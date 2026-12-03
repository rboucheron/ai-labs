package ticketing

import (
	"errors"
	"testing"
	"time"
)

func TestCRUDLifecycle(t *testing.T) {
	root := t.TempDir()
	if err := InitProject(root); err != nil {
		t.Fatal(err)
	}
	store, err := Open(root)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	created, err := store.Create(Ticket{
		Title:              "  Add local backlog  ",
		Description:        "Persist an agent prompt",
		AcceptanceCriteria: "The ticket can be retrieved",
		Priority:           PriorityHigh,
		AssignedModel:      "qwen2.5-coder:7b",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID == "" || created.Status != StatusTodo || created.Priority != PriorityHigh {
		t.Fatalf("unexpected created ticket: %+v", created)
	}
	if created.VerifyCmd != "" {
		t.Fatalf("new ticket verify command = %q, want empty default", created.VerifyCmd)
	}
	if created.Title != "Add local backlog" || created.CreatedAt.IsZero() || !created.CreatedAt.Equal(created.UpdatedAt) {
		t.Fatalf("ticket fields were not normalized: %+v", created)
	}

	got, err := store.GetByID(created.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got.Description != created.Description || got.AcceptanceCriteria != created.AcceptanceCriteria {
		t.Fatalf("GetByID() returned different content: %+v", got)
	}

	all, err := store.List("")
	if err != nil || len(all) != 1 || all[0].ID != created.ID {
		t.Fatalf("List(all) = %+v, %v", all, err)
	}
	filtered, err := store.List(string(StatusTodo))
	if err != nil || len(filtered) != 1 {
		t.Fatalf("List(TODO) = %+v, %v", filtered, err)
	}
	filtered, err = store.List(string(StatusDone))
	if err != nil || len(filtered) != 0 {
		t.Fatalf("List(DONE) = %+v, %v", filtered, err)
	}

	time.Sleep(2 * time.Millisecond)
	updated, err := store.Update(Ticket{
		ID: created.ID, Title: "Backlog persistence", Description: "Updated prompt",
		AcceptanceCriteria: "Updated criteria", Status: StatusInProgress,
		Priority: PriorityCritical, AssignedModel: "qwen-local", ExecutionLog: "Started",
		VerifyCmd: "go vet ./...",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Title != "Backlog persistence" || updated.Status != StatusInProgress ||
		updated.Priority != PriorityCritical || updated.ExecutionLog != "Started" ||
		updated.VerifyCmd != "go vet ./..." {
		t.Fatalf("Update() did not persist fields: %+v", updated)
	}
	if !updated.UpdatedAt.After(created.UpdatedAt) || !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("timestamps not maintained: created=%v updated=%v", created, updated)
	}

	if err := store.Delete(created.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := store.GetByID(created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByID() after delete error = %v, want ErrNotFound", err)
	}
	if err := store.Delete(created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second Delete() error = %v, want ErrNotFound", err)
	}
}

func TestCRUDNotInitialized(t *testing.T) {
	var store *Store
	if _, err := store.Create(Ticket{Title: "x"}); !errors.Is(err, ErrNotInitialized) {
		t.Errorf("Create() error = %v", err)
	}
	if _, err := store.GetByID("id"); !errors.Is(err, ErrNotInitialized) {
		t.Errorf("GetByID() error = %v", err)
	}
	if _, err := store.List(""); !errors.Is(err, ErrNotInitialized) {
		t.Errorf("List() error = %v", err)
	}
	if _, err := store.Update(Ticket{ID: "id", Title: "x"}); !errors.Is(err, ErrNotInitialized) {
		t.Errorf("Update() error = %v", err)
	}
	if err := store.Delete("id"); !errors.Is(err, ErrNotInitialized) {
		t.Errorf("Delete() error = %v", err)
	}
}

func TestCreateAndUpdateValidation(t *testing.T) {
	store := newTestStore(t)
	if _, err := store.Create(Ticket{}); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("Create(empty) error = %v, want ErrInvalidTicket", err)
	}
	if _, err := store.Create(Ticket{Title: "bad status", Status: "UNKNOWN"}); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("Create(invalid status) error = %v, want ErrInvalidTicket", err)
	}
	if _, err := store.Create(Ticket{Title: "bad priority", Priority: "URGENT"}); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("Create(invalid priority) error = %v, want ErrInvalidTicket", err)
	}
	if _, err := store.Update(Ticket{Title: "missing id"}); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("Update(missing ID) error = %v, want ErrInvalidTicket", err)
	}
	if _, err := store.Update(Ticket{ID: "unknown", Title: "missing ticket"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update(unknown ID) error = %v, want ErrNotFound", err)
	}
	if _, err := store.List("UNKNOWN"); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("List(invalid status) error = %v, want ErrInvalidTicket", err)
	}
}

func TestCreateDuplicateIDReturnsError(t *testing.T) {
	store := newTestStore(t)
	first, err := store.Create(Ticket{ID: "TCK-001", Title: "First"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(Ticket{ID: first.ID, Title: "Duplicate"}); err == nil {
		t.Fatal("expected duplicate ID to fail")
	}
}
