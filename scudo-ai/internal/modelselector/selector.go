package modelselector

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/catalog"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
)

var (
	titleStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("81")).Bold(true)
	cursorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("81")).Bold(true)
	currentStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("141"))
	installedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	missingStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("221"))
	mutedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
)

type selectorModel struct {
	entries []catalog.Model
	installed []ollama.Model
	current string
	cursor int
	selected int
	done bool
	cancelled bool
}

func Select(entries []catalog.Model, installed []ollama.Model, current string) (int, bool, error) {
	if len(entries) == 0 {
		return -1, false, fmt.Errorf("no chat models are available in the catalogue")
	}
	m := selectorModel{entries: entries, installed: installed, current: current, selected: -1}
	program := tea.NewProgram(m, tea.WithAltScreen())
	result, err := program.Run()
	if err != nil {
		return -1, false, fmt.Errorf("open model selector: %w", err)
	}
	final, ok := result.(selectorModel)
	if !ok {
		return -1, false, fmt.Errorf("model selector returned an unexpected state")
	}
	if final.cancelled || !final.done {
		return -1, false, nil
	}
	return final.selected, true, nil
}

func (m selectorModel) Init() tea.Cmd { return nil }

func (m selectorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			m.cancelled = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 { m.cursor-- }
		case "down", "j":
			if m.cursor < len(m.entries)-1 { m.cursor++ }
		case "enter":
			m.selected = m.cursor
			m.done = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m selectorModel) View() string {
	if len(m.entries) == 0 {
		return titleStyle.Render("scudo-ai · model selector") + "\n\n" +
			mutedStyle.Render("No chat models are available.") + "\n"
	}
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
	return view
}

func isInstalled(models []ollama.Model, name string) bool {
	for _, model := range models {
		if model.Name == name || model.Name == name+":latest" { return true }
	}
	return false
}
