package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConstants(t *testing.T) {
	if YarDir != ".yara" {
		t.Errorf("YarDir = %q, want %q", YarDir, ".yara")
	}
	if ProfileFile != "profile.yaml" {
		t.Errorf("ProfileFile = %q, want %q", ProfileFile, "profile.yaml")
	}
}

func TestGetYarDir(t *testing.T) {
	dir, err := GetYarDir("/tmp/project")
	if err != nil {
		t.Fatalf("GetYarDir: %v", err)
	}
	want := filepath.Join("/tmp/project", ".yara")
	if dir != want {
		t.Errorf("GetYarDir = %q, want %q", dir, want)
	}
}

func TestGetYarDirDefaultsToWorkDir(t *testing.T) {
	dir, err := GetYarDir("")
	if err != nil {
		t.Fatalf("GetYarDir: %v", err)
	}
	cwd, _ := os.Getwd()
	want := filepath.Join(cwd, ".yara")
	if dir != want {
		t.Errorf("GetYarDir = %q, want %q", dir, want)
	}
}

func TestGetProfilePath(t *testing.T) {
	p, err := GetProfilePath("/tmp/project")
	if err != nil {
		t.Fatalf("GetProfilePath: %v", err)
	}
	want := filepath.Join("/tmp/project", ".yara", "profile.yaml")
	if p != want {
		t.Errorf("GetProfilePath = %q, want %q", p, want)
	}
}

func TestIsInitialized(t *testing.T) {
	t.Run("not initialized", func(t *testing.T) {
		dir := t.TempDir()
		ok, err := IsInitialized(dir)
		if err != nil {
			t.Fatalf("IsInitialized: %v", err)
		}
		if ok {
			t.Error("expected not initialized")
		}
	})

	t.Run("initialized", func(t *testing.T) {
		dir := t.TempDir()
		yarDir := filepath.Join(dir, ".yara")
		if err := os.MkdirAll(yarDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(yarDir, "profile.yaml"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		ok, err := IsInitialized(dir)
		if err != nil {
			t.Fatalf("IsInitialized: %v", err)
		}
		if !ok {
			t.Error("expected initialized")
		}
	})
}

func TestLoadConfigNoFile(t *testing.T) {
	dir := t.TempDir()
	cfg := LoadProfile(dir)
	if cfg != nil {
		t.Error("expected nil when no config file exists")
	}
}

func TestLoadConfigValidYAML(t *testing.T) {
	dir := t.TempDir()
	yarDir := filepath.Join(dir, ".yara")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}

	yaml := `project:
  name: "my-app"
  language: "go"
  framework: "cobra"
  description: "A CLI tool"
rules:
  - "use slog for logging"
  - "no panics"
boundaries:
  - ".env"
  - "vendor/"
notifications:
  discord_webhook: "https://discord.example.com"
`
	if err := os.WriteFile(filepath.Join(yarDir, "profile.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := LoadProfile(dir)
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}

	if cfg.Project.Name != "my-app" {
		t.Errorf("Project.Name = %q, want %q", cfg.Project.Name, "my-app")
	}
	if cfg.Project.Language != "go" {
		t.Errorf("Project.Language = %q, want %q", cfg.Project.Language, "go")
	}
	if cfg.Project.Framework != "cobra" {
		t.Errorf("Project.Framework = %q, want %q", cfg.Project.Framework, "cobra")
	}
	if len(cfg.Rules) != 2 {
		t.Fatalf("len(Rules) = %d, want 2", len(cfg.Rules))
	}
	if cfg.Rules[0] != "use slog for logging" {
		t.Errorf("Rules[0] = %q, want %q", cfg.Rules[0], "use slog for logging")
	}
	if len(cfg.Boundaries) != 2 {
		t.Fatalf("len(Boundaries) = %d, want 2", len(cfg.Boundaries))
	}
	if cfg.Boundaries[0] != ".env" {
		t.Errorf("Boundaries[0] = %q, want %q", cfg.Boundaries[0], ".env")
	}
	if cfg.Notifications.DiscordWebhook != "https://discord.example.com" {
		t.Errorf("DiscordWebhook = %q, want %q", cfg.Notifications.DiscordWebhook, "https://discord.example.com")
	}
}

func TestLoadConfigEmptyYAML(t *testing.T) {
	dir := t.TempDir()
	yarDir := filepath.Join(dir, ".yara")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yarDir, "profile.yaml"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := LoadProfile(dir)
	if cfg == nil {
		t.Fatal("expected non-nil config for empty YAML")
	}
	if cfg.Rules == nil {
		t.Error("Rules should be non-nil empty slice")
	}
	if len(cfg.Rules) != 0 {
		t.Errorf("len(Rules) = %d, want 0", len(cfg.Rules))
	}
	if cfg.Boundaries == nil {
		t.Error("Boundaries should be non-nil empty slice")
	}
	if len(cfg.Boundaries) != 0 {
		t.Errorf("len(Boundaries) = %d, want 0", len(cfg.Boundaries))
	}
}

func TestLoadConfigInvalidYAML(t *testing.T) {
	dir := t.TempDir()
	yarDir := filepath.Join(dir, ".yara")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yarDir, "profile.yaml"), []byte("{{invalid"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := LoadProfile(dir)
	if cfg == nil {
		t.Fatal("expected default config on parse error, got nil")
	}
	if cfg.Rules == nil {
		t.Error("default config Rules should be non-nil")
	}
}

func TestLoadConfigNullSlices(t *testing.T) {
	dir := t.TempDir()
	yarDir := filepath.Join(dir, ".yara")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// YAML with explicit null for rules and boundaries
	yaml := `project:
  name: test
rules: null
boundaries: null
`
	if err := os.WriteFile(filepath.Join(yarDir, "profile.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := LoadProfile(dir)
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}
	if cfg.Rules == nil {
		t.Error("null rules should become empty slice")
	}
	if cfg.Boundaries == nil {
		t.Error("null boundaries should become empty slice")
	}
}

func TestLoadRules(t *testing.T) {
	t.Run("no config", func(t *testing.T) {
		dir := t.TempDir()
		rules := LoadRules(dir)
		if rules == nil {
			t.Error("expected non-nil empty slice")
		}
		if len(rules) != 0 {
			t.Errorf("len(rules) = %d, want 0", len(rules))
		}
	})

	t.Run("with rules", func(t *testing.T) {
		dir := setupConfig(t, `rules: ["rule1", "rule2"]`)
		rules := LoadRules(dir)
		if len(rules) != 2 {
			t.Fatalf("len(rules) = %d, want 2", len(rules))
		}
		if rules[0] != "rule1" {
			t.Errorf("rules[0] = %q, want %q", rules[0], "rule1")
		}
	})
}

func TestLoadBoundaries(t *testing.T) {
	t.Run("no config", func(t *testing.T) {
		dir := t.TempDir()
		b := LoadBoundaries(dir)
		if b == nil {
			t.Error("expected non-nil empty slice")
		}
		if len(b) != 0 {
			t.Errorf("len(boundaries) = %d, want 0", len(b))
		}
	})

	t.Run("with boundaries", func(t *testing.T) {
		dir := setupConfig(t, `boundaries:
  - ".env"
  - "secrets/"`)
		b := LoadBoundaries(dir)
		if len(b) != 2 {
			t.Fatalf("len(boundaries) = %d, want 2", len(b))
		}
		if b[0] != ".env" {
			t.Errorf("boundaries[0] = %q, want %q", b[0], ".env")
		}
	})
}




// setupConfig creates a temp dir with a .yara/profile.yaml containing the given YAML content.
func setupConfig(t *testing.T, yaml string) string {
	t.Helper()
	dir := t.TempDir()
	yarDir := filepath.Join(dir, ".yara")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yarDir, "profile.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}
