package ollama

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateModelURLAcceptsDownloadableGGUF(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method != http.MethodGet || r.Header.Get("Range") != "bytes=0-0" {
			t.Errorf("unexpected validation request: %s %s", r.Method, r.Header.Get("Range"))
		}
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("x"))
	}))
	defer server.Close()

	name, err := New(server.URL).ValidateModelURL(context.Background(), server.URL+"/models/My_Model.gguf?download=1")
	if err != nil {
		t.Fatalf("ValidateModelURL() error = %v", err)
	}
	if name != "custom-my_model" {
		t.Fatalf("model name = %q", name)
	}
}

func TestValidateModelURLRejectsNonGGUF(t *testing.T) {
	_, err := New("http://127.0.0.1").ValidateModelURL(context.Background(), "https://example.com/model.bin")
	if err == nil || !strings.Contains(err.Error(), ".gguf") {
		t.Fatalf("ValidateModelURL() error = %v, want GGUF validation error", err)
	}
}

func TestValidateModelURLFallsBackToRangeRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("Range") != "bytes=0-0" {
			t.Errorf("Range = %q", r.Header.Get("Range"))
		}
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("x"))
	}))
	defer server.Close()

	_, err := New(server.URL).ValidateModelURL(context.Background(), server.URL+"/model.gguf")
	if err != nil {
		t.Fatalf("ValidateModelURL() error = %v", err)
	}
}

func TestCreateModelFromURLStreamsProgress(t *testing.T) {
	modelBytes := []byte("GGUF model payload")
	digest := sha256.Sum256(modelBytes)
	expectedDigest := "sha256:" + hex.EncodeToString(digest[:])
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/model.gguf":
			w.Header().Set("Content-Length", fmt.Sprint(len(modelBytes)))
			_, _ = w.Write(modelBytes)
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/blobs/"):
			if strings.TrimPrefix(r.URL.Path, "/api/blobs/") != expectedDigest {
				http.Error(w, "unexpected blob digest", http.StatusBadRequest)
				return
			}
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != string(modelBytes) {
				http.Error(w, "unexpected blob body", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && r.URL.Path == "/api/create":
			var request createRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				http.Error(w, "invalid body", http.StatusBadRequest)
				return
			}
			if request.Model != "custom-model" || request.Files["model.gguf"] != expectedDigest || !request.Stream {
				http.Error(w, "unexpected create request", http.StatusBadRequest)
				return
			}
			if _, err := fmt.Fprintln(w, `{"status":"reading model metadata"}`); err != nil {
				t.Errorf("write progress response: %v", err)
			}
			if _, err := fmt.Fprintln(w, `{"status":"success"}`); err != nil {
				t.Errorf("write success response: %v", err)
			}
		default:
			http.Error(w, "unexpected request", http.StatusNotFound)
		}
	}))
	defer server.Close()

	var updates []PullProgress
	err := New(server.URL).CreateModelFromURL(context.Background(), "custom-model", server.URL+"/model.gguf", func(update PullProgress) {
		updates = append(updates, update)
	})
	if err != nil {
		t.Fatalf("CreateModelFromURL() error = %v", err)
	}
	if len(updates) < 3 {
		t.Fatalf("expected download, upload and create progress updates, got %+v", updates)
	}
}
