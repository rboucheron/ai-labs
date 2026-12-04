package cli

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/catalog"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/config"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/memoryguard"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
	webui "github.com/rboucheron/AI-Labs/scudo-ai/internal/web"
	"github.com/spf13/cobra"
)

func newWebCommand() *cobra.Command {
	cfg := config.Load()
	webDir := os.Getenv("SCUDO_AI_WEB_DIR")
	if webDir == "" {
		webDir = os.Getenv("QCODE_WEB_DIR")
	}
	if webDir == "" {
		webDir = "web/dist"
	}
	cmd := &cobra.Command{
		Use:   "web",
		Short: "Start the local web interface",
		Long:  "Serve the built web frontend and connect it to the configured local Ollama instance.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			args, err := legacyArgs(cmd)
			if err != nil {
				return err
			}
			return runWeb(cmd.Context(), args)
		},
	}
	cmd.Flags().String("model", cfg.Model, "Ollama model name")
	cmd.Flags().Bool("think", false, "Enable model thinking mode when supported")
	cmd.Flags().String("workspace", ".", "Workspace directory accessible to the agent")
	cmd.Flags().String("addr", "127.0.0.1:4173", "Local HTTP listen address")
	cmd.Flags().String("web-dir", webDir, "Built Preact frontend directory")
	return cmd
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
