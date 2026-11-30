package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
)

func TestNewServerRequiresBuiltAssets(t *testing.T) {
	if _, err := NewServer(ollama.New("http://127.0.0.1:11434"), "model", t.TempDir(), false, false, t.TempDir()); err == nil {
		t.Fatal("NewServer() expected an error when index.html is missing")
	}
}

func TestStatusEndpointReportsModelAndAvailability(t *testing.T) {
	ollamaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer ollamaServer.Close()
	server := newTestServer(t, ollama.New(ollamaServer.URL))

	request := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	request.Host = "127.0.0.1"
	request.RemoteAddr = "127.0.0.1:12345"
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status code = %d, want 200: %s", response.Code, response.Body)
	}
	var status struct {
		Model           string `json:"model"`
		OllamaAvailable bool   `json:"ollama_available"`
		SupportsTools   bool   `json:"supports_tools"`
	}
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
		t.Fatalf("decode status response: %v", err)
	}
	if status.Model != "test-model" || !status.OllamaAvailable || !status.SupportsTools {
		t.Fatalf("status = %+v, want configured model, available Ollama, and tools enabled", status)
	}
}

func TestHandlerRejectsRemoteAndCrossOriginRequests(t *testing.T) {
	server := newTestServer(t, ollama.New("http://127.0.0.1:1"))
	handler := server.Handler()

	remote := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	remote.Host = "127.0.0.1"
	remote.RemoteAddr = "203.0.113.10:12345"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, remote)
	if response.Code != http.StatusForbidden {
		t.Fatalf("remote request status = %d, want 403", response.Code)
	}

	crossOrigin := httptest.NewRequest(http.MethodPost, "/api/reset", nil)
	crossOrigin.Host = "127.0.0.1:4173"
	crossOrigin.RemoteAddr = "127.0.0.1:12345"
	crossOrigin.Header.Set("Origin", "http://attacker.example")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, crossOrigin)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin request status = %d, want 403", response.Code)
	}
}

func TestChatRejectsInvalidMessageBeforeCallingOllama(t *testing.T) {
	server := newTestServer(t, ollama.New("http://127.0.0.1:1"))
	request := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(`{"message":"x"}`))
	request.Host = "127.0.0.1"
	request.RemoteAddr = "127.0.0.1:12345"
	response := httptest.NewRecorder()

	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status code = %d, want 400: %s", response.Code, response.Body)
	}
}

func newTestServer(t *testing.T, client *ollama.Client) *Server {
	t.Helper()
	staticDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<html></html>"), 0600); err != nil {
		t.Fatal(err)
	}
	server, err := NewServer(client, "test-model", t.TempDir(), false, true, staticDir)
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	return server
}
