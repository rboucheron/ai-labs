package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing/runner"
)

func TestTicketExecutorKeepsSecretPathGuardActive(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(workspace+"/.env", []byte("TOKEN=do-not-read"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/tags" {
			_, _ = w.Write([]byte(`{"models":[{"name":"qwen3.5:4b","size":1000}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","tool_calls":[{"function":{"name":"read_file","arguments":{"path":".env"}}}]}}`))
	}))
	defer server.Close()
	executor := NewTicketExecutor(ollama.New(server.URL))
	_, err := executor.Execute(context.Background(), runner.ExecutionRequest{
		Workspace: workspace, Model: "qwen3.5:4b",
		Prompt: runner.Prompt{System: "system", User: "read the env file"},
	})
	if err == nil || !strings.Contains(err.Error(), "security guard rejected") {
		t.Fatalf("Execute() error=%v, expected guard rejection", err)
	}
}

func TestTicketExecutorRejectsModelsWithoutToolSupport(t *testing.T) {
	executor := NewTicketExecutor(ollama.New("http://127.0.0.1:1"))
	_, err := executor.Execute(context.Background(), runner.ExecutionRequest{
		Workspace: t.TempDir(), Model: "gemma3:4b", Prompt: runner.Prompt{System: "system", User: "task"},
	})
	if err == nil || !strings.Contains(err.Error(), "does not support tool calling") {
		t.Fatalf("Execute() error=%v, expected unsupported tool model error", err)
	}
}
