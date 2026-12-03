package runner

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

type memoryStore struct {
	ticket  ticketing.Ticket
	updates []ticketing.Ticket
}

func (s *memoryStore) GetByID(id string) (ticketing.Ticket, error) {
	if s.ticket.ID != id {
		return ticketing.Ticket{}, ticketing.ErrNotFound
	}
	return s.ticket, nil
}
func (s *memoryStore) Update(ticket ticketing.Ticket) (ticketing.Ticket, error) {
	s.ticket = ticket
	s.updates = append(s.updates, ticket)
	return ticket, nil
}

type mockAgent struct {
	result ExecutionResult
	err    error
	called chan struct{}
}

func (m mockAgent) Execute(ctx context.Context, request ExecutionRequest) (ExecutionResult, error) {
	if request.Model != "local-model" {
		return ExecutionResult{}, errors.New("wrong model")
	}
	if request.Prompt.User == "" {
		return ExecutionResult{}, errors.New("empty prompt")
	}
	if m.called != nil {
		close(m.called)
	}
	if m.err != nil {
		return m.result, m.err
	}
	return m.result, nil
}

func testStore() *memoryStore {
	return &memoryStore{ticket: ticketing.Ticket{ID: "ticket-1", Title: "Implement task", Description: "Details", Status: ticketing.StatusTodo}}
}

func TestRunnerSuccessPersistsLifecycle(t *testing.T) {
	store := testStore()
	runner, err := New(store, mockAgent{result: ExecutionResult{Summary: "Implemented endpoint", Log: "go test ./... passed"}}, time.Minute, ticketing.StatusReview)
	if err != nil {
		t.Fatal(err)
	}
	got, err := runner.Run(context.Background(), "ticket-1", "local-model", "/workspace")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.updates) != 2 {
		t.Fatalf("updates=%d, want IN_PROGRESS and REVIEW", len(store.updates))
	}
	if store.updates[0].Status != ticketing.StatusInProgress {
		t.Fatalf("first status=%s", store.updates[0].Status)
	}
	if got.Status != ticketing.StatusReview || got.AssignedModel != "local-model" {
		t.Fatalf("final ticket=%+v", got)
	}
	if !strings.Contains(got.ExecutionLog, "Implemented endpoint") {
		t.Fatal("execution summary not persisted")
	}
}

func TestRunnerFailurePersistsReason(t *testing.T) {
	store := testStore()
	runner, _ := New(store, mockAgent{err: errors.New("guard blocked: path outside workspace")}, time.Minute, ticketing.StatusReview)
	got, err := runner.Run(context.Background(), "ticket-1", "local-model", "/workspace")
	if err == nil {
		t.Fatal("expected agent error")
	}
	if got.Status != ticketing.StatusFailed || !strings.Contains(got.ExecutionLog, "guard blocked") {
		t.Fatalf("failure not persisted: %+v", got)
	}
}

func TestRunnerTimeoutPersistsFailure(t *testing.T) {
	store := testStore()
	blocker := mockAgent{called: make(chan struct{})}
	// The mock waits for cancellation to emulate an agent blocked by an execution timeout.
	waiting := agentWaiter{called: blocker.called}
	runner, _ := New(store, waiting, 10*time.Millisecond, ticketing.StatusDone)
	got, err := runner.Run(context.Background(), "ticket-1", "local-model", "/workspace")
	if !errors.Is(err, ErrExecutionTimeout) {
		t.Fatalf("error=%v, want timeout", err)
	}
	if got.Status != ticketing.StatusFailed || !strings.Contains(got.ExecutionLog, "deadline exceeded") {
		t.Fatalf("timeout not persisted: %+v", got)
	}
}

type agentWaiter struct{ called chan struct{} }

func (a agentWaiter) Execute(ctx context.Context, _ ExecutionRequest) (ExecutionResult, error) {
	select {
	case <-ctx.Done():
		return ExecutionResult{Log: "agent interrupted"}, ctx.Err()
	case <-time.After(time.Second):
		return ExecutionResult{}, nil
	}
}

func TestRunnerRejectsAlreadyRunningAndInvalidSuccessStatus(t *testing.T) {
	store := testStore()
	store.ticket.Status = ticketing.StatusInProgress
	runner, _ := New(store, mockAgent{}, time.Minute, ticketing.StatusReview)
	if _, err := runner.Run(context.Background(), "ticket-1", "local-model", "/workspace"); err == nil {
		t.Fatal("expected already-running error")
	}
	if _, err := New(store, mockAgent{}, time.Minute, ticketing.StatusFailed); !errors.Is(err, ErrInvalidSuccessStatus) {
		t.Fatalf("invalid status error=%v", err)
	}
}
