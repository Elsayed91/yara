package commands

import (
	"testing"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/tasks"
)

// TestApplyFileConfig_ExplicitDefaultValues verifies that when a user explicitly
// passes a CLI flag whose value happens to match the compiled default,
// applyFileConfig does NOT overwrite it with the file config value.
//
// Bug: the old implementation compared opts.Field == default to detect "was this
// set by the user?" — but if the user explicitly passes the default value
// (e.g. --max-parallel 3), it looks identical to "not set" and gets silently
// overwritten by the file config. CLI flags must always take precedence.
func TestApplyFileConfig_ExplicitDefaultValues(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	floatPtr := func(v float64) *float64 { return &v }

	tests := []struct {
		name     string
		opts     config.RuntimeOptions // simulates CLI-parsed values
		cfg      tasks.LoopConfig      // simulates file config
		check    func(t *testing.T, opts config.RuntimeOptions)
		changed  []string // flags the user explicitly set
	}{
		{
			name: "explicit --max-parallel 3 not overwritten by file config",
			opts: config.RuntimeOptions{
				AIEngine:    "claude",
				MaxParallel: 3, // default, but explicitly set
				MaxRetries:  3,
				RetryDelay:  5,
			},
			cfg: tasks.LoopConfig{
				MaxParallel: 8,
			},
			changed: []string{"max-parallel"},
			check: func(t *testing.T, opts config.RuntimeOptions) {
				if opts.MaxParallel != 3 {
					t.Errorf("MaxParallel: got %d, want 3 (explicit CLI default must not be overwritten)", opts.MaxParallel)
				}
			},
		},
		{
			name: "explicit --max-retries 3 not overwritten by file config",
			opts: config.RuntimeOptions{
				AIEngine:    "claude",
				MaxParallel: 3,
				MaxRetries:  3, // default, but explicitly set
				RetryDelay:  5,
			},
			cfg: tasks.LoopConfig{
				MaxRetries: intPtr(10),
			},
			changed: []string{"max-retries"},
			check: func(t *testing.T, opts config.RuntimeOptions) {
				if opts.MaxRetries != 3 {
					t.Errorf("MaxRetries: got %d, want 3 (explicit CLI default must not be overwritten)", opts.MaxRetries)
				}
			},
		},
		{
			name: "explicit --retry-delay 5 not overwritten by file config",
			opts: config.RuntimeOptions{
				AIEngine:    "claude",
				MaxParallel: 3,
				MaxRetries:  3,
				RetryDelay:  5, // default, but explicitly set
			},
			cfg: tasks.LoopConfig{
				RetryDelay: floatPtr(30),
			},
			changed: []string{"retry-delay"},
			check: func(t *testing.T, opts config.RuntimeOptions) {
				if opts.RetryDelay != 5 {
					t.Errorf("RetryDelay: got %d, want 5 (explicit CLI default must not be overwritten)", opts.RetryDelay)
				}
			},
		},
		{
			name: "explicit --claude not overwritten by file config engine",
			opts: config.RuntimeOptions{
				AIEngine:    "claude", // default, but explicitly set via --claude
				MaxParallel: 3,
				MaxRetries:  3,
				RetryDelay:  5,
			},
			cfg: tasks.LoopConfig{
				Engine: "opencode",
			},
			changed: []string{"claude"},
			check: func(t *testing.T, opts config.RuntimeOptions) {
				if opts.AIEngine != "claude" {
					t.Errorf("AIEngine: got %q, want %q (explicit --claude must not be overwritten)", opts.AIEngine, "claude")
				}
			},
		},
		{
			// Existing behavior that should continue to work:
			// when the user does NOT set a flag, file config should apply.
			name: "unset flags are correctly populated from file config",
			opts: config.RuntimeOptions{
				AIEngine:    "claude",
				MaxParallel: 3,
				MaxRetries:  3,
				RetryDelay:  5,
			},
			cfg: tasks.LoopConfig{
				Engine:      "opencode",
				MaxParallel: 8,
				MaxRetries:  intPtr(10),
				RetryDelay:  floatPtr(30),
			},
			changed: []string{}, // nothing explicitly set
			check: func(t *testing.T, opts config.RuntimeOptions) {
				if opts.AIEngine != "opencode" {
					t.Errorf("AIEngine: got %q, want %q", opts.AIEngine, "opencode")
				}
				if opts.MaxParallel != 8 {
					t.Errorf("MaxParallel: got %d, want 8", opts.MaxParallel)
				}
				if opts.MaxRetries != 10 {
					t.Errorf("MaxRetries: got %d, want 10", opts.MaxRetries)
				}
				if opts.RetryDelay != 30 {
					t.Errorf("RetryDelay: got %d, want 30", opts.RetryDelay)
				}
			},
		},
		{
			name: "worktree from file config applied when CLI does not set it",
			opts: config.RuntimeOptions{
				AIEngine:    "claude",
				MaxParallel: 3,
				MaxRetries:  3,
				RetryDelay:  5,
			},
			cfg: tasks.LoopConfig{
				Worktree: func() *bool { b := true; return &b }(),
			},
			changed: []string{},
			check: func(t *testing.T, opts config.RuntimeOptions) {
				if !opts.Worktree {
					t.Error("Worktree: got false, want true (file config should apply)")
				}
			},
		},
		{
			name: "worktree from CLI not overwritten by file config",
			opts: config.RuntimeOptions{
				AIEngine:    "claude",
				Worktree:    true,
				MaxParallel: 3,
				MaxRetries:  3,
				RetryDelay:  5,
			},
			cfg: tasks.LoopConfig{
				Worktree: func() *bool { b := false; return &b }(),
			},
			changed: []string{},
			check: func(t *testing.T, opts config.RuntimeOptions) {
				if !opts.Worktree {
					t.Error("Worktree: got false, want true (CLI value must not be overwritten)")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changedSet := make(map[string]bool, len(tt.changed))
			for _, f := range tt.changed {
				changedSet[f] = true
			}

			applyFileConfig(&tt.opts, tt.cfg, changedSet)
			tt.check(t, tt.opts)
		})
	}
}
