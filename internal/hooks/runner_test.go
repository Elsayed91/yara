package hooks

import (
	"testing"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/tasks"
)

func TestResolveConfigDefaults(t *testing.T) {
	cfg := ResolveConfig(config.HooksConfig{}, tasks.HooksConfig{}, nil, false)
	if cfg.SkipHooks {
		t.Error("expected SkipHooks to be false")
	}
	if cfg.MaxFixAttempts != 3 {
		t.Errorf("expected default MaxFixAttempts=3, got %d", cfg.MaxFixAttempts)
	}
	if cfg.Timeout != 300 {
		t.Errorf("expected default Timeout=300, got %d", cfg.Timeout)
	}
}

func TestResolveConfigSkipHooks(t *testing.T) {
	cfg := ResolveConfig(
		config.HooksConfig{PreTask: []string{"echo test"}},
		tasks.HooksConfig{},
		nil,
		true,
	)
	if !cfg.SkipHooks {
		t.Error("expected SkipHooks to be true")
	}
	if len(cfg.PreTask) != 0 {
		t.Error("expected no PreTask hooks when SkipHooks=true")
	}
}

func TestResolveConfigProfileOnly(t *testing.T) {
	profile := config.HooksConfig{
		PreTask:        []string{"go vet ./..."},
		PostTask:       []string{"go test ./..."},
		OnFailure:      "abort",
		MaxFixAttempts: 5,
		Timeout:        60,
	}
	cfg := ResolveConfig(profile, tasks.HooksConfig{}, nil, false)

	if len(cfg.PreTask) != 1 || cfg.PreTask[0] != "go vet ./..." {
		t.Errorf("expected PreTask from profile, got %v", cfg.PreTask)
	}
	if len(cfg.PostTask) != 1 || cfg.PostTask[0] != "go test ./..." {
		t.Errorf("expected PostTask from profile, got %v", cfg.PostTask)
	}
	if cfg.OnFailure != OnFailureAbort {
		t.Errorf("expected OnFailure=abort, got %s", cfg.OnFailure)
	}
	if cfg.MaxFixAttempts != 5 {
		t.Errorf("expected MaxFixAttempts=5, got %d", cfg.MaxFixAttempts)
	}
	if cfg.Timeout != 60 {
		t.Errorf("expected Timeout=60, got %d", cfg.Timeout)
	}
}

func TestResolveConfigLoopOverridesProfile(t *testing.T) {
	profile := config.HooksConfig{
		PreTask:  []string{"profile-pre"},
		PostTask: []string{"profile-post"},
		Timeout:  60,
	}
	loop := tasks.HooksConfig{
		PostTask:       []string{"loop-post"},
		OnFailure:      "ai-fix",
		MaxFixAttempts: 2,
	}
	cfg := ResolveConfig(profile, loop, nil, false)

	// PreTask should come from profile (loop didn't override)
	if len(cfg.PreTask) != 1 || cfg.PreTask[0] != "profile-pre" {
		t.Errorf("expected PreTask from profile, got %v", cfg.PreTask)
	}
	// PostTask should come from loop (overrides profile)
	if len(cfg.PostTask) != 1 || cfg.PostTask[0] != "loop-post" {
		t.Errorf("expected PostTask from loop, got %v", cfg.PostTask)
	}
	if cfg.OnFailure != OnFailureAIFix {
		t.Errorf("expected OnFailure=ai-fix, got %s", cfg.OnFailure)
	}
	if cfg.MaxFixAttempts != 2 {
		t.Errorf("expected MaxFixAttempts=2, got %d", cfg.MaxFixAttempts)
	}
	// Timeout from profile since loop didn't set it
	if cfg.Timeout != 60 {
		t.Errorf("expected Timeout=60, got %d", cfg.Timeout)
	}
}

func TestResolveConfigTaskOverridesAll(t *testing.T) {
	profile := config.HooksConfig{
		PreTask:  []string{"profile-pre"},
		PostTask: []string{"profile-post"},
	}
	loop := tasks.HooksConfig{
		PostTask:  []string{"loop-post"},
		OnFailure: "abort",
	}
	taskHooks := &tasks.TaskHooks{
		PostTask:  []string{"task-post"},
		OnFailure: "skip",
	}
	cfg := ResolveConfig(profile, loop, taskHooks, false)

	// PreTask: profile (loop and task didn't set it)
	if len(cfg.PreTask) != 1 || cfg.PreTask[0] != "profile-pre" {
		t.Errorf("expected PreTask from profile, got %v", cfg.PreTask)
	}
	// PostTask: task overrides loop
	if len(cfg.PostTask) != 1 || cfg.PostTask[0] != "task-post" {
		t.Errorf("expected PostTask from task, got %v", cfg.PostTask)
	}
	// OnFailure: task overrides loop
	if cfg.OnFailure != OnFailureSkip {
		t.Errorf("expected OnFailure=skip, got %s", cfg.OnFailure)
	}
}

func TestResolveConfigTaskPreTaskOverride(t *testing.T) {
	profile := config.HooksConfig{
		PreTask: []string{"profile-pre"},
	}
	taskHooks := &tasks.TaskHooks{
		PreTask: []string{"task-pre-1", "task-pre-2"},
	}
	cfg := ResolveConfig(profile, tasks.HooksConfig{}, taskHooks, false)

	if len(cfg.PreTask) != 2 || cfg.PreTask[0] != "task-pre-1" {
		t.Errorf("expected PreTask from task, got %v", cfg.PreTask)
	}
}

func TestResolveLoopHooksMerge(t *testing.T) {
	profile := config.HooksConfig{
		PreLoop:  []string{"profile-pre-loop"},
		PostLoop: []string{"profile-post-loop"},
		PreTask:  []string{"profile-pre-task"},
		Timeout:  60,
	}
	loop := tasks.HooksConfig{
		PreLoop:   []string{"loop-pre-loop"},
		OnMerge:   []string{"loop-on-merge"},
		OnFailure: "ai-fix",
	}

	resolved := ResolveLoopHooks(profile, loop)

	if len(resolved.PreLoop) != 1 || resolved.PreLoop[0] != "loop-pre-loop" {
		t.Errorf("expected PreLoop from loop, got %v", resolved.PreLoop)
	}
	if len(resolved.PostLoop) != 1 || resolved.PostLoop[0] != "profile-post-loop" {
		t.Errorf("expected PostLoop from profile, got %v", resolved.PostLoop)
	}
	if len(resolved.OnMerge) != 1 || resolved.OnMerge[0] != "loop-on-merge" {
		t.Errorf("expected OnMerge from loop, got %v", resolved.OnMerge)
	}
	if resolved.OnFailure != "ai-fix" {
		t.Errorf("expected OnFailure=ai-fix, got %s", resolved.OnFailure)
	}
	if resolved.Timeout != 60 {
		t.Errorf("expected Timeout=60, got %d", resolved.Timeout)
	}
}
