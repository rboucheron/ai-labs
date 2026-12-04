package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/rboucheron/ai-labs/client/ollama"
	"github.com/rboucheron/ai-labs/ia-cli/internal/config"
	"github.com/rboucheron/ai-labs/ia-cli/internal/memoryguard"
	"github.com/spf13/cobra"
)

const (
	claudeSetupBaseModel      = "qwen3.5:9b"
	claudeSetupModel          = "qwen3.5:9b-32k"
	claudeSetupContextTokens  = 32768
	claudeSetupMinFreePercent = 60
)

type claudeSetupClient interface {
	Available(context.Context) error
	PullModel(context.Context, string, func(ollama.PullProgress)) error
	CreateModel(context.Context, string, string, map[string]any, func(ollama.PullProgress)) error
	ListModels(context.Context) ([]ollama.Model, error)
}

type claudeSetupDependencies struct {
	checkMemory  func(context.Context, int) (memoryguard.Result, bool, error)
	showProgress func(context.Context, string, func(context.Context, func(ollama.PullProgress)) error) error
	lookPath     func(string) (string, error)
	runClaude    func(context.Context, string, string, string) error
}

func newSetupCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Configure local development integrations",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "claude",
		Short: "Download Qwen 3.5 9B and launch Claude Code through local Ollama",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := config.Load()
			return runClaudeSetup(cmd.Context(), cfg, ollama.New(cfg.Host), cmd.OutOrStdout(), claudeSetupDependencies{})
		},
	})
	return cmd
}

func runClaudeSetup(ctx context.Context, cfg config.Config, client claudeSetupClient, output io.Writer, dependencies claudeSetupDependencies) error {
	if dependencies.checkMemory == nil {
		dependencies.checkMemory = memoryguard.CheckMinimumFreePercent
	}
	if dependencies.showProgress == nil {
		dependencies.showProgress = showClaudeSetupProgress
	}
	if dependencies.lookPath == nil {
		dependencies.lookPath = exec.LookPath
	}
	if dependencies.runClaude == nil {
		dependencies.runClaude = runClaudeProcess
	}

	if err := client.Available(ctx); err != nil {
		return fmt.Errorf("Ollama is unavailable at %s; start it with 'ollama serve' and verify OLLAMA_HOST: %w", cfg.Host, err)
	}
	if err := checkClaudeSetupMemory(ctx, dependencies.checkMemory); err != nil {
		return err
	}
	if err := dependencies.showProgress(ctx, "Download "+claudeSetupBaseModel, func(pullCtx context.Context, update func(ollama.PullProgress)) error {
		return client.PullModel(pullCtx, claudeSetupBaseModel, update)
	}); err != nil {
		return fmt.Errorf("download %s: %w", claudeSetupBaseModel, err)
	}

	claudePath, err := dependencies.lookPath("claude")
	if err != nil {
		return errors.New("Erreur : Claude Code n'est pas installé ou introuvable dans le PATH. Le modèle qwen3.5:9b a bien été téléchargé, mais vous devez installer Claude Code d'abord via : npm install -g @anthropic-ai/claude-code (ou brew install --cask claude-code) avant de relancer cette commande.")
	}
	if err := checkClaudeSetupMemory(ctx, dependencies.checkMemory); err != nil {
		return err
	}
	if err := client.CreateModel(ctx, claudeSetupModel, claudeSetupBaseModel, map[string]any{"num_ctx": claudeSetupContextTokens}, nil); err != nil {
		return fmt.Errorf("configure Ollama model %q with a %d-token context: %w", claudeSetupModel, claudeSetupContextTokens, err)
	}
	models, err := client.ListModels(ctx)
	if err != nil {
		return fmt.Errorf("model profile was created but Ollama models could not be listed: %w", err)
	}
	if !isInstalled(models, claudeSetupModel) {
		return fmt.Errorf("Ollama reported a completed profile creation, but %q is not present in its model list", claudeSetupModel)
	}
	if _, err := fmt.Fprintf(output, "Starting Claude Code with local Ollama model %s (32,768-token context).\n", claudeSetupModel); err != nil {
		return fmt.Errorf("write Claude Code launch status: %w", err)
	}
	if err := dependencies.runClaude(ctx, claudePath, claudeSetupModel, cfg.Host); err != nil {
		return err
	}
	return nil
}

func checkClaudeSetupMemory(ctx context.Context, check func(context.Context, int) (memoryguard.Result, bool, error)) error {
	result, supported, err := check(ctx, claudeSetupMinFreePercent)
	if err != nil {
		return fmt.Errorf("check memory before starting the Qwen 3.5 9B model: %w", err)
	}
	if supported && result.FreePercent < result.RequiredPercent {
		return fmt.Errorf("model launch blocked: only %d%% free memory is available; Qwen 3.5 9B with a 32,768-token context requires at least %d%% (about 9.6 GiB on a 16 GiB system). Close memory-intensive apps or unload other models with 'ia-cli purge --runtime'",
			result.FreePercent, result.RequiredPercent)
	}
	return nil
}

func runClaudeProcess(ctx context.Context, executable, model, baseURL string) error {
	command := exec.CommandContext(ctx, executable, "--model", model)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Env = anthropicEnvironment(os.Environ(), baseURL)
	if err := command.Run(); err != nil {
		return fmt.Errorf("run Claude Code: %w", err)
	}
	return nil
}

func anthropicEnvironment(environment []string, baseURL string) []string {
	result := make([]string, 0, len(environment)+3)
	for _, entry := range environment {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY":
			continue
		}
		result = append(result, entry)
	}
	return append(result,
		"ANTHROPIC_BASE_URL="+strings.TrimRight(baseURL, "/"),
		"ANTHROPIC_AUTH_TOKEN=ollama",
		"ANTHROPIC_API_KEY=",
	)
}
