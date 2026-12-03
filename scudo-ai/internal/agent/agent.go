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
	if err := ui.Banner(output, "0.2.0"); err != nil {
		return fmt.Errorf("write chat banner: %w", err)
	}
	if _, err := fmt.Fprintf(output, "  %s %s\n", ui.Muted(output, "MODEL"), ui.Accent(output, a.model)); err != nil {
		return fmt.Errorf("write chat model: %w", err)
	}
	if _, err := fmt.Fprintf(output, "  %s\n", ui.Muted(output, "Commands: /clear  /exit")); err != nil {
		return fmt.Errorf("write chat commands: %w", err)
	}
	if !a.supportsTools {
		if _, err := fmt.Fprintf(output, "  %s\n", ui.Warning(output, "Workspace tools are disabled for this model (chat-only mode).")); err != nil {
			return fmt.Errorf("write chat mode: %w", err)
		}
	}
	if _, err := fmt.Fprintln(output); err != nil {
		return fmt.Errorf("write chat header: %w", err)
	}

	for {
		if err := ui.Prompt(output, "You ›"); err != nil {
			return fmt.Errorf("write chat prompt: %w", err)
		}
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
			if _, err := fmt.Fprintf(output, "%s\n", ui.Muted(output, "Session closed. See you next time.")); err != nil {
				return fmt.Errorf("write session-close message: %w", err)
			}
			return nil
		case "/clear":
			history = history[:1]
			if _, err := fmt.Fprintf(output, "%s\n", ui.Success(output, "Conversation context cleared.")); err != nil {
				return fmt.Errorf("write clear-context message: %w", err)
			}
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
			if stopErr := stop(); stopErr != nil {
				err = errors.Join(err, stopErr)
			}
			if err != nil {
				if _, writeErr := fmt.Fprintf(output, "%s %v\n", ui.Error(output, "Request failed:"), err); writeErr != nil {
					return fmt.Errorf("write request error: %w", writeErr)
				}
				break
			}
			history = append(history, message)
			if len(message.ToolCalls) > 0 && !a.supportsTools {
				if _, err := fmt.Fprintf(output, "%s\n", ui.Warning(output, "Unexpected tool call blocked: tool use is disabled for this model.")); err != nil {
					return fmt.Errorf("write blocked-tool warning: %w", err)
				}
				break
			}
			if len(message.ToolCalls) == 0 {
				if _, err := fmt.Fprintf(output, "\n%s\n%s\n", ui.Accent(output, "scudo-ai ›"), message.Content); err != nil {
					return fmt.Errorf("write assistant response: %w", err)
				}
				break
			}

			for _, call := range message.ToolCalls {
				if _, err := fmt.Fprintf(output, "%s %s\n", ui.Warning(output, "◆ TOOL"), ui.Strong(output, call.Function.Name)); err != nil {
					return fmt.Errorf("write tool name: %w", err)
				}
				result := a.tools.Execute(call.Function.Name, call.Function.Arguments)
				history = append(history, ollama.Message{
					Role: "tool", ToolName: call.Function.Name, Content: result,
				})
				if _, err := fmt.Fprintf(output, "%s\n", ui.Muted(output, result)); err != nil {
					return fmt.Errorf("write tool result: %w", err)
				}
			}
			if step == 7 {
				if _, err := fmt.Fprintf(output, "%s\n", ui.Warning(output, "Tool-call limit reached for this turn.")); err != nil {
					return fmt.Errorf("write tool-call limit warning: %w", err)
				}
			}
		}
	}
	return nil
}
