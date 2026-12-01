package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
)

type createRequest struct {
	Name string `json:"name"`
	Modelfile string `json:"modelfile"`
	Stream bool `json:"stream"`
}

type createProgress struct {
	Status string `json:"status"`
	Completed int64 `json:"completed,omitempty"`
	Total int64 `json:"total,omitempty"`
	Error string `json:"error,omitempty"`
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
	if err != nil { return "", fmt.Errorf("prepare model URL check: %w", err) }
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

	// Some model hosts do not implement HEAD; verify them with a one-byte range request.
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil { return "", fmt.Errorf("prepare model download check: %w", err) }
	req.Header.Set("Range", "bytes=0-0")
	resp, err = c.httpClient.Do(req)
	if err != nil { return "", fmt.Errorf("cannot access model URL: %w", err) }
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
	if name == "" { name = "imported-model" }
	return "custom-" + name
}

// CreateModelFromURL asks Ollama to import a remote GGUF file and streams its progress.
func (c *Client) CreateModelFromURL(ctx context.Context, name, modelURL string, progress func(PullProgress)) error {
	payload, err := json.Marshal(createRequest{
		Name: name,
		Modelfile: "FROM " + modelURL,
		Stream: true,
	})
	if err != nil { return fmt.Errorf("encode model import request: %w", err) }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host+"/api/create", bytes.NewReader(payload))
	if err != nil { return fmt.Errorf("create model import request: %w", err) }
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.pullClient.Do(req)
	if err != nil { return fmt.Errorf("ask Ollama to import model %q: %w", name, err) }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("Ollama returned %s while importing %q: %s", resp.Status, name, strings.TrimSpace(string(body)))
	}

	decoder := json.NewDecoder(resp.Body)
	succeeded := false
	for {
		var update createProgress
		if err := decoder.Decode(&update); err != nil {
			if err == io.EOF {
				if !succeeded { return fmt.Errorf("Ollama ended the import stream for %q before reporting success", name) }
				return nil
			}
			return fmt.Errorf("read import progress for %q: %w", name, err)
		}
		if update.Error != "" { return fmt.Errorf("Ollama could not import %q: %s", name, update.Error) }
		if strings.EqualFold(update.Status, "success") { succeeded = true }
		if progress != nil {
			progress(PullProgress{Status: update.Status, Completed: update.Completed, Total: update.Total, Error: update.Error})
		}
	}
}
