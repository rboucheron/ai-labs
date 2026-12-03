package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func loadSavedModel() string {
	path, err := configPath()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		legacyPath, legacyErr := legacyConfigPath()
		if legacyErr != nil {
			return ""
		}
		data, err = os.ReadFile(legacyPath)
		if err != nil {
			return ""
		}
	}
	return savedModel(data)
}

func savedModel(data []byte) string {
	var saved Config
	if err := json.Unmarshal(data, &saved); err != nil || strings.TrimSpace(saved.Model) == "" {
		return ""
	}
	return saved.Model
}

// SaveModel persists the default model in the user's scudo-ai configuration file.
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
	data, err := json.MarshalIndent(Config{Model: model}, "", "  ")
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
	return filepath.Join(home, ".config", "scudo-ai"), nil
}

func DataDirs() ([]string, error) {
	dir, err := DataDir()
	if err != nil {
		return nil, err
	}
	legacyDir, err := legacyDataDir()
	if err != nil {
		return nil, err
	}
	return []string{dir, legacyDir}, nil
}

func configPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func legacyDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "qcode"), nil
}

func legacyConfigPath() (string, error) {
	dir, err := legacyDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}
