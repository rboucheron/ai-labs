package ticketing

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInitProjectCreatesLocalFilesAndGitignore(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("bin/"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := InitProject(root); err != nil {
		t.Fatalf("InitProject() error = %v", err)
	}
	for _, name := range []string{databaseName, schemaName} {
		if _, err := os.Stat(filepath.Join(root, projectDirName, name)); err != nil {
			t.Errorf("expected %s to exist: %v", name, err)
		}
	}
	ignore, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ignore), ".ticket-ai/") {
		t.Errorf(".gitignore does not exclude ticket data: %q", ignore)
	}
	if err := InitProject(root); err != nil {
		t.Fatalf("second InitProject() should be idempotent: %v", err)
	}
	if strings.Count(string(mustReadFile(t, filepath.Join(root, ".gitignore"))), ".ticket-ai/") != 1 {
		t.Fatal(".ticket-ai entry was duplicated")
	}
}

func TestInitProjectDoesNotCreateGitignoreOutsideGitRepository(t *testing.T) {
	root := t.TempDir()
	if err := InitProject(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no .gitignore outside git repo, got %v", err)
	}
}

func TestInitProjectRejectsNonDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := InitProject(file); err == nil {
		t.Fatal("expected an error for a file path")
	}
}

func TestFindProjectRootFromNestedDirectory(t *testing.T) {
	root := t.TempDir()
	if err := InitProject(root); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := FindProjectRoot(nested)
	if err != nil {
		t.Fatalf("FindProjectRoot() error = %v", err)
	}
	if got != root {
		t.Fatalf("FindProjectRoot() = %q, want %q", got, root)
	}
}

func TestFindProjectRootFromFilePath(t *testing.T) {
	root := t.TempDir()
	if err := InitProject(root); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "nested", "file.go")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := FindProjectRoot(file)
	if err != nil || got != root {
		t.Fatalf("FindProjectRoot() = %q, %v; want %q, nil", got, err, root)
	}
}

func TestFindProjectRootReturnsNotInitialized(t *testing.T) {
	_, err := FindProjectRoot(t.TempDir())
	if !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("FindProjectRoot() error = %v, want ErrNotInitialized", err)
	}
}

func TestCRUDLifecycle(t *testing.T) {
	root := t.TempDir()
	if err := InitProject(root); err != nil {
		t.Fatal(err)
	}
	store, err := Open(root)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	created, err := store.Create(Ticket{
		Title: "  Add local backlog  ",
		Description: "Persist an agent prompt",
		AcceptanceCriteria: "The ticket can be retrieved",
		Priority: PriorityHigh,
		AssignedModel: "qwen2.5-coder:7b",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID == "" || created.Status != StatusTodo || created.Priority != PriorityHigh {
		t.Fatalf("unexpected created ticket: %+v", created)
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
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Title != "Backlog persistence" || updated.Status != StatusInProgress ||
		updated.Priority != PriorityCritical || updated.ExecutionLog != "Started" {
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

func TestOpenRequiresInitializedProject(t *testing.T) {
	_, err := Open(t.TempDir())
	if !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("Open() error = %v, want ErrNotInitialized", err)
	}
}

func TestOpenRequiresDatabaseFile(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, projectDirName), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("Open() error = %v, want ErrNotInitialized", err)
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

func newTestStore(t *testing.T) *Store {
	t.Helper()
	root := t.TempDir()
	if err := InitProject(root); err != nil {
		t.Fatal(err)
	}
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return store
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}
