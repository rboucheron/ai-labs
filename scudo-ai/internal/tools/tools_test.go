package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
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

func TestOrchestratorDefinitionsExposeOnlyPlanningTools(t *testing.T) {
	definitions := OrchestratorDefinitions()
	if len(definitions) != 2 || definitions[0].Function.Name != "list_project_tree" ||
		definitions[1].Function.Name != "create_execution_plan" {
		t.Fatalf("orchestrator tools = %+v, want tree and plan tools only", definitions)
	}
}

func TestOrchestratorTreeIsShallowAndFiltersDirectories(t *testing.T) {
	root := t.TempDir()
	for _, directory := range []string{"src/nested", ".git/hidden", "node_modules/pkg", "target/debug", "vendor/lib", ".ticket-ai"} {
		if err := os.MkdirAll(filepath.Join(root, directory), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, ".ticket-ai"), filepath.Join(root, "cache-alias")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "visible.go"), []byte("secret file content"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := openOrchestratorTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	executor, err := NewOrchestratorExecutor(root, store)
	if err != nil {
		t.Fatal(err)
	}

	result := executor.Execute("list_project_tree", map[string]any{"max_depth": 1})
	var response struct {
		Success bool   `json:"success"`
		Tree    string `json:"tree"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal([]byte(result), &response); err != nil {
		t.Fatal(err)
	}
	if !response.Success || !strings.Contains(response.Tree, "src/") || strings.Contains(response.Tree, "visible.go") ||
		strings.Contains(response.Tree, ".git") || strings.Contains(response.Tree, "node_modules") ||
		strings.Contains(response.Tree, "secret file content") {
		t.Fatalf("unexpected shallow tree result: %+v", response)
	}
	result = executor.Execute("list_project_tree", map[string]any{"subpath": ".ticket-ai"})
	if err := json.Unmarshal([]byte(result), &response); err != nil {
		t.Fatal(err)
	}
	if response.Success {
		t.Fatalf("ignored subpath should be rejected: %+v", response)
	}
	result = executor.Execute("list_project_tree", map[string]any{"subpath": "cache-alias"})
	if err := json.Unmarshal([]byte(result), &response); err != nil {
		t.Fatal(err)
	}
	if response.Success {
		t.Fatalf("symlink to an ignored directory should be rejected: %+v", response)
	}
}

func TestOrchestratorCreatePlanPersistsAndRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	store, err := openOrchestratorTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	executor, err := NewOrchestratorExecutor(root, store)
	if err != nil {
		t.Fatal(err)
	}
	task := map[string]any{
		"sequence_order": 1, "target_file": "internal/one.go", "context_deps": []any{"go.mod"},
		"skill_refs":  []any{"skills/go.md"},
		"instruction": "Create the single-file implementation.",
		"verify_cmd":  "go test ./internal",
	}
	args := map[string]any{
		"title": "Add feature", "description": "Implement the feature plan.", "priority": "HIGH",
		"verify_cmd": "go test ./...", "micro_tasks": []any{task},
	}
	result := executor.Execute("create_execution_plan", args)
	var response struct {
		Success bool                    `json:"success"`
		Error   string                  `json:"error"`
		Plan    ticketing.ExecutionPlan `json:"plan"`
	}
	if err := json.Unmarshal([]byte(result), &response); err != nil {
		t.Fatal(err)
	}
	if !response.Success || response.Plan.Ticket.ID == "" || len(response.Plan.MicroTasks) != 1 ||
		response.Plan.MicroTasks[0].Description != "Create the single-file implementation." ||
		response.Plan.MicroTasks[0].DependencyContracts[0] != "go.mod" ||
		response.Plan.MicroTasks[0].Skills[0] != "skills/go.md" ||
		response.Plan.MicroTasks[0].VerifyCmd != "go test ./internal" {
		t.Fatalf("plan creation result = %+v", response)
	}

	task["target_file"] = "../outside.go"
	result = executor.Execute("create_execution_plan", args)
	if err := json.Unmarshal([]byte(result), &response); err != nil {
		t.Fatal(err)
	}
	if response.Success || !strings.Contains(response.Error, "workspace") {
		t.Fatalf("traversal result = %+v, want validation error", response)
	}

	task["target_file"] = "internal/two.go"
	task["sequence_order"] = 2
	result = executor.Execute("create_execution_plan", args)
	if err := json.Unmarshal([]byte(result), &response); err != nil {
		t.Fatal(err)
	}
	if response.Success || !strings.Contains(response.Error, "consecutively") {
		t.Fatalf("non-consecutive plan result = %+v, want validation error", response)
	}
}

func openOrchestratorTestStore(t *testing.T) (*ticketing.Store, error) {
	t.Helper()
	root := t.TempDir()
	if err := ticketing.InitProject(root); err != nil {
		return nil, err
	}
	store, err := ticketing.Open(root)
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close ticket store: %v", err)
		}
	})
	return store, nil
}
