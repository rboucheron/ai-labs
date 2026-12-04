package cli

import (
	"fmt"
	"os"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
	"github.com/spf13/cobra"
)

var version = "dev"

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the scudo-ai version",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			_, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Accent(os.Stdout, "scudo-ai"), version)
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}
			return nil
		},
	}
}
