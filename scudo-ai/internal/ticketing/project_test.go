package ticketing

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}
