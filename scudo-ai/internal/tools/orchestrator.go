package tools

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

const (
	defaultTreeDepth = 3
	maxTreeDepth     = 10
	maxTreeEntries   = 1000
)

var ignoredTreeDirs = map[string]bool{
	".git": true, "node_modules": true, "target": true, "vendor": true, ".ticket-ai": true,
}

// OrchestratorExecutor exposes only workspace-tree inspection and plan persistence.
type OrchestratorExecutor struct {
	root  string
	store *ticketing.Store
}

func NewOrchestratorExecutor(workspace string, store *ticketing.Store) (*OrchestratorExecutor, error) {
	if store == nil {
		return nil, fmt.Errorf("ticket store is required")
	}
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	root, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace symlinks: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("inspect workspace: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("workspace is not a directory: %s", workspace)
	}
	return &OrchestratorExecutor{root: root, store: store}, nil
}

func OrchestratorDefinitions() []ollama.Tool {
	stringProperty := func(description string) map[string]any {
		return map[string]any{"type": "string", "description": description}
	}
	taskProperties := map[string]any{
		"sequence_order": map[string]any{"type": "integer"},
		"target_file":    stringProperty("Workspace-relative path of exactly one file to create or modify."),
		"context_deps":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Files whose signatures or interfaces are required."},
		"skill_refs":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Relevant local documentation or skill files."},
		"instruction":    stringProperty("Self-contained, precise implementation instruction."),
		"verify_cmd":     stringProperty("Optional quality-gate override for this step."),
	}
	taskRequired := []string{"sequence_order", "target_file", "context_deps", "instruction"}
	return []ollama.Tool{
		{
			Type: "function",
			Function: ollama.ToolFunction{
				Name:        "list_project_tree",
				Description: "List workspace paths to verify files and local skills. Never reads file contents. Ignores .git, node_modules, target, vendor, and .ticket-ai.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"max_depth": map[string]any{"type": "integer", "default": defaultTreeDepth, "description": "Maximum directory depth (0-10, default 3)."},
						"subpath":   stringProperty("Optional workspace-relative directory to list."),
					},
				},
			},
		},
		{
			Type: "function",
			Function: ollama.ToolFunction{
				Name:        "create_execution_plan",
				Description: "Validate and atomically save one parent ticket and its ordered single-file micro-tasks to the local SQLite backlog.",
				Parameters: map[string]any{
					"type":     "object",
					"required": []string{"title", "description", "priority", "verify_cmd", "micro_tasks"},
					"properties": map[string]any{
						"title":               stringProperty("Short, explicit feature title."),
						"description":         stringProperty("Technical context and overall objective."),
						"acceptance_criteria": stringProperty("Functional and technical validation criteria."),
						"priority":            map[string]any{"type": "string", "enum": []string{"LOW", "MEDIUM", "HIGH", "CRITICAL"}},
						"verify_cmd":          stringProperty("Default quality gate command."),
						"micro_tasks": map[string]any{
							"type": "array", "minItems": 1, "maxItems": ticketing.MaxPlanMicroTasks,
							"items": map[string]any{"type": "object", "required": taskRequired, "properties": taskProperties},
						},
					},
				},
			},
		},
	}
}

// Execute handles one orchestrator tool call and returns a JSON result for Ollama.
func (e *OrchestratorExecutor) Execute(name string, args map[string]any) string {
	if e == nil || e.store == nil {
		return encodeOrchestratorResult(orchestratorResult{Error: "orchestrator executor is not initialized"})
	}
	switch name {
	case "list_project_tree":
		depth, err := parseTreeDepth(args["max_depth"])
		if err != nil {
			return encodeOrchestratorResult(orchestratorResult{Error: err.Error()})
		}
		subpath, _ := args["subpath"].(string)
		tree, err := e.listProjectTree(subpath, depth)
		if err != nil {
			return encodeOrchestratorResult(orchestratorResult{Error: err.Error()})
		}
		return encodeOrchestratorResult(orchestratorResult{Success: true, Tree: tree})
	case "create_execution_plan":
		plan, err := e.createExecutionPlan(args)
		if err != nil {
			return encodeOrchestratorResult(orchestratorResult{Error: err.Error()})
		}
		return encodeOrchestratorResult(orchestratorResult{Success: true, Plan: &plan})
	default:
		return encodeOrchestratorResult(orchestratorResult{Error: fmt.Sprintf("unknown orchestrator tool %q", name)})
	}
}

type orchestratorResult struct {
	Success bool                     `json:"success"`
	Error   string                   `json:"error,omitempty"`
	Tree    string                   `json:"tree,omitempty"`
	Plan    *ticketing.ExecutionPlan `json:"plan,omitempty"`
}

func encodeOrchestratorResult(result orchestratorResult) string {
	data, err := json.Marshal(result)
	if err != nil {
		return `{"success":false,"error":"encode tool result"}`
	}
	return string(data)
}

type executionPlanArguments struct {
	Title              string               `json:"title"`
	Description        string               `json:"description"`
	AcceptanceCriteria string               `json:"acceptance_criteria"`
	Priority           ticketing.Priority   `json:"priority"`
	VerifyCmd          string               `json:"verify_cmd"`
	MicroTasks         []executionMicroTask `json:"micro_tasks"`
}

type executionMicroTask struct {
	SequenceOrder int      `json:"sequence_order"`
	TargetFile    string   `json:"target_file"`
	ContextDeps   []string `json:"context_deps"`
	SkillRefs     []string `json:"skill_refs"`
	Instruction   string   `json:"instruction"`
	VerifyCmd     string   `json:"verify_cmd"`
}

func (e *OrchestratorExecutor) createExecutionPlan(args map[string]any) (ticketing.ExecutionPlan, error) {
	data, err := json.Marshal(args)
	if err != nil {
		return ticketing.ExecutionPlan{}, fmt.Errorf("encode create_execution_plan arguments: %w", err)
	}
	var input executionPlanArguments
	if err := json.Unmarshal(data, &input); err != nil {
		return ticketing.ExecutionPlan{}, fmt.Errorf("decode create_execution_plan arguments: %w", err)
	}
	switch input.Priority {
	case ticketing.PriorityLow, ticketing.PriorityMedium, ticketing.PriorityHigh, ticketing.PriorityCritical:
	default:
		return ticketing.ExecutionPlan{}, fmt.Errorf("priority must be LOW, MEDIUM, HIGH, or CRITICAL")
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.VerifyCmd = strings.TrimSpace(input.VerifyCmd)
	if input.Description == "" || input.VerifyCmd == "" {
		return ticketing.ExecutionPlan{}, fmt.Errorf("description and verify_cmd are required")
	}
	if len(input.MicroTasks) == 0 || len(input.MicroTasks) > ticketing.MaxPlanMicroTasks {
		return ticketing.ExecutionPlan{}, fmt.Errorf("micro_tasks must contain between 1 and %d tasks", ticketing.MaxPlanMicroTasks)
	}
	tasks := make([]ticketing.MicroTask, 0, len(input.MicroTasks))
	for i, task := range input.MicroTasks {
		if task.SequenceOrder != i+1 {
			return ticketing.ExecutionPlan{}, fmt.Errorf("micro_tasks must be ordered consecutively starting at 1")
		}
		if strings.TrimSpace(task.Instruction) == "" {
			return ticketing.ExecutionPlan{}, fmt.Errorf("micro_task %d instruction is required", i+1)
		}
		targetFile, err := validateOrchestratorPath(e.root, task.TargetFile)
		if err != nil {
			return ticketing.ExecutionPlan{}, fmt.Errorf("micro_task %d target_file: %w", i+1, err)
		}
		contextDeps, err := normalizeOrchestratorPaths(e.root, task.ContextDeps)
		if err != nil {
			return ticketing.ExecutionPlan{}, fmt.Errorf("micro_task %d context_deps: %w", i+1, err)
		}
		skillRefs, err := normalizeOrchestratorPaths(e.root, task.SkillRefs)
		if err != nil {
			return ticketing.ExecutionPlan{}, fmt.Errorf("micro_task %d skill_refs: %w", i+1, err)
		}
		tasks = append(tasks, ticketing.MicroTask{
			SequenceOrder:       task.SequenceOrder,
			Title:               filepath.Base(targetFile),
			Description:         strings.TrimSpace(task.Instruction),
			TargetFile:          filepath.ToSlash(targetFile),
			DependencyContracts: contextDeps,
			Skills:              skillRefs,
			VerifyCmd:           strings.TrimSpace(task.VerifyCmd),
		})
	}
	ticket, err := e.store.ImportPlan(ticketing.Ticket{
		Title: input.Title, Description: input.Description,
		AcceptanceCriteria: input.AcceptanceCriteria, Priority: input.Priority, VerifyCmd: input.VerifyCmd,
	}, tasks)
	if err != nil {
		return ticketing.ExecutionPlan{}, err
	}
	return ticketing.ExecutionPlan{Ticket: ticket, MicroTasks: ticket.MicroTasks}, nil
}

func normalizeOrchestratorPaths(root string, paths []string) ([]string, error) {
	normalized := make([]string, 0, len(paths))
	for _, path := range paths {
		cleaned, err := validateOrchestratorPath(root, path)
		if err != nil {
			return nil, fmt.Errorf("path %q: %w", path, err)
		}
		normalized = append(normalized, filepath.ToSlash(cleaned))
	}
	return normalized, nil
}

func validateOrchestratorPath(root, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.Contains(value, "\\") || filepath.IsAbs(filepath.FromSlash(value)) {
		return "", fmt.Errorf("path must be workspace-relative")
	}
	cleaned := filepath.Clean(filepath.FromSlash(value))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path must stay within the workspace")
	}
	target := filepath.Join(root, cleaned)
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path must stay within the workspace")
	}
	probe := target
	for {
		resolved, resolveErr := filepath.EvalSymlinks(probe)
		if resolveErr == nil {
			relative, err = filepath.Rel(root, resolved)
			if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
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
	return cleaned, nil
}

func parseTreeDepth(value any) (int, error) {
	if value == nil {
		return defaultTreeDepth, nil
	}
	var depth int
	switch number := value.(type) {
	case int:
		depth = number
	case int64:
		depth = int(number)
	case float64:
		if number != float64(int(number)) {
			return 0, fmt.Errorf("max_depth must be an integer")
		}
		depth = int(number)
	default:
		return 0, fmt.Errorf("max_depth must be an integer")
	}
	if depth < 0 || depth > maxTreeDepth {
		return 0, fmt.Errorf("max_depth must be between 0 and %d", maxTreeDepth)
	}
	return depth, nil
}

func (e *OrchestratorExecutor) listProjectTree(subpath string, maxDepth int) (string, error) {
	root := e.root
	if strings.TrimSpace(subpath) != "" && subpath != "." {
		cleaned := filepath.Clean(filepath.FromSlash(subpath))
		if strings.Contains(subpath, "\\") || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("subpath must stay within the workspace")
		}
		for _, component := range strings.Split(filepath.ToSlash(cleaned), "/") {
			if ignoredTreeDirs[component] {
				return "", fmt.Errorf("subpath targets an ignored directory")
			}
		}
		target := filepath.Join(root, cleaned)
		resolved, err := filepath.EvalSymlinks(target)
		if err != nil {
			return "", fmt.Errorf("resolve subpath: %w", err)
		}
		relative, err := filepath.Rel(root, resolved)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("subpath resolves outside the workspace")
		}
		for _, component := range strings.Split(filepath.ToSlash(relative), "/") {
			if ignoredTreeDirs[component] {
				return "", fmt.Errorf("subpath resolves to an ignored directory")
			}
		}
		info, err := os.Stat(resolved)
		if err != nil {
			return "", fmt.Errorf("inspect subpath: %w", err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("subpath is not a directory")
		}
		root = resolved
	}

	var lines []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if entry.IsDir() && ignoredTreeDirs[entry.Name()] {
			return filepath.SkipDir
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		depth := strings.Count(relative, string(filepath.Separator)) + 1
		if depth > maxDepth {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			name += "/"
		}
		lines = append(lines, strings.Repeat("  ", depth-1)+name)
		if len(lines) >= maxTreeEntries {
			return fs.SkipAll
		}
		if entry.IsDir() && depth >= maxDepth {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("list project tree: %w", err)
	}
	return strings.Join(lines, "\n"), nil
}
