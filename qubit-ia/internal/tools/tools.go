package tools

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rboucheron/AI-Labs/qubit-ia/internal/ollama"
)

type Executor struct {
	root    string
	reader  *bufio.Reader
	approve func(string) bool
}

func New(root string, reader *bufio.Reader) (*Executor, error) {
	return newExecutor(root, reader, nil)
}

// NewWithApproval creates an executor whose sensitive operations are approved
// by the supplied callback. It is intended for non-interactive clients such as
// the local web interface.
func NewWithApproval(root string, approve func(string) bool) (*Executor, error) {
	return newExecutor(root, nil, approve)
}

func newExecutor(root string, reader *bufio.Reader, approve func(string) bool) (*Executor, error) {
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
		{Type: "function", Function: ollama.ToolFunction{Name: "list_files", Description: "List files in the current workspace, excluding dependency and VCS directories.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"dir": stringProperty("Workspace-relative directory; defaults to .")}, "required": []string{"dir"}}}},
		{Type: "function", Function: ollama.ToolFunction{Name: "read_file", Description: "Read a UTF-8 text file inside the current workspace.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": stringProperty("Workspace-relative file path")}, "required": []string{"path"}}}},
		{Type: "function", Function: ollama.ToolFunction{Name: "write_file", Description: "Create or replace a file after explicit user confirmation.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": stringProperty("Workspace-relative file path"), "content": stringProperty("Complete file content")}, "required": []string{"path", "content"}}}},
		{Type: "function", Function: ollama.ToolFunction{Name: "run_cmd", Description: "Run a command in the workspace after explicit user confirmation. Prefer read-only QA and Git commands.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"command": stringProperty("Command line to execute")}, "required": []string{"command"}}}},
	}
}

func (e *Executor) Execute(name string, args map[string]any) string {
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
			if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "node_modules" || entry.Name() == "vendor") {
				return filepath.SkipDir
			}
			if !entry.IsDir() {
				rel, _ := filepath.Rel(e.root, path)
				entries = append(entries, rel)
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
		if !e.confirm("Write " + fmt.Sprintf("%d bytes to %q", len(content), path) + "?") {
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
		if strings.TrimSpace(command) == "" {
			return "Command cannot be empty."
		}
		if !e.confirm("Run command: " + command + "?") {
			return "Command cancelled by user."
		}
		cmd := exec.Command("sh", "-c", command)
		cmd.Dir = e.root
		var output bytes.Buffer
		cmd.Stdout = &output
		cmd.Stderr = &output
		err := cmd.Run()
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

func (e *Executor) confirm(prompt string) bool {
	if e.approve != nil {
		return e.approve(prompt)
	}
	fmt.Printf("\n[Confirmation required] %s [y/N]: ", prompt)
	answer, _ := e.reader.ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
