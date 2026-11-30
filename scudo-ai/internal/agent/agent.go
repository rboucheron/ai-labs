package agent

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/tools"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
)

type Agent struct {
	client        *ollama.Client
	model         string
	tools         *tools.Executor
	think         bool
	systemPrompt  string
	supportsTools bool
}

func New(client *ollama.Client, model string, executor *tools.Executor, think bool, systemPrompt string, supportsTools bool) *Agent {
	return &Agent{
		client:        client,
		model:         model,
		tools:         executor,
		think:         think,
		systemPrompt:  systemPrompt,
		supportsTools: supportsTools,
	}
}

func (a *Agent) Run(ctx context.Context, input *bufio.Reader, output io.Writer) error {
	history := []ollama.Message{{Role: "system", Content: a.systemPrompt}}
	ui.Banner(output, "0.2.0")
	fmt.Fprintf(output, "  %s %s\n", ui.Muted(output, "MODEL"), ui.Accent(output, a.model))
	fmt.Fprintf(output, "  %s\n", ui.Muted(output, "Commands: /clear  /exit"))
	if !a.supportsTools {
		fmt.Fprintf(output, "  %s\n", ui.Warning(output, "Workspace tools are disabled for this model (chat-only mode)."))
	}
	fmt.Fprintln(output)

	for {
		ui.Prompt(output, "You ›")
		line, readErr := input.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return fmt.Errorf("read input: %w", readErr)
		}
		if errors.Is(readErr, io.EOF) && line == "" {
			break
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch line {
		case "/exit", "/quit":
			fmt.Fprintf(output, "%s\n", ui.Muted(output, "Session closed. See you next time."))
			return nil
		case "/clear":
			history = history[:1]
			fmt.Fprintf(output, "%s\n", ui.Success(output, "Conversation context cleared."))
			continue
		}

		history = append(history, ollama.Message{Role: "user", Content: line})
		for step := 0; step < 8; step++ {
			var definitions []ollama.Tool
			if a.supportsTools {
				definitions = tools.Definitions()
			}
			stop := ui.StartSpinner(output, "Thinking with "+a.model)
			message, err := a.client.Chat(ctx, a.model, history, definitions, a.think)
			stop()
			if err != nil {
				fmt.Fprintf(output, "%s %v\n", ui.Error(output, "Request failed:"), err)
				break
			}
			history = append(history, message)
			if len(message.ToolCalls) > 0 && !a.supportsTools {
				fmt.Fprintf(output, "%s\n", ui.Warning(output, "Unexpected tool call blocked: tool use is disabled for this model."))
				break
			}
			if len(message.ToolCalls) == 0 {
				fmt.Fprintf(output, "\n%s\n%s\n", ui.Accent(output, "scudo-ai ›"), message.Content)
				break
			}

			for _, call := range message.ToolCalls {
				fmt.Fprintf(output, "%s %s\n", ui.Warning(output, "◆ TOOL"), ui.Strong(output, call.Function.Name))
				result := a.tools.Execute(call.Function.Name, call.Function.Arguments)
				history = append(history, ollama.Message{
					Role: "tool", ToolName: call.Function.Name, Content: result,
				})
				fmt.Fprintf(output, "%s\n", ui.Muted(output, result))
			}
			if step == 7 {
				fmt.Fprintf(output, "%s\n", ui.Warning(output, "Tool-call limit reached for this turn."))
			}
		}
	}
	return nil
}
