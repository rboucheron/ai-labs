package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveModelPersistsDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(ModelEnv, "")
	t.Setenv(legacyModelEnv, "")
	t.Setenv("OLLAMA_HOST", "")

	if err := SaveModel("qwen3:4b"); err != nil {
		t.Fatalf("SaveModel: %v", err)
	}
	cfg := Load()
	if cfg.Model != "qwen3:4b" {
		t.Fatalf("expected persisted model qwen3:4b, got %q", cfg.Model)
	}
	info, err := os.Stat(filepath.Join(home, ".config", "scudo-ai", "config.json"))
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected config permissions 0600, got %o", info.Mode().Perm())
	}
}

func TestEnvironmentOverridesPersistedModel(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(ModelEnv, "")
	t.Setenv(legacyModelEnv, "")
	if err := SaveModel("qwen3:4b"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(ModelEnv, "qwen3.5:4b")
	if got := Load().Model; got != "qwen3.5:4b" {
		t.Fatalf("expected environment override, got %q", got)
	}
}

func TestLoadReadsLegacyConfigAndEnvironment(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(ModelEnv, "")
	t.Setenv(legacyModelEnv, "")
	legacyDir := filepath.Join(home, ".config", "qcode")
	if err := os.MkdirAll(legacyDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), []byte(`{"model":"qwen3:4b"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := Load().Model; got != "qwen3:4b" {
		t.Fatalf("expected legacy config model, got %q", got)
	}
	t.Setenv(legacyModelEnv, "qwen3.5:4b")
	if got := Load().Model; got != "qwen3.5:4b" {
		t.Fatalf("expected legacy environment override, got %q", got)
	}
	t.Setenv(ModelEnv, "gemma3:4b")
	if got := Load().Model; got != "gemma3:4b" {
		t.Fatalf("expected new environment variable to take precedence, got %q", got)
	}
}

func TestSaveHostPersistsWithoutOverwritingModel(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(ModelEnv, "")
	t.Setenv(legacyModelEnv, "")
	t.Setenv("OLLAMA_HOST", "")
	if err := SaveModel("custom-model"); err != nil { t.Fatal(err) }
	if err := SaveHost("https://ollama.example.com"); err != nil { t.Fatal(err) }
	cfg := Load()
	if cfg.Model != "custom-model" { t.Fatalf("model was overwritten: %q", cfg.Model) }
	if cfg.Host != "https://ollama.example.com" { t.Fatalf("host = %q", cfg.Host) }
}

func TestSaveModelPreservesConfiguredHost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(ModelEnv, "")
	t.Setenv(legacyModelEnv, "")
	t.Setenv("OLLAMA_HOST", "")
	if err := SaveHost("http://localhost:11435"); err != nil { t.Fatal(err) }
	if err := SaveModel("custom-model"); err != nil { t.Fatal(err) }
	if got := Load().Host; got != "http://localhost:11435" { t.Fatalf("host was overwritten: %q", got) }
}
