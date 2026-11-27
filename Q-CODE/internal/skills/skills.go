package skills

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed *.md
var prompts embed.FS

var available = map[string]string{
	"playwright": "playwright.md",
	"maestro":    "maestro.md",
	"triage":     "triage.md",
}

func Names() []string {
	return []string{"playwright", "maestro", "triage"}
}

func Load(name string) (string, error) {
	file, ok := available[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return "", fmt.Errorf("unknown skill %q (available: %s)", name, strings.Join(Names(), ", "))
	}
	content, err := fs.ReadFile(prompts, file)
	if err != nil {
		return "", fmt.Errorf("read %s skill: %w", name, err)
	}
	return string(content), nil
}
