package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEscapeYaml(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"hello", "hello"},
		{`say "hi"`, `say \"hi\"`},
		{"", ""},
		{`""`, `\"\"`},
	}
	for _, tc := range tests {
		got := escapeYaml(tc.in)
		if got != tc.want {
			t.Errorf("escapeYaml(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestOrDefault(t *testing.T) {
	if got := orDefault("Go", "Unknown"); got != "Go" {
		t.Errorf("orDefault(\"Go\", \"Unknown\") = %q, want %q", got, "Go")
	}
	if got := orDefault("", "Unknown"); got != "Unknown" {
		t.Errorf("orDefault(\"\", \"Unknown\") = %q, want %q", got, "Unknown")
	}
}

func TestCreateConfigContent(t *testing.T) {
	detected := DetectedProject{
		Name:      "my-app",
		Language:  "Go",
		Framework: "",
		TestCmd:   "go test ./...",
		LintCmd:   "golangci-lint run",
		BuildCmd:  "",
	}

	content := createProfileContent(detected)

	// Check key parts of the generated content
	if !strings.Contains(content, `name: "my-app"`) {
		t.Error("expected content to contain project name")
	}
	if !strings.Contains(content, `language: "Go"`) {
		t.Error("expected content to contain language")
	}
	if !strings.Contains(content, "# Yara Profile") {
		t.Error("expected content to start with Yara Configuration header")
	}
}

func TestCreateConfigContentDefaultLanguage(t *testing.T) {
	detected := DetectedProject{Name: "test"}
	content := createProfileContent(detected)

	if !strings.Contains(content, `language: "Unknown"`) {
		t.Error("expected empty language to default to Unknown")
	}
}

func TestCreateConfigContentEscaping(t *testing.T) {
	detected := DetectedProject{Name: `my "app"`}
	content := createProfileContent(detected)

	if !strings.Contains(content, `name: "my \"app\""`) {
		t.Errorf("expected escaped name, got content:\n%s", content)
	}
}

func TestInitConfig(t *testing.T) {
	dir := t.TempDir()
	// Create a go.mod so DetectProject finds Go
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	detected, err := InitConfig(dir)
	if err != nil {
		t.Fatalf("InitConfig: %v", err)
	}

	if detected.Language != "Go" {
		t.Errorf("detected.Language = %q, want %q", detected.Language, "Go")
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

	// Check profile.yaml was created with correct content
	configData, err := os.ReadFile(filepath.Join(yarDir, "profile.yaml"))
	if err != nil {
		t.Fatalf("profile.yaml not created: %v", err)
	}
	configStr := string(configData)
	if !strings.Contains(configStr, "# Yara Profile") {
		t.Error("profile.yaml missing header")
	}
	if !strings.Contains(configStr, `language: "Go"`) {
		t.Error("profile.yaml missing detected language")
	}

}

func TestInitConfigCreatesDirectory(t *testing.T) {
	dir := t.TempDir()

	_, err := InitConfig(dir)
	if err != nil {
		t.Fatalf("InitConfig: %v", err)
	}

	// .yara should exist
	if _, err := os.Stat(filepath.Join(dir, ".yara")); err != nil {
		t.Errorf(".yara directory not created: %v", err)
	}
}

func TestInitConfigIdempotent(t *testing.T) {
	dir := t.TempDir()

	// Init twice should succeed
	if _, err := InitConfig(dir); err != nil {
		t.Fatalf("first InitConfig: %v", err)
	}
	if _, err := InitConfig(dir); err != nil {
		t.Fatalf("second InitConfig: %v", err)
	}
}

func TestAddRule(t *testing.T) {
	dir := t.TempDir()

	// Init first
	if _, err := InitConfig(dir); err != nil {
		t.Fatal(err)
	}

	// Add a rule
	if err := AddRule("always use slog", dir); err != nil {
		t.Fatalf("AddRule: %v", err)
	}

	// Verify the rule was added
	cfg := LoadProfile(dir)
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}
	if !slices.Contains(cfg.Rules, "always use slog") {
		t.Errorf("rule not found in config, rules = %v", cfg.Rules)
	}
}

func TestAddRuleMultiple(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitConfig(dir); err != nil {
		t.Fatal(err)
	}

	if err := AddRule("rule1", dir); err != nil {
		t.Fatal(err)
	}
	if err := AddRule("rule2", dir); err != nil {
		t.Fatal(err)
	}

	cfg := LoadProfile(dir)
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}

	// Both rules should exist
	if len(cfg.Rules) < 2 {
		t.Fatalf("expected at least 2 rules, got %d: %v", len(cfg.Rules), cfg.Rules)
	}

	if !slices.Contains(cfg.Rules, "rule1") || !slices.Contains(cfg.Rules, "rule2") {
		t.Errorf("missing rules, got %v", cfg.Rules)
	}
}

func TestAddRuleNoConfig(t *testing.T) {
	dir := t.TempDir()

	err := AddRule("some rule", dir)
	if err == nil {
		t.Fatal("expected error when no config exists")
	}
	if !strings.Contains(err.Error(), "no profile found") {
		t.Errorf("error = %q, want to contain 'no profile found'", err.Error())
	}
}

