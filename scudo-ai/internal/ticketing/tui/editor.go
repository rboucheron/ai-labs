package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

var (
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	mutedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	focusedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
)

var priorities = []ticketing.Priority{
	ticketing.PriorityLow,
	ticketing.PriorityMedium,
	ticketing.PriorityHigh,
	ticketing.PriorityCritical,
}

// EditorModel is the Bubble Tea form used to create or edit a ticket.
type EditorModel struct {
	title         textinput.Model
	description   textarea.Model
	criteria      textarea.Model
	assignedModel textinput.Model
	verifyCmd     textinput.Model
	priority      int
	focus         int
	editing       bool
	saved         bool
	cancelled     bool
	err           string
}

// NewEditor creates a form prefilled with ticket when editing.
func NewEditor(ticket ticketing.Ticket) EditorModel {
	title := textinput.New()
	title.Placeholder = "A concise, actionable title"
	title.SetValue(ticket.Title)
	title.Focus()
	title.CharLimit = 160
	title.Width = 72

	description := textarea.New()
	description.Placeholder = "Describe the task and context for the local AI..."
	description.SetValue(ticket.Description)
	description.SetWidth(72)
	description.SetHeight(5)
	description.ShowLineNumbers = false

	criteria := textarea.New()
	criteria.Placeholder = "List acceptance criteria, constraints and expected results..."
	criteria.SetValue(ticket.AcceptanceCriteria)
	criteria.SetWidth(72)
	criteria.SetHeight(4)
	criteria.ShowLineNumbers = false

	model := textinput.New()
	model.Placeholder = "Optional (e.g. qwen2.5-coder:7b)"
	model.SetValue(ticket.AssignedModel)
	model.Width = 72

	verifyCmd := textinput.New()
	verifyCmd.Placeholder = "Optional (e.g. go vet ./...)"
	verifyCmd.SetValue(ticket.VerifyCmd)
	verifyCmd.Width = 72

	priority := 1
	for i, value := range priorities {
		if value == ticket.Priority {
			priority = i
			break
		}
	}
	return EditorModel{
		title: title, description: description, criteria: criteria,
		assignedModel: model, verifyCmd: verifyCmd, priority: priority, editing: ticket.ID != "",
	}
}

func (m EditorModel) Init() tea.Cmd { return textinput.Blink }

func (m EditorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			m.cancelled = true
			return m, tea.Quit
		case "ctrl+s":
			if strings.TrimSpace(m.title.Value()) == "" {
				m.err = "Title is required."
				return m, nil
			}
			m.saved = true
			return m, tea.Quit
		case "tab", "shift+tab":
			delta := 1
			if keyMsg.String() == "shift+tab" {
				delta = -1
			}
			m.focus = (m.focus + delta + 6) % 6
			m.syncFocus()
			return m, nil
		}
		if m.focus == 3 {
			switch keyMsg.String() {
			case "left", "h":
				m.priority = (m.priority + len(priorities) - 1) % len(priorities)
				return m, nil
			case "right", "l":
				m.priority = (m.priority + 1) % len(priorities)
				return m, nil
			case "1", "2", "3", "4":
				m.priority = int(keyMsg.String()[0] - '1')
				return m, nil
			}
		}
	}
	var cmd tea.Cmd
	switch m.focus {
	case 0:
		m.title, cmd = m.title.Update(msg)
	case 1:
		m.description, cmd = m.description.Update(msg)
	case 2:
		m.criteria, cmd = m.criteria.Update(msg)
	case 4:
		m.assignedModel, cmd = m.assignedModel.Update(msg)
	case 5:
		m.verifyCmd, cmd = m.verifyCmd.Update(msg)
	}
	return m, cmd
}

func (m *EditorModel) syncFocus() {
	m.title.Blur()
	m.description.Blur()
	m.criteria.Blur()
	m.assignedModel.Blur()
	m.verifyCmd.Blur()
	switch m.focus {
	case 0:
		m.title.Focus()
	case 1:
		m.description.Focus()
	case 2:
		m.criteria.Focus()
	case 4:
		m.assignedModel.Focus()
	case 5:
		m.verifyCmd.Focus()
	}
}

// Ticket returns the edited values. The caller persists the returned ticket.
func (m EditorModel) Ticket() ticketing.Ticket {
	return ticketing.Ticket{
		Title:              strings.TrimSpace(m.title.Value()),
		Description:        m.description.Value(),
		AcceptanceCriteria: m.criteria.Value(),
		Priority:           priorities[m.priority],
		AssignedModel:      strings.TrimSpace(m.assignedModel.Value()),
		VerifyCmd:          strings.TrimSpace(m.verifyCmd.Value()),
	}
}

func (m EditorModel) Saved() bool     { return m.saved }
func (m EditorModel) Cancelled() bool { return m.cancelled }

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

func (m EditorModel) String() string { return fmt.Sprintf("ticket editor (focus=%d)", m.focus) }
