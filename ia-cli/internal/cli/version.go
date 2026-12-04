package cli

import (
	"fmt"
	"os"

	"github.com/rboucheron/ai-labs/ia-cli/internal/ui"
	"github.com/spf13/cobra"
)

var version = "dev"

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the ia-cli version",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			_, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Accent(os.Stdout, "ia-cli"), version)
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}
			return nil
		},
	}
}
