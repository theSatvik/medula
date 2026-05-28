package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCreatesDefaultConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.App != "codex" {
		t.Fatalf("default app = %q, want codex", cfg.App)
	}
	if _, err := os.Stat(Path()); err != nil {
		t.Fatalf("config file was not created: %v", err)
	}
}

func TestSaveAndLoadConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cfg := &Config{App: "claude"}
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.App != "claude" {
		t.Fatalf("loaded app = %q, want claude", loaded.App)
	}
}

func TestLoadBackfillsMissingApp(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(Dir(), 0755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(Dir(), "config.json"), []byte(`{}`), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.App != "codex" {
		t.Fatalf("backfilled app = %q, want codex", cfg.App)
	}
}
