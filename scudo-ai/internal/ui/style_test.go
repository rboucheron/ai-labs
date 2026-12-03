package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestBannerUsesPlainTextForNonTerminalWriter(t *testing.T) {
	var output bytes.Buffer
	if err := Banner(&output, "test"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "\x1b[") {
		t.Fatal("banner should not emit ANSI escapes for a non-terminal writer")
	}
	if !strings.Contains(output.String(), "██████╗") || !strings.Contains(output.String(), "scudo-ai") {
		t.Fatal("banner should include the scudo-ai logo and product label")
	}
}

func TestProgressClampsPercentage(t *testing.T) {
	var output bytes.Buffer
	if err := Progress(&output, "pulling", 150); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "100.0%") {
		t.Fatalf("expected clamped progress, got %q", output.String())
	}
}
