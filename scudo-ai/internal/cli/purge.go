package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/config"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
	"github.com/spf13/cobra"
)

func newPurgeCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "purge",
		Short: "Unload models or remove scudo-ai data",
		Long:  "Preview cleanup with --dry-run. Destructive cleanup requires an interactive terminal and the exact confirmation PURGE.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			args, err := legacyArgs(cmd)
			if err != nil {
				return err
			}
			return runPurge(cmd.Context(), args)
		},
	}
	cmd.Flags().Bool("models", false, "Remove all models from the configured Ollama instance")
	cmd.Flags().Bool("runtime", false, "Unload running models and release Ollama runtime memory")
	cmd.Flags().Bool("config", false, "Remove scudo-ai configuration")
	cmd.Flags().Bool("cache", false, "Remove scudo-ai cache directories")
	cmd.Flags().Bool("dry-run", false, "Preview cleanup without deleting anything")
	return cmd
}

func runPurge(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("purge", flag.ContinueOnError)
	models := flags.Bool("models", false, "Remove all models from the configured Ollama instance")
	runtime := flags.Bool("runtime", false, "Unload running models and release Ollama runtime memory")
	configFiles := flags.Bool("config", false, "Remove scudo-ai configuration")
	cache := flags.Bool("cache", false, "Remove scudo-ai cache directories")
	dryRun := flags.Bool("dry-run", false, "Preview cleanup without deleting anything")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}

	selectedTarget := false
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "models", "runtime", "config", "cache":
			selectedTarget = true
		}
	})
	if !selectedTarget {
		*models, *runtime, *configFiles, *cache = true, true, true, true
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	configDirs, err := config.DataDirs()
	if err != nil {
		return err
	}
	cacheDirs := []string{
		filepath.Join(home, ".cache", "scudo-ai"),
		filepath.Join(home, "Library", "Caches", "scudo-ai"),
		filepath.Join(home, ".cache", "qcode"),
		filepath.Join(home, "Library", "Caches", "qcode"),
	}

	var client *ollama.Client
	var installed []ollama.Model
	var running []ollama.Model
	if *models || *runtime {
		cfg := config.Load()
		client = ollama.New(cfg.Host)
		if err := client.Available(ctx); err != nil {
			return fmt.Errorf("connect to Ollama before cleaning model runtime or models: %w", err)
		}
		if *models {
			installed, err = client.ListModels(ctx)
			if err != nil {
				return err
			}
		}
		if *runtime {
			running, err = client.ListRunningModels(ctx)
			if err != nil {
				return err
			}
		}
	}

	if err := ui.Section(os.Stdout, "scudo-ai cleanup"); err != nil {
		return fmt.Errorf("write cleanup heading: %w", err)
	}
	if *runtime {
		if _, err := fmt.Fprintf(os.Stdout, "  %s Unload %d running model(s) and release Ollama runtime/KV cache memory\n", ui.Warning(os.Stdout, "•"), len(running)); err != nil {
			return fmt.Errorf("write runtime cleanup plan: %w", err)
		}
	}
	if *models {
		if _, err := fmt.Fprintf(os.Stdout, "  %s Remove %d Ollama model(s) from %s\n", ui.Warning(os.Stdout, "•"), len(installed), config.Load().Host); err != nil {
			return fmt.Errorf("write model cleanup plan: %w", err)
		}
		for _, model := range installed {
			if _, err := fmt.Fprintf(os.Stdout, "      - %s\n", model.Name); err != nil {
				return fmt.Errorf("write model cleanup plan: %w", err)
			}
		}
	}
	if *configFiles {
		for _, dir := range configDirs {
			if _, err := fmt.Fprintf(os.Stdout, "  %s %s\n", ui.Warning(os.Stdout, "•"), dir); err != nil {
				return fmt.Errorf("write configuration cleanup plan: %w", err)
			}
		}
	}
	if *cache {
		for _, dir := range cacheDirs {
			if _, err := fmt.Fprintf(os.Stdout, "  %s %s\n", ui.Warning(os.Stdout, "•"), dir); err != nil {
				return fmt.Errorf("write cache cleanup plan: %w", err)
			}
		}
	}
	if _, err := fmt.Fprintf(os.Stdout, "\n%s\n", ui.Muted(os.Stdout, "Ollama stays running. Runtime unloading releases model memory; model files are only removed with --models. Shared Ollama files, logs, other applications' data, and project workspaces are not touched.")); err != nil {
		return fmt.Errorf("write cleanup warning: %w", err)
	}

	if *dryRun {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Success(os.Stdout, "Dry run: nothing was changed.")); err != nil {
			return fmt.Errorf("write dry-run status: %w", err)
		}
		return nil
	}
	if !isTerminal(os.Stdin) {
		return fmt.Errorf("refusing to clean up without an interactive terminal")
	}

	reader := bufio.NewReader(os.Stdin)
	if err := ui.Prompt(os.Stdout, "Type PURGE to confirm these destructive operations ›"); err != nil {
		return fmt.Errorf("write cleanup prompt: %w", err)
	}
	confirmation, err := reader.ReadString('\n')
	if err != nil && confirmation == "" {
		return fmt.Errorf("read confirmation: %w", err)
	}
	if strings.TrimSpace(confirmation) != "PURGE" {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, "Cleanup cancelled.")); err != nil {
			return fmt.Errorf("write cleanup cancellation: %w", err)
		}
		return nil
	}

	if *runtime {
		for _, model := range running {
			if _, err := fmt.Fprintf(os.Stdout, "Unloading Ollama model %s...\n", model.Name); err != nil {
				return fmt.Errorf("write model unload status: %w", err)
			}
			if err := client.UnloadModel(ctx, model.Name); err != nil {
				return fmt.Errorf("unload model %q: %w", model.Name, err)
			}
		}
	}
	if *models {
		for _, model := range installed {
			if _, err := fmt.Fprintf(os.Stdout, "Removing Ollama model %s...\n", model.Name); err != nil {
				return fmt.Errorf("write model removal status: %w", err)
			}
			if err := client.DeleteModel(ctx, model.Name); err != nil {
				return fmt.Errorf("remove model %q: %w", model.Name, err)
			}
		}
	}
	if *configFiles {
		for _, dir := range configDirs {
			if err := removeProductPath(dir); err != nil {
				return fmt.Errorf("remove scudo-ai configuration %q: %w", dir, err)
			}
		}
	}
	if *cache {
		for _, dir := range cacheDirs {
			if err := removeProductPath(dir); err != nil {
				return fmt.Errorf("remove scudo-ai cache %q: %w", dir, err)
			}
		}
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Success(os.Stdout, "Cleanup completed.")); err != nil {
		return fmt.Errorf("write cleanup completion: %w", err)
	}
	return nil
}

func removeProductPath(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to remove symbolic link %q", path)
	}
	return os.RemoveAll(path)
}

func isTerminal(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
