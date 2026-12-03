package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

var (
	accentStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
	secondaryStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("141"))
	mutedStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	warningStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	userStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("81")).Bold(true)
	assistantStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("141")).Bold(true)
	errorStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	inputStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("255"))
	cursorStyle          = lipgloss.NewStyle().Reverse(true)
	mentionSelectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("232")).Background(lipgloss.Color("81")).Bold(true)
	mentionItemStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	mentionBoxStyle      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(0, 1)
)

func (m *chatModel) appendBlock(label, content string, failed bool) {
	style := assistantStyle
	if label == "You" {
		style = userStyle
	}
	if failed {
		style = errorStyle
	}
	m.lines = append(m.lines, style.Render(label), content, "")
	m.scroll = 0
}

func (m chatModel) View() string {
	if m.quitting {
		return ""
	}
	width := max(24, m.width-4)
	header := accentStyle.Render("scudo-ai") + mutedStyle.Render(" · local ai toolkit") +
		"  " + secondaryStyle.Render("model: "+m.model) +
		"  " + m.renderContextIndicator()
	if m.orchestrator {
		header += "  " + warningStyle.Render("[MODE: ORCHESTRATOR]")
	}
	if m.chatOnly {
		header += "\n" + warningStyle.Render("CHAT ONLY · NO FILE ACCESS · NO COMMAND EXECUTION")
	}
	header += "\n" + mutedStyle.Render(strings.Repeat("─", width))

	var footerParts []string
	if m.mentionActive && m.pendingApproval == nil && !m.busy {
		footerParts = append(footerParts, m.renderMentionPopup(width))
	}
	footerParts = append(footerParts, mutedStyle.Render(strings.Repeat("─", width)))

	switch {
	case m.pendingApproval != nil:
		footerParts = append(footerParts,
			errorStyle.Render("! ACTION APPROVAL REQUIRED"),
			mutedStyle.Render(m.pendingApproval.action.String()),
			mutedStyle.Render("[y/enter] approve · [n/esc] reject"),
		)
	case m.statusError:
		footerParts = append(footerParts, errorStyle.Render("! "+m.status))
	case m.busy:
		footerParts = append(footerParts, secondaryStyle.Render("◌ Thinking with "+m.model+"…"))
	default:
		footerParts = append(footerParts, m.renderInput(width))
	}
	footerParts = append(footerParts, mutedStyle.Render("Enter send · @ file/dir · ←/→ edit · ↑/↓ scroll · /refresh · /clear · Esc quit"))
	footer := strings.Join(footerParts, "\n")

	headerLines := strings.Count(header, "\n") + 1
	footerLines := strings.Count(footer, "\n") + 1
	bodyHeight := max(1, m.height-headerLines-footerLines)

	wrapped := make([]string, 0, len(m.lines))
	for _, line := range m.lines {
		rendered := lipgloss.NewStyle().Width(width).Render(line)
		wrapped = append(wrapped, strings.Split(rendered, "\n")...)
	}
	maxScroll := max(0, len(wrapped)-bodyHeight)
	offset := max(0, maxScroll-m.scroll)
	if offset+bodyHeight > len(wrapped) {
		offset = max(0, len(wrapped)-bodyHeight)
	}
	visible := wrapped[offset:min(len(wrapped), offset+bodyHeight)]
	for len(visible) < bodyHeight {
		visible = append(visible, "")
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, strings.Join(visible, "\n"), footer)
}

func renderExecutionPlanSummary(plan ticketing.ExecutionPlan) string {
	var summary strings.Builder
	fmt.Fprintf(&summary, "Execution plan saved\nParent: %s (%s) · %s",
		plan.Ticket.Title, plan.Ticket.ID, plan.Ticket.Priority)
	if plan.Ticket.Description != "" {
		fmt.Fprintf(&summary, "\nDescription: %s", plan.Ticket.Description)
	}
	if plan.Ticket.AcceptanceCriteria != "" {
		fmt.Fprintf(&summary, "\nAcceptance criteria: %s", plan.Ticket.AcceptanceCriteria)
	}
	if plan.Ticket.VerifyCmd != "" {
		fmt.Fprintf(&summary, "\nQuality gate: %s", plan.Ticket.VerifyCmd)
	}
	summary.WriteString("\nMicro-tasks:")
	for _, task := range plan.MicroTasks {
		fmt.Fprintf(&summary, "\n  %d. %s — %s", task.SequenceOrder, task.TargetFile, task.Description)
		if len(task.DependencyContracts) > 0 {
			fmt.Fprintf(&summary, "\n     Context: %s", strings.Join(task.DependencyContracts, ", "))
		}
		if len(task.Skills) > 0 {
			fmt.Fprintf(&summary, "\n     Skills: %s", strings.Join(task.Skills, ", "))
		}
		if task.VerifyCmd != "" {
			fmt.Fprintf(&summary, "\n     Quality gate: %s", task.VerifyCmd)
		}
	}
	return summary.String()
}
