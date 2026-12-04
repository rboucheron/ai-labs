package cli

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

func TestReorderTicketRunArgsSupportsFlagsAfterTicketID(t *testing.T) {
	input := []string{"ticket-123", "--model", "qwen3.5:4b", "--timeout", "45m", "--on-success=done"}
	got := reorderTicketRunArgs(input)
	want := []string{"--model", "qwen3.5:4b", "--timeout", "45m", "--on-success=done", "ticket-123"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reorderTicketRunArgs()=%v, want %v", got, want)
	}
}

func TestTicketImportLoadsParentAndOrderedMicroTasks(t *testing.T) {
	root := t.TempDir()
	if err := ticketing.InitProject(root); err != nil {
		t.Fatal(err)
	}
	planPath := filepath.Join(root, "plan.json")
	plan := `{
		"ticket": {
			"title": "Build a feature",
			"description": "Parent scope",
			"acceptance_criteria": "Feature works",
			"priority": "HIGH",
			"verify_cmd": "go test ./..."
		},
		"micro_tasks": [
			{"sequence_order": 2, "title": "Add tests", "target_file": "feature_test.go"},
			{"sequence_order": 1, "title": "Add implementation", "target_file": "feature.go"}
		]
	}`
	if err := os.WriteFile(planPath, []byte(plan), 0o600); err != nil {
		t.Fatal(err)
	}
	previousDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(previousDir); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	}()

	if err := Run(context.Background(), []string{"ticket", "import", planPath}); err != nil {
		t.Fatalf("Run(ticket import): %v", err)
	}
	store, err := ticketing.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	tickets, err := store.List("")
	if err != nil {
		t.Fatal(err)
	}
	if len(tickets) != 1 || tickets[0].VerifyCmd != "go test ./..." ||
		len(tickets[0].MicroTasks) != 2 || tickets[0].MicroTasks[0].Title != "Add implementation" ||
		tickets[0].MicroTasks[1].Title != "Add tests" {
		t.Fatalf("imported ticket plan = %+v", tickets)
	}
	if err := Run(context.Background(), []string{
		"ticket", "subtask", "add", tickets[0].ID, "--title", "Document API", "--target-file", "README.md",
	}); err != nil {
		t.Fatalf("Run(ticket subtask add): %v", err)
	}
	ticket, err := store.GetByID(tickets[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ticket.MicroTasks) != 3 || ticket.MicroTasks[2].SequenceOrder != 3 ||
		ticket.MicroTasks[2].Title != "Document API" {
		t.Fatalf("subtask was not appended in sequence: %+v", ticket.MicroTasks)
	}
}

func TestTicketImportRejectsUnknownPlanFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(path, []byte(`{"ticket":{"title":"Bad","unknown":"field"},"micro_tasks":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := importTicketPlan(path)
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("importTicketPlan() error = %v, want unknown-field error", err)
	}
}
