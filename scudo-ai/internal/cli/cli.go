package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/catalog"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/config"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/memoryguard"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/modelselector"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/skills"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/tui"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
	webui "github.com/rboucheron/AI-Labs/scudo-ai/internal/web"
)

var version = "dev"

func Run(ctx context.Context, args []string) error {
	if len(args) == 0 { return runChat(ctx, nil) }
	switch args[0] {
	case "chat": return runChat(ctx, args[1:])
	case "web": return runWeb(ctx, args[1:])
	case "models": return runModels(ctx, args[1:])
	case "purge": return runPurge(ctx, args[1:])
	case "ticket": return runTicket(ctx, args[1:])
	case "config":
		cfg := config.Load()
		ui.Section(os.Stdout, "Configuration")
		fmt.Printf("  %-14s %s\n  %-14s %s\n", ui.Muted(os.Stdout, "Model"), ui.Accent(os.Stdout, cfg.Model), ui.Muted(os.Stdout, "Ollama host"), cfg.Host)
		return nil
	case "version":
		fmt.Printf("%s %s\n", ui.Accent(os.Stdout, "scudo-ai"), version)
		return nil
	case "help", "-h", "--help": usage(); return nil
	default: usage(); return fmt.Errorf("unknown command %q", args[0])
	}
}

func runModels(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("models", flag.ContinueOnError)
	listOnly := flags.Bool("list", false, "List available chat models without selecting one")
	if err := flags.Parse(args); err != nil { return err }

	cfg := config.Load()
	reader := bufio.NewReader(os.Stdin)
	if !*listOnly {
		ui.Section(os.Stdout, "Ollama-compatible endpoint")
		fmt.Fprintf(os.Stdout, "  API URL [%s]: ", cfg.Host)
		hostInput, readErr := reader.ReadString('\n')
		if readErr != nil && strings.TrimSpace(hostInput) == "" { return fmt.Errorf("read endpoint URL: %w", readErr) }
		hostInput = strings.TrimSpace(hostInput)
		if hostInput != "" {
			host, parseErr := url.ParseRequestURI(hostInput)
			if parseErr != nil || host.Host == "" || (host.Scheme != "http" && host.Scheme != "https") {
				return fmt.Errorf("invalid endpoint URL %q: expected an http:// or https:// base URL", hostInput)
			}
			cfg.Host = strings.TrimRight(hostInput, "/")
			if err := config.SaveHost(cfg.Host); err != nil { return err }
		}
	}
	client := ollama.New(cfg.Host)
	var installed []ollama.Model
	if err := client.Available(ctx); err != nil {
		if !*listOnly { return fmt.Errorf("%w. Check the configured endpoint URL and ensure the Ollama-compatible API is running.", err) }
		fmt.Fprintf(os.Stdout, "%s %v\n\n", ui.Warning(os.Stdout, "Endpoint unavailable:"), err)
	} else {
		installed, err = client.ListModels(ctx)
		if err != nil { return err }
	}

	entries := catalog.ChatModels()
	entries = appendEndpointModels(entries, installed)
	if *listOnly {
		ui.Banner(os.Stdout, version)
		printModelCatalogue(entries, installed, cfg.Model)
		return nil
	}

	index, selectedOK, err := modelselector.Select(entries, installed, cfg.Model)
	if err != nil { return err }
	if !selectedOK {
		fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, "Selection cancelled."))
		return nil
	}
	selected := entries[index]
	if !isInstalled(installed, selected.Name) {
		ui.Prompt(os.Stdout, fmt.Sprintf("%s is not installed on this endpoint. Download it? [Y/n] ›", selected.Name))
		answer, readErr := reader.ReadString('\n')
		if readErr != nil && answer == "" { return fmt.Errorf("read download confirmation: %w", readErr) }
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
			} else { fmt.Fprintf(os.Stdout, "\r%s", ui.Muted(os.Stdout, progress.Status)) }
		}); err != nil {
			fmt.Fprintln(os.Stdout)
			return err
		}
		fmt.Fprintf(os.Stdout, "\n%s\n", ui.Success(os.Stdout, "Download completed."))
	}
	if err := config.SaveModel(selected.Name); err != nil { return err }
	fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓ Default model set to"), ui.Accent(os.Stdout, selected.Name))
	fmt.Fprintf(os.Stdout, "  Endpoint: %s\n", cfg.Host)
	fmt.Fprintf(os.Stdout, "  Run %s to start chatting.\n", ui.Strong(os.Stdout, "scudo-ai chat"))
	if !selected.SupportsTools {
		fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "This model does not advertise tool calling; chat-only mode will be used."))
	}
	if config.ModelEnvironmentValue() != "" {
		fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "SCUDO_AI_MODEL (or legacy QCODE_MODEL) overrides the saved default until unset."))
	}
	return nil
}

func appendEndpointModels(entries []catalog.Model, installed []ollama.Model) []catalog.Model {
	known := make(map[string]bool, len(entries))
	for _, entry := range entries { known[entry.Name] = true }
	for _, model := range installed {
		if model.Name == "" || known[model.Name] { continue }
		entries = append(entries, catalog.Model{
			Name: model.Name, Publisher: "Custom endpoint",
			Description: "Model exposed by the configured Ollama-compatible API.",
			Capabilities: "Text · tool support not declared", ChatCompatible: true, SupportsTools: false,
		})
		known[model.Name] = true
	}
	return entries
}

func printModelCatalogue(entries []catalog.Model, installed []ollama.Model, current string) {
	ui.Section(os.Stdout, "Available chat models")
	fmt.Fprintf(os.Stdout, "  %s\n\n", ui.Muted(os.Stdout, "Curated catalogue and models exposed by your configured endpoint."))
	for index, model := range entries {
		status := ui.Warning(os.Stdout, "not installed")
		if isInstalled(installed, model.Name) { status = ui.Success(os.Stdout, "● installed") }
		marker := " "
		if current == model.Name { marker = ui.Accent(os.Stdout, "◆") }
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
		if model.Name == name || model.Name == name+":latest" { return true }
	}
	return false
}

func runChat(ctx context.Context, args []string) error {
	cfg := config.Load()
	flags := flag.NewFlagSet("chat", flag.ContinueOnError)
	model := flags.String("model", cfg.Model, "Ollama model name")
	think := flags.Bool("think", false, "Enable model thinking mode when supported")
	workspace := flags.String("workspace", ".", "Workspace directory accessible to the agent")
	chatOnly := flags.Bool("chat-only", false, "Disable all workspace tools; chat only, with no file or command access")
	skill := flags.String("skill", "", "Optional QA skill: playwright, maestro, or triage")
	if err := flags.Parse(args); err != nil { return err }

	systemPrompt := "You are scudo-ai, a local software engineering and QA assistant. Inspect before changing files. Never claim an action succeeded unless its tool result confirms it. All user-facing communication must be in English."
	if *skill != "" {
		prompt, err := skills.Load(*skill)
		if err != nil { return err }
		systemPrompt += "\n\n" + prompt
	}
	supportsTools := false
	if entry, ok := catalog.Find(*model); ok { supportsTools = entry.SupportsTools }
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
	if webDirDefault == "" { webDirDefault = os.Getenv("QCODE_WEB_DIR") }
	if webDirDefault == "" { webDirDefault = "web/dist" }
	webDir := flags.String("web-dir", webDirDefault, "Built Preact frontend directory")
	if err := flags.Parse(args); err != nil { return err }
	client := ollama.New(cfg.Host)
	if err := client.Available(ctx); err != nil { return fmt.Errorf("%w. Start the Ollama-compatible API and verify the configured endpoint URL.", err) }
	modelInfo, err := ensureModel(ctx, client, *model)
	if err != nil { return err }
	memory, supported, err := memoryguard.Check(ctx, modelInfo.Size)
	if err != nil { return err }
	if supported && memory.FreePercent < memory.RequiredPercent {
		return fmt.Errorf("model launch blocked: macOS reports only %d%% free memory; %s requires at least %d%%. Close memory-intensive apps or unload other models with 'scudo-ai purge --runtime'",
			memory.FreePercent, modelInfo.Name, memory.RequiredPercent)
	}
	supportsTools := false
	if entry, ok := catalog.Find(*model); ok { supportsTools = entry.SupportsTools }
	server, err := webui.NewServer(client, *model, *workspace, *think, supportsTools, *webDir)
	if err != nil { return err }
	fmt.Fprintf(os.Stdout, "%s\n", ui.Success(os.Stdout, "scudo-ai web interface is ready."))
	fmt.Fprintf(os.Stdout, "  Model: %s\n  Workspace: %s\n  Endpoint: %s\n  URL: http://%s\n", ui.Accent(os.Stdout, *model), *workspace, cfg.Host, *addr)
	fmt.Fprintf(os.Stdout, "  Press Ctrl+C to stop the local server.\n")
	httpServer := &http.Server{Addr: *addr, Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second}
	err = httpServer.ListenAndServe()
	if err == http.ErrServerClosed { return nil }
	return err
}

func ensureModel(ctx context.Context, client *ollama.Client, name string) (ollama.Model, error) {
	models, err := client.ListModels(ctx)
	if err != nil { return ollama.Model{}, err }
	for _, model := range models {
		if model.Name == name || model.Name == name+":latest" { return model, nil }
	}
	return ollama.Model{}, fmt.Errorf("model %q is not installed; download it with 'ollama pull %s' or select it with 'scudo-ai models'", name, name)
}

func usage() {
	ui.Banner(os.Stdout, version)
	fmt.Fprintf(os.Stdout, "%s\n", ui.Strong(os.Stdout, "Usage"))
	fmt.Println("  scudo-ai [chat] [--model NAME] [--think] [--workspace PATH] [--skill NAME] [--chat-only]")
	fmt.Println("  scudo-ai web [--model NAME] [--think] [--workspace PATH] [--addr HOST:PORT] [--web-dir PATH]")
	fmt.Println("  scudo-ai models [--list]")
	fmt.Println("  scudo-ai purge [--runtime] [--models] [--config] [--cache] [--dry-run]")
	fmt.Println("  scudo-ai ticket init | create | edit <id> | list | run <id> [--model NAME] [--timeout 30m] | run-all [--priority HIGH] [--limit N] [--dry-run] [--git-branch-per-ticket]")
	fmt.Println("  scudo-ai config")
	fmt.Println("  scudo-ai version")
	fmt.Println("  scudo-ai help")
	fmt.Fprintf(os.Stdout, "\n%s\n", ui.Strong(os.Stdout, "Model management"))
	fmt.Println("  scudo-ai models         Configure an Ollama-compatible URL and choose a model")
	fmt.Println("  scudo-ai models --list  List catalogue and endpoint models")
	fmt.Println("  scudo-ai purge          Unload model memory and optionally remove models/scudo-ai data (requires PURGE confirmation)")
	fmt.Fprintf(os.Stdout, "\n%s\n", ui.Strong(os.Stdout, "Skills:")+ " playwright, maestro, triage")
	fmt.Fprintf(os.Stdout, "\n%s\n", ui.Strong(os.Stdout, "Environment"))
	fmt.Println("  SCUDO_AI_MODEL Default model override (legacy QCODE_MODEL is also supported; default: " + config.DefaultModel + ")")
	fmt.Println("  OLLAMA_HOST   Ollama API URL (default: " + config.DefaultHost + ")")
	fmt.Println("  SCUDO_AI_WEB_DIR Optional path to built web assets (legacy QCODE_WEB_DIR is also supported; default: web/dist)")
}
