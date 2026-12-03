package modelselector

import (
	"fmt"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/catalog"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
)

var (
	titleStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("81")).Bold(true)
	cursorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("81")).Bold(true)
	currentStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("141"))
	installedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	missingStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("221"))
	mutedStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	errorStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
)

const addModelLabel = "＋ Add a model from URL"

type selectorModel struct {
	entries   []catalog.Model
	installed []ollama.Model
	current   string
	cursor    int
	selected  int
	customURL string
	err       string
	done      bool
	cancelled bool
	input     textinput.Model
}

func Select(entries []catalog.Model, installed []ollama.Model, current string) (int, string, bool, error) {
	if len(entries) == 0 {
		return -1, "", false, fmt.Errorf("no chat models are available in the catalogue")
	}
	m := selectorModel{entries: entries, installed: installed, current: current, selected: -1, input: newModelURLInput()}
	program := tea.NewProgram(m, tea.WithAltScreen())
	result, err := program.Run()
	if err != nil {
		return -1, "", false, fmt.Errorf("open model selector: %w", err)
	}
	final, ok := result.(selectorModel)
	if !ok {
		return -1, "", false, fmt.Errorf("model selector returned an unexpected state")
	}
	if final.cancelled || !final.done {
		return -1, "", false, nil
	}
	return final.selected, final.customURL, true, nil
}

func (m selectorModel) Init() tea.Cmd { return nil }

func (m selectorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" || msg.String() == "esc" || (msg.String() == "q" && m.cursor != len(m.entries)) {
			m.cancelled = true
			return m, tea.Quit
		}
		if m.cursor == len(m.entries) {
			switch msg.String() {
			case "enter":
				if m.input.Value() == "" {
					m.err = "Enter a direct URL to a GGUF model."
					return m, nil
				}
				m.customURL = m.input.Value()
				m.selected = len(m.entries)
				m.done = true
				return m, tea.Quit
			case "up":
				m.cursor--
				m.input.Blur()
				m.err = ""
				return m, nil
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.entries) {
				m.cursor++
			}
			if m.cursor == len(m.entries) {
				if m.input.Prompt == "" {
					m.input = newModelURLInput()
				}
				return m, m.input.Focus()
			}
		case "enter":
			m.selected = m.cursor
			m.done = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func newModelURLInput() textinput.Model {
	input := textinput.New()
	input.Placeholder = "https://.../model.gguf"
	input.Prompt = "URL › "
	input.CharLimit = 2048
	input.Width = 72
	return input
}

func (m selectorModel) View() string {
	view := titleStyle.Render("scudo-ai · select a model") + "\n"
	view += mutedStyle.Render("↑/↓ or j/k navigate · Enter select · Esc cancel") + "\n\n"
	for i, entry := range m.entries {
		cursor := "  "
		nameStyle := lipgloss.NewStyle()
		if i == m.cursor {
			cursor = cursorStyle.Render("› ")
			nameStyle = nameStyle.Foreground(lipgloss.Color("81")).Bold(true)
		}
		status := missingStyle.Render("not installed")
		if isInstalled(m.installed, entry.Name) {
			status = installedStyle.Render("● installed")
		}
		if m.current == entry.Name {
			status += " " + currentStyle.Render("◆ default")
		}
		view += cursor + nameStyle.Render(entry.Name) + "  " + status + "\n"
		view += "    " + mutedStyle.Render(entry.Publisher+" · "+entry.Description) + "\n"
	}
	cursor := "  "
	if m.cursor == len(m.entries) {
		cursor = cursorStyle.Render("› ")
	}
	view += "\n" + cursor + titleStyle.Render(addModelLabel) + "\n"
	view += "    " + m.input.View() + "\n"
	view += "    " + mutedStyle.Render("Direct GGUF download URL · Ollama will import it as a local model.") + "\n"
	if m.err != "" {
		view += "\n" + errorStyle.Render(m.err) + "\n"
	}
	return view
}

func isInstalled(models []ollama.Model, name string) bool {
	for _, model := range models {
		if model.Name == name || model.Name == name+":latest" {
			return true
		}
	}
	return false
}
