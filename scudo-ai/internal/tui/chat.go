package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/memoryguard"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/tools"
)

const (
	defaultContextLimit = 4096
	warnContextRatio    = 0.70
	critContextRatio    = 0.90
)

var (
	accentStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
	secondaryStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("141"))
	mutedStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	warningStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	userStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("81")).Bold(true)
	assistantStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("141")).Bold(true)
	errorStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	inputStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("255"))
	cursorStyle    = lipgloss.NewStyle().Reverse(true)
)

type statusMsg struct {
	message string
	err     bool
}
type responseMsg struct {
	message ollama.Message
	history []ollama.Message
	err     error
}
type approvalMsg struct {
	action   tools.Action
	response chan bool
}

type chatModel struct {
	ctx             context.Context
	client          *ollama.Client
	executor        *tools.Executor
	model           string
	think           bool
	supportsTools   bool
	chatOnly        bool
	history         []ollama.Message
	lines           []string
	input           string
	cursor          int
	status          string
	statusError     bool
	width           int
	height          int
	scroll          int
	busy            bool
	ready           bool
	quitting        bool
	pendingApproval *approvalMsg
}

func Run(ctx context.Context, client *ollama.Client, model string, think bool, systemPrompt, workspace string, supportsTools, chatOnly bool) error {
	var program *tea.Program
	var executor *tools.Executor
	if supportsTools {
		var err error
		executor, err = tools.NewWithApproval(workspace, func(action tools.Action) bool {
			if program == nil {
				return false
			}
			response := make(chan bool, 1)
			program.Send(approvalMsg{action: action, response: response})
			select {
			case approved := <-response:
				return approved
			case <-ctx.Done():
				return false
			}
		})
		if err != nil {
			return err
		}
	}

	m := chatModel{
		ctx: ctx, client: client, executor: executor, model: model, think: think,
		supportsTools: supportsTools, chatOnly: chatOnly, width: 80, height: 24,
		history: []ollama.Message{{Role: "system", Content: systemPrompt}},
	}
	program = tea.NewProgram(m, tea.WithAltScreen())
	_, err := program.Run()
	return err
}

func (m chatModel) Init() tea.Cmd { return m.checkModel }

func (m chatModel) checkModel() tea.Msg {
	if err := m.client.Available(m.ctx); err != nil {
		return statusMsg{message: fmt.Sprintf("Ollama is unavailable: %v\nStart the local engine with 'ollama serve', then try again.", err), err: true}
	}
	models, err := m.client.ListModels(m.ctx)
	if err != nil {
		return statusMsg{message: fmt.Sprintf("Unable to retrieve Ollama models: %v", err), err: true}
	}
	var selected *ollama.Model
	for i := range models {
		if models[i].Name == m.model || models[i].Name == m.model+":latest" {
			selected = &models[i]
			break
		}
	}
	if selected == nil {
		return statusMsg{message: fmt.Sprintf("No model loaded for this session: %q is not installed.\nRun 'scudo-ai models' to select and download a model, then restart chat.", m.model), err: true}
	}
	memory, supported, err := memoryguard.Check(m.ctx, selected.Size)
	if err != nil {
		return statusMsg{message: fmt.Sprintf("Memory guard could not verify available memory: %v", err), err: true}
	}
	if supported && memory.FreePercent < memory.RequiredPercent {
		return statusMsg{message: fmt.Sprintf("Model launch blocked: %d%% free memory available; %s requires at least %d%%.\nClose memory-intensive apps or run 'scudo-ai purge --runtime'.", memory.FreePercent, m.model, memory.RequiredPercent), err: true}
	}
	return statusMsg{message: "Connected to Ollama · ready", err: false}
}

func (m chatModel) sendMessage() tea.Cmd {
	return func() tea.Msg {
		history := append([]ollama.Message(nil), m.history...)
		var definitions []ollama.Tool
		if m.supportsTools {
			definitions = tools.Definitions()
		}
		for step := 0; step < 8; step++ {
			message, err := m.client.Chat(m.ctx, m.model, history, definitions, m.think)
			if err != nil {
				return responseMsg{history: history, err: err}
			}
			history = append(history, message)
			if len(message.ToolCalls) == 0 {
				return responseMsg{message: message, history: history}
			}
			if !m.supportsTools {
				return responseMsg{history: history, err: fmt.Errorf("tool calls are disabled for this model")}
			}
			for _, call := range message.ToolCalls {
				result := m.executor.Execute(call.Function.Name, call.Function.Arguments)
				history = append(history, ollama.Message{Role: "tool", ToolName: call.Function.Name, Content: result})
			}
		}
		return responseMsg{history: history, err: fmt.Errorf("tool-call limit reached for this turn")}
	}
}

func (m *chatModel) insertRunes(r []rune) {
	runes := []rune(m.input)
	m.cursor = max(0, min(m.cursor, len(runes)))
	updated := make([]rune, 0, len(runes)+len(r))
	updated = append(updated, runes[:m.cursor]...)
	updated = append(updated, r...)
	updated = append(updated, runes[m.cursor:]...)
	m.input = string(updated)
	m.cursor += len(r)
}

func (m chatModel) estimatePayload() (tokens int, chars int) {
	for _, msg := range m.history {
		chars += utf8.RuneCountInString(msg.Role) + utf8.RuneCountInString(msg.Content) + 12
		if len(msg.ToolCalls) > 0 {
			if raw, err := json.Marshal(msg.ToolCalls); err == nil {
				chars += utf8.RuneCountInString(string(raw))
			}
		}
	}
	if trimmed := strings.TrimSpace(m.input); trimmed != "" {
		chars += utf8.RuneCountInString("user") + utf8.RuneCountInString(trimmed) + 12
	}
	if m.supportsTools {
		if raw, err := json.Marshal(tools.Definitions()); err == nil {
			chars += utf8.RuneCountInString(string(raw))
		}
	}
	tokens = (chars + 3) / 4
	return tokens, chars
}

func (m chatModel) renderContextIndicator() string {
	tokens, chars := m.estimatePayload()
	ratio := float64(tokens) / float64(defaultContextLimit)
	pct := int(ratio * 100)

	const barWidth = 10
	filled := min(barWidth, max(0, int(ratio*barWidth)))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
	info := fmt.Sprintf("[%s] ~%d/%d tok (%d%% · %d chars)", bar, tokens, defaultContextLimit, pct, chars)

	switch {
	case tokens >= defaultContextLimit:
		return errorStyle.Render(info + " · SATURÉ (/clear)")
	case ratio >= critContextRatio:
		return errorStyle.Render(info + " · CRITIQUE (/clear)")
	case ratio >= warnContextRatio:
		return warningStyle.Render(info + " · ÉLEVÉ")
	default:
		return mutedStyle.Render(info)
	}
}

func (m chatModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case statusMsg:
		m.ready = !msg.err
		m.status, m.statusError = msg.message, msg.err
		if msg.err {
			m.appendBlock("scudo-ai", msg.message, true)
		}
		return m, nil
	case approvalMsg:
		m.pendingApproval = &msg
		return m, nil
	case responseMsg:
		m.busy = false
		m.history = msg.history
		if msg.err != nil {
			m.appendBlock("scudo-ai", "Request failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.appendBlock("scudo-ai", msg.message.Content, false)
		return m, nil
	case tea.KeyMsg:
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

		switch msg.String() {
		case "ctrl+c", "esc":
			m.quitting = true
			return m, tea.Quit
		case "ctrl+u":
			m.input = ""
			m.cursor = 0
			return m, nil
		case "left", "ctrl+b":
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case "right", "ctrl+f":
			if m.cursor < len(runes) {
				m.cursor++
			}
			return m, nil
		case "home", "ctrl+a":
			m.cursor = 0
			return m, nil
		case "end", "ctrl+e":
			m.cursor = len(runes)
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
			m.appendBlock("You", prompt, false)
			m.history = append(m.history, ollama.Message{Role: "user", Content: prompt})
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
			}
			return m, nil
		case "delete", "ctrl+d":
			if m.cursor < len(runes) {
				updated := append(runes[:m.cursor], runes[m.cursor+1:]...)
				m.input = string(updated)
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
	return m, nil
}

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

func (m chatModel) renderInput(width int) string {
	runes := []rune(m.input)
	cursor := max(0, min(m.cursor, len(runes)))
	contentWidth := max(1, width-2) // réserve 2 colonnes pour le préfixe "› "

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

func (m chatModel) View() string {
	if m.quitting {
		return ""
	}
	width := max(24, m.width-4)
	header := accentStyle.Render("scudo-ai") + mutedStyle.Render(" · local ai toolkit") +
		"  " + secondaryStyle.Render("model: "+m.model) +
		"  " + m.renderContextIndicator()
	if m.chatOnly {
		header += "\n" + warningStyle.Render("CHAT ONLY · NO FILE ACCESS · NO COMMAND EXECUTION")
	}
	header += "\n" + mutedStyle.Render(strings.Repeat("─", width))

	footer := mutedStyle.Render(strings.Repeat("─", width)) + "\n"
	switch {
	case m.pendingApproval != nil:
		footer += errorStyle.Render("! ACTION APPROVAL REQUIRED")
		footer += "\n" + mutedStyle.Render(m.pendingApproval.action.String())
		footer += "\n" + mutedStyle.Render("[y/enter] approve · [n/esc] reject")
	case m.statusError:
		footer += errorStyle.Render("! " + m.status)
	case m.busy:
		footer += secondaryStyle.Render("◌ Thinking with " + m.model + "…")
	default:
		footer += m.renderInput(width)
	}
	footer += "\n" + mutedStyle.Render("Enter send · ←/→ edit · ↑/↓ scroll · /clear reset · Esc quit")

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
