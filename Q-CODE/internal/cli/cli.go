package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/rboucheron/AI-Labs/Q-CODE/internal/agent"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/catalog"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/config"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/ollama"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/skills"
	"github.com/rboucheron/AI-Labs/Q-CODE/internal/tools"
)

const version = "0.2.0"

func Run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return runChat(ctx, nil)
	}
	switch args[0] {
	case "chat":
		return runChat(ctx, args[1:])
	case "models":
		return runModels(ctx, args[1:])
	case "config":
		cfg := config.Load()
		fmt.Printf("Model: %s\nOllama host: %s\n", cfg.Model, cfg.Host)
		return nil
	case "version":
		fmt.Println("qcode", version)
		return nil
	case "help", "-h", "--help":
		usage()
		return nil
	default:
		usage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runModels(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("models", flag.ContinueOnError)
	listOnly := flags.Bool("list", false, "List available 4B models without selecting one")
	if err := flags.Parse(args); err != nil {
		return err
	}

	cfg := config.Load()
	client := ollama.New(cfg.Host)
	if err := client.Available(ctx); err != nil {
		return fmt.Errorf("%w. Start Ollama with 'ollama serve' and verify OLLAMA_HOST.", err)
	}
	var installed []ollama.Model
	if err := client.Available(ctx); err != nil {
		if !*listOnly {
			return fmt.Errorf("%w. Start Ollama with 'ollama serve' to select or download a model.", err)
		}
		fmt.Printf("Ollama is unavailable; installed status cannot be checked: %v\\n\\n", err)
	} else {
		installed, err = client.ListModels(ctx)
		if err != nil {
			return err
		}
	}
	entries := catalog.ChatModels()
	printModelCatalogue(entries, installed, cfg.Model)
	if *listOnly {
		return nil
	}

	reader := bufio.NewReader(os.Stdin)
	fmt.Printf("\nSelect a model [1-%d] or press Enter to cancel: ", len(entries))
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return fmt.Errorf("read model selection: %w", err)
	}
	line = strings.TrimSpace(line)
	if line == "" || strings.EqualFold(line, "q") {
		fmt.Println("Model selection cancelled.")
		return nil
	}
	choice, err := strconv.Atoi(line)
	if err != nil || choice < 1 || choice > len(entries) {
		return fmt.Errorf("invalid selection %q: choose a number between 1 and %d", line, len(entries))
	}

	selected := entries[choice-1]
	if !isInstalled(installed, selected.Name) {
		fmt.Printf("\nModel %s is not installed. Download it now? [Y/n]: ", selected.Name)
		answer, readErr := reader.ReadString('\n')
		if readErr != nil && answer == "" {
			return fmt.Errorf("read download confirmation: %w", readErr)
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		if answer != "" && answer != "y" && answer != "yes" {
			fmt.Println("Download cancelled. The default model was not changed.")
			return nil
		}
		fmt.Printf("\nDownloading %s...\n", selected.Name)
		if err := client.PullModel(ctx, selected.Name, func(progress ollama.PullProgress) {
			if progress.Total > 0 {
				percent := float64(progress.Completed) / float64(progress.Total) * 100
				fmt.Printf("\r%-28s %6.1f%%", progress.Status, percent)
			} else {
				fmt.Printf("\r%s", progress.Status)
			}
		}); err != nil {
			fmt.Println()
			return err
		}
		fmt.Println("\nDownload completed.")
	}

	if err := config.SaveModel(selected.Name); err != nil {
		return err
	}
	fmt.Printf("Default model set to %s. Run 'qcode chat' to start.\n", selected.Name)
	if !selected.SupportsTools {
		fmt.Println("Note: this model does not advertise tool calling. Q-CODE will use chat-only mode.")
	}
	if os.Getenv("QCODE_MODEL") != "" {
		fmt.Println("Note: QCODE_MODEL is set and overrides the saved default until that environment variable is unset.")
	}
	return nil
}

func printModelCatalogue(entries []catalog.Model, installed []ollama.Model, current string) {
	fmt.Println("Available 4B models in the Ollama Library")
	fmt.Println()
	for index, model := range entries {
		status := "not installed"
		if isInstalled(installed, model.Name) {
			status = "installed"
		}
		marker := " "
		if current == model.Name {
			marker = "*"
		}
		fmt.Printf("%s %2d. %-24s %-10s %s\n", marker, index+1, model.Name, status, model.Publisher)
		fmt.Printf("      %s\n", model.Description)
		fmt.Printf("      Capabilities: %s\n", model.Capabilities)
	}
	fmt.Println()
	fmt.Println("* Current default model")
	fmt.Println("The selectable catalogue contains official Ollama chat models with an exact :4b tag.")
	specialized := catalog.SpecializedModels()
	fmt.Println("\\nSpecialized 4B models not selectable for chat:")
	for _, model := range specialized {
		fmt.Printf("  %-28s %s\\n", model.Name, model.Description)
	}
}

func isInstalled(installed []ollama.Model, name string) bool {
	for _, model := range installed {
		if model.Name == name || model.Name == name+":latest" {
			return true
		}
	}
	return false
}

func runChat(ctx context.Context, args []string) error {
	cfg := config.Load()
	flags := flag.NewFlagSet("chat", flag.ContinueOnError)
	model := flags.String("model", cfg.Model, "Ollama model name")
	think := flags.Bool("think", false, "Enable model thinking mode when supported")
	workspace := flags.String("workspace", ".", "Workspace directory accessible to the agent")
	skill := flags.String("skill", "", "Optional QA skill: playwright, maestro, or triage")
	if err := flags.Parse(args); err != nil {
		return err
	}

	systemPrompt := "You are Q-CODE, a local software engineering and QA assistant. Inspect before changing files. Use workspace tools carefully. Never claim an action succeeded unless its tool result confirms it. All user-facing communication must be in English."
	if *skill != "" {
		prompt, err := skills.Load(*skill)
		if err != nil {
			return err
		}
		systemPrompt += "\n\n" + prompt
	}

	terminalInput := bufio.NewReader(os.Stdin)
	executor, err := tools.New(*workspace, terminalInput)
	if err != nil {
		return err
	}
	client := ollama.New(cfg.Host)
	if err := client.Available(ctx); err != nil {
		return fmt.Errorf("%w. Start Ollama with 'ollama serve' and verify OLLAMA_HOST.", err)
	}
	if err := ensureModel(ctx, client, *model); err != nil {
		return err
	}

	supportsTools := true
	if entry, ok := catalog.Find(*model); ok {
		supportsTools = entry.SupportsTools
	}
	return agent.New(client, *model, executor, *think, systemPrompt, supportsTools).Run(ctx, terminalInput, os.Stdout)
}

func ensureModel(ctx context.Context, client *ollama.Client, name string) error {
	models, err := client.ListModels(ctx)
	if err != nil {
		return err
	}
	for _, model := range models {
		if model.Name == name {
			return nil
		}
	}
	return fmt.Errorf("model %q is not installed; download it with 'ollama pull %s' or select it with 'qcode models'", name, name)
}

func usage() {
	fmt.Println("Q-CODE - Local AI coding and QA assistant")
	fmt.Println("\nUsage:")
	fmt.Println("  qcode [chat] [--model NAME] [--think] [--workspace PATH] [--skill NAME]")
	fmt.Println("  qcode models [--list]")
	fmt.Println("  qcode config")
	fmt.Println("  qcode version")
	fmt.Println("  qcode help")
	fmt.Println("\nModel management:")
	fmt.Println("  qcode models       Interactively choose and optionally download a 4B model")
	fmt.Println("  qcode models --list  List the curated Ollama 4B catalogue")
	fmt.Println("\nSkills: playwright, maestro, triage")
	fmt.Println("\nEnvironment:")
	fmt.Println("  QCODE_MODEL   Default model override (default: " + config.DefaultModel + ")")
	fmt.Println("  OLLAMA_HOST   Ollama API URL (default: " + config.DefaultHost + ")")
}
