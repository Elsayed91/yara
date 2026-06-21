package main

import (
	"os"
	"testing"

	"github.com/Elsayed91/yara/internal/cli"
	"github.com/Elsayed91/yara/internal/config"
)

// TestRunWithInit verifies that --init flag routes to init command.
func TestRunWithInit(t *testing.T) {
	tempDir := t.TempDir()
	oldWd, _ := os.Getwd()
	defer func() { _ = os.Chdir(oldWd) }()
	_ = os.Chdir(tempDir)

	result := &cli.ParseResult{
		InitMode: true,
		Options:  config.DefaultRuntimeOptions(),
	}

	err := run(result)
	if err != nil {
		t.Errorf("run() with InitMode failed: %v", err)
	}

	// Check that .yar directory was created
	if _, err := os.Stat(".yara"); os.IsNotExist(err) {
		t.Error(".yara directory was not created")
	}
}

// TestRunWithShowConfig verifies that --config flag routes to show config command.
func TestRunWithShowConfig(t *testing.T) {
	tempDir := t.TempDir()
	oldWd, _ := os.Getwd()
	defer func() { _ = os.Chdir(oldWd) }()
	_ = os.Chdir(tempDir)

	// Initialize first
	_ = os.MkdirAll(".yara", 0o755)
	configContent := `project:
  name: test
  language: go
  framework: ""
  description: ""
commands:
  test: "go test"
  lint: "go vet"
  build: "go build"
rules: []
boundaries: []
notifications:
  discord_webhook: ""
  slack_webhook: ""
  custom_webhook: ""
`
	_ = os.WriteFile(".yara/profile.yaml", []byte(configContent), 0o644)

	result := &cli.ParseResult{
		ShowConfig: true,
		Options:    config.DefaultRuntimeOptions(),
	}

	err := run(result)
	if err != nil {
		t.Errorf("run() with ShowConfig failed: %v", err)
	}
}

// TestRunWithAddRule verifies that --add-rule flag routes to add rule command.
func TestRunWithAddRule(t *testing.T) {
	tempDir := t.TempDir()
	oldWd, _ := os.Getwd()
	defer func() { _ = os.Chdir(oldWd) }()
	_ = os.Chdir(tempDir)

	// Initialize first
	_ = os.MkdirAll(".yara", 0o755)
	configContent := `project:
  name: test
  language: go
  framework: ""
  description: ""
commands:
  test: "go test"
  lint: "go vet"
  build: "go build"
rules: []
boundaries: []
notifications:
  discord_webhook: ""
  slack_webhook: ""
  custom_webhook: ""
`
	_ = os.WriteFile(".yara/profile.yaml", []byte(configContent), 0o644)

	result := &cli.ParseResult{
		AddRule: "Always write tests",
		Options: config.DefaultRuntimeOptions(),
	}

	err := run(result)
	if err != nil {
		t.Errorf("run() with AddRule failed: %v", err)
	}

	// Verify rule was added
	cfg := config.LoadProfile(tempDir)
	if len(cfg.Rules) == 0 {
		t.Error("Rule was not added to config")
	}
	if cfg.Rules[0] != "Always write tests" {
		t.Errorf("Expected rule 'Always write tests', got '%s'", cfg.Rules[0])
	}
}

// TestRunWithInvalidDirectory verifies error handling for invalid directory.
func TestRunWithInvalidDirectory(t *testing.T) {
	// SKIP: This test cannot run because RunLoop now calls os.Exit(1) directly
	// (matching yara's process.exit(1) behavior for parity). os.Exit terminates
	// the process immediately, so it cannot be caught by tests.
	// CLI behavior is validated by test-error-parity-final.sh instead.
	t.Skip("RunLoop calls os.Exit(1) for missing PRD files (yara parity) - use test-error-parity-final.sh to validate CLI behavior")

	// Save original working directory
	oldWd, _ := os.Getwd()
	defer func() { _ = os.Chdir(oldWd) }()

	// Try to change to a non-existent directory
	// This test validates that run() properly handles os.Getwd() errors
	// by checking the error path when the current directory is invalid

	result := &cli.ParseResult{
		InitMode: false,
		Options:  config.DefaultRuntimeOptions(),
	}

	// Create a temp directory, change to it, then delete it
	tempDir := t.TempDir()
	_ = os.Chdir(tempDir)
	// The temp directory will be cleaned up automatically,
	// but we're already in it, so os.Getwd() should still work
	// This test just verifies the structure is correct

	// In a real scenario where os.Getwd() fails, run() would return an error
	err := run(result)
	// This will fail because no PRD file exists, which is expected
	if err == nil {
		t.Error("Expected error for missing PRD file, got nil")
	}
}
