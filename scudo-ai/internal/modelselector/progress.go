package modelselector

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type progressUpdate struct {
	status    string
	completed int64
	total     int64
	err       error
	done      bool
}

type progressModel struct {
	title     string
	spinner   spinner.Model
	updates   chan progressUpdate
	operation func(func(string, int64, int64)) error
	status    string
	completed int64
	total     int64
	err       error
	done      bool
}

func ShowProgress(title string, operation func(func(string, int64, int64)) error) error {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
	m := progressModel{title: title, spinner: s, updates: make(chan progressUpdate, 16), operation: operation, status: "Preparing download"}
	program := tea.NewProgram(m, tea.WithAltScreen())
	result, err := program.Run()

	if err != nil {
		return fmt.Errorf("show model download progress: %w", err)
	}
	final, ok := result.(progressModel)
	if !ok {
		return fmt.Errorf("download progress screen returned an unexpected state")
	}
	return final.err
}

func (m progressModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, runOperation(m.operation, m.updates))
}

func runOperation(operation func(func(string, int64, int64)) error, updates chan progressUpdate) tea.Cmd {
	return func() tea.Msg {
		go func() {
			err := operation(func(status string, completed, total int64) {
				updates <- progressUpdate{status: status, completed: completed, total: total}
			})
			updates <- progressUpdate{err: err, done: true}
		}()
		return waitForUpdate(updates)()
	}
}

func waitForUpdate(updates <-chan progressUpdate) tea.Cmd {
	return func() tea.Msg { return <-updates }
}

func (m progressModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case progressUpdate:
		if msg.done {
			m.done = true
			m.err = msg.err
			return m, tea.Quit
		}
		m.status, m.completed, m.total = msg.status, msg.completed, msg.total
		return m, waitForUpdate(m.updates)
	}
	return m, nil
}

func (m progressModel) View() string {
	view := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81")).Render("scudo-ai · " + m.title)
	view += "\n\n" + m.spinner.View() + " " + m.status
	if m.total > 0 {
		percent := float64(m.completed) / float64(m.total) * 100
		width := 32
		filled := int(percent / 100 * float64(width))
		if filled > width {
			filled = width
		}
		bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
		view += fmt.Sprintf("\n\n%s  %5.1f%%", lipgloss.NewStyle().Foreground(lipgloss.Color("114")).Render(bar), percent)
	}
	view += "\n\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render("Keep this terminal open while Ollama imports the model.")
	return view
}
