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

func TestValidateModelURLAcceptsDownloadableGGUF(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead { t.Fatalf("method = %s, want HEAD", r.Method) }
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	name, err := New(server.URL).ValidateModelURL(context.Background(), server.URL+"/models/My_Model.gguf?download=1")
	if err != nil { t.Fatalf("ValidateModelURL() error = %v", err) }
	if name != "custom-my_model" { t.Fatalf("model name = %q", name) }
}

func TestValidateModelURLRejectsNonGGUF(t *testing.T) {
	_, err := New("http://127.0.0.1").ValidateModelURL(context.Background(), "https://example.com/model.bin")
	if err == nil || !strings.Contains(err.Error(), ".gguf") {
		t.Fatalf("ValidateModelURL() error = %v, want GGUF validation error", err)
	}
}

func TestValidateModelURLFallsBackToRangeRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead { w.WriteHeader(http.StatusMethodNotAllowed); return }
		if r.Header.Get("Range") != "bytes=0-0" { t.Errorf("Range = %q", r.Header.Get("Range")) }
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("x"))
	}))
	defer server.Close()

	_, err := New(server.URL).ValidateModelURL(context.Background(), server.URL+"/model.gguf")
	if err != nil { t.Fatalf("ValidateModelURL() error = %v", err) }
}

func TestCreateModelFromURLStreamsProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/create" { http.Error(w, "unexpected path", http.StatusNotFound); return }
		if r.Method != http.MethodPost { http.Error(w, "unexpected method", http.StatusMethodNotAllowed); return }
		var request createRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil { http.Error(w, "invalid body", http.StatusBadRequest); return }
		if request.Name != "custom-model" || request.Modelfile != "FROM https://example.com/model.gguf" || !request.Stream {
			http.Error(w, "unexpected create request", http.StatusBadRequest)
			return
		}
		fmt.Fprintln(w, `{"status":"pulling model manifest"}`)
		fmt.Fprintln(w, `{"status":"downloading","completed":50,"total":100}`)
		fmt.Fprintln(w, `{"status":"success"}`)
	}))
	defer server.Close()

	var updates []PullProgress
	err := New(server.URL).CreateModelFromURL(context.Background(), "custom-model", "https://example.com/model.gguf", func(update PullProgress) {
		updates = append(updates, update)
	})
	if err != nil { t.Fatalf("CreateModelFromURL() error = %v", err) }
	if len(updates) != 3 || updates[1].Completed != 50 || updates[1].Total != 100 {
		t.Fatalf("unexpected progress updates: %+v", updates)
	}
}
