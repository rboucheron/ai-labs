package main

import (
	"context"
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
		fmt.Fprintln(stderr, "Error:", err)
		return err
	}
	return nil
}
