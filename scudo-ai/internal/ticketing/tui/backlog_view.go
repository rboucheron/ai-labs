package tui

import (
	"fmt"
	"strings"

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
