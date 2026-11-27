package config

import (
	"encoding/json"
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
	Model string `json:"model"`
	Host  string `json:"-"`
}

func Load() Config {
	cfg := Config{Model: DefaultModel, Host: DefaultHost}
	if path, err := configPath(); err == nil {
		if data, readErr := os.ReadFile(path); readErr == nil {
			var saved Config
			if json.Unmarshal(data, &saved) == nil && strings.TrimSpace(saved.Model) != "" {
				cfg.Model = saved.Model
			}
		}
	}
	if value := strings.TrimSpace(os.Getenv("QCODE_MODEL")); value != "" {
		cfg.Model = value
	}
	if value := strings.TrimSpace(os.Getenv("OLLAMA_HOST")); value != "" {
		cfg.Host = strings.TrimRight(value, "/")
	}
	return cfg
}

// SaveModel persists the default model in the user's Q-CODE configuration file.
func SaveModel(model string) error {
	model = strings.TrimSpace(model)
	if model == "" {
		return fmt.Errorf("model name cannot be empty")
	}
	dir, err := DataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create configuration directory: %w", err)
	}
	data, err := json.MarshalIndent(Config{Model:model}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode configuration: %w", err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
		return fmt.Errorf("save configuration: %w", err)
	}
	return nil
}

func DataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "qcode"), nil
}

func configPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}
