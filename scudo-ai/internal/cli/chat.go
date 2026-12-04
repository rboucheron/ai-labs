package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/catalog"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/config"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/skills"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/tui"
	"github.com/spf13/cobra"
)

func newChatCommand() *cobra.Command {
	cfg := config.Load()
	cmd := &cobra.Command{
		Use:   "chat",
		Short: "Start an interactive coding and QA chat",
		Long:  "Start a local conversation with an Ollama model. Workspace tools are enabled only when the model supports them.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			args, err := legacyArgs(cmd)
			if err != nil {
				return err
			}
			return runChat(cmd.Context(), args)
		},
	}
	cmd.Flags().String("model", cfg.Model, "Ollama model name")
	cmd.Flags().Bool("think", false, "Enable model thinking mode when supported")
	cmd.Flags().String("workspace", ".", "Workspace directory accessible to the agent")
	cmd.Flags().Bool("chat-only", false, "Disable all workspace tools; chat only, with no file or command access")
	cmd.Flags().Bool("orchestrator", false, "Plan features and save an ordered ticket plan to the local backlog")
	cmd.Flags().String("skill", "", "Optional QA skill: playwright, maestro, or triage")
	return cmd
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
