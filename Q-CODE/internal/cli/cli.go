package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/rboucheron/AI-Labs/Q-CODE/internal/agent"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/config"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/ollama"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/skills"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/tools"
)

const version = "0.1.0"

func Run(ctx context.Context, args []string) error {
	if len(args) == 0 { return runChat(ctx, nil) }
	switch args[0] {
	case "chat": return runChat(ctx, args[1:])
	case "models":
		cfg := config.Load()
		models, err := ollama.New(cfg.Host).ListModels(ctx)
		if err != nil { return err }
		if len(models) == 0 {
			fmt.Println("No models found. Run 'ollama pull " + cfg.Model + "' to download the default model.")
			return nil
		}
		for _, model := range models { fmt.Printf("%-28s %8.2f GiB\n", model.Name, float64(model.Size)/(1024*1024*1024)) }
		return nil
	case "config":
		cfg := config.Load()
		fmt.Printf("Model: %s\nOllama host: %s\n", cfg.Model, cfg.Host)
		return nil
	case "version": fmt.Println("qcode", version); return nil
	case "help", "-h", "--help": usage(); return nil
	default: usage(); return fmt.Errorf("unknown command %q", args[0])
	}
}

func runChat(ctx context.Context, args []string) error {
	cfg := config.Load()
	flags := flag.NewFlagSet("chat", flag.ContinueOnError)
	model := flags.String("model", cfg.Model, "Ollama model name")
	think := flags.Bool("think", false, "Enable model thinking mode when supported")
	workspace := flags.String("workspace", ".", "Workspace directory accessible to the agent")
	skill := flags.String("skill", "", "Optional QA skill: playwright, maestro, or triage")
	if err := flags.Parse(args); err != nil { return err }

	systemPrompt := "You are Q-CODE, a local software engineering and QA assistant. Inspect before changing files. Use workspace tools carefully. Never claim an action succeeded unless its tool result confirms it. All user-facing communication must be in English."
	if *skill != "" {
		prompt, err := skills.Load(*skill)
		if err != nil { return err }
		systemPrompt += "\n\n" + prompt
	}

	terminalInput := bufio.NewReader(os.Stdin)
	executor, err := tools.New(*workspace, terminalInput)
	if err != nil { return err }
	client := ollama.New(cfg.Host)
	if err := client.Available(ctx); err != nil {
		return fmt.Errorf("%w. Start Ollama with 'ollama serve' and verify OLLAMA_HOST.", err)
	}
	if err := ensureModel(ctx, client, *model); err != nil { return err }
	return agent.New(client, *model, executor, *think, systemPrompt).Run(ctx, terminalInput, os.Stdout)
}

func ensureModel(ctx context.Context, client *ollama.Client, name string) error {
	models, err := client.ListModels(ctx)
	if err != nil { return err }
	for _, model := range models { if model.Name == name { return nil } }
	return fmt.Errorf("model %q is not installed; download it with 'ollama pull %s'", name, name)
}

func usage() {
	fmt.Println("Q-CODE - Local AI coding and QA assistant")
	fmt.Println("\nUsage:")
	fmt.Println("  qcode [chat] [--model NAME] [--think] [--workspace PATH] [--skill NAME]")
	fmt.Println("  qcode models")
	fmt.Println("  qcode config")
	fmt.Println("  qcode version")
	fmt.Println("  qcode help")
	fmt.Println("\nSkills: playwright, maestro, triage")
	fmt.Println("\nEnvironment:")
	fmt.Println("  QCODE_MODEL   Default model (default: " + config.DefaultModel + ")")
	fmt.Println("  OLLAMA_HOST   Ollama API URL (default: " + config.DefaultHost + ")")
}
