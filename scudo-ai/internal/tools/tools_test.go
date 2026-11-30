package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafePathRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	executor, err := NewWithApproval(root, func(Action) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.safePath("../outside"); err == nil {
		t.Fatal("expected traversal path to be rejected")
	}
}

func TestSafePathRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "outside")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	executor, err := NewWithApproval(root, func(Action) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.safePath(filepath.Join("outside", "secret.txt")); err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
}

func TestSafePathAllowsWorkspaceFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	executor, err := NewWithApproval(root, func(Action) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := executor.safePath("README.md"); err != nil {
		t.Fatalf("expected workspace path to be allowed: %v", err)
	}
}
