package agent

import (
	"bufio"
	"errors"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/rboucheron/AI-Labs/Q-CODE/internal/ollama"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/tools"
)

type Agent struct {
	client *ollama.Client
	model string
	tools *tools.Executor
	think bool
	systemPrompt string
}

func New(client *ollama.Client, model string, executor *tools.Executor, think bool, systemPrompt string) *Agent {
	return &Agent{client: client, model: model, tools: executor, think: think, systemPrompt: systemPrompt}
}

func (a *Agent) Run(ctx context.Context, input *bufio.Reader, output io.Writer) error {
	history := []ollama.Message{{Role: "system", Content: a.systemPrompt}}
	fmt.Fprintf(output, "Q-CODE ready | Model: %s | Commands: /clear, /exit\n", a.model)
	for {
		fmt.Fprint(output, "\nYou > ")
		line, readErr := input.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) { return fmt.Errorf("read input: %w", readErr) }
		if errors.Is(readErr, io.EOF) && line == "" { break }
		line = strings.TrimSpace(line)
		if line == "" { continue }
		switch line {
		case "/exit", "/quit": return nil
		case "/clear":
			history = history[:1]
			fmt.Fprintln(output, "Conversation context cleared.")
			continue
		}
		history = append(history, ollama.Message{Role: "user", Content: line})
		for step := 0; step < 8; step++ {
			var definitions []ollama.Tool\n\t\t\tif a.supportsTools {\n\t\t\t\tdefinitions = tools.Definitions()\n\t\t\t}\n\t\t\tmessage, err := a.client.Chat(ctx, a.model, history, definitions, a.think)
			if err != nil { fmt.Fprintf(output, "Request failed: %v\n", err); break }
			history = append(history, message)
			if len(message.ToolCalls) == 0 {
				fmt.Fprintf(output, "\n%s\n", message.Content)
				break
			}
			for _, call := range message.ToolCalls {
				fmt.Fprintf(output, "[Tool] %s\n", call.Function.Name)
				result := a.tools.Execute(call.Function.Name, call.Function.Arguments)
				history = append(history, ollama.Message{Role: "tool", ToolName: call.Function.Name, Content: result})
				fmt.Fprintf(output, "%s\n", result)
			}
			if step == 7 { fmt.Fprintln(output, "Tool-call limit reached for this turn.") }
		}
	}
	return nil
}
