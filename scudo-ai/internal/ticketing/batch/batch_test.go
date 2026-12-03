package batch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

type memoryStore struct {
	tickets []ticketing.Ticket
	updates []ticketing.Ticket
}

func (s *memoryStore) List(_ string) ([]ticketing.Ticket, error) {
	return append([]ticketing.Ticket(nil), s.tickets...), nil
}
func (s *memoryStore) Update(ticket ticketing.Ticket) (ticketing.Ticket, error) {
	s.updates = append(s.updates, ticket)
	for i := range s.tickets {
		if s.tickets[i].ID == ticket.ID {
			s.tickets[i] = ticket
			return ticket, nil
		}
	}
	return ticketing.Ticket{}, ticketing.ErrNotFound
}

type fakeRunner struct{ calls []string }

func (r *fakeRunner) Run(_ context.Context, id, model, workspace string) (ticketing.Ticket, error) {
	r.calls = append(r.calls, id)
	for _, ticket := range []ticketing.Ticket{{ID: "high-old", Title: "High old", Priority: ticketing.PriorityHigh}, {ID: "critical", Title: "Critical", Priority: ticketing.PriorityCritical}, {ID: "high-new", Title: "High new", Priority: ticketing.PriorityHigh}, {ID: "low", Title: "Low", Priority: ticketing.PriorityLow}} {
		if ticket.ID == id {
			if id == "high-old" {
				ticket.Status = ticketing.StatusFailed
				ticket.ExecutionLog = "guard blocked"
				return ticket, errors.New("guard blocked")
			}
			ticket.Status = ticketing.StatusReview
			return ticket, nil
		}
	}
	return ticketing.Ticket{}, errors.New("missing ticket")
}
func sampleTickets() []ticketing.Ticket {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return []ticketing.Ticket{
		{ID: "high-new", Title: "High new", Priority: ticketing.PriorityHigh, Status: ticketing.StatusTodo, CreatedAt: base.Add(time.Hour)},
		{ID: "done", Title: "Already done", Priority: ticketing.PriorityCritical, Status: ticketing.StatusDone, CreatedAt: base},
		{ID: "high-old", Title: "High old", Priority: ticketing.PriorityHigh, Status: ticketing.StatusTodo, CreatedAt: base},
		{ID: "critical", Title: "Critical", Priority: ticketing.PriorityCritical, Status: ticketing.StatusTodo, CreatedAt: base},
		{ID: "low", Title: "Low", Priority: ticketing.PriorityLow, Status: ticketing.StatusTodo, CreatedAt: base},
	}
}
func TestBatchPriorityOrderAndContinuesAfterFailure(t *testing.T) {
	store := &memoryStore{tickets: sampleTickets()}
	runner := &fakeRunner{}
	orchestrator, _ := New(store, runner)
	dir := t.TempDir()
	summary, err := orchestrator.Run(context.Background(), Options{Workspace: dir, ReportsDir: filepath.Join(dir, "reports")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"critical", "high-old", "high-new", "low"}
	if strings.Join(runner.calls, ",") != strings.Join(want, ",") {
		t.Fatalf("order=%v want=%v", runner.calls, want)
	}
	if summary.Succeeded != 3 || summary.Failed != 1 || summary.Skipped != 1 {
		t.Fatalf("summary=%+v", summary)
	}
	if _, err := os.Stat(summary.ReportPath); err != nil {
		t.Fatalf("report missing: %v", err)
	}
	report, err := os.ReadFile(summary.ReportPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(report), "guard blocked") || !strings.Contains(string(report), "Already done") {
		t.Fatalf("report missing outcome details: %s", report)
	}
}
func TestBatchDryRunHonorsPriorityAndLimitWithoutCallingRunner(t *testing.T) {
	store := &memoryStore{tickets: sampleTickets()}
	runner := &fakeRunner{}
	orchestrator, _ := New(store, runner)
	var progress []Outcome
	summary, err := orchestrator.Run(context.Background(), Options{MinPriority: ticketing.PriorityHigh, Limit: 1, DryRun: true, Workspace: t.TempDir()}, func(o Outcome) { progress = append(progress, o) })
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("dry-run called runner: %v", runner.calls)
	}
	if summary.Processed != 0 || summary.Skipped != 4 || len(progress) != 1 || progress[0].Status != "PLANNED" || progress[0].Ticket.ID != "critical" {
		t.Fatalf("unexpected dry-run summary=%+v progress=%+v", summary, progress)
	}
	if summary.ReportPath != "" {
		t.Fatalf("dry-run should not write report: %s", summary.ReportPath)
	}
}
func TestBatchRejectsInvalidPriorityAndLimit(t *testing.T) {
	orchestrator, _ := New(&memoryStore{}, &fakeRunner{})
	if _, err := orchestrator.Run(context.Background(), Options{MinPriority: "URGENT"}, nil); err == nil {
		t.Fatal("expected invalid priority")
	}
	if _, err := orchestrator.Run(context.Background(), Options{Limit: -1}, nil); err == nil {
		t.Fatal("expected invalid limit")
	}
}
