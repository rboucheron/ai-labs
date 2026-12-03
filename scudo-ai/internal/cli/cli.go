package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/catalog"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/config"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/memoryguard"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/modelselector"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/skills"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/tui"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
	webui "github.com/rboucheron/AI-Labs/scudo-ai/internal/web"
)

var version = "dev"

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
	case "max-tokens":
		return runMaxTokens(ctx, args[1:])
	case "ticket":
		return runTicket(ctx, args[1:])
	case "config":
		cfg := config.Load()
		if err := ui.Section(os.Stdout, "Configuration"); err != nil {
			return fmt.Errorf("write configuration heading: %w", err)
		}
		fmt.Printf("  %-14s %s\n  %-14s %s\n", ui.Muted(os.Stdout, "Model"), ui.Accent(os.Stdout, cfg.Model), ui.Muted(os.Stdout, "Ollama host"), cfg.Host)
		return nil
	case "version":
		fmt.Printf("%s %s\n", ui.Accent(os.Stdout, "scudo-ai"), version)
		return nil
	case "help", "-h", "--help":
		return usage()
	default:
		if err := usage(); err != nil {
			return err
		}
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runMaxTokens(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("max-tokens", flag.ContinueOnError)
	setTokens := flags.Int("set-tokens", 0, "Set maximum number of context tokens for Ollama (e.g. 8192, 16384)")
	if err := flags.Parse(args); err != nil {
		return err
	}

	hasSetFlag := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "set-tokens" {
			hasSetFlag = true
		}
	})

	if hasSetFlag {
		if err := ollama.SetTokens(*setTokens); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓ Ollama context limit updated to"), ui.Accent(os.Stdout, fmt.Sprintf("%d tokens", *setTokens))); err != nil {
			return fmt.Errorf("write context-limit update: %w", err)
		}
		return nil
	}

	current, err := ollama.GetMaxTokens(ctx)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Muted(os.Stdout, "Current Ollama max context:"), ui.Accent(os.Stdout, fmt.Sprintf("%d tokens", current))); err != nil {
		return fmt.Errorf("write current context limit: %w", err)
	}
	return nil
}

func runModels(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("models", flag.ContinueOnError)
	listOnly := flags.Bool("list", false, "List available models without selecting one")
	if err := flags.Parse(args); err != nil {
		return err
	}

	cfg := config.Load()
	client := ollama.New(cfg.Host)
	var installed []ollama.Model
	if err := client.Available(ctx); err != nil {
		if !*listOnly {
			return fmt.Errorf("%w: start Ollama with 'ollama serve' to select or download a model", err)
		}
		if _, writeErr := fmt.Fprintf(os.Stdout, "%s %v\n\n", ui.Warning(os.Stdout, "Ollama unavailable:"), err); writeErr != nil {
			return fmt.Errorf("write Ollama warning: %w", writeErr)
		}
	} else {
		var err error
		installed, err = client.ListModels(ctx)
		if err != nil {
			return err
		}
	}

	entries := appendInstalledModels(catalog.ChatModels(), installed)
	if *listOnly {
		if err := ui.Banner(os.Stdout, version); err != nil {
			return fmt.Errorf("write model banner: %w", err)
		}
		return printModelCatalogue(entries, installed, cfg.Model)
	}

	index, customURL, selectedOK, err := modelselector.Select(entries, installed, cfg.Model)
	if err != nil {
		return err
	}
	if !selectedOK {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, "Selection cancelled.")); err != nil {
			return fmt.Errorf("write selection cancellation: %w", err)
		}
		return nil
	}

	isCustom := index == len(entries)
	var selected catalog.Model
	if isCustom {
		customURL = strings.TrimSpace(customURL)
		modelName, err := client.ValidateModelURL(ctx, customURL)
		if err != nil {
			return fmt.Errorf("invalid model URL: %w", err)
		}
		if isInstalled(installed, modelName) {
			return fmt.Errorf("model %q is already installed; select it from the model list", modelName)
		}
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Accent(os.Stdout, "Importing "+modelName)); err != nil {
			return fmt.Errorf("write model import status: %w", err)
		}
		err = modelselector.ShowProgress("Import model from URL", func(update func(string, int64, int64)) error {
			return client.CreateModelFromURL(ctx, modelName, customURL, func(progress ollama.PullProgress) {
				update(progress.Status, progress.Completed, progress.Total)
			})
		})
		if err != nil {
			return err
		}
		installed, err = client.ListModels(ctx)
		if err != nil {
			return fmt.Errorf("model import completed but Ollama model list could not be refreshed: %w", err)
		}
		if !isInstalled(installed, modelName) {
			return fmt.Errorf("ollama reported a completed import but %q is not present in its model list", modelName)
		}
		selected = catalog.Model{Name: modelName, Publisher: "Custom URL", Description: "Imported from a remote GGUF file.", Capabilities: "Text · GGUF", ChatCompatible: true, SupportsTools: false}
		if _, err := fmt.Fprintf(os.Stdout, "\n%s\n", ui.Success(os.Stdout, "Model imported and added to the selection list.")); err != nil {
			return fmt.Errorf("write model import completion: %w", err)
		}
	} else {
		selected = entries[index]
	}

	if !isCustom && !isInstalled(installed, selected.Name) {
		reader := bufio.NewReader(os.Stdin)
		if err := ui.Prompt(os.Stdout, fmt.Sprintf("%s is not installed. Download it? [Y/n] ›", selected.Name)); err != nil {
			return fmt.Errorf("write download prompt: %w", err)
		}
		answer, readErr := reader.ReadString('\n')
		if readErr != nil && answer == "" {
			return fmt.Errorf("read download confirmation: %w", readErr)
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		if answer != "" && answer != "y" && answer != "yes" {
			if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, "Download cancelled. Default model unchanged.")); err != nil {
				return fmt.Errorf("write download cancellation: %w", err)
			}
			return nil
		}
		if err := modelselector.ShowProgress("Download "+selected.Name, func(update func(string, int64, int64)) error {
			return client.PullModel(ctx, selected.Name, func(progress ollama.PullProgress) {
				update(progress.Status, progress.Completed, progress.Total)
			})
		}); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(os.Stdout, "\n%s\n", ui.Success(os.Stdout, "Download completed.")); err != nil {
			return fmt.Errorf("write download completion: %w", err)
		}
	}

	if err := config.SaveModel(selected.Name); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓ Default model set to"), ui.Accent(os.Stdout, selected.Name)); err != nil {
		return fmt.Errorf("write selected model: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "  Run %s to start chatting.\n", ui.Strong(os.Stdout, "scudo-ai chat")); err != nil {
		return fmt.Errorf("write chat instruction: %w", err)
	}
	if !selected.SupportsTools {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "This model does not advertise tool calling; chat-only mode will be used.")); err != nil {
			return fmt.Errorf("write model capability warning: %w", err)
		}
	}
	if config.ModelEnvironmentValue() != "" {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "SCUDO_AI_MODEL (or legacy QCODE_MODEL) overrides the saved default until unset.")); err != nil {
			return fmt.Errorf("write model override warning: %w", err)
		}
	}
	return nil
}

func printModelCatalogue(entries []catalog.Model, installed []ollama.Model, current string) error {
	if err := ui.Section(os.Stdout, "Ollama model library · chat models"); err != nil {
		return fmt.Errorf("write model-library heading: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "  %s\n\n", ui.Muted(os.Stdout, "Choose a model to make it your local default.")); err != nil {
		return fmt.Errorf("write model-selection instruction: %w", err)
	}
	for index, model := range entries {
		status := ui.Warning(os.Stdout, "not installed")
		if isInstalled(installed, model.Name) {
			status = ui.Success(os.Stdout, "● installed")
		}
		marker := " "
		if current == model.Name {
			marker = ui.Accent(os.Stdout, "◆")
		}
		if _, err := fmt.Fprintf(os.Stdout, " %s %s %-23s %s\n", marker, ui.Muted(os.Stdout, fmt.Sprintf("%2d.", index+1)), ui.Strong(os.Stdout, model.Name), status); err != nil {
			return fmt.Errorf("write model entry: %w", err)
		}
		if _, err := fmt.Fprintf(os.Stdout, "      %s · %s\n", model.Publisher, ui.Muted(os.Stdout, model.Description)); err != nil {
			return fmt.Errorf("write model description: %w", err)
		}
		if _, err := fmt.Fprintf(os.Stdout, "      %s %s\n\n", ui.Muted(os.Stdout, "Capabilities:"), model.Capabilities); err != nil {
			return fmt.Errorf("write model capabilities: %w", err)
		}
	}
	if _, err := fmt.Fprintf(os.Stdout, "  %s\n", ui.Muted(os.Stdout, "◆ Current default  ·  ● Installed")); err != nil {
		return fmt.Errorf("write model legend: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "\n%s\n", ui.Muted(os.Stdout, "Specialized 4B models (not conversational):")); err != nil {
		return fmt.Errorf("write specialized model heading: %w", err)
	}
	for _, model := range catalog.SpecializedModels() {
		if _, err := fmt.Fprintf(os.Stdout, "  %s %-26s %s\n", ui.Muted(os.Stdout, "–"), model.Name, ui.Muted(os.Stdout, model.Description)); err != nil {
			return fmt.Errorf("write specialized model: %w", err)
		}
	}
	return nil
}

func appendInstalledModels(entries []catalog.Model, installed []ollama.Model) []catalog.Model {
	for _, model := range installed {
		if _, exists := catalog.Find(model.Name); exists {
			continue
		}
		if strings.HasSuffix(model.Name, ":latest") {
			if _, exists := catalog.Find(strings.TrimSuffix(model.Name, ":latest")); exists {
				continue
			}
		}
		name := model.Name
		for _, entry := range entries {
			if entry.Name == name {
				name = ""
				break
			}
		}
		if name == "" {
			continue
		}
		entries = append(entries, catalog.Model{
			Name: name, Publisher: "Local Ollama", Description: "Installed local model.",
			Capabilities: "Capabilities not declared", ChatCompatible: true, SupportsTools: false,
		})
	}
	return entries
}

func isInstalled(installed []ollama.Model, name string) bool {
	for _, model := range installed {
		if model.Name == name || model.Name == name+":latest" {
			return true
		}
	}
	return false
}

func runChat(ctx context.Context, args []string) (retErr error) {
	cfg := config.Load()
	flags := flag.NewFlagSet("chat", flag.ContinueOnError)
	model := flags.String("model", cfg.Model, "Ollama model name")
	think := flags.Bool("think", false, "Enable model thinking mode when supported")
	workspace := flags.String("workspace", ".", "Workspace directory accessible to the agent")
	chatOnly := flags.Bool("chat-only", false, "Disable all workspace tools; chat only, with no file or command access")
	orchestrator := flags.Bool("orchestrator", false, "Plan features and save an ordered ticket plan to the local backlog")
	skill := flags.String("skill", "", "Optional QA skill: playwright, maestro, or triage")
	if err := flags.Parse(args); err != nil {
		return err
	}

	if *orchestrator && *chatOnly {
		return fmt.Errorf("--orchestrator cannot be combined with --chat-only")
	}
	if *orchestrator && *skill != "" {
		return fmt.Errorf("--orchestrator cannot be combined with --skill")
	}
	systemPrompt := "You are scudo-ai, a local software engineering and QA assistant. Inspect before changing files. Never claim an action succeeded unless its tool result confirms it. All user-facing communication must be in English."
	if *orchestrator {
		systemPrompt = orchestratorSystemPrompt
	} else if *skill != "" {
		prompt, err := skills.Load(*skill)
		if err != nil {
			return err
		}
		systemPrompt += "\n\n" + prompt
	}

	supportsTools := false
	if entry, ok := catalog.Find(*model); ok {
		supportsTools = entry.SupportsTools
	}
	if *orchestrator {
		if entry, ok := catalog.Find(*model); ok && !entry.SupportsTools {
			return fmt.Errorf("--orchestrator requires a tool-calling model; %q does not support tool calling", *model)
		}
		root, err := ticketing.FindProjectRoot(*workspace)
		if err != nil {
			return fmt.Errorf("orchestrator requires an initialized ticket backlog; run 'scudo-ai ticket init' first: %w", err)
		}
		store, err := ticketing.Open(root)
		if err != nil {
			return fmt.Errorf("open orchestrator ticket backlog: %w", err)
		}
		defer func() {
			if err := store.Close(); err != nil {
				retErr = errors.Join(retErr, fmt.Errorf("close orchestrator ticket backlog: %w", err))
			}
		}()
		return tui.RunOrchestrator(ctx, ollama.New(cfg.Host), *model, *think, systemPrompt, *workspace, store)
	}
	if *chatOnly {
		supportsTools = false
		systemPrompt += "\n\nThis session is strictly chat-only. You have no tools and cannot inspect, read, create, modify, or delete files, execute commands, or interact with the workspace. Answer using only the conversation and your model knowledge. Never claim to have performed local actions."
	}
	client := ollama.New(cfg.Host)
	return tui.Run(ctx, client, *model, *think, systemPrompt, *workspace, supportsTools, *chatOnly)
}

func runWeb(ctx context.Context, args []string) error {
	cfg := config.Load()
	flags := flag.NewFlagSet("web", flag.ContinueOnError)
	model := flags.String("model", cfg.Model, "Ollama model name")
	think := flags.Bool("think", false, "Enable model thinking mode when supported")
	workspace := flags.String("workspace", ".", "Workspace directory accessible to the agent")
	addr := flags.String("addr", "127.0.0.1:4173", "Local HTTP listen address")
	webDirDefault := os.Getenv("SCUDO_AI_WEB_DIR")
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
		return fmt.Errorf("%w: start Ollama with 'ollama serve' and verify OLLAMA_HOST", err)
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
		return fmt.Errorf("model launch blocked: macOS reports only %d%% free memory; %s requires at least %d%%. Close memory-intensive apps or unload other models with 'scudo-ai purge --runtime'",
			memory.FreePercent, modelInfo.Name, memory.RequiredPercent)
	}
	supportsTools := false
	if entry, ok := catalog.Find(*model); ok {
		supportsTools = entry.SupportsTools
	}
	server, err := webui.NewServer(client, *model, *workspace, *think, supportsTools, *webDir)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Success(os.Stdout, "scudo-ai web interface is ready.")); err != nil {
		return fmt.Errorf("write web readiness message: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "  Model: %s\n  Workspace: %s\n  URL: http://%s\n", ui.Accent(os.Stdout, *model), *workspace, *addr); err != nil {
		return fmt.Errorf("write web server details: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "  Press Ctrl+C to stop the local server.\n"); err != nil {
		return fmt.Errorf("write web server instruction: %w", err)
	}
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
	return ollama.Model{}, fmt.Errorf("model %q is not installed; download it with 'ollama pull %s' or select it with 'scudo-ai models'", name, name)
}

func usage() error {
	if err := ui.Banner(os.Stdout, version); err != nil {
		return fmt.Errorf("write help banner: %w", err)
	}
	write := func(format string, args ...any) error {
		if _, err := fmt.Fprintf(os.Stdout, format, args...); err != nil {
			return fmt.Errorf("write help: %w", err)
		}
		return nil
	}
	if err := write("%s\n", ui.Strong(os.Stdout, "Usage")); err != nil {
		return err
	}
	for _, line := range []string{
		"  scudo-ai [chat] [--model NAME] [--think] [--workspace PATH] [--skill NAME] [--chat-only] [--orchestrator]",
		"  scudo-ai web [--model NAME] [--think] [--workspace PATH] [--addr HOST:PORT] [--web-dir PATH]",
		"  scudo-ai models [--list]",
		"  scudo-ai max-tokens [--set-tokens N]",
		"  scudo-ai purge [--runtime] [--models] [--config] [--cache] [--dry-run]",
		"  scudo-ai ticket init | create | import <plan.json> | subtask add <id> --title TITLE | edit <id> | list | run <id> [--model NAME] [--timeout 30m] | run-all [--priority HIGH] [--limit N] [--dry-run] [--git-branch-per-ticket]",
		"  scudo-ai config",
		"  scudo-ai version",
		"  scudo-ai help",
	} {
		if err := write("%s\n", line); err != nil {
			return err
		}
	}
	if err := write("\n%s\n", ui.Strong(os.Stdout, "Model management")); err != nil {
		return err
	}
	for _, line := range []string{
		"  scudo-ai models         Interactively choose, download, or import a model from a GGUF URL",
		"  scudo-ai models --list  List curated and locally installed chat models",
		"  scudo-ai purge          Unload model memory and optionally remove models/scudo-ai data (requires PURGE confirmation)",
	} {
		if err := write("%s\n", line); err != nil {
			return err
		}
	}
	if err := write("\n%s\n", ui.Strong(os.Stdout, "Skills:")+" playwright, maestro, triage"); err != nil {
		return err
	}
	if err := write("\n%s\n", ui.Strong(os.Stdout, "Environment")); err != nil {
		return err
	}
	for _, line := range []string{
		"  SCUDO_AI_MODEL Default model override (legacy QCODE_MODEL is also supported; default: " + config.DefaultModel + ")",
		"  OLLAMA_HOST   Ollama API URL (default: " + config.DefaultHost + ")",
		"  SCUDO_AI_WEB_DIR Optional path to built web assets (legacy QCODE_WEB_DIR is also supported; default: web/dist)",
	} {
		if err := write("%s\n", line); err != nil {
			return err
		}
	}
	return nil
}
