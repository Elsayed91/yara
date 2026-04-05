package tasks

import (
	"os"
	"path/filepath"
	"testing"
)

// TestYamlGetConfig_TopLevelKeysNotSilentlyIgnored verifies that top-level
// config keys (engine, model, etc.) placed outside the config: block are
// either parsed correctly or produce a warning/error.
//
// Bug: top-level `engine: opencode` is silently ignored because the YAML
// struct only parses it under `config:`. Users get no feedback that their
// config is being ignored.
func TestYamlGetConfig_TopLevelEngineUnderConfig(t *testing.T) {
	// This is the CORRECT format — should work
	content := `
config:
  engine: opencode
  max_parallel: 5
tasks:
  - title: "Test task"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	src := NewYamlTaskSource(path)
	cfg, err := src.GetConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Engine != "opencode" {
		t.Errorf("Engine = %q, want %q", cfg.Engine, "opencode")
	}
	if cfg.MaxParallel != 5 {
		t.Errorf("MaxParallel = %d, want 5", cfg.MaxParallel)
	}
}

func TestYamlGetConfig_TopLevelEngineOutsideConfig(t *testing.T) {
	// This is the WRONG format that users might write — top-level engine
	// should either be recognized or produce a warning via returned config.
	content := `
engine: opencode
model: haiku
tasks:
  - title: "Test task"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	src := NewYamlTaskSource(path)
	cfg, err := src.GetConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// After the fix, top-level engine/model should be picked up when
	// there's no config: block.
	if cfg.Engine != "opencode" {
		t.Errorf("Top-level engine ignored: Engine = %q, want %q", cfg.Engine, "opencode")
	}
	if cfg.Model != "haiku" {
		t.Errorf("Top-level model ignored: Model = %q, want %q", cfg.Model, "haiku")
	}
}

func TestYamlGetConfig_ConfigBlockTakesPrecedenceOverTopLevel(t *testing.T) {
	// When both exist, config: block should win
	content := `
engine: opencode
config:
  engine: claude
tasks:
  - title: "Test task"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	src := NewYamlTaskSource(path)
	cfg, err := src.GetConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Engine != "claude" {
		t.Errorf("config: block should take precedence: Engine = %q, want %q", cfg.Engine, "claude")
	}
}
