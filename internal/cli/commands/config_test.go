package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Elsayed91/yara/internal/config"
)

func TestShowConfig(t *testing.T) {
	dir := t.TempDir()

	// Initialize first
	if err := RunInit(dir); err != nil {
		t.Fatal(err)
	}

	// ShowConfig should succeed
	if err := ShowConfig(dir); err != nil {
		t.Errorf("ShowConfig: %v", err)
	}
}

func TestShowConfigNotInitialized(t *testing.T) {
	dir := t.TempDir()

	// ShowConfig should return nil (not error) when not initialized
	// and print a warning message
	if err := ShowConfig(dir); err != nil {
		t.Errorf("ShowConfig should not error when not initialized: %v", err)
	}
}

func TestShowConfigEmptyWorkDir(t *testing.T) {
	// Save current directory
	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(originalDir) }()

	// Create temp dir and cd into it
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	// Initialize
	if err := RunInit(""); err != nil {
		t.Fatal(err)
	}

	// ShowConfig with empty workDir should use current directory
	if err := ShowConfig(""); err != nil {
		t.Errorf("ShowConfig: %v", err)
	}
}

func TestShowConfigWithCustomValues(t *testing.T) {
	dir := t.TempDir()

	// Create a custom config
	yarDir := filepath.Join(dir, ".yara")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}

	configContent := `# Yara Configuration
project:
  name: "test-project"
  language: "Go"
  framework: "Echo"
  description: "A test project"

commands:
  test: "go test ./..."
  lint: "golangci-lint run"
  build: "go build"

rules:
  - "Use strict error handling"
  - "Follow Go conventions"

boundaries:
    - "legacy/**"
    - "vendor/**"
`

	configPath := filepath.Join(yarDir, "profile.yaml")
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// ShowConfig should display all these values
	if err := ShowConfig(dir); err != nil {
		t.Errorf("ShowConfig: %v", err)
	}

	// Verify config was loaded correctly
	cfg := config.LoadProfile(dir)
	if cfg == nil {
		t.Fatal("config should not be nil")
	}

	if cfg.Project.Name != "test-project" {
		t.Errorf("project.name = %q, want %q", cfg.Project.Name, "test-project")
	}
	if len(cfg.Rules) != 2 {
		t.Errorf("len(rules) = %d, want 2", len(cfg.Rules))
	}
	if len(cfg.Boundaries) != 2 {
		t.Errorf("len(boundaries) = %d, want 2", len(cfg.Boundaries))
	}
}

func TestShowConfigFailedLoad(t *testing.T) {
	dir := t.TempDir()

	// Create .yar directory with invalid config
	yarDir := filepath.Join(dir, ".yara")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}

	configPath := filepath.Join(yarDir, "profile.yaml")
	// Write invalid YAML
	if err := os.WriteFile(configPath, []byte("invalid: yaml: content:\n  - bad\n  bad"), 0o644); err != nil {
		t.Fatal(err)
	}

	// ShowConfig should handle this gracefully (the config loader will return a default config)
	if err := ShowConfig(dir); err != nil {
		t.Errorf("ShowConfig should handle invalid config gracefully: %v", err)
	}
}

func TestAddRuleCommand(t *testing.T) {
	dir := t.TempDir()

	// Initialize first
	if err := RunInit(dir); err != nil {
		t.Fatal(err)
	}

	// Add a rule
	rule := "Always use TypeScript strict mode"
	if err := AddRuleCommand(rule, dir); err != nil {
		t.Errorf("AddRuleCommand: %v", err)
	}

	// Verify the rule was added
	cfg := config.LoadProfile(dir)
	if cfg == nil {
		t.Fatal("config should not be nil")
	}

	if len(cfg.Rules) != 1 {
		t.Fatalf("len(rules) = %d, want 1", len(cfg.Rules))
	}

	if cfg.Rules[0] != rule {
		t.Errorf("rules[0] = %q, want %q", cfg.Rules[0], rule)
	}
}

func TestAddRuleCommandMultiple(t *testing.T) {
	dir := t.TempDir()

	// Initialize first
	if err := RunInit(dir); err != nil {
		t.Fatal(err)
	}

	// Add multiple rules
	rules := []string{
		"Use strict error handling",
		"Follow Go conventions",
		"Write unit tests",
	}

	for _, rule := range rules {
		if err := AddRuleCommand(rule, dir); err != nil {
			t.Errorf("AddRuleCommand(%q): %v", rule, err)
		}
	}

	// Verify all rules were added
	cfg := config.LoadProfile(dir)
	if cfg == nil {
		t.Fatal("config should not be nil")
	}

	if len(cfg.Rules) != len(rules) {
		t.Fatalf("len(rules) = %d, want %d", len(cfg.Rules), len(rules))
	}

	for i, rule := range rules {
		if cfg.Rules[i] != rule {
			t.Errorf("rules[%d] = %q, want %q", i, cfg.Rules[i], rule)
		}
	}
}

func TestAddRuleCommandNotInitialized(t *testing.T) {
	dir := t.TempDir()

	// AddRuleCommand should return nil (not error) when not initialized
	// and print an error message
	if err := AddRuleCommand("some rule", dir); err != nil {
		t.Errorf("AddRuleCommand should not error when not initialized: %v", err)
	}

	// Verify no config was created
	configPath := filepath.Join(dir, ".yara", "profile.yaml")
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Error("config should not be created when not initialized")
	}
}

func TestAddRuleCommandEmptyWorkDir(t *testing.T) {
	// Save current directory
	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(originalDir) }()

	// Create temp dir and cd into it
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	// Initialize
	if err := RunInit(""); err != nil {
		t.Fatal(err)
	}

	// AddRuleCommand with empty workDir should use current directory
	rule := "Test rule"
	if err := AddRuleCommand(rule, ""); err != nil {
		t.Errorf("AddRuleCommand: %v", err)
	}

	// Verify the rule was added to current directory's config
	cfg := config.LoadProfile("")
	if cfg == nil {
		t.Fatal("config should not be nil")
	}

	if len(cfg.Rules) != 1 || cfg.Rules[0] != rule {
		t.Errorf("rule not added correctly")
	}
}

func TestAddRuleCommandPreservesExistingConfig(t *testing.T) {
	dir := t.TempDir()

	// Create a custom config with existing values
	yarDir := filepath.Join(dir, ".yara")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatal(err)
	}

	configContent := `project:
  name: "existing-project"
  language: "Go"
  framework: "Gin"
  description: "Existing description"

commands:
  test: "go test"
  lint: "golangci-lint run"
  build: "go build"

rules:
  - "Existing rule"

boundaries:
    - "legacy/**"
`

	configPath := filepath.Join(yarDir, "profile.yaml")
	if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// Add a new rule
	newRule := "New rule added"
	if err := AddRuleCommand(newRule, dir); err != nil {
		t.Errorf("AddRuleCommand: %v", err)
	}

	// Read the config file directly to check formatting
	updatedContent, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}

	content := string(updatedContent)

	// Verify existing values are preserved
	if !strings.Contains(content, `name: existing-project`) {
		t.Error("project name should be preserved")
	}
	if !strings.Contains(content, `framework: Gin`) {
		t.Error("framework should be preserved")
	}
	if !strings.Contains(content, `- Existing rule`) {
		t.Error("existing rule should be preserved")
	}
	if !strings.Contains(content, `- New rule added`) {
		t.Error("new rule should be added")
	}
	if !strings.Contains(content, `- legacy/**`) {
		t.Error("boundaries should be preserved")
	}
}
