package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

func TestChatModelEditsInputAtCursor(t *testing.T) {
	model := chatModel{}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ac")})
	model = updated.(chatModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyLeft})
	model = updated.(chatModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
	model = updated.(chatModel)
	if model.input != "abc" || model.cursor != 2 {
		t.Fatalf("input = %q, cursor = %d, want abc at cursor 2", model.input, model.cursor)
	}
}

func TestChatModelClearResetsConversationAndView(t *testing.T) {
	model := chatModel{
		history: []ollama.Message{
			{Role: "system", Content: "system"},
			{Role: "user", Content: "old prompt"},
		},
		lines:  []string{"old conversation"},
		input:  "/clear",
		cursor: len([]rune("/clear")),
		scroll: 3,
	}
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(chatModel)
	if cmd != nil || len(model.history) != 1 || model.history[0].Role != "system" ||
		len(model.lines) != 0 || model.scroll != 0 || model.status != "Conversation cleared" {
		t.Fatalf("state after clear = %+v, command = %v", model, cmd)
	}
}

func TestContextIndicatorWarnsNearCapacity(t *testing.T) {
	model := chatModel{history: []ollama.Message{{Role: "user", Content: strings.Repeat("x", 12000)}}}
	if indicator := model.renderContextIndicator(); !strings.Contains(indicator, "HIGH") {
		t.Fatalf("context indicator = %q, want elevated warning", indicator)
	}
}

func TestOrchestratorModeIsVisibleInHeader(t *testing.T) {
	model := chatModel{model: "qwen3:4b", orchestrator: true, width: 100, height: 12}
	if view := model.View(); !strings.Contains(view, "[MODE: ORCHESTRATOR]") {
		t.Fatalf("orchestrator header missing from view: %q", view)
	}
}

func TestExecutionPlanSummaryListsOrderedTasks(t *testing.T) {
	plan := ticketing.ExecutionPlan{
		Ticket: ticketing.Ticket{
			ID: "ticket-1", Title: "Add feature", Description: "Feature context",
			AcceptanceCriteria: "Feature works", Priority: ticketing.PriorityHigh, VerifyCmd: "go test ./...",
		},
		MicroTasks: []ticketing.MicroTask{
			{SequenceOrder: 1, TargetFile: "internal/types.go", DependencyContracts: []string{"go.mod"}, Description: "Add the feature types."},
			{SequenceOrder: 2, TargetFile: "internal/service.go", Skills: []string{"skills/go.md"}, Description: "Implement the feature service.", VerifyCmd: "go test ./internal/service"},
		},
	}
	summary := renderExecutionPlanSummary(plan)
	for _, expected := range []string{
		"Add feature (ticket-1)", "Description: Feature context", "Acceptance criteria: Feature works",
		"Quality gate: go test ./...", "1. internal/types.go", "Context: go.mod",
		"2. internal/service.go", "Skills: skills/go.md", "go test ./internal/service",
	} {
		if !strings.Contains(summary, expected) {
			t.Errorf("summary %q does not contain %q", summary, expected)
		}
	}
	updated, _ := (chatModel{}).Update(planCreatedMsg{plan: plan})
	if !strings.Contains(strings.Join(updated.(chatModel).lines, "\n"), "Execution plan saved") {
		t.Fatal("successful plan notification was not shown in the chat")
	}
}

func TestOrchestratorDoesNotInjectMentionedFileContents(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("private file contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	model := chatModel{
		workspace: root, entries: indexWorkspace(root), orchestrator: true, ready: true,
		history: []ollama.Message{{Role: "system", Content: "system"}},
		input:   "Please plan around @secret.txt", cursor: len([]rune("Please plan around @secret.txt")),
	}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(chatModel)
	userMessage := model.history[len(model.history)-1].Content
	if strings.Contains(userMessage, "private file contents") || strings.Contains(userMessage, "<referenced_context>") {
		t.Fatalf("orchestrator injected file content into the prompt: %q", userMessage)
	}
}
