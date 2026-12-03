package tools

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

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
		return ticketing.ExecutionPlan{}, fmt.Errorf("persist execution plan: %w", err)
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
