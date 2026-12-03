package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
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
