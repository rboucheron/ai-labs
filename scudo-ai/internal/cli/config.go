package cli

import (
	"fmt"
	"os"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/config"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
	"github.com/spf13/cobra"
)

func newConfigCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "config",
		Short: "Show the active scudo-ai configuration",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			cfg := config.Load()
			if err := ui.Section(os.Stdout, "Configuration"); err != nil {
				return fmt.Errorf("write configuration heading: %w", err)
			}
			_, err := fmt.Printf("  %-14s %s\n  %-14s %s\n",
				ui.Muted(os.Stdout, "Model"), ui.Accent(os.Stdout, cfg.Model),
				ui.Muted(os.Stdout, "Ollama host"), cfg.Host)
			if err != nil {
				return fmt.Errorf("write configuration: %w", err)
			}
			return nil
		},
	}
}
