package cli

import (
	"context"
	"fmt"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rboucheron/ai-labs/client/ollama"
)

type claudeSetupProgressMsg struct {
	progress ollama.PullProgress
	err      error
	done     bool
}

type claudeSetupProgressModel struct {
	ctx       context.Context
	cancel    context.CancelFunc
	spinner   spinner.Model
	updates   chan claudeSetupProgressMsg
	operation func(context.Context, func(ollama.PullProgress)) error
	title     string
	status    string
	completed int64
	total     int64
	err       error
}

func showClaudeSetupProgress(ctx context.Context, title string, operation func(context.Context, func(ollama.PullProgress)) error) error {
	operationCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
	model := claudeSetupProgressModel{
		ctx:       operationCtx,
		cancel:    cancel,
		spinner:   sp,
		updates:   make(chan claudeSetupProgressMsg, 8),
		operation: operation,
		title:     title,
		status:    "Preparing download",
	}
	program := tea.NewProgram(model, tea.WithAltScreen())
	result, err := program.Run()
	if err != nil {
		return fmt.Errorf("show model download progress: %w", err)
	}
	final, ok := result.(claudeSetupProgressModel)
	if !ok {
		return fmt.Errorf("download progress screen returned an unexpected state")
	}
	if final.err != nil {
		return final.err
	}
	return nil
}

func (m claudeSetupProgressModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.startOperation())
}

func (m claudeSetupProgressModel) startOperation() tea.Cmd {
	return func() tea.Msg {
		go func() {
			err := m.operation(m.ctx, func(progress ollama.PullProgress) {
				select {
				case m.updates <- claudeSetupProgressMsg{progress: progress}:
				case <-m.ctx.Done():
				}
			})
			select {
			case m.updates <- claudeSetupProgressMsg{err: err, done: true}:
			case <-m.ctx.Done():
			}
		}()
		return waitClaudeSetupProgress(m.ctx, m.updates)()
	}
}

func waitClaudeSetupProgress(ctx context.Context, updates <-chan claudeSetupProgressMsg) tea.Cmd {
	return func() tea.Msg {
		select {
		case update := <-updates:
			return update
		case <-ctx.Done():
			return claudeSetupProgressMsg{err: ctx.Err(), done: true}
		}
	}
}

func (m claudeSetupProgressModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var command tea.Cmd
		m.spinner, command = m.spinner.Update(msg)
		return m, command
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			m.cancel()
			m.err = context.Canceled
			return m, tea.Quit
		}
	case claudeSetupProgressMsg:
		if msg.done {
			m.err = msg.err
			return m, tea.Quit
		}
		m.status = msg.progress.Status
		m.completed = msg.progress.Completed
		m.total = msg.progress.Total
		return m, waitClaudeSetupProgress(m.ctx, m.updates)
	}
	return m, nil
}

func (m claudeSetupProgressModel) View() string {
	view := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81")).Render("ia-cli · " + m.title)
	view += "\n\n" + m.spinner.View() + " " + m.status
	if m.total > 0 {
		percent := float64(m.completed) / float64(m.total) * 100
		if percent > 100 {
			percent = 100
		}
		view += fmt.Sprintf("\n\n%5.1f%%  %s / %s", percent, formatSetupBytes(m.completed), formatSetupBytes(m.total))
	} else if m.completed > 0 {
		view += fmt.Sprintf("\n\n%s downloaded", formatSetupBytes(m.completed))
	}
	view += "\n\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render("Press Ctrl+C to cancel.")
	return view
}

func formatSetupBytes(value int64) string {
	if value < 0 {
		value = 0
	}
	const unit = int64(1024)
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	size := float64(value)
	index := -1
	for size >= float64(unit) && index < len(units)-1 {
		size /= float64(unit)
		index++
	}
	return fmt.Sprintf("%.1f %s", size, units[index])
}
