package main

import (
	"context"
	"fmt"
	"os"

	"github.com/rboucheron/AI-Labs/qubit-ia/internal/cli"
)

func main() {
	if err := cli.Run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
