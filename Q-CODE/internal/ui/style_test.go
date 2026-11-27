package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestBannerUsesPlainTextForNonTerminalWriter(t *testing.T) {
	var output bytes.Buffer
	Banner(&output, "test")
	if strings.Contains(output.String(), "\x1b[") {
		t.Fatal("banner should not emit ANSI escapes for a non-terminal writer")
	}
	if !strings.Contains(output.String(), "LOCAL AI") {
		t.Fatal("banner should include the Q-CODE product label")
	}
}

func TestProgressClampsPercentage(t *testing.T) {
	var output bytes.Buffer
	Progress(&output, "pulling", 150)
	if !strings.Contains(output.String(), "100.0%") {
		t.Fatalf("expected clamped progress, got %q", output.String())
	}
}
