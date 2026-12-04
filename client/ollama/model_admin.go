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

// CreateModel creates or updates an Ollama model using a local base model and
// the supplied Modelfile parameters.
func (c *Client) CreateModel(ctx context.Context, name, from string, parameters map[string]any, progress func(PullProgress)) (err error) {
	name = strings.TrimSpace(name)
	from = strings.TrimSpace(from)
	if name == "" || from == "" {
		return fmt.Errorf("model name and base model cannot be empty")
	}
	payload, err := json.Marshal(createRequest{
		Model:      name,
		From:       from,
		Parameters: parameters,
		Stream:     true,
	})
	if err != nil {
		return fmt.Errorf("encode Ollama model creation request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host+"/api/create", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create Ollama model request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.pullClient.Do(req)
	if err != nil {
		return fmt.Errorf("create Ollama model %q: %w", name, err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close Ollama model-creation response body: %w", closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("ollama returned %s while creating %q: %s", resp.Status, name, strings.TrimSpace(string(body)))
	}

	decoder := json.NewDecoder(resp.Body)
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
			return fmt.Errorf("read Ollama model-creation progress: %w", err)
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
