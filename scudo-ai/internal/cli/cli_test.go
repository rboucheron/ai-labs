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

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
)

func TestRunVersion(t *testing.T) {
	output := captureStdout(t, func() {
		if err := Run(context.Background(), []string{"version"}); err != nil {
			t.Fatalf("Run(version) error = %v", err)
		}
	})
	if !strings.Contains(output, "scudo-ai") || !strings.Contains(output, version) {
		t.Fatalf("version output = %q", output)
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	err := Run(context.Background(), []string{"unknown"})
	if err == nil || !strings.Contains(err.Error(), `unknown command "unknown"`) {
		t.Fatalf("Run(unknown) error = %v, want unknown-command error", err)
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

func TestAppendEndpointModelsIncludesUncataloguedModelsWithoutTools(t *testing.T) {
	entries := appendEndpointModels(nil, []ollama.Model{
		{Name: "community-model:latest"},
		{Name: "qwen3.5:4b"},
		{Name: "community-model:latest"},
	})
	if len(entries) != 2 { t.Fatalf("got %d entries, want 2", len(entries)) }
	if entries[0].Name != "community-model:latest" { t.Fatalf("unexpected custom model: %+v", entries[0]) }
	if entries[0].SupportsTools { t.Fatal("unknown endpoint model must not be granted tool access by default") }
	if !entries[0].ChatCompatible { t.Fatal("custom endpoint model should be selectable for chat") }
}
