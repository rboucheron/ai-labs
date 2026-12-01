package ollama

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
)

type createRequest struct {
	Model string `json:"model"`
	Files map[string]string `json:"files"`
	Stream bool `json:"stream"`
}

type createProgress struct {
	Status string `json:"status"`
	Error string `json:"error,omitempty"`
}

type progressWriter struct {
	writer io.Writer
	completed int64
	total int64
	status string
	progress func(PullProgress)
}

func (w *progressWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	w.completed += int64(n)
	if w.progress != nil {
		w.progress(PullProgress{Status: w.status, Completed: w.completed, Total: w.total})
	}
	return n, err
}

type progressReader struct {
	reader io.Reader
	completed int64
	total int64
	status string
	progress func(PullProgress)
}

func (r *progressReader) Read(data []byte) (int, error) {
	n, err := r.reader.Read(data)
	r.completed += int64(n)
	if n > 0 && r.progress != nil {
		r.progress(PullProgress{Status: r.status, Completed: r.completed, Total: r.total})
	}
	return n, err
}

// ValidateModelURL verifies that the URL is a reachable direct GGUF download.
func (c *Client) ValidateModelURL(ctx context.Context, rawURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", fmt.Errorf("enter a valid HTTP or HTTPS URL")
	}
	if !strings.EqualFold(path.Ext(parsed.Path), ".gguf") {
		return "", fmt.Errorf("the URL must point directly to a .gguf model file")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, parsed.String(), nil)
	if err != nil {
		return "", fmt.Errorf("prepare model URL check: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 400 {
			return customModelName(parsed.Path), nil
		}
		if resp.StatusCode != http.StatusMethodNotAllowed && resp.StatusCode != http.StatusNotImplemented {
			return "", fmt.Errorf("model URL returned %s; the file cannot be downloaded", resp.Status)
		}
	}

	req, err = http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", fmt.Errorf("prepare model download check: %w", err)
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err = c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("cannot access model URL: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("model URL returned %s; the file cannot be downloaded", resp.Status)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1))
	return customModelName(parsed.Path), nil
}

func customModelName(filePath string) string {
	name := strings.TrimSuffix(path.Base(filePath), path.Ext(filePath))
	name = strings.ToLower(name)
	name = regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(name, "-")
	name = strings.Trim(name, ".-_")
	if name == "" {
		name = "imported-model"
	}
	return "custom-" + name
}

// CreateModelFromURL downloads a GGUF, uploads it to Ollama's blob store,
// then creates a local Ollama model referencing that blob.
func (c *Client) CreateModelFromURL(ctx context.Context, name, modelURL string, progress func(PullProgress)) error {
	sourceRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, modelURL, nil)
	if err != nil {
		return fmt.Errorf("prepare GGUF download: %w", err)
	}
	sourceResponse, err := c.pullClient.Do(sourceRequest)
	if err != nil {
		return fmt.Errorf("download GGUF model: %w", err)
	}
	defer sourceResponse.Body.Close()
	if sourceResponse.StatusCode != http.StatusOK {
		return fmt.Errorf("model URL returned %s while downloading the GGUF", sourceResponse.Status)
	}

	tempFile, err := os.CreateTemp("", "scudo-ai-model-*.gguf")
	if err != nil {
		return fmt.Errorf("create temporary model file: %w", err)
	}
	tempPath := tempFile.Name()
	defer os.Remove(tempPath)
	defer tempFile.Close()

	hasher := sha256.New()
	downloadWriter := &progressWriter{writer: io.Discard, total: sourceResponse.ContentLength, status: "Downloading GGUF"}
	if progress != nil {
		downloadWriter.progress = progress
	}
	if _, err := io.Copy(io.MultiWriter(tempFile, hasher, downloadWriter), sourceResponse.Body); err != nil {
		return fmt.Errorf("save downloaded GGUF: %w", err)
	}
	if err := tempFile.Sync(); err != nil {
		return fmt.Errorf("flush downloaded GGUF: %w", err)
	}
	if _, err := tempFile.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind downloaded GGUF: %w", err)
	}
	magic := make([]byte, 4)
	if _, err := io.ReadFull(tempFile, magic); err != nil || !bytes.Equal(magic, []byte("GGUF")) {
		return fmt.Errorf("downloaded file is not a valid GGUF model")
	}
	if _, err := tempFile.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind GGUF before upload: %w", err)
	}

	digest := "sha256:" + hex.EncodeToString(hasher.Sum(nil))
	fileInfo, err := tempFile.Stat()
	if err != nil {
		return fmt.Errorf("inspect downloaded GGUF: %w", err)
	}

	blobRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host+"/api/blobs/"+digest,
		&progressReader{reader: tempFile, total: fileInfo.Size(), status: "Uploading model to Ollama", progress: progress})
	if err != nil {
		return fmt.Errorf("prepare Ollama blob upload: %w", err)
	}
	blobRequest.ContentLength = fileInfo.Size()
	blobRequest.Header.Set("Content-Type", "application/octet-stream")
	blobResponse, err := c.pullClient.Do(blobRequest)
	if err != nil {
		return fmt.Errorf("upload GGUF to Ollama: %w", err)
	}
	defer blobResponse.Body.Close()
	if blobResponse.StatusCode != http.StatusCreated && blobResponse.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(blobResponse.Body, 4096))
		return fmt.Errorf("Ollama returned %s while storing the GGUF: %s", blobResponse.Status, strings.TrimSpace(string(body)))
	}

	payload, err := json.Marshal(createRequest{
		Model: name,
		Files: map[string]string{"model.gguf": digest},
		Stream: true,
	})
	if err != nil {
		return fmt.Errorf("encode Ollama model creation request: %w", err)
	}
	createRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host+"/api/create", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("prepare Ollama model creation: %w", err)
	}
	createRequest.Header.Set("Content-Type", "application/json")
	createResponse, err := c.pullClient.Do(createRequest)
	if err != nil {
		return fmt.Errorf("create Ollama model %q: %w", name, err)
	}
	defer createResponse.Body.Close()
	if createResponse.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(createResponse.Body, 4096))
		return fmt.Errorf("Ollama returned %s while creating %q: %s", createResponse.Status, name, strings.TrimSpace(string(body)))
	}

	decoder := json.NewDecoder(createResponse.Body)
	succeeded := false
	for {
		var update createProgress
		if err := decoder.Decode(&update); err != nil {
			if err == io.EOF {
				if !succeeded {
					return fmt.Errorf("Ollama ended model creation for %q before reporting success", name)
				}
				return nil
			}
			return fmt.Errorf("read Ollama model creation progress: %w", err)
		}
		if update.Error != "" {
			return fmt.Errorf("Ollama could not create %q: %s", name, update.Error)
		}
		if strings.EqualFold(update.Status, "success") {
			succeeded = true
		}
		if progress != nil {
			progress(PullProgress{Status: update.Status})
		}
	}
}
