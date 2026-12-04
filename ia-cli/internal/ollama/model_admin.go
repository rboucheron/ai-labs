package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// DeleteModel removes a model from the Ollama instance configured for this client.
func (c *Client) DeleteModel(ctx context.Context, name string) (err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("model name cannot be empty")
	}
	payload, err := json.Marshal(map[string]string{"name": name})
	if err != nil {
		return fmt.Errorf("encode model deletion request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.host+"/api/delete", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create model deletion request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("delete Ollama model %q: %w", name, err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close Ollama model-delete response body: %w", closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("ollama returned %s while deleting %q: %s", resp.Status, name, strings.TrimSpace(string(body)))
	}
	return nil
}

// UnloadModel asks Ollama to unload a model and release its runtime memory,
// including the model's in-memory KV cache. It does not remove model files.
func (c *Client) UnloadModel(ctx context.Context, name string) (err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("model name cannot be empty")
	}
	payload, err := json.Marshal(map[string]any{
		"model":      name,
		"prompt":     "",
		"stream":     false,
		"keep_alive": 0,
	})
	if err != nil {
		return fmt.Errorf("encode model unload request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host+"/api/generate", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create model unload request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("unload Ollama model %q: %w", name, err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close Ollama model-unload response body: %w", closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("ollama returned %s while unloading %q: %s", resp.Status, name, strings.TrimSpace(string(body)))
	}
	return nil
}

// ListRunningModels returns only models currently loaded in Ollama memory.
func (c *Client) ListRunningModels(ctx context.Context) (models []Model, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.host+"/api/ps", nil)
	if err != nil {
		return nil, fmt.Errorf("create running-model list request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list running Ollama models: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close running-model response body: %w", closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama returned %s while listing running models", resp.Status)
	}
	var result tagsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode running model list: %w", err)
	}
	return result.Models, nil
}
