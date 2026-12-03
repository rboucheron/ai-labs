package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/cli"
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		os.Exit(1)
	}
}

func run(args []string, stderr io.Writer) error {
	if err := cli.Run(context.Background(), args); err != nil {
		if _, writeErr := fmt.Fprintln(stderr, "Error:", err); writeErr != nil {
			return errors.Join(err, fmt.Errorf("write error message: %w", writeErr))
		}
		return err
	}
	return nil
}
