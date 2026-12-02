package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

func key(value string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(value)} }

func TestEditorUpdateAndView(t *testing.T) {
	model := NewEditor(ticketing.Ticket{})
	if !strings.Contains(model.View(), "SCUDO / TICKET EDITOR") {
		t.Fatal("editor heading missing")
	}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	model = updated.(EditorModel)
	if model.Saved() {
		t.Fatal("editor saved without a title")
	}
	updated, _ = model.Update(key("Build backlog"))
	model = updated.(EditorModel)

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(EditorModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(EditorModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(EditorModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRight})
	model = updated.(EditorModel)
	if model.Ticket().Priority != ticketing.PriorityHigh {
		t.Fatalf("priority = %s, want HIGH", model.Ticket().Priority)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	model = updated.(EditorModel)
	if !model.Saved() {
		t.Fatal("Ctrl+S did not save a valid ticket")
	}
	if !strings.Contains(model.View(), "Acceptance criteria") {
		t.Fatal("editor view missing criteria field")
	}
}

func TestEditorCancelAndEditPrefill(t *testing.T) {
	ticket := ticketing.Ticket{ID: "abc", Title: "Existing", Description: "Details", Priority: ticketing.PriorityCritical, VerifyCmd: "go vet ./..."}
	model := NewEditor(ticket)
	if !strings.Contains(model.View(), "edit") {
		t.Fatal("edit mode not shown")
	}
	if model.Ticket().Title != "Existing" || model.Ticket().Priority != ticketing.PriorityCritical ||
		model.Ticket().VerifyCmd != "go vet ./..." {
		t.Fatal("ticket values were not prefilled")
	}
	if !strings.Contains(model.View(), "Quality Gate command") {
		t.Fatal("editor view missing Quality Gate field")
	}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !updated.(EditorModel).Cancelled() {
		t.Fatal("Esc did not cancel")
	}
}

func TestBacklogTransitionsAndView(t *testing.T) {
	tickets := []ticketing.Ticket{
		{ID: "1", Title: "Todo task", Status: ticketing.StatusTodo, Priority: ticketing.PriorityHigh},
		{ID: "2", Title: "Done task", Status: ticketing.StatusDone, Priority: ticketing.PriorityLow},
	}
	model := NewBacklog(tickets)
	if !strings.Contains(model.View(), "Todo task") || !strings.Contains(model.View(), "Done task") {
		t.Fatal("backlog view missing tickets")
	}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	model = updated.(BacklogModel)
	if strings.Contains(model.View(), "Done task") || !strings.Contains(model.View(), "Todo task") {
		t.Fatal("TODO filter not applied")
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(BacklogModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	model = updated.(BacklogModel)
	action, selected := model.Action()
	if action != "edit" || selected.ID != "1" {
		t.Fatalf("action=%q selected=%q", action, selected.ID)
	}
}

func TestBacklogInspectAndQuit(t *testing.T) {
	model := NewBacklog([]ticketing.Ticket{{ID: "x", Title: "Inspect me", Status: ticketing.StatusTodo, Description: "Full description"}})
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(BacklogModel)
	if !strings.Contains(model.View(), "Full description") {
		t.Fatal("detail view did not show description")
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = updated.(BacklogModel)
	if !strings.Contains(model.View(), "Inspect me") {
		t.Fatal("Esc did not return to backlog")
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	action, _ := updated.(BacklogModel).Action()
	if action != "quit" {
		t.Fatal("q did not quit")
	}
}
