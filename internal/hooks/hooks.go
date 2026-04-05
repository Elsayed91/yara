package hooks

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// HookType identifies when a hook runs.
type HookType string

const (
	HookPreLoop  HookType = "pre_loop"
	HookPreTask  HookType = "pre_task"
	HookPostTask HookType = "post_task"
	HookOnMerge  HookType = "on_merge"
	HookPostLoop HookType = "post_loop"
)

// OnFailure defines what happens when a hook fails.
type OnFailure string

const (
	OnFailureRetry OnFailure = "retry"
	OnFailureSkip  OnFailure = "skip"
	OnFailureAbort OnFailure = "abort"
	OnFailureAIFix OnFailure = "ai-fix"
)

// ValidOnFailure checks if value is valid.
func ValidOnFailure(s string) bool {
	switch OnFailure(s) {
	case OnFailureRetry, OnFailureSkip, OnFailureAbort, OnFailureAIFix, "":
		return true
	}
	return false
}

// HookResult holds the outcome of running a single hook command.
type HookResult struct {
	Command  string
	ExitCode int
	Output   string // combined stdout + stderr
	Duration time.Duration
	Err      error
}

// RunResult holds the outcome of running all commands in a hook stage.
type RunResult struct {
	HookType HookType
	Results  []HookResult
	Passed   bool // true if all commands passed
}

// FailedCommand returns the last failed HookResult, or nil if all passed.
func (r RunResult) FailedCommand() *HookResult {
	for i := len(r.Results) - 1; i >= 0; i-- {
		if r.Results[i].ExitCode != 0 || r.Results[i].Err != nil {
			return &r.Results[i]
		}
	}
	return nil
}

// HookEnv holds environment variables passed to hooks.
type HookEnv struct {
	TaskID       string
	TaskTitle    string
	WorkDir      string
	DiffFile     string   // path to diff file (post_task only)
	FilesChanged []string
	Attempt      int
	FixAttempt   int
	Engine       string
	Model        string
	LoopID       string
}

// Run executes a list of shell commands sequentially.
// Commands run in workDir with the provided environment.
// Stops on first failure (non-zero exit code).
// Each command has a timeout.
func Run(ctx context.Context, hookType HookType, commands []string, workDir string, env HookEnv, timeoutSecs int) RunResult {
	if len(commands) == 0 {
		return RunResult{HookType: hookType, Passed: true}
	}
	if timeoutSecs <= 0 {
		timeoutSecs = 300
	}

	result := RunResult{HookType: hookType}
	envVars := buildEnvVars(env)

	for _, cmd := range commands {
		cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSecs)*time.Second)
		hr := runSingleCommand(cmdCtx, cmd, workDir, envVars)
		cancel()
		result.Results = append(result.Results, hr)
		if hr.ExitCode != 0 || hr.Err != nil {
			result.Passed = false
			return result
		}
	}
	result.Passed = true
	return result
}

func runSingleCommand(ctx context.Context, command, workDir string, envVars []string) HookResult {
	start := time.Now()
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), envVars...)

	// Set up process group so we can kill all child processes on timeout.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf

	if err := cmd.Start(); err != nil {
		return HookResult{
			Command:  command,
			ExitCode: -1,
			Output:   err.Error(),
			Duration: time.Since(start),
			Err:      err,
		}
	}

	// Wait for either the command to finish or context cancellation/timeout.
	doneCh := make(chan error, 1)
	go func() {
		doneCh <- cmd.Wait()
	}()

	var err error
	select {
	case err = <-doneCh:
		// Command finished normally (or with an exit error).
	case <-ctx.Done():
		// Context cancelled or timed out — kill the entire process group.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		err = <-doneCh // reap the process
		if err == nil {
			err = ctx.Err()
		}
	}

	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	return HookResult{
		Command:  command,
		ExitCode: exitCode,
		Output:   outBuf.String(),
		Duration: time.Since(start),
		Err:      err,
	}
}

func buildEnvVars(env HookEnv) []string {
	vars := []string{
		"YARA_TASK_ID=" + env.TaskID,
		"YARA_TASK_TITLE=" + env.TaskTitle,
		"YARA_WORK_DIR=" + env.WorkDir,
		"YARA_ATTEMPT=" + fmt.Sprintf("%d", env.Attempt),
		"YARA_FIX_ATTEMPT=" + fmt.Sprintf("%d", env.FixAttempt),
		"YARA_ENGINE=" + env.Engine,
		"YARA_MODEL=" + env.Model,
		"YARA_LOOP_ID=" + env.LoopID,
	}
	if env.DiffFile != "" {
		vars = append(vars, "YARA_DIFF_FILE="+env.DiffFile)
	}
	if len(env.FilesChanged) > 0 {
		vars = append(vars, "YARA_FILES_CHANGED="+strings.Join(env.FilesChanged, ","))
	}
	return vars
}
