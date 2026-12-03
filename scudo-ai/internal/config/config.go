package config

import (
	"os"
	"strings"
)

const (
	DefaultModel   = "qwen3.5:4b"
	DefaultHost    = "http://127.0.0.1:11434"
	ModelEnv       = "SCUDO_AI_MODEL"
	legacyModelEnv = "QCODE_MODEL"
)

type Config struct {
	Model string `json:"model"`
	Host  string `json:"-"`
}

func Load() Config {
	cfg := Config{Model: DefaultModel, Host: DefaultHost}
	if model := loadSavedModel(); model != "" {
		cfg.Model = model
	}
	if value := ModelEnvironmentValue(); value != "" {
		cfg.Model = value
	}
	if value := strings.TrimSpace(os.Getenv("OLLAMA_HOST")); value != "" {
		cfg.Host = strings.TrimRight(value, "/")
	}
	return cfg
}

func ModelEnvironmentValue() string {
	if value := strings.TrimSpace(os.Getenv(ModelEnv)); value != "" {
		return value
	}
	return strings.TrimSpace(os.Getenv(legacyModelEnv))
}
