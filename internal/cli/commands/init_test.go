package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain redirects HOME to a temp dir for the whole package so no test here
// writes the developer's real ~/.yara/yara.db. RunInit's trackProject resolves
// the dashboard DB via HOME, so without this `go test ./...` registers phantom
// temp-dir projects in the real dashboard.
func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "yara-cmd-test-home")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("HOME", tmp)
	code := m.Run()
	_ = os.RemoveAll(tmp)
	os.Exit(code)
}

// isolateHome points HOME at a fresh temp dir for a single test.
func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func TestRunInitTracksProjectUnderIsolatedHome(t *testing.T) {
	home := isolateHome(t)
	if err := RunInit(t.TempDir()); err != nil {
		t.Fatalf("RunInit: %v", err)
	}
	// Proves trackProject resolves the DB via HOME — so isolating HOME in tests
	// actually protects the real ~/.yara. If GetDBPath stops honoring HOME, this fails.
	db := filepath.Join(home, ".yara", "yara.db")
	if _, err := os.Stat(db); err != nil {
		t.Fatalf("expected dashboard DB under redirected HOME, got: %v", err)
	}
}

func TestRunInit(t *testing.T) {
	dir := t.TempDir()

	// Create a go.mod so DetectProject finds Go
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RunInit(dir); err != nil {
		t.Fatalf("RunInit: %v", err)
	}

	// Check .yara directory was created
	yarDir := filepath.Join(dir, ".yara")
	info, err := os.Stat(yarDir)
	if err != nil {
		t.Fatalf(".yara directory not created: %v", err)
	}
	if !info.IsDir() {
		t.Fatal(".yara should be a directory")
	}

	// Check profile.yaml exists
	configPath := filepath.Join(yarDir, "profile.yaml")
	if _, err := os.Stat(configPath); err != nil {
		t.Errorf("profile.yaml not created: %v", err)
	}

}

func TestRunInitEmptyWorkDir(t *testing.T) {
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

	// RunInit with empty workDir should use current directory
	if err := RunInit(""); err != nil {
		t.Fatalf("RunInit: %v", err)
	}

	// Check .yara directory was created in current directory
	yarDir := filepath.Join(dir, ".yara")
	if _, err := os.Stat(yarDir); err != nil {
		t.Fatalf(".yara directory not created: %v", err)
	}
}

func TestRunInitAlreadyInitialized(t *testing.T) {
	dir := t.TempDir()

	// Initialize once
	if err := RunInit(dir); err != nil {
		t.Fatalf("first RunInit: %v", err)
	}

	// Initialize again should not error, but should warn
	if err := RunInit(dir); err != nil {
		t.Errorf("second RunInit should not error: %v", err)
	}

	// The function should return nil when already initialized
	// (matches TypeScript behavior)
}

func TestRunInitCreatesConfigFile(t *testing.T) {
	dir := t.TempDir()

	// Create package.json to test detection
	packageJSON := `{
		"name": "test-project",
		"scripts": {
			"test": "jest",
			"lint": "eslint ."
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(packageJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RunInit(dir); err != nil {
		t.Fatal(err)
	}

	configPath := filepath.Join(dir, ".yara", "profile.yaml")
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("profile.yaml not created: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, "# Yara Profile") {
		t.Error("profile.yaml missing header")
	}
	if !strings.Contains(content, `name: "test-project"`) {
		t.Error("profile.yaml missing detected project name")
	}
}

func TestRunInitInvalidWorkDir(t *testing.T) {
	// Try to initialize in a directory that doesn't exist
	err := RunInit("/nonexistent/directory/that/should/not/exist")
	if err == nil {
		t.Error("expected error for nonexistent directory")
	}
}
