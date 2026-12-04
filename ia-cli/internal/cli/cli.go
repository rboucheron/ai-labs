package cli

import (
	"context"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func Run(ctx context.Context, args []string) error {
	root := newRootCommand()
	root.SetArgs(args)
	root.SetContext(ctx)
	root.SetIn(os.Stdin)
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	return root.Execute()
}

func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "ia-cli",
		Short:         "A local AI coding and QA assistant powered by Ollama",
		Long:          "ia-cli runs local language models through Ollama and provides chat, model management, and ticket workflow commands.",
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runChat(cmd.Context(), nil)
		},
	}
	root.AddCommand(
		newChatCommand(),
		newWebCommand(),
		newModelsCommand(),
		newMaxTokensCommand(),
		newPurgeCommand(),
		newSetupCommand(),
		newTicketCommand(),
		newConfigCommand(),
		newVersionCommand(),
	)
	return root
}

func legacyArgs(cmd *cobra.Command) ([]string, error) {
	var args []string
	var visitErr error
	cmd.Flags().Visit(func(flag *pflag.Flag) {
		if visitErr != nil {
			return
		}
		if flag.Value.Type() == "stringArray" {
			values, err := cmd.Flags().GetStringArray(flag.Name)
			if err != nil {
				visitErr = err
				return
			}
			for _, value := range values {
				args = append(args, "--"+flag.Name+"="+value)
			}
			return
		}
		args = append(args, "--"+flag.Name+"="+flag.Value.String())
	})
	if visitErr != nil {
		return nil, visitErr
	}
	return append(args, cmd.Flags().Args()...), nil
}
