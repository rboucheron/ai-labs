package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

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
