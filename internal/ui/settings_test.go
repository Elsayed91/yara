package ui

import (
	"testing"

	"github.com/Elsayed91/yara/internal/config"
)

func TestBuildActiveSettings(t *testing.T) {
	defaults := config.DefaultRuntimeOptions()

	tests := []struct {
		name    string
		options config.RuntimeOptions
		want    []string
	}{
		{
			name:    "default options returns empty",
			options: defaults,
			want:    nil,
		},
		{
			name: "fast mode when both tests and lint skipped",
			options: func() config.RuntimeOptions {
				o := defaults
				return o
			}(),
			want: []string{},
		},
		{
			name: "no-tests only",
			options: func() config.RuntimeOptions {
				o := defaults
				return o
			}(),
			want: []string{},
		},
		{
			name: "no-lint only",
			options: func() config.RuntimeOptions {
				o := defaults
				return o
			}(),
			want: []string{},
		},
		{
			name: "dry-run",
			options: func() config.RuntimeOptions {
				o := defaults
				o.DryRun = true
				return o
			}(),
			want: []string{"dry-run"},
		},
		{
			name: "worktree",
			options: func() config.RuntimeOptions {
				o := defaults
				o.Worktree = true
				return o
			}(),
			want: []string{"worktree"},
		},
		{
			name: "branch-per-task",
			options: func() config.RuntimeOptions {
				o := defaults
				o.BranchPerTask = true
				return o
			}(),
			want: []string{"branch"},
		},
		{
			name: "create-pr",
			options: func() config.RuntimeOptions {
				o := defaults
				o.CreatePR = true
				return o
			}(),
			want: []string{"pr"},
		},
		{
			name: "parallel",
			options: func() config.RuntimeOptions {
				o := defaults
				o.Parallel = true
				return o
			}(),
			want: []string{"parallel"},
		},
		{
			name: "no-commit when auto-commit disabled",
			options: func() config.RuntimeOptions {
				o := defaults
				o.AutoCommit = false
				return o
			}(),
			want: []string{"no-commit"},
		},
		{
			name: "multiple settings combined",
			options: func() config.RuntimeOptions {
				o := defaults
				o.DryRun = true
				o.Parallel = true
				o.AutoCommit = false
				return o
			}(),
			want: []string{"dry-run", "parallel", "no-commit"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildActiveSettings(tt.options)
			if len(got) != len(tt.want) {
				t.Fatalf("BuildActiveSettings() = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("BuildActiveSettings()[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}
