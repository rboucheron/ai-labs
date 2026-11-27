package agent

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/rboucheron/AI-Labs/Q-CODE/internal/ollama"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/tools"
)

type Agent struct {
	client *ollama.Client
	model  string
	tools  *tools.Executor
	think  bool
}

func New(client *ollama.Client, model string, executor *tools.Executor, think bool) *Agent {
	return &Agent{client:client,model:model,tools:executor,think:think}
}

func (a *Agent) Run(ctx context.Context, input io.Reader, output io.Writer) error {
	scanner:=bufio.NewScanner(input)
	scanner.Buffer(make([]byte,4096),1024*1024)
	history:=[]ollama.Message{{Role:"system",Content:"You are Q-CODE, a local software engineering and QA assistant. Inspect before changing files. Use workspace tools carefully. Never claim an action succeeded unless its tool result confirms it. All user-facing communication must be in English."}}
	fmt.Fprintf(output,"Q-CODE ready | Model: %s | Commands: /clear, /exit\n",a.model)
	for {
		fmt.Fprint(output,"\nYou > ")
		if !scanner.Scan() { break }
		line:=strings.TrimSpace(scanner.Text())
		if line=="" { continue }
		switch line {
		case "/exit","/quit": return nil
		case "/clear": history=history[:1]; fmt.Fprintln(output,"Conversation context cleared."); continue
		}
		history=append(history,ollama.Message{Role:"user",Content:line})
		for step:=0;step<8;step++ {
			message,err:=a.client.Chat(ctx,a.model,history,tools.Definitions(),a.think)
			if err!=nil { fmt.Fprintf(output,"Request failed: %v\n",err); break }
			history=append(history,message)
			if len(message.ToolCalls)==0 { fmt.Fprintf(output,"\n%s\n",message.Content); break }
			for _,call:=range message.ToolCalls {
				fmt.Fprintf(output,"[Tool] %s\n",call.Function.Name)
				result:=a.tools.Execute(call.Function.Name,call.Function.Arguments)
				history=append(history,ollama.Message{Role:"tool",ToolName:call.Function.Name,Content:result})
				fmt.Fprintf(output,"%s\n",result)
			}
			if step==7 { fmt.Fprintln(output,"Tool-call limit reached for this turn.") }
		}
	}
	if err:=scanner.Err(); err!=nil { return fmt.Errorf("read input: %w",err) }
	return nil
}
