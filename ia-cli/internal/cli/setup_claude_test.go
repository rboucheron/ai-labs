package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/rboucheron/ai-labs/client/ollama"
	"github.com/rboucheron/ai-labs/ia-cli/internal/config"
	"github.com/rboucheron/ai-labs/ia-cli/internal/memoryguard"
)

type fakeClaudeSetupClient struct {
	availableErr error
	pullErr      error
	createErr    error
	models       []ollama.Model
	pulled       []string
	createdName  string
	createdFrom  string
	parameters   map[string]any
}

func (c *fakeClaudeSetupClient) Available(context.Context) error {
	return c.availableErr
}

func (c *fakeClaudeSetupClient) PullModel(_ context.Context, name string, progress func(ollama.PullProgress)) error {
	c.pulled = append(c.pulled, name)
	if progress != nil {
		progress(ollama.PullProgress{Status: "downloading", Completed: 50, Total: 100})
		progress(ollama.PullProgress{Status: "success"})
	}
	return c.pullErr
}

func (c *fakeClaudeSetupClient) CreateModel(_ context.Context, name, from string, parameters map[string]any, _ func(ollama.PullProgress)) error {
	c.createdName = name
	c.createdFrom = from
	c.parameters = parameters
	return c.createErr
}

func (c *fakeClaudeSetupClient) ListModels(context.Context) ([]ollama.Model, error) {
	return c.models, nil
}

func testClaudeSetupDependencies(check func(context.Context, int) (memoryguard.Result, bool, error)) claudeSetupDependencies {
	return claudeSetupDependencies{
		checkMemory: check,
		showProgress: func(ctx context.Context, _ string, operation func(context.Context, func(ollama.PullProgress)) error) error {
			return operation(ctx, func(ollama.PullProgress) {})
		},
		lookPath: func(name string) (string, error) {
			if name != "claude" {
				return "", errors.New("unexpected executable")
			}
			return "/usr/local/bin/claude", nil
		},
		runClaude: func(context.Context, string, string, string) error { return nil },
	}
}

func TestRunClaudeSetupBlocksLowMemoryBeforePull(t *testing.T) {
	client := &fakeClaudeSetupClient{}
	checks := 0
	dependencies := testClaudeSetupDependencies(func(context.Context, int) (memoryguard.Result, bool, error) {
		checks++
		return memoryguard.Result{FreePercent: 59, RequiredPercent: 60}, true, nil
	})
	err := runClaudeSetup(context.Background(), config.Config{Host: "http://127.0.0.1:11434"}, client, io.Discard, dependencies)
	if err == nil || !strings.Contains(err.Error(), "requires at least 60%") {
		t.Fatalf("runClaudeSetup() error = %v, want memory guard rejection", err)
	}
	if checks != 1 || len(client.pulled) != 0 {
		t.Fatalf("memory checks = %d, pulls = %v; want one check before any pull", checks, client.pulled)
	}
}

func TestRunClaudeSetupBlocksLowMemoryAgainAfterPull(t *testing.T) {
	client := &fakeClaudeSetupClient{}
	checks := 0
	dependencies := testClaudeSetupDependencies(func(context.Context, int) (memoryguard.Result, bool, error) {
		checks++
		free := 60
		if checks == 2 {
			free = 59
		}
		return memoryguard.Result{FreePercent: free, RequiredPercent: 60}, true, nil
	})
	err := runClaudeSetup(context.Background(), config.Config{Host: "http://127.0.0.1:11434"}, client, io.Discard, dependencies)
	if err == nil || !strings.Contains(err.Error(), "requires at least 60%") {
		t.Fatalf("runClaudeSetup() error = %v, want second memory guard rejection", err)
	}
	if checks != 2 || len(client.pulled) != 1 || client.createdName != "" {
		t.Fatalf("checks=%d pulls=%v created=%q; want recheck after pull before profile creation", checks, client.pulled, client.createdName)
	}
}

func TestRunClaudeSetupReportsMissingClaudeAfterPull(t *testing.T) {
	client := &fakeClaudeSetupClient{}
	dependencies := testClaudeSetupDependencies(func(context.Context, int) (memoryguard.Result, bool, error) {
		return memoryguard.Result{FreePercent: 60, RequiredPercent: 60}, true, nil
	})
	dependencies.lookPath = func(string) (string, error) { return "", errors.New("not found") }
	err := runClaudeSetup(context.Background(), config.Config{Host: "http://127.0.0.1:11434"}, client, io.Discard, dependencies)
	if err == nil || !strings.Contains(err.Error(), "npm install -g @anthropic-ai/claude-code") {
		t.Fatalf("runClaudeSetup() error = %v, want actionable missing-Claude message", err)
	}
	if len(client.pulled) != 1 || client.createdName != "" {
		t.Fatalf("pulls=%v created=%q; want download done and profile not created", client.pulled, client.createdName)
	}
}

func TestRunClaudeSetupCreates32KProfileAndLaunchesLocalModel(t *testing.T) {
	client := &fakeClaudeSetupClient{models: []ollama.Model{{Name: claudeSetupModel}}}
	dependencies := testClaudeSetupDependencies(func(_ context.Context, required int) (memoryguard.Result, bool, error) {
		if required != claudeSetupMinFreePercent {
			t.Errorf("required memory = %d, want %d", required, claudeSetupMinFreePercent)
		}
		return memoryguard.Result{FreePercent: 60, RequiredPercent: required}, true, nil
	})
	var gotPath, gotModel, gotHost string
	dependencies.runClaude = func(_ context.Context, path, model, host string) error {
		gotPath, gotModel, gotHost = path, model, host
		return nil
	}
	var output bytes.Buffer
	err := runClaudeSetup(context.Background(), config.Config{Host: "http://localhost:11434/"}, client, &output, dependencies)
	if err != nil {
		t.Fatalf("runClaudeSetup() error = %v", err)
	}
	if client.createdName != claudeSetupModel || client.createdFrom != claudeSetupBaseModel || client.parameters["num_ctx"] != claudeSetupContextTokens {
		t.Fatalf("created name=%q from=%q parameters=%v; want 32k profile from base model", client.createdName, client.createdFrom, client.parameters)
	}
	if gotPath != "/usr/local/bin/claude" || gotModel != claudeSetupModel || gotHost != "http://localhost:11434/" {
		t.Fatalf("Claude launch path=%q model=%q host=%q", gotPath, gotModel, gotHost)
	}
	if !strings.Contains(output.String(), claudeSetupModel) {
		t.Fatalf("launch status = %q, want model name", output.String())
	}
}

func TestAnthropicEnvironmentOverridesExistingCredentials(t *testing.T) {
	env := anthropicEnvironment([]string{
		"PATH=/bin",
		"ANTHROPIC_BASE_URL=https://api.anthropic.com",
		"ANTHROPIC_AUTH_TOKEN=old-token",
		"ANTHROPIC_API_KEY=old-key",
	}, "http://127.0.0.1:11434/")
	values := make(map[string][]string)
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		values[key] = append(values[key], value)
	}
	for key, expected := range map[string]string{
		"ANTHROPIC_BASE_URL":   "http://127.0.0.1:11434",
		"ANTHROPIC_AUTH_TOKEN": "ollama",
		"ANTHROPIC_API_KEY":    "",
	} {
		if len(values[key]) != 1 || values[key][0] != expected {
			t.Errorf("%s entries = %q, want exactly %q", key, values[key], expected)
		}
	}
}
