package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
)

func (m *chatModel) insertRunes(r []rune) {
	runes := []rune(m.input)
	m.cursor = max(0, min(m.cursor, len(runes)))
	updated := make([]rune, 0, len(runes)+len(r))
	updated = append(updated, runes[:m.cursor]...)
	updated = append(updated, r...)
	updated = append(updated, runes[m.cursor:]...)
	m.input = string(updated)
	m.cursor += len(r)
	m.mentionDismissed = false
	m.updateMentionState()
}

func (m chatModel) renderInput(width int) string {
	runes := []rune(m.input)
	cursor := max(0, min(m.cursor, len(runes)))
	contentWidth := max(1, width-2)

	var lines []string
	var current strings.Builder
	col := 0

	flush := func() {
		prefix := "  "
		if len(lines) == 0 {
			prefix = mutedStyle.Render("› ")
		}
		lines = append(lines, prefix+current.String())
		current.Reset()
		col = 0
	}

	for i, r := range runes {
		if col >= contentWidth {
			flush()
		}
		if i == cursor {
			current.WriteString(cursorStyle.Render(string(r)))
		} else {
			current.WriteString(inputStyle.Render(string(r)))
		}
		col++
	}

	if cursor == len(runes) {
		if col >= contentWidth {
			flush()
		}
		current.WriteString(cursorStyle.Render(" "))
	}

	flush()
	return strings.Join(lines, "\n")
}

func (m chatModel) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.pendingApproval != nil {
		switch msg.String() {
		case "y", "enter":
			m.pendingApproval.response <- true
			m.pendingApproval = nil
		case "n", "esc":
			m.pendingApproval.response <- false
			m.pendingApproval = nil
		case "ctrl+c":
			m.pendingApproval.response <- false
			m.pendingApproval = nil
			m.quitting = true
			return m, tea.Quit
		}
		return m, nil
	}

	runes := []rune(m.input)
	m.cursor = max(0, min(m.cursor, len(runes)))

	if m.mentionActive {
		switch msg.String() {
		case "up", "ctrl+p":
			if len(m.mentionMatches) > 0 {
				m.mentionIdx = (m.mentionIdx - 1 + len(m.mentionMatches)) % len(m.mentionMatches)
			}
			return m, nil
		case "down", "ctrl+n":
			if len(m.mentionMatches) > 0 {
				m.mentionIdx = (m.mentionIdx + 1) % len(m.mentionMatches)
			}
			return m, nil
		case "tab", "enter":
			if len(m.mentionMatches) > 0 {
				m.applySelectedMention()
				return m, nil
			}
			m.mentionActive = false
		case "esc":
			m.mentionActive = false
			m.mentionDismissed = true
			return m, nil
		}
	}

	switch msg.String() {
	case "ctrl+c", "esc":
		m.quitting = true
		return m, tea.Quit
	case "ctrl+u":
		m.input = ""
		m.cursor = 0
		m.mentionActive = false
		return m, nil
	case "left", "ctrl+b":
		if m.cursor > 0 {
			m.cursor--
			m.updateMentionState()
		}
		return m, nil
	case "right", "ctrl+f":
		if m.cursor < len(runes) {
			m.cursor++
			m.updateMentionState()
		}
		return m, nil
	case "home", "ctrl+a":
		m.cursor = 0
		m.updateMentionState()
		return m, nil
	case "end", "ctrl+e":
		m.cursor = len(runes)
		m.updateMentionState()
		return m, nil
	case "pgup":
		m.scroll += max(1, m.height-6)
		return m, nil
	case "pgdown":
		m.scroll = max(0, m.scroll-max(1, m.height-6))
		return m, nil
	case "up":
		m.scroll++
		return m, nil
	case "down":
		m.scroll = max(0, m.scroll-1)
		return m, nil
	case "enter":
		if m.busy || strings.TrimSpace(m.input) == "" {
			return m, nil
		}
		prompt := strings.TrimSpace(m.input)
		m.input = ""
		m.cursor = 0
		m.mentionActive = false
		m.mentionDismissed = false

		if prompt == "/exit" || prompt == "/quit" {
			return m, tea.Quit
		}
		if prompt == "/clear" {
			m.history = m.history[:1]
			m.lines = nil
			m.scroll = 0
			m.status = "Conversation cleared"
			m.statusError = false
			return m, nil
		}
		if prompt == "/refresh" {
			m.entries = indexWorkspace(m.workspace)
			m.status = fmt.Sprintf("Workspace re-indexed (%d entries)", len(m.entries))
			m.statusError = false
			return m, nil
		}

		resolvedPrompt, count, warnings := prompt, 0, []string(nil)
		if !m.orchestrator {
			resolvedPrompt, count, warnings = m.resolveMentions(prompt)
		}
		displayPrompt := prompt
		if count > 0 {
			displayPrompt += "\n" + mutedStyle.Render(fmt.Sprintf("↳ %d context reference(s) injected", count))
		}
		m.appendBlock("You", displayPrompt, false)
		for _, w := range warnings {
			m.appendBlock("scudo-ai", "Context ignored — "+w, true)
		}

		m.history = append(m.history, ollama.Message{Role: "user", Content: resolvedPrompt})
		if !m.ready {
			m.appendBlock("scudo-ai", "Message not sent: "+m.status, true)
			return m, nil
		}
		m.busy = true
		return m, m.sendMessage()
	case "backspace":
		if m.cursor > 0 {
			updated := append(runes[:m.cursor-1], runes[m.cursor:]...)
			m.input = string(updated)
			m.cursor--
			m.mentionDismissed = false
			m.updateMentionState()
		}
		return m, nil
	case "delete", "ctrl+d":
		if m.cursor < len(runes) {
			updated := append(runes[:m.cursor], runes[m.cursor+1:]...)
			m.input = string(updated)
			m.updateMentionState()
		}
		return m, nil
	default:
		if !m.busy {
			switch msg.Type {
			case tea.KeySpace:
				m.insertRunes([]rune{' '})
			case tea.KeyRunes:
				m.insertRunes(msg.Runes)
			}
		}
		return m, nil
	}
}
