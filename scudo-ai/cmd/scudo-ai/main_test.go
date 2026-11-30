package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunReportsCLIError(t *testing.T) {
	var stderr bytes.Buffer
	err := run([]string{"not-a-command"}, &stderr)
	if err == nil {
		t.Fatal("run() expected an error for an unknown command")
	}
	if !strings.Contains(stderr.String(), `Error: unknown command "not-a-command"`) {
		t.Fatalf("stderr = %q, want CLI error", stderr.String())
	}
}
