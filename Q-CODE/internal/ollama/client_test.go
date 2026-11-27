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
			t.Fatalf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != "/api/delete" {
			t.Fatalf("path = %s, want /api/delete", r.URL.Path)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if payload["name"] != "qwen3.5:4b" {
			t.Fatalf("model name = %q, want qwen3.5:4b", payload["name"])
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
