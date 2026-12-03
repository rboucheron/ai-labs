package modelselector

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/catalog"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
)

func TestSelectorMovesAndSelectsCurrentEntry(t *testing.T) {
	model := selectorModel{
		entries:  []catalog.Model{{Name: "first"}, {Name: "second"}},
		selected: -1,
	}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(selectorModel)
	if model.cursor != 1 {
		t.Fatalf("cursor after down = %d, want 1", model.cursor)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(selectorModel)
	if !model.done || model.selected != 1 {
		t.Fatalf("state after enter = %+v, want second item selected", model)
	}
}

func TestSelectorCancelAndNavigationBounds(t *testing.T) {
	model := selectorModel{entries: []catalog.Model{{Name: "only"}}, selected: -1}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyUp})
	model = updated.(selectorModel)
	if model.cursor != 0 {
		t.Fatalf("cursor moved above first entry: %d", model.cursor)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(selectorModel)
	if model.cursor != len(model.entries) {
		t.Fatalf("cursor did not move to the add-model entry: %d", model.cursor)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(selectorModel)
	if model.cursor != len(model.entries) {
		t.Fatalf("cursor moved below last entry: %d", model.cursor)
	}
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = updated.(selectorModel)
	if !model.cancelled || cmd == nil {
		t.Fatalf("escape state = %+v, quit command = %v", model, cmd)
	}
}

func TestSelectorViewShowsInstallationAndDefaultStatus(t *testing.T) {
	model := selectorModel{
		entries:   []catalog.Model{{Name: "installed-model", Publisher: "Publisher", Description: "Description"}},
		installed: []ollama.Model{{Name: "installed-model:latest"}},
		current:   "installed-model",
	}
	view := model.View()
	for _, expected := range []string{"installed-model", "installed", "default"} {
		if !strings.Contains(view, expected) {
			t.Errorf("View() missing %q in %q", expected, view)
		}
	}
}
