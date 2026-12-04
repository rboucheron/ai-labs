package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeleteModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
			return
		}
		if r.URL.Path != "/api/delete" {
			t.Errorf("path = %s, want /api/delete", r.URL.Path)
			return
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if payload["name"] != "qwen3.5:4b" {
			t.Errorf("model name = %q, want qwen3.5:4b", payload["name"])
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	if err := New(server.URL).DeleteModel(context.Background(), "qwen3.5:4b"); err != nil {
		t.Fatalf("DeleteModel() error = %v", err)
	}
}

func TestDeleteModelRejectsEmptyName(t *testing.T) {
	if err := New("http://127.0.0.1:11434").DeleteModel(context.Background(), "  "); err == nil {
		t.Fatal("DeleteModel() expected an error for an empty model name")
	}
}

func TestUnloadModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/generate" {
			t.Errorf("path = %s, want /api/generate", r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if payload["model"] != "qwen3.5:4b" || payload["prompt"] != "" || payload["stream"] != false || payload["keep_alive"] != float64(0) {
			t.Errorf("unexpected unload payload: %+v", payload)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	if err := New(server.URL).UnloadModel(context.Background(), "qwen3.5:4b"); err != nil {
		t.Fatalf("UnloadModel() error = %v", err)
	}
}

func TestUnloadModelRejectsEmptyName(t *testing.T) {
	if err := New("http://127.0.0.1:11434").UnloadModel(context.Background(), "  "); err == nil {
		t.Fatal("UnloadModel() expected an error for an empty model name")
	}
}

func TestChatUsesShortModelKeepAlive(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/chat" {
			t.Errorf("request = %s %s, want POST /api/chat", r.Method, r.URL.Path)
			return
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if payload["keep_alive"] != defaultKeepAlive {
			t.Errorf("keep_alive = %v, want %q", payload["keep_alive"], defaultKeepAlive)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"ok"}}`))
	}))
	defer server.Close()

	message, err := New(server.URL).Chat(context.Background(), "qwen3.5:4b", nil, nil, false)
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	if message.Content != "ok" {
		t.Fatalf("message content = %q, want ok", message.Content)
	}
}

func TestListRunningModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/ps" {
			t.Errorf("request = %s %s, want GET /api/ps", r.Method, r.URL.Path)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"qwen3.5:4b"}]}`))
	}))
	defer server.Close()

	models, err := New(server.URL).ListRunningModels(context.Background())
	if err != nil {
		t.Fatalf("ListRunningModels() error = %v", err)
	}
	if len(models) != 1 || models[0].Name != "qwen3.5:4b" {
		t.Fatalf("ListRunningModels() = %+v, want one running qwen3.5:4b model", models)
	}
}

func TestCreateModelUsesBaseAndParameters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/create" {
			t.Errorf("request = %s %s, want POST /api/create", r.Method, r.URL.Path)
			return
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		parameters, ok := payload["parameters"].(map[string]any)
		if payload["model"] != "qwen3.5:9b-32k" || payload["from"] != "qwen3.5:9b" || !ok || parameters["num_ctx"] != float64(32768) || payload["stream"] != true {
			t.Errorf("unexpected create request: %+v", payload)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte("{\"status\":\"creating model layer\"}\n{\"status\":\"success\"}\n"))
	}))
	defer server.Close()

	var updates []PullProgress
	err := New(server.URL).CreateModel(context.Background(), "qwen3.5:9b-32k", "qwen3.5:9b", map[string]any{"num_ctx": 32768}, func(progress PullProgress) {
		updates = append(updates, progress)
	})
	if err != nil {
		t.Fatalf("CreateModel() error = %v", err)
	}
	if len(updates) != 2 || updates[1].Status != "success" {
		t.Fatalf("CreateModel() progress = %+v, want creating and success updates", updates)
	}
}
