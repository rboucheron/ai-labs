package tui

import (
	"context"
	"fmt"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/memoryguard"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/tools"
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
	ctx              context.Context
	client           *ollama.Client
	executor         *tools.Executor
	workspace        string
	entries          []workspaceEntry
	model            string
	think            bool
	supportsTools    bool
	chatOnly         bool
	history          []ollama.Message
	lines            []string
	input            string
	cursor           int
	status           string
	statusError      bool
	width            int
	height           int
	scroll           int
	busy             bool
	ready            bool
	quitting         bool
	pendingApproval  *approvalMsg
	mentionActive    bool
	mentionStart     int
	mentionQuery     string
	mentionMatches   []mentionMatch
	mentionIdx       int
	mentionDismissed bool
	maxTokens        int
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

	absWorkspace := workspace
	if abs, err := filepath.Abs(workspace); err == nil {
		absWorkspace = abs
	}

	m := chatModel{
		ctx:           ctx,
		client:        client,
		executor:      executor,
		workspace:     absWorkspace,
		entries:       indexWorkspace(absWorkspace),
		model:         model,
		think:         think,
		supportsTools: supportsTools,
		chatOnly:      chatOnly,
		width:         80,
		height:        24,
		history:       []ollama.Message{{Role: "system", Content: systemPrompt}},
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
		return m.handleKeyMsg(msg)
	}
	return m, nil
}
