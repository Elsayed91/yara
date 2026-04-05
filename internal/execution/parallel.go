package execution

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/tasks"
	"github.com/Elsayed91/yara/internal/ui"
)

// ParallelAgentResult holds the outcome of a single parallel agent execution.
// Matches the TS ParallelAgentResult interface.
type ParallelAgentResult struct {
	Task        tasks.Task
	AgentNum    int
	WorktreeDir string
	BranchName  string
	Result      *engine.AIResult
	Error       string
	// UsedSandbox indicates whether this agent used sandbox mode instead of a worktree.
	UsedSandbox bool
}

// agentWorktreeOptions holds parameters for runAgentInWorktree.
type agentWorktreeOptions struct {
	Engine         engine.AIEngine
	Task           tasks.Task
	AgentNum       int
	BaseBranch     string
	WorktreeBase   string
	OriginalDir    string
	TaskSourceType      string
	TaskFile        string
	TaskIsFolder    bool
	MaxRetries     int
	RetryDelay     float64
	BrowserEnabled config.BrowserMode
	ModelOverride  string
	EngineArgs     []string
}

// runAgentInWorktree creates a git worktree for a parallel agent, executes the
// AI engine on the task, and returns the result. Matches TS runAgentInWorktree().
func runAgentInWorktree(opts agentWorktreeOptions) ParallelAgentResult {
	worktreeDir, branchName, result, err := doRunAgentInWorktree(opts)
	if err != nil {
		updateAgentStatusFn(strconv.Itoa(opts.AgentNum), "failed")
		emitEvent("agent.failed", map[string]any{
			"agentId":   strconv.Itoa(opts.AgentNum),
			"agentNum":  opts.AgentNum,
			"taskTitle": opts.Task.Title,
			"error":     err.Error(),
		})
		return ParallelAgentResult{
			Task:        opts.Task,
			AgentNum:    opts.AgentNum,
			WorktreeDir: worktreeDir,
			BranchName:  branchName,
			Result:      nil,
			Error:       err.Error(),
		}
	}

	updateAgentStatusFn(strconv.Itoa(opts.AgentNum), "done")
	emitEvent("agent.done", map[string]any{
		"agentId":  strconv.Itoa(opts.AgentNum),
		"agentNum": opts.AgentNum,
	})
	return ParallelAgentResult{
		Task:        opts.Task,
		AgentNum:    opts.AgentNum,
		WorktreeDir: worktreeDir,
		BranchName:  branchName,
		Result:      result,
	}
}

// doRunAgentInWorktree is the inner implementation of runAgentInWorktree.
// Any error returned here triggers the "failed" agent status in the wrapper.
func doRunAgentInWorktree(opts agentWorktreeOptions) (worktreeDir, branchName string, result *engine.AIResult, err error) {
	// Create worktree
	worktreeDir, branchName, err = git.CreateAgentWorktree(
		opts.Task.Title,
		opts.AgentNum,
		opts.BaseBranch,
		opts.WorktreeBase,
		opts.OriginalDir,
	)
	if err != nil {
		return
	}

	ui.LogDebug(fmt.Sprintf("Agent %d: Created worktree at %s", opts.AgentNum, worktreeDir))

	// Copy PRD file or folder to worktree
	if err = copyTaskFileToWorktree(opts.TaskSourceType, opts.TaskFile, opts.TaskIsFolder, opts.OriginalDir, worktreeDir); err != nil {
		return
	}

	// Ensure .yara/ exists in worktree
	yarDir := filepath.Join(worktreeDir, config.YarDir)
	if _, statErr := os.Stat(yarDir); os.IsNotExist(statErr) {
		if err = os.MkdirAll(yarDir, 0o755); err != nil {
			return
		}
	}

	// Build prompt
	prompt := BuildParallelPrompt(ParallelPromptOptions{
		Task:           opts.Task.Title,
		TaskFile:        opts.TaskFile,
		WorkDir:        worktreeDir,
		BrowserEnabled: opts.BrowserEnabled,
	})

	// Execute with retry
	monitorID := strconv.Itoa(opts.AgentNum)
	writeAgentMetaFn(monitorID, opts.Task.Title, "running", opts.AgentNum, opts.Engine.Name())

	emitEvent("agent.spawned", map[string]any{
		"agentId":   monitorID,
		"agentNum":  opts.AgentNum,
		"taskTitle": opts.Task.Title,
	})
	emitEvent("task.started", map[string]any{
		"taskId":    opts.Task.ID,
		"taskTitle": opts.Task.Title,
		"agentId":   monitorID,
		"agentNum":  opts.AgentNum,
		"iteration": opts.AgentNum,
	})

	engineOpts := &engine.EngineOptions{
		MonitorAgentID: monitorID,
	}
	if opts.ModelOverride != "" {
		engineOpts.ModelOverride = opts.ModelOverride
	}
	if len(opts.EngineArgs) > 0 {
		engineOpts.EngineArgs = opts.EngineArgs
	}

	result, err = WithRetry(func() (*engine.AIResult, error) {
		// Use streaming when available for real-time monitor data
		res, streamErr := opts.Engine.ExecuteStreaming(prompt, worktreeDir, func(step string) {
			emitEvent("agent.progress", map[string]any{
				"agentId": monitorID,
				"step":    step,
			})
		}, engineOpts)
		if streamErr == nil {
			return res, nil
		}
		if !isStreamingNotSupported(streamErr) {
			return nil, streamErr
		}

		// Fall back to non-streaming
		res, execErr := opts.Engine.Execute(prompt, worktreeDir, engineOpts)
		if execErr != nil {
			return nil, execErr
		}
		if !res.Success && res.Error != "" && IsRetryableError(res.Error) {
			return nil, fmt.Errorf("%s", res.Error)
		}
		return res, nil
	}, RetryOptions{
		MaxRetries: opts.MaxRetries,
		RetryDelay: opts.RetryDelay,
	})

	return
}

// copyTaskFileToWorktree copies the PRD file or folder from originalDir to worktreeDir.
// Matches the TS PRD copy logic in runAgentInWorktree.
func copyTaskFileToWorktree(prdSource, prdFile string, prdIsFolder bool, originalDir, worktreeDir string) error {
	srcPath := filepath.Join(originalDir, prdFile)
	destPath := filepath.Join(worktreeDir, prdFile)

	switch {
	case prdSource == "markdown" || prdSource == "yaml" || prdSource == "json":
		if _, err := os.Stat(srcPath); err == nil {
			if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
				return err
			}
			data, err := os.ReadFile(srcPath)
			if err != nil {
				return err
			}
			return os.WriteFile(destPath, data, 0o644)
		}
	case prdSource == "markdown-folder" && prdIsFolder:
		if _, err := os.Stat(srcPath); err == nil {
			return copyDirRecursive(srcPath, destPath)
		}
	}

	return nil
}

// agentSandboxOptions holds parameters for runAgentInSandbox.
type agentSandboxOptions struct {
	Engine         engine.AIEngine
	Task           tasks.Task
	AgentNum       int
	SandboxBase    string
	OriginalDir    string
	TaskSourceType      string
	TaskFile        string
	TaskIsFolder    bool
	MaxRetries     int
	RetryDelay     float64
	BrowserEnabled config.BrowserMode
	ModelOverride  string
	EngineArgs     []string
}

// runAgentInSandbox creates a sandbox for a parallel agent, executes the
// AI engine on the task, and returns the result. Matches TS runAgentInSandbox().
func runAgentInSandbox(opts agentSandboxOptions) ParallelAgentResult {
	sandboxDir, result, err := doRunAgentInSandbox(opts)
	if err != nil {
		updateAgentStatusFn(strconv.Itoa(opts.AgentNum), "failed")
		return ParallelAgentResult{
			Task:        opts.Task,
			AgentNum:    opts.AgentNum,
			WorktreeDir: sandboxDir,
			BranchName:  "",
			Result:      nil,
			Error:       err.Error(),
			UsedSandbox: true,
		}
	}

	updateAgentStatusFn(strconv.Itoa(opts.AgentNum), "done")
	return ParallelAgentResult{
		Task:        opts.Task,
		AgentNum:    opts.AgentNum,
		WorktreeDir: sandboxDir,
		BranchName:  "",
		Result:      result,
		UsedSandbox: true,
	}
}

// doRunAgentInSandbox is the inner implementation of runAgentInSandbox.
// Any error returned here triggers the "failed" agent status in the wrapper.
func doRunAgentInSandbox(opts agentSandboxOptions) (sandboxDir string, result *engine.AIResult, err error) {
	// Generate unique sandbox directory
	uniqueSuffix := randomSuffix(6)
	sandboxDir = filepath.Join(opts.SandboxBase, fmt.Sprintf("agent-%d-%s", opts.AgentNum, uniqueSuffix))

	// Create sandbox
	sandboxResult, err := CreateSandbox(SandboxOptions{
		OriginalDir: opts.OriginalDir,
		SandboxDir:  sandboxDir,
		AgentNum:    opts.AgentNum,
	})
	if err != nil {
		return
	}

	ui.LogDebug(fmt.Sprintf("Agent %d: Created sandbox (%d symlinks, %d copies)",
		opts.AgentNum, sandboxResult.SymlinksCreated, sandboxResult.FilesCopied))

	// Copy PRD file or folder to sandbox (same as worktree mode)
	if err = copyTaskFileToWorktree(opts.TaskSourceType, opts.TaskFile, opts.TaskIsFolder, opts.OriginalDir, sandboxDir); err != nil {
		return
	}

	// Ensure .yara/ exists in sandbox
	yarDir := filepath.Join(sandboxDir, config.YarDir)
	if _, statErr := os.Stat(yarDir); os.IsNotExist(statErr) {
		if err = os.MkdirAll(yarDir, 0o755); err != nil {
			return
		}
	}

	// Build prompt (allowCommit: false for sandbox mode)
	prompt := BuildParallelPrompt(ParallelPromptOptions{
		Task:           opts.Task.Title,
		TaskFile:        opts.TaskFile,
		WorkDir:        sandboxDir,
		BrowserEnabled: opts.BrowserEnabled,
		AllowCommit:    BoolPtr(false),
	})

	// Execute with retry
	monitorID := strconv.Itoa(opts.AgentNum)
	writeAgentMetaFn(monitorID, opts.Task.Title, "running", opts.AgentNum, opts.Engine.Name())

	emitEvent("agent.spawned", map[string]any{
		"agentId":   monitorID,
		"agentNum":  opts.AgentNum,
		"taskTitle": opts.Task.Title,
	})
	emitEvent("task.started", map[string]any{
		"taskId":    opts.Task.ID,
		"taskTitle": opts.Task.Title,
		"agentId":   monitorID,
		"agentNum":  opts.AgentNum,
		"iteration": opts.AgentNum,
	})

	engineOpts := &engine.EngineOptions{
		MonitorAgentID: monitorID,
	}
	if opts.ModelOverride != "" {
		engineOpts.ModelOverride = opts.ModelOverride
	}
	if len(opts.EngineArgs) > 0 {
		engineOpts.EngineArgs = opts.EngineArgs
	}

	result, err = WithRetry(func() (*engine.AIResult, error) {
		// Use streaming when available for real-time monitor data
		res, streamErr := opts.Engine.ExecuteStreaming(prompt, sandboxDir, func(step string) {
			emitEvent("agent.progress", map[string]any{
				"agentId": monitorID,
				"step":    step,
			})
		}, engineOpts)
		if streamErr == nil {
			return res, nil
		}
		if !isStreamingNotSupported(streamErr) {
			return nil, streamErr
		}

		// Fall back to non-streaming
		res, execErr := opts.Engine.Execute(prompt, sandboxDir, engineOpts)
		if execErr != nil {
			return nil, execErr
		}
		if !res.Success && res.Error != "" && IsRetryableError(res.Error) {
			return nil, fmt.Errorf("%s", res.Error)
		}
		return res, nil
	}, RetryOptions{
		MaxRetries: opts.MaxRetries,
		RetryDelay: opts.RetryDelay,
	})

	return
}

// randomSuffix generates a random hex string of the given byte length.
// For n=6, produces a 6-character string matching the TS
// Math.random().toString(36).substring(2, 8) pattern.
func randomSuffix(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}
