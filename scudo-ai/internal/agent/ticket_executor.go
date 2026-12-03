package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/catalog"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/memoryguard"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing/runner"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/tools"
)

// TicketExecutor adapts the existing Ollama agent and guarded workspace tools
// to the ticket runner's non-interactive AgentExecutor contract.
type TicketExecutor struct {
	client        *ollama.Client
	maxIterations int
}

func NewTicketExecutor(client *ollama.Client) *TicketExecutor {
	return &TicketExecutor{client: client, maxIterations: 8}
}

func (e *TicketExecutor) Execute(ctx context.Context, request runner.ExecutionRequest) (runner.ExecutionResult, error) {
	if e == nil || e.client == nil {
		return runner.ExecutionResult{}, fmt.Errorf("Ollama client is required")
	}
	if strings.TrimSpace(request.Model) == "" {
		return runner.ExecutionResult{}, fmt.Errorf("model is required")
	}
	model, known := catalog.Find(request.Model)
	if known && !model.SupportsTools {
		return runner.ExecutionResult{}, fmt.Errorf("model %q does not support tool calling; autonomous execution requires a tool-capable model", request.Model)
	}
	installed, err := e.client.ListModels(ctx)
	if err != nil {
		return runner.ExecutionResult{}, fmt.Errorf("inspect installed Ollama models: %w", err)
	}
	var modelSize int64
	for _, candidate := range installed {
		if candidate.Name == request.Model || candidate.Name == request.Model+":latest" {
			modelSize = candidate.Size
			break
		}
	}
	if modelSize == 0 {
		return runner.ExecutionResult{}, fmt.Errorf("model %q is not installed", request.Model)
	}
	memory, supported, err := memoryguard.Check(ctx, modelSize)
	if err != nil {
		return runner.ExecutionResult{}, fmt.Errorf("check model memory requirements: %w", err)
	}
	if supported && memory.FreePercent < memory.RequiredPercent {
		return runner.ExecutionResult{}, fmt.Errorf("model launch blocked by memory guard: %d%% free memory; %s requires at least %d%%", memory.FreePercent, request.Model, memory.RequiredPercent)
	}
	executor, err := tools.NewWithApproval(request.Workspace, func(action tools.Action) bool {
		// Headless ticket execution auto-approves the action request, but never
		// bypasses safePath, validateCommand, sensitive-file checks or allowlists.
		// The guards remain authoritative and reject disallowed operations.
		return true
	})
	if err != nil {
		return runner.ExecutionResult{}, fmt.Errorf("initialize guarded workspace tools: %w", err)
	}

	history := []ollama.Message{
		{Role: "system", Content: request.Prompt.System},
		{Role: "user", Content: request.Prompt.User},
	}
	var log strings.Builder
	var summary string
	for iteration := 0; iteration < e.maxIterations; iteration++ {
		if err := ctx.Err(); err != nil {
			return runner.ExecutionResult{Log: log.String(), Summary: summary}, err
		}
		message, err := e.client.Chat(ctx, request.Model, history, tools.Definitions(), false)
		if err != nil {
			return runner.ExecutionResult{Log: log.String(), Summary: summary}, fmt.Errorf("agent model request: %w", err)
		}
		history = append(history, message)
		if len(message.ToolCalls) == 0 {
			summary = strings.TrimSpace(message.Content)
			if summary == "" {
				return runner.ExecutionResult{Log: log.String()}, fmt.Errorf("agent returned an empty completion")
			}
			fmt.Fprintf(&log, "Agent completed after %d iteration(s).\n", iteration+1)
			return runner.ExecutionResult{Summary: summary, Log: log.String()}, nil
		}
		for _, call := range message.ToolCalls {
			if err := ctx.Err(); err != nil {
				return runner.ExecutionResult{Log: log.String(), Summary: summary}, err
			}
			name := call.Function.Name
			result := executor.ExecuteContext(ctx, name, call.Function.Arguments)
			fmt.Fprintf(&log, "[%d] %s\n%s\n", iteration+1, name, result)
			if isGuardRejection(result) {
				return runner.ExecutionResult{Log: log.String()}, fmt.Errorf("security guard rejected %s: %s", name, result)
			}
			history = append(history, ollama.Message{Role: "tool", ToolName: name, Content: result})
		}
	}
	return runner.ExecutionResult{Log: log.String(), Summary: summary}, fmt.Errorf("agent reached the maximum of %d tool iterations", e.maxIterations)
}

func isGuardRejection(result string) bool {
	lower := strings.ToLower(strings.TrimSpace(result))
	for _, marker := range []string{"blocked by security policy", "command blocked", "access to sensitive", "absolute paths are not allowed", "path is outside the workspace", "path resolves outside the workspace", "not in the allowed command list", "shell interpreters are disabled", "privilege escalation is forbidden", "network transfer commands are disabled", "action cancelled by user", "unknown tool"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// Compile-time assertion that the adapter satisfies the ticket runner contract.
var _ runner.AgentExecutor = (*TicketExecutor)(nil)
