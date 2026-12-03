package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/tools"
)

const (
	defaultContextLimit = 4096
	warnContextRatio    = 0.70
	critContextRatio    = 0.90
)

func resolveContextLimit() int {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	limit, err := ollama.GetMaxTokens(ctx)
	if err != nil || limit <= 0 {
		return defaultContextLimit
	}
	return limit
}

func (m chatModel) estimatePayload() (tokens int, chars int) {
	for _, msg := range m.history {
		chars += utf8.RuneCountInString(msg.Role) + utf8.RuneCountInString(msg.Content) + 12
		if len(msg.ToolCalls) > 0 {
			if raw, err := json.Marshal(msg.ToolCalls); err == nil {
				chars += utf8.RuneCountInString(string(raw))
			}
		}
	}
	if trimmed := strings.TrimSpace(m.input); trimmed != "" {
		effective := trimmed
		if strings.Contains(trimmed, "@") {
			effective, _, _ = m.resolveMentions(trimmed)
		}
		chars += utf8.RuneCountInString("user") + utf8.RuneCountInString(effective) + 12
	}
	if m.supportsTools {
		if raw, err := json.Marshal(m.toolDefinitions()); err == nil {
			chars += utf8.RuneCountInString(string(raw))
		}
	}
	tokens = (chars + 3) / 4
	return tokens, chars
}

func (m chatModel) toolDefinitions() []ollama.Tool {
	if m.orchestrator {
		return tools.OrchestratorDefinitions()
	}
	if m.supportsTools {
		return tools.Definitions()
	}
	return nil
}

func (m chatModel) renderContextIndicator() string {
	limit := m.maxTokens
	if limit <= 0 {
		limit = defaultContextLimit
	}

	tokens, chars := m.estimatePayload()
	ratio := float64(tokens) / float64(limit)
	pct := int(ratio * 100)

	const barWidth = 10
	filled := min(barWidth, max(0, int(ratio*barWidth)))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
	info := fmt.Sprintf("[%s] ~%d/%d tok (%d%% · %d chars)", bar, tokens, limit, pct, chars)

	switch {
	case tokens >= limit:
		return errorStyle.Render(info + " · SATURATED (/clear)")
	case ratio >= critContextRatio:
		return errorStyle.Render(info + " · CRITIQUE (/clear)")
	case ratio >= warnContextRatio:
		return warningStyle.Render(info + " · HIGH")
	default:
		return mutedStyle.Render(info)
	}
}
