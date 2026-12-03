package ollama

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// ValidateModelURL verifies that the URL is a reachable direct GGUF download.
func (c *Client) ValidateModelURL(ctx context.Context, rawURL string) (name string, retErr error) {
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
		status := resp.StatusCode
		if closeErr := resp.Body.Close(); closeErr != nil {
			return "", fmt.Errorf("close model URL check response: %w", closeErr)
		}
		if status == http.StatusNotFound || status == http.StatusGone {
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
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close model download-check response: %w", closeErr))
		}
	}()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("model URL returned %s; the file cannot be downloaded", resp.Status)
	}
	read, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 1))
	if err != nil || read == 0 {
		return "", fmt.Errorf("model URL did not provide a readable file")
	}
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
