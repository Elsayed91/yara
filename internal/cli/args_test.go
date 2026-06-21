package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/version"
)

func TestCreateCommand(t *testing.T) {
	cmd := CreateCommand()

	if cmd.Use != "yara [task]" {
		t.Errorf("Expected Use to be 'yara [task]', got %s", cmd.Use)
	}

	if cmd.Version != version.VERSION {
		t.Errorf("Expected Version to be %s, got %s", version.VERSION, cmd.Version)
	}

	// Verify key flags exist
	flags := []string{
		"init", "config", "add-rule", "claude", "ccs", "opencode",
		"cursor", "codex", "qwen", "droid", "copilot", "gemini",
		"dry-run", "max-iterations", "max-retries", "retry-delay",
		"parallel", "max-parallel", "branch-per-task",
		"base-branch", "create-pr", "draft-pr",
		"github", "github-label", "sync-issue", "no-commit",
		"browser", "no-browser", "model", "sonnet", "no-merge", "verbose", "tasks",
	}

	for _, flagName := range flags {
		if cmd.Flags().Lookup(flagName) == nil {
			t.Errorf("Expected flag --%s to be defined", flagName)
		}
	}
}

func TestParseArgs_DefaultValues(t *testing.T) {
	result, err := ParseArgs([]string{})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	opts := result.Options

	// Check defaults match TypeScript DEFAULT_OPTIONS
	if opts.AIEngine != "claude" {
		t.Errorf("Expected AIEngine to be 'claude', got %s", opts.AIEngine)
	}
	if opts.DryRun != false {
		t.Errorf("Expected DryRun to be false, got %v", opts.DryRun)
	}
	if opts.MaxIterations != 0 {
		t.Errorf("Expected MaxIterations to be 0, got %d", opts.MaxIterations)
	}
	if opts.MaxRetries != 3 {
		t.Errorf("Expected MaxRetries to be 3, got %d", opts.MaxRetries)
	}
	if opts.RetryDelay != 5 {
		t.Errorf("Expected RetryDelay to be 5, got %d", opts.RetryDelay)
	}
	if opts.QuotaWait != true {
		t.Errorf("Expected QuotaWait to default to true, got %v", opts.QuotaWait)
	}
	if opts.Verbose != false {
		t.Errorf("Expected Verbose to be false, got %v", opts.Verbose)
	}
	if opts.MaxParallel != 3 {
		t.Errorf("Expected MaxParallel to be 3, got %d", opts.MaxParallel)
	}
	if opts.TaskFile != "" {
		t.Errorf("Expected TaskFile to be empty (default), got %s", opts.TaskFile)
	}
	if opts.AutoCommit != true {
		t.Errorf("Expected AutoCommit to be true, got %v", opts.AutoCommit)
	}
	if opts.BrowserEnabled != config.BrowserModeAuto {
		t.Errorf("Expected BrowserEnabled to be 'auto', got %s", opts.BrowserEnabled)
	}
}

func TestParseArgs_QuotaWaitDisable(t *testing.T) {
	result, err := ParseArgs([]string{"--quota-wait=false"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}
	if result.Options.QuotaWait != false {
		t.Errorf("Expected QuotaWait to be false with --quota-wait=false, got %v", result.Options.QuotaWait)
	}
}

func TestParseArgs_TaskArgument(t *testing.T) {
	result, err := ParseArgs([]string{"fix the bug"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Task != "fix the bug" {
		t.Errorf("Expected Task to be 'fix the bug', got %s", result.Task)
	}
}

func TestParseArgs_InitMode(t *testing.T) {
	result, err := ParseArgs([]string{"--init"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if !result.InitMode {
		t.Errorf("Expected InitMode to be true")
	}
}

func TestParseArgs_ShowConfig(t *testing.T) {
	result, err := ParseArgs([]string{"--config"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if !result.ShowConfig {
		t.Errorf("Expected ShowConfig to be true")
	}
}

func TestParseArgs_AddRule(t *testing.T) {
	result, err := ParseArgs([]string{"--add-rule", "always write tests"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.AddRule != "always write tests" {
		t.Errorf("Expected AddRule to be 'always write tests', got %s", result.AddRule)
	}
}

func TestParseArgs_EngineSelection(t *testing.T) {
	tests := []struct {
		flag     string
		expected string
	}{
		{"--claude", "claude"},
		{"--ccs", "ccs-claude"},
		{"--opencode", "opencode"},
		{"--cursor", "cursor"},
		{"--codex", "codex"},
		{"--qwen", "qwen"},
		{"--droid", "droid"},
		{"--copilot", "copilot"},
		{"--gemini", "gemini"},
		{"--sonnet", "claude"}, // --sonnet implies --claude
	}

	for _, tt := range tests {
		t.Run(tt.flag, func(t *testing.T) {
			result, err := ParseArgs([]string{tt.flag})
			if err != nil {
				t.Fatalf("ParseArgs failed: %v", err)
			}

			if result.Options.AIEngine != tt.expected {
				t.Errorf("Expected AIEngine to be %s, got %s", tt.expected, result.Options.AIEngine)
			}
		})
	}
}

func TestParseArgs_ModelOverride(t *testing.T) {
	// Test --model flag
	result, err := ParseArgs([]string{"--model", "opus"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.ModelOverride == nil {
		t.Fatalf("Expected ModelOverride to be set")
	}
	if *result.Options.ModelOverride != "opus" {
		t.Errorf("Expected ModelOverride to be 'opus', got %s", *result.Options.ModelOverride)
	}

	// Test --sonnet flag (shortcut for --model sonnet)
	result2, err := ParseArgs([]string{"--sonnet"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result2.Options.ModelOverride == nil {
		t.Fatalf("Expected ModelOverride to be set with --sonnet")
	}
	if *result2.Options.ModelOverride != "sonnet" {
		t.Errorf("Expected ModelOverride to be 'sonnet', got %s", *result2.Options.ModelOverride)
	}
}

func TestParseArgs_IntegerFlags(t *testing.T) {
	result, err := ParseArgs([]string{
		"--max-iterations", "10",
		"--max-retries", "5",
		"--retry-delay", "3",
		"--max-parallel", "8",
	})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.MaxIterations != 10 {
		t.Errorf("Expected MaxIterations to be 10, got %d", result.Options.MaxIterations)
	}
	if result.Options.MaxRetries != 5 {
		t.Errorf("Expected MaxRetries to be 5, got %d", result.Options.MaxRetries)
	}
	if result.Options.RetryDelay != 3 {
		t.Errorf("Expected RetryDelay to be 3, got %d", result.Options.RetryDelay)
	}
	if result.Options.MaxParallel != 8 {
		t.Errorf("Expected MaxParallel to be 8, got %d", result.Options.MaxParallel)
	}
}

func TestParseArgs_TasksJSON(t *testing.T) {
	result, err := ParseArgs([]string{"--tasks", "tasks.json"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.TaskFile != "tasks.json" {
		t.Errorf("Expected TaskFile to be 'tasks.json', got %s", result.Options.TaskFile)
	}
}

func TestParseArgs_TasksYAML(t *testing.T) {
	result, err := ParseArgs([]string{"--tasks", "tasks.yaml"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.TaskFile != "tasks.yaml" {
		t.Errorf("Expected TaskFile to be 'tasks.yaml', got %s", result.Options.TaskFile)
	}
}

func TestParseArgs_PrdSourceGitHub(t *testing.T) {
	result, err := ParseArgs([]string{"--github", "owner/repo"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.GitHubRepo != "owner/repo" {
		t.Errorf("Expected GitHubRepo to be 'owner/repo', got %s", result.Options.GitHubRepo)
	}
}

func TestParseArgs_TasksAutoDetectFolder(t *testing.T) {
	// Create temporary directory
	tmpDir := t.TempDir()

	result, err := ParseArgs([]string{"--tasks", tmpDir})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.TaskFile != tmpDir {
		t.Errorf("Expected TaskFile to be %q, got %s", tmpDir, result.Options.TaskFile)
	}
	if !result.Options.TaskIsFolder {
		t.Errorf("Expected TaskIsFolder to be true")
	}
}

func TestParseArgs_TasksAutoDetectJSONFile(t *testing.T) {
	// Create temporary JSON file
	tmpDir := t.TempDir()
	jsonFile := filepath.Join(tmpDir, "test.json")
	if err := os.WriteFile(jsonFile, []byte("{}"), 0644); err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}

	result, err := ParseArgs([]string{"--tasks", jsonFile})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.TaskFile != jsonFile {
		t.Errorf("Expected TaskFile to be %q, got %s", jsonFile, result.Options.TaskFile)
	}
}

func TestParseArgs_GitHubLabel(t *testing.T) {
	result, err := ParseArgs([]string{"--github", "owner/repo", "--github-label", "bug"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.GitHubLabel != "bug" {
		t.Errorf("Expected GitHubLabel to be 'bug', got %s", result.Options.GitHubLabel)
	}
}

func TestParseArgs_SyncIssue(t *testing.T) {
	result, err := ParseArgs([]string{"--sync-issue", "123"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.SyncIssue == nil {
		t.Fatalf("Expected SyncIssue to be set")
	}
	if *result.Options.SyncIssue != 123 {
		t.Errorf("Expected SyncIssue to be 123, got %d", *result.Options.SyncIssue)
	}
}

func TestParseArgs_NoCommit(t *testing.T) {
	result, err := ParseArgs([]string{"--no-commit"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.AutoCommit {
		t.Errorf("Expected AutoCommit to be false with --no-commit")
	}
}

func TestParseArgs_BrowserFlags(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		expected config.BrowserMode
	}{
		{"browser enabled", []string{"--browser"}, config.BrowserModeTrue},
		{"browser disabled", []string{"--no-browser"}, config.BrowserModeFalse},
		{"browser auto", []string{}, config.BrowserModeAuto},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseArgs(tt.args)
			if err != nil {
				t.Fatalf("ParseArgs failed: %v", err)
			}

			if result.Options.BrowserEnabled != tt.expected {
				t.Errorf("Expected BrowserEnabled to be %s, got %s", tt.expected, result.Options.BrowserEnabled)
			}
		})
	}
}

func TestParseArgs_NoMerge(t *testing.T) {
	result, err := ParseArgs([]string{"--no-merge"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Options.SkipMerge == nil {
		t.Fatalf("Expected SkipMerge to be set")
	}
	if !*result.Options.SkipMerge {
		t.Errorf("Expected SkipMerge to be true")
	}
}

func TestParseArgs_EngineArgsSeparator(t *testing.T) {
	result, err := ParseArgs([]string{
		"fix bug",
		"--verbose",
		"--",
		"--custom-flag",
		"value",
	})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Task != "fix bug" {
		t.Errorf("Expected Task to be 'fix bug', got %s", result.Task)
	}

	if !result.Options.Verbose {
		t.Errorf("Expected Verbose to be true")
	}

	if len(result.Options.EngineArgs) != 2 {
		t.Fatalf("Expected 2 engine args, got %d", len(result.Options.EngineArgs))
	}

	if result.Options.EngineArgs[0] != "--custom-flag" {
		t.Errorf("Expected first engine arg to be '--custom-flag', got %s", result.Options.EngineArgs[0])
	}
	if result.Options.EngineArgs[1] != "value" {
		t.Errorf("Expected second engine arg to be 'value', got %s", result.Options.EngineArgs[1])
	}
}

func TestParseArgs_ComplexScenario(t *testing.T) {
	result, err := ParseArgs([]string{
		"implement feature X",
		"--sonnet",
		"--parallel",
		"--max-parallel", "5",
		"--branch-per-task",
		"--create-pr",
		"--draft-pr",
		"--tasks", "tasks.yaml",
		"--verbose",
		"--",
		"--engine-option", "value",
	})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}

	if result.Task != "implement feature X" {
		t.Errorf("Expected Task to be 'implement feature X', got %s", result.Task)
	}

	if result.Options.AIEngine != "claude" {
		t.Errorf("Expected AIEngine to be 'claude', got %s", result.Options.AIEngine)
	}

	if result.Options.ModelOverride == nil || *result.Options.ModelOverride != "sonnet" {
		t.Errorf("Expected ModelOverride to be 'sonnet'")
	}

	if !result.Options.Parallel {
		t.Errorf("Expected Parallel to be true")
	}

	if result.Options.MaxParallel != 5 {
		t.Errorf("Expected MaxParallel to be 5, got %d", result.Options.MaxParallel)
	}

	if !result.Options.BranchPerTask {
		t.Errorf("Expected BranchPerTask to be true")
	}

	if !result.Options.CreatePR {
		t.Errorf("Expected CreatePR to be true")
	}

	if !result.Options.DraftPR {
		t.Errorf("Expected DraftPR to be true")
	}

	if result.Options.TaskFile != "tasks.yaml" {
		t.Errorf("Expected TaskFile to be 'tasks.yaml', got %s", result.Options.TaskFile)
	}

	if !result.Options.Verbose {
		t.Errorf("Expected Verbose to be true")
	}

	if len(result.Options.EngineArgs) != 2 {
		t.Fatalf("Expected 2 engine args, got %d", len(result.Options.EngineArgs))
	}
}

func TestPrintVersion(t *testing.T) {
	// This is a simple smoke test
	PrintVersion()
}

func TestPrintHelp(t *testing.T) {
	// This is a simple smoke test
	PrintHelp()
}
