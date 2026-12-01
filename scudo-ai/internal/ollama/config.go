package ollama

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	minTokens            = 512
	maxTokens            = 32768
	defaultOllamaContext = 4096
)

// SetOllamaTokens updates the Ollama context window limit on macOS and restarts the app.
func SetTokens(tokens int) error {
	if tokens < minTokens || tokens > maxTokens {
		return fmt.Errorf("token limit %d out of safe bounds (%d - %d) for 16GB RAM", tokens, minTokens, maxTokens)
	}

	cmd := exec.Command("launchctl", "setenv", "OLLAMA_CONTEXT_LENGTH", strconv.Itoa(tokens))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to set env var via launchctl: %w (%s)", err, string(out))
	}

	_ = exec.Command("osascript", "-e", `quit app "Ollama"`).Run()
	time.Sleep(1500 * time.Millisecond)

	if err := exec.Command("open", "-a", "Ollama").Start(); err != nil {
		return fmt.Errorf("failed to restart Ollama: %w", err)
	}

	return nil
}

func GetMaxTokens(ctx context.Context) (int, error) {
	cmd := exec.CommandContext(ctx, "launchctl", "getenv", "OLLAMA_CONTEXT_LENGTH")
	out, err := cmd.Output()
	if err != nil {
		return defaultOllamaContext, nil
	}

	raw := strings.TrimSpace(string(out))
	if raw == "" {
		return defaultOllamaContext, nil
	}

	tokens, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid OLLAMA_CONTEXT_LENGTH value %q: %w", raw, err)
	}

	return tokens, nil
}
