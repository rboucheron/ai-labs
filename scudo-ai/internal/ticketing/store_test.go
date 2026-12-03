package ticketing

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenMigratesLegacyDatabaseIdempotently(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, projectDirName)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dataDir, databaseName))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE tickets (
			id TEXT PRIMARY KEY NOT NULL,
			title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			acceptance_criteria TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			priority TEXT NOT NULL,
			assigned_model TEXT NOT NULL DEFAULT '',
			execution_log TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO tickets
			(id, title, description, acceptance_criteria, status, priority, created_at, updated_at)
			VALUES ('legacy-ticket', 'Existing ticket', 'kept', '', 'TODO', 'MEDIUM', ?, ?)`,
		time.Now().UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := Open(root)
	if err != nil {
		t.Fatalf("Open() legacy database: %v", err)
	}
	legacy, err := store.GetByID("legacy-ticket")
	if err != nil || legacy.Title != "Existing ticket" || legacy.Description != "kept" || legacy.VerifyCmd != "" {
		t.Fatalf("legacy ticket was not preserved: %+v, %v", legacy, err)
	}
	ticket, err := store.Create(Ticket{Title: "Migrated ticket", VerifyCmd: "go test ./..."})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(root)
	if err != nil {
		t.Fatalf("second Open() after migration: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	got, err := store.GetByID(ticket.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.VerifyCmd != "go test ./..." {
		t.Fatalf("VerifyCmd after reopen = %q", got.VerifyCmd)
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
