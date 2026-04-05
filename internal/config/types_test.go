package config

import (
	"encoding/json"
	"testing"
)

func TestDefaultRuntimeOptions(t *testing.T) {
	opts := DefaultRuntimeOptions()

	// Boolean defaults
	if opts.DryRun {
		t.Error("DryRun should default to false")
	}
	if opts.Verbose {
		t.Error("Verbose should default to false")
	}
	if opts.BranchPerTask {
		t.Error("BranchPerTask should default to false")
	}
	if opts.CreatePR {
		t.Error("CreatePR should default to false")
	}
	if opts.DraftPR {
		t.Error("DraftPR should default to false")
	}
	if opts.Parallel {
		t.Error("Parallel should default to false")
	}
	if opts.TaskIsFolder {
		t.Error("TaskIsFolder should default to false")
	}
	if !opts.AutoCommit {
		t.Error("AutoCommit should default to true")
	}

	// String defaults
	if opts.AIEngine != "claude" {
		t.Errorf("AIEngine = %q, want %q", opts.AIEngine, "claude")
	}
	if opts.BaseBranch != "" {
		t.Errorf("BaseBranch = %q, want empty", opts.BaseBranch)
	}
	if opts.TaskFile != "" {
		t.Errorf("TaskFile = %q, want empty", opts.TaskFile)
	}
	if opts.GitHubRepo != "" {
		t.Errorf("GitHubRepo = %q, want empty", opts.GitHubRepo)
	}
	if opts.GitHubLabel != "" {
		t.Errorf("GitHubLabel = %q, want empty", opts.GitHubLabel)
	}

	// Numeric defaults
	if opts.MaxIterations != 0 {
		t.Errorf("MaxIterations = %d, want 0", opts.MaxIterations)
	}
	if opts.MaxRetries != 3 {
		t.Errorf("MaxRetries = %d, want 3", opts.MaxRetries)
	}
	if opts.RetryDelay != 5 {
		t.Errorf("RetryDelay = %d, want 5", opts.RetryDelay)
	}
	if opts.MaxParallel != 3 {
		t.Errorf("MaxParallel = %d, want 3", opts.MaxParallel)
	}

	// Enum defaults
	// TaskFile defaults to empty string (auto-detected at runtime)
	if opts.TaskFile != "" {
		t.Errorf("TaskFile = %q, want empty", opts.TaskFile)
	}
	if opts.BrowserEnabled != BrowserModeAuto {
		t.Errorf("BrowserEnabled = %q, want %q", opts.BrowserEnabled, BrowserModeAuto)
	}

	// Optional fields should be nil
	if opts.SyncIssue != nil {
		t.Error("SyncIssue should default to nil")
	}
	if opts.ModelOverride != nil {
		t.Error("ModelOverride should default to nil")
	}
	if opts.SkipMerge != nil {
		t.Error("SkipMerge should default to nil")
	}
	if opts.UseSandbox != nil {
		t.Error("UseSandbox should default to nil")
	}
	if opts.EngineArgs != nil {
		t.Error("EngineArgs should default to nil")
	}
}

func TestRuntimeOptionsJSONRoundTrip(t *testing.T) {
	syncIssue := 42
	model := "opus"
	skipMerge := true
	useSandbox := false

	opts := RuntimeOptions{
		AIEngine:       "gemini",
		DryRun:         true,
		MaxIterations:  10,
		MaxRetries:     5,
		RetryDelay:     10,
		Verbose:        true,
		BranchPerTask:  true,
		BaseBranch:     "develop",
		CreatePR:       true,
		DraftPR:        true,
		Parallel:       true,
		MaxParallel:    8,
		TaskFile:       "tasks.yaml",
		TaskIsFolder:   true,
		GitHubRepo:     "owner/repo",
		GitHubLabel:    "bug",
		SyncIssue:      &syncIssue,
		AutoCommit:     false,
		BrowserEnabled: BrowserModeTrue,
		ModelOverride:  &model,
		SkipMerge:      &skipMerge,
		UseSandbox:     &useSandbox,
		EngineArgs:     []string{"--flag", "value"},
	}

	data, err := json.Marshal(opts)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var got RuntimeOptions
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	// Verify all fields survived the round trip
	if got.AIEngine != opts.AIEngine {
		t.Errorf("AIEngine = %q, want %q", got.AIEngine, opts.AIEngine)
	}
	if got.MaxIterations != opts.MaxIterations {
		t.Errorf("MaxIterations = %d, want %d", got.MaxIterations, opts.MaxIterations)
	}
	if got.TaskFile != opts.TaskFile {
		t.Errorf("TaskFile = %q, want %q", got.TaskFile, opts.TaskFile)
	}
	if got.BrowserEnabled != opts.BrowserEnabled {
		t.Errorf("BrowserEnabled = %q, want %q", got.BrowserEnabled, opts.BrowserEnabled)
	}
	if got.SyncIssue == nil || *got.SyncIssue != syncIssue {
		t.Errorf("SyncIssue = %v, want %d", got.SyncIssue, syncIssue)
	}
	if got.ModelOverride == nil || *got.ModelOverride != model {
		t.Errorf("ModelOverride = %v, want %q", got.ModelOverride, model)
	}
	if got.SkipMerge == nil || *got.SkipMerge != skipMerge {
		t.Errorf("SkipMerge = %v, want %v", got.SkipMerge, skipMerge)
	}
	if got.UseSandbox == nil || *got.UseSandbox != useSandbox {
		t.Errorf("UseSandbox = %v, want %v", got.UseSandbox, useSandbox)
	}
	if len(got.EngineArgs) != 2 || got.EngineArgs[0] != "--flag" || got.EngineArgs[1] != "value" {
		t.Errorf("EngineArgs = %v, want %v", got.EngineArgs, opts.EngineArgs)
	}
}

func TestRuntimeOptionsOmitsNilOptionals(t *testing.T) {
	opts := DefaultRuntimeOptions()

	data, err := json.Marshal(opts)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	for _, key := range []string{"syncIssue", "modelOverride", "skipMerge", "useSandbox", "engineArgs"} {
		if _, ok := raw[key]; ok {
			t.Errorf("expected %q to be omitted from JSON when nil", key)
		}
	}
}

func TestBrowserModeConstants(t *testing.T) {
	cases := []struct {
		got  BrowserMode
		want string
	}{
		{BrowserModeAuto, "auto"},
		{BrowserModeTrue, "true"},
		{BrowserModeFalse, "false"},
	}
	for _, tc := range cases {
		if string(tc.got) != tc.want {
			t.Errorf("BrowserMode constant = %q, want %q", tc.got, tc.want)
		}
	}
}

func TestProfileZeroValue(t *testing.T) {
	var cfg Profile
	if cfg.Project.Name != "" {
		t.Error("zero-value Project.Name should be empty")
	}
	if cfg.Rules != nil {
		t.Error("zero-value Rules should be nil")
	}
	if cfg.Boundaries != nil {
		t.Error("zero-value Boundaries should be nil")
	}
}
