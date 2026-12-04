package ollama

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

type createRequest struct {
	Model      string            `json:"model"`
	From       string            `json:"from,omitempty"`
	Files      map[string]string `json:"files,omitempty"`
	Parameters map[string]any    `json:"parameters,omitempty"`
	Stream     bool              `json:"stream"`
}

type createProgress struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type progressWriter struct {
	writer    io.Writer
	completed int64
	total     int64
	status    string
	progress  func(PullProgress)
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
	reader    io.Reader
	completed int64
	total     int64
	status    string
	progress  func(PullProgress)
}

func (r *progressReader) Read(data []byte) (int, error) {
	n, err := r.reader.Read(data)
	r.completed += int64(n)
	if n > 0 && r.progress != nil {
		r.progress(PullProgress{Status: r.status, Completed: r.completed, Total: r.total})
	}
	return n, err
}

// CreateModelFromURL downloads a GGUF, uploads it to Ollama's blob store,
// then creates a local Ollama model referencing that blob.
func (c *Client) CreateModelFromURL(ctx context.Context, name, modelURL string, progress func(PullProgress)) (err error) {
	sourceRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, modelURL, nil)
	if err != nil {
		return fmt.Errorf("prepare GGUF download: %w", err)
	}
	sourceResponse, err := c.pullClient.Do(sourceRequest)
	if err != nil {
		return fmt.Errorf("download GGUF model: %w", err)
	}
	defer func() {
		if closeErr := sourceResponse.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close model download response body: %w", closeErr))
		}
	}()
	if sourceResponse.StatusCode != http.StatusOK {
		return fmt.Errorf("model URL returned %s while downloading the GGUF", sourceResponse.Status)
	}

	tempFile, err := os.CreateTemp("", "ia-cli-model-*.gguf")
	if err != nil {
		return fmt.Errorf("create temporary model file: %w", err)
	}
	tempPath := tempFile.Name()
	defer func() {
		if removeErr := os.Remove(tempPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove temporary model file: %w", removeErr))
		}
	}()
	defer func() {
		if closeErr := tempFile.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close temporary model file: %w", closeErr))
		}
	}()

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
	defer func() {
		if closeErr := blobResponse.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close Ollama blob response body: %w", closeErr))
		}
	}()
	if blobResponse.StatusCode != http.StatusCreated && blobResponse.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(blobResponse.Body, 4096))
		return fmt.Errorf("ollama returned %s while storing the GGUF: %s", blobResponse.Status, strings.TrimSpace(string(body)))
	}

	payload, err := json.Marshal(createRequest{
		Model:  name,
		Files:  map[string]string{"model.gguf": digest},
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
	defer func() {
		if closeErr := createResponse.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close Ollama create response body: %w", closeErr))
		}
	}()
	if createResponse.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(createResponse.Body, 4096))
		return fmt.Errorf("ollama returned %s while creating %q: %s", createResponse.Status, name, strings.TrimSpace(string(body)))
	}

	decoder := json.NewDecoder(createResponse.Body)
	succeeded := false
	for {
		var update createProgress
		if err := decoder.Decode(&update); err != nil {
			if err == io.EOF {
				if !succeeded {
					return fmt.Errorf("ollama ended model creation for %q before reporting success", name)
				}
				return nil
			}
			return fmt.Errorf("read Ollama model creation progress: %w", err)
		}
		if update.Error != "" {
			return fmt.Errorf("ollama could not create %q: %s", name, update.Error)
		}
		if strings.EqualFold(update.Status, "success") {
			succeeded = true
		}
		if progress != nil {
			progress(PullProgress{Status: update.Status})
		}
	}
}
