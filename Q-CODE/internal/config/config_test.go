package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveModelPersistsDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("QCODE_MODEL", "")
	t.Setenv("OLLAMA_HOST", "")

	if err := SaveModel("qwen3:4b"); err != nil {
		t.Fatalf("SaveModel: %v", err)
	}
	cfg := Load()
	if cfg.Model != "qwen3:4b" {
		t.Fatalf("expected persisted model qwen3:4b, got %q", cfg.Model)
	}
	info, err := os.Stat(filepath.Join(home, ".config", "qcode", "config.json"))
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
	t.Setenv("QCODE_MODEL", "")
	if err := SaveModel("qwen3:4b"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QCODE_MODEL", "qwen3.5:4b")
	if got := Load().Model; got != "qwen3.5:4b" {
		t.Fatalf("expected environment override, got %q", got)
	}
}
