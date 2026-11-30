package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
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
	if indicator := model.renderContextIndicator(); !strings.Contains(indicator, "ÉLEVÉ") {
		t.Fatalf("context indicator = %q, want elevated warning", indicator)
	}
}
