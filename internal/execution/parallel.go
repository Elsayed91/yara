package execution

import (
	"fmt"
	"io"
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
	// Find or create worktree (deterministic: reuses existing on resume).
	var reused bool
	worktreeDir, branchName, reused, err = git.FindOrCreateWorktree(
		opts.Task.Title,
		opts.Task.Title,
		opts.BaseBranch,
		opts.WorktreeBase,
		opts.OriginalDir,
	)
	if err != nil {
		return
	}
	if err = git.LockWorktree(worktreeDir); err != nil {
		return
	}
	defer git.UnlockWorktree(worktreeDir)

	verb := "Created"
	if reused {
		verb = "Reusing"
	}
	ui.LogDebug(fmt.Sprintf("Agent %d: %s worktree at %s", opts.AgentNum, verb, worktreeDir))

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

// copyFilePreserve copies a file and preserves its modification time.
func copyFilePreserve(src, dst string, srcInfo os.FileInfo) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return err
	}

	if err := dstFile.Close(); err != nil {
		return err
	}

	if srcInfo != nil {
		_ = os.Chtimes(dst, srcInfo.ModTime(), srcInfo.ModTime())
	}

	return nil
}

// copyDirRecursive recursively copies a directory, preserving timestamps.
func copyDirRecursive(src, dst string) error {
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dst, srcInfo.Mode().Perm()); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		info, err := os.Lstat(srcPath)
		if err != nil {
			return err
		}

		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(srcPath)
			if err != nil {
				return err
			}
			if err := os.Symlink(target, dstPath); err != nil {
				return err
			}
		case info.IsDir():
			if err := copyDirRecursive(srcPath, dstPath); err != nil {
				return err
			}
		default:
			if err := copyFilePreserve(srcPath, dstPath, info); err != nil {
				return err
			}
		}
	}

	_ = os.Chtimes(dst, srcInfo.ModTime(), srcInfo.ModTime())

	return nil
}
