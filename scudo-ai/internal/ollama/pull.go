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

type PullProgress struct {
	Status    string `json:"status"`
	Completed int64  `json:"completed,omitempty"`
	Total     int64  `json:"total,omitempty"`
	Error     string `json:"error,omitempty"`
}

type pullRequest struct {
	Name   string `json:"name"`
	Stream bool   `json:"stream"`
}

// PullModel downloads a model and streams progress updates to the caller.
func (c *Client) PullModel(ctx context.Context, name string, progress func(PullProgress)) (err error) {
	payload, err := json.Marshal(pullRequest{Name: name, Stream: true})
	if err != nil {
		return fmt.Errorf("encode model pull request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host+"/api/pull", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create model pull request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.pullClient.Do(req)
	if err != nil {
		return fmt.Errorf("download model %q: %w", name, err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close model-pull response body: %w", closeErr))
		}
	}()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("ollama returned %s while downloading %q: %s", resp.Status, name, strings.TrimSpace(string(body)))
	}

	decoder := json.NewDecoder(resp.Body)
	succeeded := false
	for {
		var update PullProgress
		if err := decoder.Decode(&update); err != nil {
			if err == io.EOF {
				if !succeeded {
					return fmt.Errorf("ollama ended the download stream for %q before reporting success", name)
				}
				return nil
			}
			return fmt.Errorf("read download progress for %q: %w", name, err)
		}
		if update.Error != "" {
			return fmt.Errorf("ollama could not download %q: %s", name, update.Error)
		}
		if update.Status == "success" {
			succeeded = true
		}
		if progress != nil {
			progress(update)
		}
	}
}
