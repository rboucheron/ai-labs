package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
)

func TestRunSendsUserMessageAndPrintsReply(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/chat" {
			t.Errorf("request = %s %s, want POST /api/chat", r.Method, r.URL.Path)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		var request struct {
			Model    string           `json:"model"`
			Messages []ollama.Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode chat request: %v", err)
			return
		}
		if request.Model != "test-model" {
			t.Errorf("model = %q, want test-model", request.Model)
		}
		if len(request.Messages) != 2 || request.Messages[0].Role != "system" ||
			request.Messages[1].Role != "user" || request.Messages[1].Content != "hello" {
			t.Errorf("messages = %+v, want system prompt followed by hello", request.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"Hello back."}}`))
	}))
	defer server.Close()

	agent := New(ollama.New(server.URL), "test-model", nil, false, "system prompt", false)
	var output strings.Builder
	err := agent.Run(context.Background(), bufio.NewReader(strings.NewReader("hello\n/exit\n")), &output)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !strings.Contains(output.String(), "Hello back.") || !strings.Contains(output.String(), "Session closed.") {
		t.Fatalf("output = %q, want reply and session-closed message", output.String())
	}
	if !strings.Contains(output.String(), "chat-only mode") {
		t.Fatalf("output = %q, want chat-only mode notice", output.String())
	}
}
