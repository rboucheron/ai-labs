package batch

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

func gitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestGitWorktreeHookCreatesIsolatedTicketBranch(t *testing.T) {
	root := t.TempDir()
	gitTest(t, root, "init")
	gitTest(t, root, "config", "user.email", "scudo-test@example.invalid")
	gitTest(t, root, "config", "user.name", "Scudo Test")
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitTest(t, root, "add", "README.md")
	gitTest(t, root, "commit", "-m", "initial")
	workspace, err := (GitWorktreeHook{}).Prepare(context.Background(), ticketing.Ticket{ID: "ticket-123"}, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workspace, "README.md")); err != nil {
		t.Fatalf("worktree missing tracked file: %v", err)
	}
	branch := gitTest(t, workspace, "branch", "--show-current")
	if branch != "ai/ticket-ticket-123" {
		t.Fatalf("branch=%q", branch)
	}
	if got := gitTest(t, root, "branch", "--list", "ai/ticket-ticket-123"); got == "" {
		t.Fatal("ticket branch was not created")
	}
}

func TestGitWorktreeHookRefusesDirtyMainWorkspace(t *testing.T) {
	root := t.TempDir()
	gitTest(t, root, "init")
	gitTest(t, root, "config", "user.email", "scudo-test@example.invalid")
	gitTest(t, root, "config", "user.name", "Scudo Test")
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitTest(t, root, "add", "README.md")
	gitTest(t, root, "commit", "-m", "initial")
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("modified"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := (GitWorktreeHook{}).Prepare(context.Background(), ticketing.Ticket{ID: "ticket-456"}, root)
	if err == nil || !strings.Contains(err.Error(), "not clean") {
		t.Fatalf("expected dirty-worktree rejection, got %v", err)
	}
}
