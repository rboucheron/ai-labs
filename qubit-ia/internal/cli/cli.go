package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rboucheron/AI-Labs/qubit-ia/internal/agent"
	"github.com/rboucheron/AI-Labs/qubit-ia/internal/catalog"
	"github.com/rboucheron/AI-Labs/qubit-ia/internal/config"
	"github.com/rboucheron/AI-Labs/qubit-ia/internal/memoryguard"
	"github.com/rboucheron/AI-Labs/qubit-ia/internal/ollama"
	"github.com/rboucheron/AI-Labs/qubit-ia/internal/skills"
	"github.com/rboucheron/AI-Labs/qubit-ia/internal/tools"
	"github.com/rboucheron/AI-Labs/qubit-ia/internal/ui"
	webui "github.com/rboucheron/AI-Labs/qubit-ia/internal/web"
)

const version = "0.2.0"

func Run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return runChat(ctx, nil)
	}
	switch args[0] {
	case "chat":
		return runChat(ctx, args[1:])
	case "web":
		return runWeb(ctx, args[1:])
	case "models":
		return runModels(ctx, args[1:])
	case "purge":
		return runPurge(ctx, args[1:])
	case "config":
		cfg := config.Load()
		ui.Section(os.Stdout, "Configuration")
		fmt.Printf("  %-14s %s\n  %-14s %s\n", ui.Muted(os.Stdout, "Model"), ui.Accent(os.Stdout, cfg.Model), ui.Muted(os.Stdout, "Ollama host"), cfg.Host)
		return nil
	case "version":
		fmt.Printf("%s %s\n", ui.Accent(os.Stdout, "qubit-ia"), version)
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
	var installed []ollama.Model
	if err := client.Available(ctx); err != nil {
		if !*listOnly {
			return fmt.Errorf("%w. Start Ollama with 'ollama serve' to select or download a model.", err)
		}
		fmt.Fprintf(os.Stdout, "%s %v\n\n", ui.Warning(os.Stdout, "Ollama unavailable:"), err)
	} else {
		var err error
		installed, err = client.ListModels(ctx)
		if err != nil {
			return err
		}
	}

	ui.Banner(os.Stdout, version)
	entries := catalog.ChatModels()
	printModelCatalogue(entries, installed, cfg.Model)
	if *listOnly {
		return nil
	}

	reader := bufio.NewReader(os.Stdin)
	ui.Prompt(os.Stdout, fmt.Sprintf("Select a model [1-%d] (Enter to cancel) ›", len(entries)))
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return fmt.Errorf("read model selection: %w", err)
	}
	line = strings.TrimSpace(line)
	if line == "" || strings.EqualFold(line, "q") {
		fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, "Selection cancelled."))
		return nil
	}
	choice, err := strconv.Atoi(line)
	if err != nil || choice < 1 || choice > len(entries) {
		return fmt.Errorf("invalid selection %q: choose a number between 1 and %d", line, len(entries))
	}

	selected := entries[choice-1]
	if !isInstalled(installed, selected.Name) {
		ui.Prompt(os.Stdout, fmt.Sprintf("%s is not installed. Download it? [Y/n] ›", selected.Name))
		answer, readErr := reader.ReadString('\n')
		if readErr != nil && answer == "" {
			return fmt.Errorf("read download confirmation: %w", readErr)
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		if answer != "" && answer != "y" && answer != "yes" {
			fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, "Download cancelled. Default model unchanged."))
			return nil
		}
		fmt.Fprintf(os.Stdout, "\n%s\n", ui.Accent(os.Stdout, "Downloading "+selected.Name))
		if err := client.PullModel(ctx, selected.Name, func(progress ollama.PullProgress) {
			if progress.Total > 0 {
				percent := float64(progress.Completed) / float64(progress.Total) * 100
				ui.Progress(os.Stdout, progress.Status, percent)
			} else {
				fmt.Fprintf(os.Stdout, "\r%s", ui.Muted(os.Stdout, progress.Status))
			}
		}); err != nil {
			fmt.Fprintln(os.Stdout)
			return err
		}
		fmt.Fprintf(os.Stdout, "\n%s\n", ui.Success(os.Stdout, "Download completed."))
	}

	if err := config.SaveModel(selected.Name); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓ Default model set to"), ui.Accent(os.Stdout, selected.Name))
	fmt.Fprintf(os.Stdout, "  Run %s to start chatting.\n", ui.Strong(os.Stdout, "qubit-ia chat"))
	if !selected.SupportsTools {
		fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "This model does not advertise tool calling; chat-only mode will be used."))
	}
	if config.ModelEnvironmentValue() != "" {
		fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "QUBIT_IA_MODEL (or legacy QCODE_MODEL) overrides the saved default until unset."))
	}
	return nil
}

func printModelCatalogue(entries []catalog.Model, installed []ollama.Model, current string) {
	ui.Section(os.Stdout, "Ollama model library · 4B chat models")
	fmt.Fprintf(os.Stdout, "  %s\n\n", ui.Muted(os.Stdout, "Choose a model to make it your local default."))
	for index, model := range entries {
		status := ui.Warning(os.Stdout, "not installed")
		if isInstalled(installed, model.Name) {
			status = ui.Success(os.Stdout, "● installed")
		}
		marker := " "
		if current == model.Name {
			marker = ui.Accent(os.Stdout, "◆")
		}
		fmt.Fprintf(os.Stdout, " %s %s %-23s %s\n", marker, ui.Muted(os.Stdout, fmt.Sprintf("%2d.", index+1)), ui.Strong(os.Stdout, model.Name), status)
		fmt.Fprintf(os.Stdout, "      %s · %s\n", model.Publisher, ui.Muted(os.Stdout, model.Description))
		fmt.Fprintf(os.Stdout, "      %s %s\n\n", ui.Muted(os.Stdout, "Capabilities:"), model.Capabilities)
	}
	fmt.Fprintf(os.Stdout, "  %s\n", ui.Muted(os.Stdout, "◆ Current default  ·  ● Installed"))
	fmt.Fprintf(os.Stdout, "\n%s\n", ui.Muted(os.Stdout, "Specialized 4B models (not conversational):"))
	for _, model := range catalog.SpecializedModels() {
		fmt.Fprintf(os.Stdout, "  %s %-26s %s\n", ui.Muted(os.Stdout, "–"), model.Name, ui.Muted(os.Stdout, model.Description))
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

	systemPrompt := "You are qubit-ia, a local software engineering and QA assistant. Inspect before changing files. Use workspace tools carefully. Never claim an action succeeded unless its tool result confirms it. All user-facing communication must be in English."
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
	modelInfo, err := ensureModel(ctx, client, *model)
	if err != nil {
		return err
	}
	memory, supported, err := memoryguard.Check(ctx, modelInfo.Size)
	if err != nil {
		return err
	}
	if supported {
		fmt.Fprintf(os.Stdout, "  %s macOS memory available: %d%% (minimum for %s: %d%%)\n",
			ui.Muted(os.Stdout, "Memory guard:"), memory.FreePercent, modelInfo.Name, memory.RequiredPercent)
		if memory.FreePercent < memory.RequiredPercent {
			return fmt.Errorf("model launch blocked: macOS reports only %d%% free memory; %s requires at least %d%%. Close memory-intensive apps or unload other models with 'qubit-ia purge --runtime'",
				memory.FreePercent, modelInfo.Name, memory.RequiredPercent)
		}
		fmt.Fprintf(os.Stdout, "  %s\n", ui.Success(os.Stdout, "Memory check passed."))
	}

	supportsTools := true
	if entry, ok := catalog.Find(*model); ok {
		supportsTools = entry.SupportsTools
	}
	return agent.New(client, *model, executor, *think, systemPrompt, supportsTools).Run(ctx, terminalInput, os.Stdout)
}

func runWeb(ctx context.Context, args []string) error {
	cfg := config.Load()
	flags := flag.NewFlagSet("web", flag.ContinueOnError)
	model := flags.String("model", cfg.Model, "Ollama model name")
	think := flags.Bool("think", false, "Enable model thinking mode when supported")
	workspace := flags.String("workspace", ".", "Workspace directory accessible to the agent")
	addr := flags.String("addr", "127.0.0.1:4173", "Local HTTP listen address")
	webDirDefault := os.Getenv("QUBIT_IA_WEB_DIR")
	if webDirDefault == "" {
		webDirDefault = os.Getenv("QCODE_WEB_DIR")
	}
	if webDirDefault == "" {
		webDirDefault = "web/dist"
	}
	webDir := flags.String("web-dir", webDirDefault, "Built Preact frontend directory")
	if err := flags.Parse(args); err != nil {
		return err
	}

	client := ollama.New(cfg.Host)
	if err := client.Available(ctx); err != nil {
		return fmt.Errorf("%w. Start Ollama with 'ollama serve' and verify OLLAMA_HOST.", err)
	}
	modelInfo, err := ensureModel(ctx, client, *model)
	if err != nil {
		return err
	}
	memory, supported, err := memoryguard.Check(ctx, modelInfo.Size)
	if err != nil {
		return err
	}
	if supported && memory.FreePercent < memory.RequiredPercent {
		return fmt.Errorf("model launch blocked: macOS reports only %d%% free memory; %s requires at least %d%%. Close memory-intensive apps or unload other models with 'qubit-ia purge --runtime'",
			memory.FreePercent, modelInfo.Name, memory.RequiredPercent)
	}
	supportsTools := true
	if entry, ok := catalog.Find(*model); ok {
		supportsTools = entry.SupportsTools
	}
	server, err := webui.NewServer(client, *model, *workspace, *think, supportsTools, *webDir)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "%s\n", ui.Success(os.Stdout, "qubit-ia web interface is ready."))
	fmt.Fprintf(os.Stdout, "  Model: %s\n  Workspace: %s\n  URL: http://%s\n", ui.Accent(os.Stdout, *model), *workspace, *addr)
	fmt.Fprintf(os.Stdout, "  Press Ctrl+C to stop the local server.\n")
	httpServer := &http.Server{Addr: *addr, Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second}
	err = httpServer.ListenAndServe()
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func ensureModel(ctx context.Context, client *ollama.Client, name string) (ollama.Model, error) {
	models, err := client.ListModels(ctx)
	if err != nil {
		return ollama.Model{}, err
	}
	for _, model := range models {
		if model.Name == name || model.Name == name+":latest" {
			return model, nil
		}
	}
	return ollama.Model{}, fmt.Errorf("model %q is not installed; download it with 'ollama pull %s' or select it with 'qubit-ia models'", name, name)
}

func usage() {
	ui.Banner(os.Stdout, version)
	fmt.Fprintf(os.Stdout, "%s\n", ui.Strong(os.Stdout, "Usage"))
	fmt.Println("  qubit-ia [chat] [--model NAME] [--think] [--workspace PATH] [--skill NAME]")
	fmt.Println("  qubit-ia web [--model NAME] [--think] [--workspace PATH] [--addr HOST:PORT] [--web-dir PATH]")
	fmt.Println("  qubit-ia models [--list]")
	fmt.Println("  qubit-ia purge [--runtime] [--models] [--config] [--cache] [--dry-run]")
	fmt.Println("  qubit-ia config")
	fmt.Println("  qubit-ia version")
	fmt.Println("  qubit-ia help")
	fmt.Fprintf(os.Stdout, "\n%s\n", ui.Strong(os.Stdout, "Model management"))
	fmt.Println("  qubit-ia models         Interactively choose and optionally download a 4B model")
	fmt.Println("  qubit-ia models --list  List the curated Ollama 4B catalogue")
	fmt.Println("  qubit-ia purge          Unload model memory and optionally remove models/qubit-ia data (requires PURGE confirmation)")
	fmt.Fprintf(os.Stdout, "\n%s\n", ui.Strong(os.Stdout, "Skills:")+" playwright, maestro, triage")
	fmt.Fprintf(os.Stdout, "\n%s\n", ui.Strong(os.Stdout, "Environment"))
	fmt.Println("  QUBIT_IA_MODEL Default model override (legacy QCODE_MODEL is also supported; default: " + config.DefaultModel + ")")
	fmt.Println("  OLLAMA_HOST   Ollama API URL (default: " + config.DefaultHost + ")")
	fmt.Println("  QUBIT_IA_WEB_DIR Optional path to built web assets (legacy QCODE_WEB_DIR is also supported; default: web/dist)")
}
