package tools

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
)

type Executor struct {
	root    string
	reader  *bufio.Reader
	approve func(Action) bool
}

func New(root string, reader *bufio.Reader) (*Executor, error) {
	return newExecutor(root, reader, nil)
}

// NewWithApproval creates an executor whose sensitive operations are approved
// by the supplied callback. It is intended for non-interactive clients.
func NewWithApproval(root string, approve func(Action) bool) (*Executor, error) {
	return newExecutor(root, nil, approve)
}

func newExecutor(root string, reader *bufio.Reader, approve func(Action) bool) (*Executor, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace symlinks: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, fmt.Errorf("inspect workspace: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("workspace is not a directory: %s", root)
	}
	if reader == nil && approve == nil {
		reader = bufio.NewReader(os.Stdin)
	}
	return &Executor{root: resolved, reader: reader, approve: approve}, nil
}

func Definitions() []ollama.Tool {
	stringProperty := func(description string) map[string]any {
		return map[string]any{"type": "string", "description": description}
	}
	return []ollama.Tool{
		{Type: "function", Function: ollama.ToolFunction{Name: "list_files", Description: "List non-sensitive files in the current workspace. Secret and credential files are hidden.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"dir": stringProperty("Workspace-relative directory; defaults to .")}, "required": []string{"dir"}}}},
		{Type: "function", Function: ollama.ToolFunction{Name: "read_file", Description: "Read a non-sensitive UTF-8 text file inside the current workspace. Credential and secret files are blocked.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": stringProperty("Workspace-relative file path")}, "required": []string{"path"}}}},
		{Type: "function", Function: ollama.ToolFunction{Name: "write_file", Description: "Create or replace a workspace file after showing an explicit action preview and receiving user confirmation. Secret and credential paths are blocked.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": stringProperty("Workspace-relative file path"), "content": stringProperty("Complete file content")}, "required": []string{"path", "content"}}}},
		{Type: "function", Function: ollama.ToolFunction{Name: "run_cmd", Description: "Run one allowlisted command in the workspace without a shell. Shell operators, command chaining, redirection, interpreters, destructive commands, network tools, absolute paths and paths outside the workspace are blocked. Every command requires explicit user approval.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"command": stringProperty("A single command with arguments; shell syntax is not supported")}, "required": []string{"command"}}}},
	}
}

func (e *Executor) Execute(name string, args map[string]any) string {
	return e.ExecuteContext(context.Background(), name, args)
}

// ExecuteContext runs one guarded tool and cancels subprocesses when ctx expires.
func (e *Executor) ExecuteContext(ctx context.Context, name string, args map[string]any) string {
	if err := ctx.Err(); err != nil {
		return "Tool execution cancelled: " + err.Error()
	}
	switch name {
	case "list_files":
		dir, _ := args["dir"].(string)
		if dir == "" {
			dir = "."
		}
		target, err := e.safePath(dir)
		if err != nil {
			return err.Error()
		}
		var entries []string
		err = filepath.WalkDir(target, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "node_modules" || entry.Name() == "vendor" || isSensitivePath(entry.Name())) {
				return filepath.SkipDir
			}
			if !entry.IsDir() {
				rel, _ := filepath.Rel(e.root, path)
				if !isSensitivePath(rel) {
					entries = append(entries, rel)
				}
			}
			if len(entries) >= 200 {
				return fs.SkipAll
			}
			return nil
		})
		if err != nil {
			return fmt.Sprintf("list files: %v", err)
		}
		return strings.Join(entries, "\n")
	case "read_file":
		path, _ := args["path"].(string)
		target, err := e.safePath(path)
		if err != nil {
			return err.Error()
		}
		data, err := os.ReadFile(target)
		if err != nil {
			return fmt.Sprintf("read file: %v", err)
		}
		if len(data) > 16*1024 {
			data = data[:16*1024]
			return string(data) + "\n[Output truncated at 16 KiB]"
		}
		return string(data)
	case "write_file":
		path, _ := args["path"].(string)
		content, _ := args["content"].(string)
		target, err := e.safePath(path)
		if err != nil {
			return err.Error()
		}
		preview := content
		if len(preview) > 1200 {
			preview = preview[:1200] + "\n[Preview truncated]"
		}
		action := Action{Tool: "write_file", Summary: "Create or replace a workspace file", Target: path, Workspace: e.root, Risk: "high", Reason: fmt.Sprintf("This writes %d bytes. Existing content may be overwritten.", len(content)), Preview: preview}
		if !e.confirm(action) {
			return "Action cancelled by user."
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return fmt.Sprintf("create parent directory: %v", err)
		}
		if err := os.WriteFile(target, []byte(content), 0644); err != nil {
			return fmt.Sprintf("write file: %v", err)
		}
		return "File written successfully."
	case "run_cmd":
		command, _ := args["command"].(string)
		argv, err := validateCommand(command)
		if err != nil {
			return "Command blocked by security policy: " + err.Error()
		}
		action := Action{Tool: "run_cmd", Summary: "Execute an allowlisted command in the workspace", Command: command, Workspace: e.root, Risk: "high", Reason: "Commands run with your macOS user permissions and may execute project scripts or modify project files."}
		if !e.confirm(action) {
			return "Command cancelled by user."
		}
		executable, err := exec.LookPath(argv[0])
		if err != nil {
			return fmt.Sprintf("command unavailable: %v", err)
		}
		if !filepath.IsAbs(executable) {
			return "Command blocked: executable path must be absolute."
		}
		executable, err = filepath.EvalSymlinks(executable)
		if err != nil {
			return fmt.Sprintf("resolve executable: %v", err)
		}
		relative, err := filepath.Rel(e.root, executable)
		if err != nil || relative == "." || !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && relative != ".." {
			return "Command blocked: executables located inside the workspace are not trusted."
		}
		cmd := exec.CommandContext(ctx, executable, argv[1:]...)
		cmd.Dir = e.root
		var output bytes.Buffer
		cmd.Stdout, cmd.Stderr = &output, &output
		err = cmd.Run()
		result := output.String()
		if len(result) > 12*1024 {
			result = result[len(result)-12*1024:] + "\n[Output truncated]"
		}
		if err != nil {
			return fmt.Sprintf("Command failed: %v\n%s", err, result)
		}
		return result
	default:
		return "Unknown tool."
	}
}

func (e *Executor) safePath(path string) (string, error) {
	if filepath.IsAbs(path) {
		return "", fmt.Errorf("absolute paths are not allowed")
	}
	if isSensitivePath(path) {
		return "", fmt.Errorf("access to sensitive or credential files is blocked")
	}
	target := filepath.Join(e.root, filepath.Clean(path))
	rel, err := filepath.Rel(e.root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path is outside the workspace")
	}
	probe := target
	for {
		resolved, resolveErr := filepath.EvalSymlinks(probe)
		if resolveErr == nil {
			rel, relErr := filepath.Rel(e.root, resolved)
			if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return "", fmt.Errorf("path resolves outside the workspace")
			}
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}
	return target, nil
}

func (e *Executor) confirm(action Action) bool {
	if e.approve != nil {
		return e.approve(action)
	}
	fmt.Printf("\n[Confirmation required]\n%s\nApprove? [y/N]: ", action.String())
	answer, _ := e.reader.ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
