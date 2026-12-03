package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	mutedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	focusedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
)

func (m EditorModel) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("SCUDO / TICKET EDITOR"))
	if m.editing {
		b.WriteString(mutedStyle.Render("  ·  edit"))
	} else {
		b.WriteString(mutedStyle.Render("  ·  new"))
	}
	b.WriteString("\n\n")
	b.WriteString(m.fieldLabel(0, "Title"))
	b.WriteString("\n" + m.title.View() + "\n\n")
	b.WriteString(m.fieldLabel(1, "Description"))
	b.WriteString("\n" + m.description.View() + "\n\n")
	b.WriteString(m.fieldLabel(2, "Acceptance criteria / constraints"))
	b.WriteString("\n" + m.criteria.View() + "\n\n")
	b.WriteString(m.fieldLabel(3, "Priority"))
	b.WriteString("\n")
	for i, priority := range priorities {
		value := string(priority)
		if i == m.priority {
			value = focusedStyle.Render("[" + value + "]")
		} else {
			value = mutedStyle.Render(" " + value + " ")
		}
		if i > 0 {
			b.WriteString("  ")
		}
		b.WriteString(value)
	}
	b.WriteString("\n\n")
	b.WriteString(m.fieldLabel(4, "Local model (optional)"))
	b.WriteString("\n" + m.assignedModel.View() + "\n")
	b.WriteString("\n" + m.fieldLabel(5, "Quality Gate command (optional)"))
	b.WriteString("\n" + m.verifyCmd.View() + "\n")
	if m.err != "" {
		b.WriteString("\n" + errorStyle.Render(m.err) + "\n")
	}
	b.WriteString("\n" + mutedStyle.Render("Tab / Shift+Tab: navigate  ·  ←/→: priority  ·  Ctrl+S: save  ·  Esc: cancel"))
	return b.String()
}

func (m EditorModel) fieldLabel(index int, label string) string {
	if m.focus == index {
		return focusedStyle.Render("▸ " + label)
	}
	return mutedStyle.Render("  " + label)
}

func (m EditorModel) String() string {
	return fmt.Sprintf("ticket editor (focus=%d)", m.focus)
}
