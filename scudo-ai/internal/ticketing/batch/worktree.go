package batch

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

// GitWorktreeHook creates a retained worktree and branch per ticket. It never
// resets or deletes user data; each task's uncommitted changes remain isolated
// in .ticket-ai/worktrees/<ticket-id> for later review.
type GitWorktreeHook struct{}

var safeBranchPart = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func (GitWorktreeHook) Prepare(ctx context.Context, ticket ticketing.Ticket, root string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve project root: %w", err)
	}
	status, err := gitOutput(ctx, root, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return "", fmt.Errorf("inspect Git working tree: %w", err)
	}
	if strings.TrimSpace(status) != "" {
		return "", fmt.Errorf("Git working tree is not clean; commit or stash changes before enabling --git-branch-per-ticket")
	}
	id := safeBranchPart.ReplaceAllString(ticket.ID, "-")
	if id == "" {
		return "", fmt.Errorf("ticket ID cannot form a branch name")
	}
	branch := "ai/ticket-" + id
	worktree := filepath.Join(root, ".ticket-ai", "worktrees", id)
	if _, err := os.Stat(worktree); err == nil {
		return "", fmt.Errorf("worktree path already exists: %s", worktree)
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect worktree path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(worktree), 0o700); err != nil {
		return "", fmt.Errorf("create worktree directory: %w", err)
	}
	if _, err := gitOutput(ctx, root, "worktree", "add", "-b", branch, worktree, "HEAD"); err != nil {
		return "", fmt.Errorf("create branch/worktree %s: %w", branch, err)
	}
	return worktree, nil
}

func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return string(output), nil
}

func inspectGitStatus(ctx context.Context, workspace string) (string, error) {
	output, err := gitOutput(ctx, workspace, "status", "--short", "--untracked-files=normal")
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(output), nil
}
