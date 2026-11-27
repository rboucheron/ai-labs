package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	host       string
	httpClient *http.Client
	pullClient *http.Client
}

func New(host string) *Client {
	return &Client{
		host: strings.TrimRight(host, "/"),
		httpClient: &http.Client{Timeout: 3 * time.Minute},
		pullClient: &http.Client{Timeout: 45 * time.Minute},
	}
}

type Model struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modified_at"`
}

type tagsResponse struct {
	Models []Model `json:"models"`
}

type Message struct {
	Role      string     `json:"role"`
	Content   string     `json:"content,omitempty"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	ToolName  string     `json:"tool_name,omitempty"`
}

type ToolCall struct {
	Function struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	} `json:"function"`
}

type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

const defaultKeepAlive = "1m"

type chatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Tools    []Tool    `json:"tools,omitempty"`
	Stream   bool      `json:"stream"`
	Think     bool      `json:"think,omitempty"`
	KeepAlive string    `json:"keep_alive,omitempty"`
	Options   any       `json:"options,omitempty"`
}

type chatResponse struct {
	Message Message `json:"message"`
	Error   string  `json:"error"`
}

func (c *Client) Available(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.host+"/api/tags", nil)
	if err != nil { return err }
	resp, err := c.httpClient.Do(req)
	if err != nil { return fmt.Errorf("connect to Ollama at %s: %w", c.host, err) }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK { return fmt.Errorf("Ollama returned %s", resp.Status) }
	return nil
}

func (c *Client) ListModels(ctx context.Context) ([]Model, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.host+"/api/tags", nil)
	if err != nil { return nil, err }
	resp, err := c.httpClient.Do(req)
	if err != nil { return nil, fmt.Errorf("list Ollama models: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK { return nil, fmt.Errorf("Ollama returned %s", resp.Status) }
	var result tagsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil { return nil, fmt.Errorf("decode model list: %w", err) }
	return result.Models, nil
}

func (c *Client) Chat(ctx context.Context, model string, messages []Message, tools []Tool, think bool) (Message, error) {
	payload := chatRequest{
		Model: model, Messages: messages, Tools: tools, Stream: false, Think: think, KeepAlive: defaultKeepAlive,
		Options: map[string]any{"num_ctx": 8192, "temperature": 0.2},
	}
	data, err := json.Marshal(payload)
	if err != nil { return Message{}, fmt.Errorf("encode chat request: %w", err) }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host+"/api/chat", bytes.NewReader(data))
	if err != nil { return Message{}, err }
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil { return Message{}, fmt.Errorf("send chat request: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return Message{}, fmt.Errorf("Ollama returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var result chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil { return Message{}, fmt.Errorf("decode chat response: %w", err) }
	if result.Error != "" { return Message{}, fmt.Errorf("Ollama: %s", result.Error) }
	return result.Message, nil
}


// DeleteModel removes a model from the Ollama instance configured for this client.
func (c *Client) DeleteModel(ctx context.Context, name string) error {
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
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("Ollama returned %s while deleting %q: %s", resp.Status, name, strings.TrimSpace(string(body)))
	}
	return nil
}

// UnloadModel asks Ollama to unload a model and release its runtime memory,
// including the model's in-memory KV cache. It does not remove model files.
func (c *Client) UnloadModel(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("model name cannot be empty")
	}
	payload, err := json.Marshal(map[string]any{
		"model": name,
		"prompt": "",
		"stream": false,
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
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("Ollama returned %s while unloading %q: %s", resp.Status, name, strings.TrimSpace(string(body)))
	}
	return nil
}


// ListRunningModels returns only models currently loaded in Ollama memory.
func (c *Client) ListRunningModels(ctx context.Context) ([]Model, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.host+"/api/ps", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list running Ollama models: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Ollama returned %s while listing running models", resp.Status)
	}
	var result tagsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode running model list: %w", err)
	}
	return result.Models, nil
}
