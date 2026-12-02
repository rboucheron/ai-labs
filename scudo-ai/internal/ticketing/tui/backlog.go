package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

var (
	statusColors = map[ticketing.Status]lipgloss.Color{
		ticketing.StatusTodo: "244", ticketing.StatusInProgress: "39",
		ticketing.StatusReview: "214", ticketing.StatusDone: "42",
		ticketing.StatusFailed: "9",
	}
	priorityColors = map[ticketing.Priority]lipgloss.Color{
		ticketing.PriorityLow: "244", ticketing.PriorityMedium: "39",
		ticketing.PriorityHigh: "214", ticketing.PriorityCritical: "9",
	}
)

// BacklogModel is an interactive, read-only view over the local ticket backlog.
type BacklogModel struct {
	tickets  []ticketing.Ticket
	filter   string
	cursor   int
	detail   bool
	action   string
	selected ticketing.Ticket
}

// NewBacklog creates a navigable backlog. Filter defaults to ALL.
func NewBacklog(tickets []ticketing.Ticket) BacklogModel {
	copyOfTickets := append([]ticketing.Ticket(nil), tickets...)
	return BacklogModel{tickets: copyOfTickets, filter: "ALL"}
}

func (m BacklogModel) Init() tea.Cmd { return nil }

func (m BacklogModel) visible() []ticketing.Ticket {
	if m.filter == "ALL" {
		return m.tickets
	}
	result := make([]ticketing.Ticket, 0, len(m.tickets))
	for _, ticket := range m.tickets {
		if string(ticket.Status) == m.filter {
			result = append(result, ticket)
		}
	}
	return result
}

func (m BacklogModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	visible := m.visible()
	if m.detail {
		switch keyMsg.String() {
		case "esc", "backspace", "left":
			m.detail = false
		case "e":
			if len(visible) > 0 {
				m.selected = visible[m.cursor]
				m.action = "edit"
				return m, tea.Quit
			}
		case "q":
			m.action = "quit"
			return m, tea.Quit
		}
		return m, nil
	}
	switch keyMsg.String() {
	case "q", "ctrl+c":
		m.action = "quit"
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(visible)-1 {
			m.cursor++
		}
	case "enter":
		if len(visible) > 0 {
			m.selected = visible[m.cursor]
			m.detail = true
		}
	case "e":
		if len(visible) > 0 {
			m.selected = visible[m.cursor]
			m.action = "edit"
			return m, tea.Quit
		}
	case "1":
		m.filter, m.cursor = "TODO", 0
	case "2":
		m.filter, m.cursor = "DONE", 0
	case "3", "a":
		m.filter, m.cursor = "ALL", 0
	case "f":
		switch m.filter {
		case "ALL":
			m.filter = "TODO"
		case "TODO":
			m.filter = "DONE"
		default:
			m.filter = "ALL"
		}
		m.cursor = 0
	}
	return m, nil
}

func (m BacklogModel) Action() (string, ticketing.Ticket) { return m.action, m.selected }

func (m BacklogModel) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("SCUDO / LOCAL BACKLOG"))
	b.WriteString(fmt.Sprintf("\n\nFilter: %s   %s\n", focusedStyle.Render(m.filter), mutedStyle.Render("1 TODO · 2 DONE · 3 ALL · f cycle")))
	visible := m.visible()
	if m.detail {
		t := m.selected
		b.WriteString("\n" + titleStyle.Render(t.Title) + "\n")
		b.WriteString(fmt.Sprintf("ID: %s\nStatus: %s   Priority: %s\n\n", t.ID, statusLabel(t.Status), priorityLabel(t.Priority)))
		b.WriteString("Description\n" + t.Description + "\n\nAcceptance criteria\n" + t.AcceptanceCriteria + "\n")
		if t.AssignedModel != "" {
			b.WriteString("\nModel: " + t.AssignedModel + "\n")
		}
		if t.VerifyCmd != "" {
			b.WriteString("Quality Gate: " + t.VerifyCmd + "\n")
		}
		if len(t.MicroTasks) > 0 {
			b.WriteString("\nMicro-tasks\n")
			for _, task := range t.MicroTasks {
				b.WriteString(fmt.Sprintf("%d. %s  %s\n", task.SequenceOrder, task.Title, statusLabel(task.Status)))
				if task.TargetFile != "" {
					b.WriteString("   Target: " + task.TargetFile + "\n")
				}
				if len(task.DependencyContracts) > 0 {
					b.WriteString("   Dependency contracts: " + strings.Join(task.DependencyContracts, "; ") + "\n")
				}
				if len(task.Skills) > 0 {
					b.WriteString("   Skills: " + strings.Join(task.Skills, ", ") + "\n")
				}
				if task.HandoffSummary != "" {
					b.WriteString("   Handoff: " + task.HandoffSummary + "\n")
				}
			}
		}
		b.WriteString("\n" + mutedStyle.Render("Esc: back · e: edit · q: quit"))
		return b.String()
	}
	if len(visible) == 0 {
		b.WriteString("\nNo tickets in this view. Use 'scudo ticket create' to add one.\n")
	} else {
		b.WriteString("\n")
		for i, ticket := range visible {
			cursor := "  "
			if i == m.cursor {
				cursor = focusedStyle.Render("▸ ")
			}
			taskCount := ""
			if len(ticket.MicroTasks) > 0 {
				taskCount = fmt.Sprintf("  ·  %d micro-task(s)", len(ticket.MicroTasks))
			}
			b.WriteString(cursor + ticket.Title + "  " + statusLabel(ticket.Status) + "  " + priorityLabel(ticket.Priority) + taskCount + "\n")
			b.WriteString(mutedStyle.Render("    "+ticket.ID) + "\n")
		}
	}
	b.WriteString("\n" + mutedStyle.Render("↑/↓: navigate · Enter: inspect · e: edit · q: quit"))
	return b.String()
}

func statusLabel(status ticketing.Status) string {
	color := statusColors[status]
	if color == "" {
		color = "244"
	}
	return lipgloss.NewStyle().Foreground(color).Render(string(status))
}

func priorityLabel(priority ticketing.Priority) string {
	color := priorityColors[priority]
	if color == "" {
		color = "244"
	}
	return lipgloss.NewStyle().Foreground(color).Render(string(priority))
}
