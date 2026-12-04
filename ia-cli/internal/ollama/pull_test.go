package ollama

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPullModelStreamsProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/pull" {
			http.Error(w, "unexpected path", http.StatusNotFound)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "unexpected method", http.StatusMethodNotAllowed)
			return
		}
		var request pullRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if request.Name != "qwen3:4b" || !request.Stream {
			http.Error(w, "unexpected pull request", http.StatusBadRequest)
			return
		}
		for _, line := range []string{
			`{"status":"pulling manifest"}`,
			`{"status":"downloading","completed":50,"total":100}`,
			`{"status":"success"}`,
		} {
			if _, err := fmt.Fprintln(w, line); err != nil {
				t.Errorf("write pull progress: %v", err)
			}
		}
	}))
	defer server.Close()

	client := New(server.URL)
	var updates []PullProgress
	err := client.PullModel(context.Background(), "qwen3:4b", func(update PullProgress) {
		updates = append(updates, update)
	})
	if err != nil {
		t.Fatalf("PullModel: %v", err)
	}
	if len(updates) != 3 {
		t.Fatalf("expected 3 progress updates, got %d", len(updates))
	}
	if updates[1].Completed != 50 || updates[1].Total != 100 {
		t.Fatalf("unexpected download progress: %+v", updates[1])
	}
}

func TestPullModelReturnsRegistryError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := fmt.Fprintln(w, `{"error":"model not found"}`); err != nil {
			t.Errorf("write error response: %v", err)
		}
	}))
	defer server.Close()

	err := New(server.URL).PullModel(context.Background(), "missing:4b", nil)
	if err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("expected model registry error, got %v", err)
	}
}

func TestPullModelRejectsIncompleteStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := fmt.Fprintln(w, `{"status":"downloading","completed":50,"total":100}`); err != nil {
			t.Errorf("write pull progress: %v", err)
		}
	}))
	defer server.Close()

	err := New(server.URL).PullModel(context.Background(), "qwen3:4b", nil)
	if err == nil || !strings.Contains(err.Error(), "before reporting success") {
		t.Fatalf("expected incomplete download error, got %v", err)
	}
}
