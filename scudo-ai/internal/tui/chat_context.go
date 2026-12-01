package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/tools"
)

const (
	defaultContextLimit = 4096
	warnContextRatio    = 0.70
	critContextRatio    = 0.90
)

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
		if raw, err := json.Marshal(tools.Definitions()); err == nil {
			chars += utf8.RuneCountInString(string(raw))
		}
	}
	tokens = (chars + 3) / 4
	return tokens, chars
}

func (m chatModel) renderContextIndicator() string {
	tokens, chars := m.estimatePayload()
	ratio := float64(tokens) / float64(defaultContextLimit)
	pct := int(ratio * 100)

	const barWidth = 10
	filled := min(barWidth, max(0, int(ratio*barWidth)))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
	info := fmt.Sprintf("[%s] ~%d/%d tok (%d%% · %d chars)", bar, tokens, defaultContextLimit, pct, chars)

	switch {
	case tokens >= defaultContextLimit:
		return errorStyle.Render(info + " · SATURATED (/clear)")
	case ratio >= critContextRatio:
		return errorStyle.Render(info + " · CRITIQUE (/clear)")
	case ratio >= warnContextRatio:
		return warningStyle.Render(info + " · HIGH")
	default:
		return mutedStyle.Render(info)
	}
}
