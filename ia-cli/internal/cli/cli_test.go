package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/rboucheron/ai-labs/client/ollama"
)

func TestRunVersion(t *testing.T) {
	output := captureStdout(t, func() {
		if err := Run(context.Background(), []string{"version"}); err != nil {
			t.Fatalf("Run(version) error = %v", err)
		}
	})
	if !strings.Contains(output, "ia-cli") || !strings.Contains(output, version) {
		t.Fatalf("version output = %q", output)
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	err := Run(context.Background(), []string{"unknown"})
	if err == nil || !strings.Contains(err.Error(), `unknown command "unknown" for "ia-cli"`) {
		t.Fatalf("Run(unknown) error = %v, want unknown-command error", err)
	}
}

func TestCobraHelpDocumentsChatCommand(t *testing.T) {
	output := captureStdout(t, func() {
		if err := Run(context.Background(), []string{"chat", "--help"}); err != nil {
			t.Fatalf("Run(chat --help) error = %v", err)
		}
	})
	for _, expected := range []string{"Start a local conversation", "--model", "--chat-only", "--orchestrator", "--skill"} {
		if !strings.Contains(output, expected) {
			t.Errorf("chat help does not contain %q: %s", expected, output)
		}
	}
}

func TestCobraHelpDocumentsClaudeSetup(t *testing.T) {
	output := captureStdout(t, func() {
		if err := Run(context.Background(), []string{"setup", "claude", "--help"}); err != nil {
			t.Fatalf("Run(setup claude --help) error = %v", err)
		}
	})
	for _, expected := range []string{"Download Qwen 3.5 9B", "Claude Code", "local Ollama"} {
		if !strings.Contains(output, expected) {
			t.Errorf("setup claude help does not contain %q: %s", expected, output)
		}
	}
}

func TestRunChatRejectsConflictingOrchestratorAndChatOnly(t *testing.T) {
	err := runChat(context.Background(), []string{"--orchestrator", "--chat-only"})
	if err == nil || !strings.Contains(err.Error(), "cannot be combined with --chat-only") {
		t.Fatalf("runChat() error = %v, want incompatible-mode error", err)
	}
}

func TestEnsureModelMatchesLatestTag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("path = %q, want /api/tags", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"models": []ollama.Model{{Name: "test-model:latest", Size: 42}},
		})
	}))
	defer server.Close()

	model, err := ensureModel(context.Background(), ollama.New(server.URL), "test-model")
	if err != nil {
		t.Fatalf("ensureModel() error = %v", err)
	}
	if model.Name != "test-model:latest" || model.Size != 42 {
		t.Fatalf("ensureModel() = %+v, want installed latest model", model)
	}
}

func TestEnsureModelReportsMissingModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer server.Close()

	_, err := ensureModel(context.Background(), ollama.New(server.URL), "missing")
	if err == nil || !strings.Contains(err.Error(), `model "missing" is not installed`) {
		t.Fatalf("ensureModel() error = %v, want missing-model error", err)
	}
}

func TestAppendInstalledModelsIncludesUncataloguedModelsWithoutTools(t *testing.T) {
	entries := appendInstalledModels(nil, []ollama.Model{
		{Name: "qwen3.5:4b"},
		{Name: "custom-llama"},
	})
	if len(entries) != 1 {
		t.Fatalf("expected only the uncatalogued model, got %d entries", len(entries))
	}
	if entries[0].Name != "custom-llama" || entries[0].SupportsTools {
		t.Fatalf("unexpected custom model entry: %+v", entries[0])
	}
}

func TestIsInstalledAcceptsLatestTag(t *testing.T) {
	if !isInstalled([]ollama.Model{{Name: "test-model:latest"}}, "test-model") {
		t.Fatal("isInstalled() did not recognize the implicit latest tag")
	}
	if isInstalled([]ollama.Model{{Name: "other-model"}}, "test-model") {
		t.Fatal("isInstalled() recognized an unrelated model")
	}
}

func captureStdout(t *testing.T, run func()) string {
	t.Helper()
	old := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	t.Cleanup(func() { os.Stdout = old })

	run()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = old
	var output strings.Builder
	if _, err := io.Copy(&output, reader); err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	return output.String()
}
