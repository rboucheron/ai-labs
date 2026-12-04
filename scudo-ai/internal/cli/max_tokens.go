package cli

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
	"github.com/spf13/cobra"
)

func newMaxTokensCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "max-tokens",
		Short: "Show or set Ollama's maximum context size",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			args, err := legacyArgs(cmd)
			if err != nil {
				return err
			}
			return runMaxTokens(cmd.Context(), args)
		},
	}
	cmd.Flags().Int("set-tokens", 0, "Set maximum number of context tokens for Ollama (e.g. 8192, 16384)")
	return cmd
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
