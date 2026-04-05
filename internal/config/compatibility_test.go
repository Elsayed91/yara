package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sampleYaraConfig is an actual yara-generated config file.
const sampleYaraConfig = `# Yara Configuration
# https://github.com/Elsayed91/yara

# Project info (auto-detected, edit if needed)
project:
  name: "test-project"
  language: "TypeScript"
  framework: "Next.js"
  description: ""  # Add a brief description

# Rules - instructions the AI MUST follow
# These are injected into every prompt
rules:
  # Examples:
  # - "Always use TypeScript strict mode"
  # - "Follow the error handling pattern in src/utils/errors.ts"
  # - "All API endpoints must have input validation with Zod"
  # - "Use server actions instead of API routes in Next.js"
  #
  # Skills/playbooks (optional):
  # - "Before coding, read and follow any relevant skill/playbook docs under .opencode/skills, .claude/skills, or .github/skills."

# Boundaries - files/folders the AI should not modify
boundaries:
  # Examples:
  # - "src/legacy/**"
  # - "migrations/**"
  # - "*.lock"
`

// TestYaraConfigCompatibility verifies that yar can read yara-generated configs
func TestYaraConfigCompatibility(t *testing.T) {
	// Create temp directory with a yara-style config
	tempDir := t.TempDir()
	yarDir := filepath.Join(tempDir, ".yara")
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		t.Fatalf("failed to create .yara directory: %v", err)
	}

	// Write yara-style config
	yarConfigPath := filepath.Join(yarDir, "profile.yaml")
	if err := os.WriteFile(yarConfigPath, []byte(sampleYaraConfig), 0o644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	// Try to load the config with yara's loader
	cfg := LoadProfile(tempDir)
	if cfg == nil {
		t.Fatal("yara failed to parse yara-generated config")
	}

	// Verify basic structure is present
	if cfg.Project.Name != "test-project" {
		t.Errorf("expected project name 'test-project', got '%s'", cfg.Project.Name)
	}
	if cfg.Project.Language != "TypeScript" {
		t.Errorf("expected language 'TypeScript', got '%s'", cfg.Project.Language)
	}
	if cfg.Project.Framework != "Next.js" {
		t.Errorf("expected framework 'Next.js', got '%s'", cfg.Project.Framework)
	}

	// Verify rules is a slice (may be empty)
	if cfg.Rules == nil {
		t.Error("rules should be initialized as empty slice, not nil")
	}

	// Verify boundaries structure exists
	if cfg.Boundaries == nil {
		t.Error("boundaries should be initialized as empty slice, not nil")
	}

	// Verify notifications structure exists (empty values are ok)
	_ = cfg.Notifications.DiscordWebhook
	_ = cfg.Notifications.SlackWebhook
	_ = cfg.Notifications.CustomWebhook
}

// TestYaraOutputConfigCompatibility verifies that yar-generated configs match yara's schema
func TestYaraOutputConfigCompatibility(t *testing.T) {
	// Create temp directory for yara init
	yarTempDir := t.TempDir()

	// Run yara init (use InitConfig directly)
	_, err := InitConfig(yarTempDir)
	if err != nil {
		t.Fatalf("yara InitConfig failed: %v", err)
	}

	// Verify yara created its config
	yarConfigPath := filepath.Join(yarTempDir, ".yara", "profile.yaml")
	if _, err := os.Stat(yarConfigPath); err != nil {
		t.Fatalf("yara did not create config file: %v", err)
	}

	// Read yar config and verify it has all required fields
	cfg := LoadProfile(yarTempDir)
	if cfg == nil {
		t.Fatal("failed to load yara-generated config")
	}

	// Verify all yara schema fields are present
	// Project
	_ = cfg.Project.Name
	_ = cfg.Project.Language
	_ = cfg.Project.Framework
	_ = cfg.Project.Description

	// Rules (must be slice, not nil)
	if cfg.Rules == nil {
		t.Error("rules must be initialized as empty slice for yara compatibility")
	}

	// Boundaries (must be slice, not nil)
	if cfg.Boundaries == nil {
		t.Error("boundaries must be initialized as empty slice for yara compatibility")
	}

	// Notifications (yara expects these fields with snake_case)
	_ = cfg.Notifications.DiscordWebhook
	_ = cfg.Notifications.SlackWebhook
	_ = cfg.Notifications.CustomWebhook

	// Read the raw YAML content to verify field names
	yarConfigData, err := os.ReadFile(yarConfigPath)
	if err != nil {
		t.Fatalf("failed to read yara config: %v", err)
	}

	content := string(yarConfigData)

	// Verify boundaries is a flat list (not nested under never_touch)
	if strings.Contains(content, "never_touch:") {
		t.Error("config should use flat 'boundaries:' list, not nested 'never_touch:'")
	}
}

// TestConfigRoundTrip verifies configs maintain structure through load/save cycles
func TestConfigRoundTrip(t *testing.T) {
	tempDir := t.TempDir()

	// Initialize config
	_, err := InitConfig(tempDir)
	if err != nil {
		t.Fatalf("InitConfig failed: %v", err)
	}

	// Load config
	cfg1 := LoadProfile(tempDir)
	if cfg1 == nil {
		t.Fatal("failed to load initial config")
	}

	// Add a rule
	if err := AddRule("Test rule", tempDir); err != nil {
		t.Fatalf("AddRule failed: %v", err)
	}

	// Load again
	cfg2 := LoadProfile(tempDir)
	if cfg2 == nil {
		t.Fatal("failed to load config after adding rule")
	}

	// Verify rule was added
	if len(cfg2.Rules) != 1 {
		t.Errorf("expected 1 rule, got %d", len(cfg2.Rules))
	}
	if len(cfg2.Rules) > 0 && cfg2.Rules[0] != "Test rule" {
		t.Errorf("expected rule 'Test rule', got '%s'", cfg2.Rules[0])
	}

	// Verify other fields remain intact
	if cfg2.Project.Name != cfg1.Project.Name {
		t.Error("project name changed after adding rule")
	}
	if cfg2.Project.Language != cfg1.Project.Language {
		t.Error("project language changed after adding rule")
	}
}
