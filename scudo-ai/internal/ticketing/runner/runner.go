package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

var (
	ErrExecutionTimeout     = errors.New("ticket execution timed out")
	ErrInvalidSuccessStatus = errors.New("success status must be REVIEW or DONE")
)

// AgentExecutor decouples ticket lifecycle management from the concrete AI agent.
type AgentExecutor interface {
	Execute(ctx context.Context, request ExecutionRequest) (ExecutionResult, error)
}

type ExecutionRequest struct {
	Workspace string
	Model     string
	Prompt    Prompt
}

type ExecutionResult struct {
	Summary string
	Log     string
}

type TicketStore interface {
	GetByID(id string) (ticketing.Ticket, error)
	Update(ticket ticketing.Ticket) (ticketing.Ticket, error)
}

type TicketRunner struct {
	store         TicketStore
	executor      AgentExecutor
	timeout       time.Duration
	successStatus ticketing.Status
}

func New(store TicketStore, executor AgentExecutor, timeout time.Duration, successStatus ticketing.Status) (*TicketRunner, error) {
	if store == nil {
		return nil, fmt.Errorf("ticket store is required")
	}
	if executor == nil {
		return nil, fmt.Errorf("agent executor is required")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("execution timeout must be positive")
	}
	if successStatus == "" {
		successStatus = ticketing.StatusReview
	}
	if successStatus != ticketing.StatusReview && successStatus != ticketing.StatusDone {
		return nil, ErrInvalidSuccessStatus
	}
	return &TicketRunner{store: store, executor: executor, timeout: timeout, successStatus: successStatus}, nil
}

// Run executes a ticket and persists every terminal outcome.
func (r *TicketRunner) Run(ctx context.Context, id, model, workspace string) (ticketing.Ticket, error) {
	ticket, err := r.store.GetByID(id)
	if err != nil {
		return ticketing.Ticket{}, fmt.Errorf("load ticket: %w", err)
	}
	if ticket.Status == ticketing.StatusInProgress {
		return ticketing.Ticket{}, fmt.Errorf("ticket %s is already IN_PROGRESS", id)
	}
	if strings.TrimSpace(model) == "" {
		model = ticket.AssignedModel
	}
	if strings.TrimSpace(model) == "" {
		return ticketing.Ticket{}, fmt.Errorf("no model specified and ticket has no assigned model")
	}

	ticket.Status = ticketing.StatusInProgress
	ticket.AssignedModel = model
	ticket.ExecutionLog = "Execution started at " + time.Now().UTC().Format(time.RFC3339)
	ticket, err = r.store.Update(ticket)
	if err != nil {
		return ticketing.Ticket{}, fmt.Errorf("mark ticket IN_PROGRESS: %w", err)
	}

	prompt := (PromptBuilder{}).Build(ticket)
	execCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	result, execErr := r.executor.Execute(execCtx, ExecutionRequest{Workspace: workspace, Model: model, Prompt: prompt})
	if errors.Is(execCtx.Err(), context.DeadlineExceeded) {
		execErr = fmt.Errorf("%w: %v", ErrExecutionTimeout, execCtx.Err())
	} else if execCtx.Err() != nil {
		execErr = execCtx.Err()
	}
	if execErr != nil {
		reason := execErr.Error()
		log := strings.TrimSpace(result.Log + "\nExecution failed: " + reason)
		if result.Summary != "" {
			log += "\nPartial summary: " + result.Summary
		}
		ticket.Status = ticketing.StatusFailed
		ticket.ExecutionLog = log
		updated, updateErr := r.store.Update(ticket)
		if updateErr != nil {
			return ticketing.Ticket{}, fmt.Errorf("execution failed (%s); persist FAILED status: %w", reason, updateErr)
		}
		return updated, execErr
	}

	ticket.Status = r.successStatus
	ticket.ExecutionLog = strings.TrimSpace(result.Log + "\n" + result.Summary)
	if ticket.ExecutionLog == "" {
		ticket.ExecutionLog = "Agent completed without returning a summary."
	}
	updated, err := r.store.Update(ticket)
	if err != nil {
		return ticketing.Ticket{}, fmt.Errorf("persist successful execution: %w", err)
	}
	return updated, nil
}
