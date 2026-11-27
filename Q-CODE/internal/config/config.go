package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultModel = "qwen3.5:4b"
	DefaultHost  = "http://127.0.0.1:11434"
)

type Config struct {
	Model string
	Host  string
}

func Load() Config {
	cfg := Config{Model: DefaultModel, Host: DefaultHost}
	if value := strings.TrimSpace(os.Getenv("QCODE_MODEL")); value != "" {
		cfg.Model = value
	}
	if value := strings.TrimSpace(os.Getenv("OLLAMA_HOST")); value != "" {
		cfg.Host = strings.TrimRight(value, "/")
	}
	return cfg
}

func DataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "qcode"), nil
}
