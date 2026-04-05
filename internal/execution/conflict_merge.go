package execution

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/tasks"
	"github.com/Elsayed91/yara/internal/ui"
)

// BranchMeta carries task context for a branch being merged.
// This links a git branch back to the task/pipeline that produced it.
type BranchMeta struct {
	Branch    string
	TaskTitle string
	TaskID    string
	Pipeline  string
}

// MergeOptions configures the conflict-aware merge phase.
type MergeOptions struct {
	// Branches to merge, with task metadata.
	Branches []BranchMeta
	// TargetBranch to merge into.
	TargetBranch string
	// Engine for AI conflict resolution (may be nil if AIResolve is false).
	Engine engine.AIEngine
	// WorkDir is the repository root.
	WorkDir string
	// ModelOverride for the AI engine.
	ModelOverride string
	// EngineArgs for the AI engine.
	EngineArgs []string
	// AIResolve controls whether AI conflict resolution is attempted.
	AIResolve bool
	// ConflictState for persisting conflicts (may be nil for legacy callers).
	ConflictState *ConflictState
	// Mode is the execution mode ("sequential", "parallel", "pipeline").
	Mode string
	// AllTasks provides full task list for computing blocked tasks.
	AllTasks []BlockedTaskCandidate
}

// MergeOutcome summarizes what happened during the merge phase.
type MergeOutcome struct {
	Merged          []string
	Failed          []string
	ConflictEntries []*ConflictEntry
}

// MergeWithConflictTracking performs the merge phase with full conflict lifecycle:
//  1. Parallel pre-merge analysis
//  2. Sort by conflict likelihood
//  3. Sequential merges with AI resolution (if enabled)
//  4. On failure: persist conflict, compute blocked tasks, emit events
//  5. Parallel branch deletion for successful merges
//
// This replaces mergeCompletedBranches for callers that have a MergeOptions.
// The original function is preserved for backward compatibility.
func MergeWithConflictTracking(opts MergeOptions) MergeOutcome {
	outcome := MergeOutcome{}

	if len(opts.Branches) == 0 {
		return outcome
	}

	branchNames := make([]string, len(opts.Branches))
	branchMetaMap := make(map[string]BranchMeta, len(opts.Branches))
	for i, bm := range opts.Branches {
		branchNames[i] = bm.Branch
		branchMetaMap[bm.Branch] = bm
	}

	mergeStartTime := time.Now()
	ui.LogInfo(fmt.Sprintf("\nMerge phase: merging %d branch(es) into %s", len(branchNames), opts.TargetBranch))

	// Stage 1: Parallel pre-merge analysis
	ui.LogDebug("Analyzing branches for potential conflicts...")
	analyses := make([]git.PreMergeAnalysis, len(branchNames))
	var analysisWg sync.WaitGroup
	for i, branch := range branchNames {
		analysisWg.Add(1)
		go func(idx int, b string) {
			defer analysisWg.Done()
			analyses[idx] = git.AnalyzePreMerge(b, opts.TargetBranch, opts.WorkDir)
		}(i, branch)
	}
	analysisWg.Wait()

	// Stage 2: Sort by conflict likelihood (merge clean ones first)
	sortedAnalyses := git.SortByConflictLikelihood(analyses)
	sortedBranches := make([]string, len(sortedAnalyses))
	for i, a := range sortedAnalyses {
		sortedBranches[i] = a.Branch
	}

	if len(sortedBranches) > 0 && sortedBranches[0] != branchNames[0] {
		ui.LogDebug("Reordered branches to minimize conflicts")
	}

	// Stage 3: Sequential merges
	for _, branch := range sortedBranches {
		var fileCount int
		for _, a := range analyses {
			if a.Branch == branch {
				fileCount = a.FileCount
				break
			}
		}

		fileSuffix := "s"
		if fileCount == 1 {
			fileSuffix = ""
		}
		ui.LogInfo(fmt.Sprintf("Merging %s... (%d file%s changed)", branch, fileCount, fileSuffix))

		mergeResult := git.MergeAgentBranch(branch, opts.TargetBranch, opts.WorkDir)
		meta := branchMetaMap[branch]

		if mergeResult.Success {
			ui.LogSuccess(fmt.Sprintf("Merged %s", branch))
			outcome.Merged = append(outcome.Merged, branch)

			emitEvent("merge.completed", map[string]any{
				"branch":       branch,
				"targetBranch": opts.TargetBranch,
				"taskTitle":    meta.TaskTitle,
				"pipeline":     meta.Pipeline,
			})
			continue
		}

		if mergeResult.HasConflicts && len(mergeResult.ConflictedFiles) > 0 {
			aiAttempted := false
			aiError := ""

			// Try AI resolution if enabled.
			if opts.AIResolve && opts.Engine != nil {
				aiAttempted = true
				ui.LogWarn(fmt.Sprintf("Merge conflict in %s, attempting AI resolution...", branch))

				resolved, _ := ResolveConflictsWithAI(opts.Engine, mergeResult.ConflictedFiles, branch, opts.WorkDir, opts.ModelOverride, opts.EngineArgs)
				if resolved {
					ui.LogSuccess(fmt.Sprintf("Resolved conflicts and merged %s", branch))
					outcome.Merged = append(outcome.Merged, branch)

					emitEvent(string(EventConflictResolved), map[string]any{
						"branch":       branch,
						"targetBranch": opts.TargetBranch,
						"method":       "ai_auto",
						"taskTitle":    meta.TaskTitle,
						"pipeline":     meta.Pipeline,
					})
					continue
				}
				aiError = "AI failed to resolve all conflict markers"
			}

			// Merge failed — abort and escalate.
			git.AbortMerge(opts.WorkDir)
			outcome.Failed = append(outcome.Failed, branch)

			// Compute blocked tasks.
			blocked := ComputeBlockedTasks(meta.TaskTitle, meta.Pipeline, opts.AllTasks, opts.Mode)

			// Persist conflict state.
			if opts.ConflictState != nil {
				entry, err := opts.ConflictState.AddConflict(ConflictEntry{
					Branch:          branch,
					TargetBranch:    opts.TargetBranch,
					ConflictedFiles: mergeResult.ConflictedFiles,
					Status:          "pending",
					TaskTitle:       meta.TaskTitle,
					TaskID:          meta.TaskID,
					Pipeline:        meta.Pipeline,
					AIAttempted:     aiAttempted,
					AIError:         aiError,
					BlockedTasks:    blocked,
				})
				if err != nil {
					ui.LogError(fmt.Sprintf("Failed to persist conflict: %s", err))
				} else {
					outcome.ConflictEntries = append(outcome.ConflictEntries, entry)
					logConflictEscalation(entry)
				}
			}

			// Emit conflict event for the web UI.
			emitEvent(string(EventConflictDetected), map[string]any{
				"branch":          branch,
				"targetBranch":    opts.TargetBranch,
				"conflictedFiles": mergeResult.ConflictedFiles,
				"taskTitle":       meta.TaskTitle,
				"taskId":          meta.TaskID,
				"pipeline":        meta.Pipeline,
				"aiAttempted":     aiAttempted,
				"aiError":         aiError,
				"blockedTasks":    blocked,
			})

		} else {
			// Non-conflict merge failure.
			errMsg := mergeResult.Error
			if errMsg == "" {
				errMsg = "Unknown merge error"
			}
			ui.LogError(fmt.Sprintf("Failed to merge %s: %s", branch, errMsg))
			git.AbortMerge(opts.WorkDir)
			outcome.Failed = append(outcome.Failed, branch)

			emitEvent("merge.failed", map[string]any{
				"branch":       branch,
				"targetBranch": opts.TargetBranch,
				"error":        errMsg,
				"taskTitle":    meta.TaskTitle,
				"pipeline":     meta.Pipeline,
			})
		}
	}

	// Stage 4: Parallel branch deletion for merged branches.
	if len(outcome.Merged) > 0 {
		var deleteWg sync.WaitGroup
		for _, branch := range outcome.Merged {
			deleteWg.Add(1)
			go func(b string) {
				defer deleteWg.Done()
				if git.DeleteLocalBranch(b, opts.WorkDir, true) {
					ui.LogDebug(fmt.Sprintf("Deleted merged branch: %s", b))
				}
			}(branch)
		}
		deleteWg.Wait()
	}

	// Summary.
	mergeDuration := ui.FormatDuration(time.Since(mergeStartTime).Milliseconds())
	if len(outcome.Merged) > 0 {
		ui.LogSuccess(fmt.Sprintf("Successfully merged %d branch(es) in %s", len(outcome.Merged), mergeDuration))
	}
	if len(outcome.Failed) > 0 {
		ui.LogWarn(fmt.Sprintf("Failed to merge %d branch(es): %s", len(outcome.Failed), strings.Join(outcome.Failed, ", ")))
		if len(outcome.ConflictEntries) > 0 {
			ui.LogInfo("Conflicts have been escalated to the web UI for resolution.")
			for _, ce := range outcome.ConflictEntries {
				if len(ce.BlockedTasks) > 0 {
					titles := make([]string, len(ce.BlockedTasks))
					for i, bt := range ce.BlockedTasks {
						titles[i] = bt.Title
					}
					ui.LogWarn(fmt.Sprintf("  %s blocks %d task(s): %s", ce.Branch, len(ce.BlockedTasks), strings.Join(titles, ", ")))
				}
			}
		} else {
			ui.LogInfo("These branches have been preserved for manual review.")
		}
	}

	return outcome
}

// logConflictEscalation logs a clear summary when a conflict is escalated.
func logConflictEscalation(entry *ConflictEntry) {
	ui.LogError(fmt.Sprintf("Conflict escalated: %s", entry.Branch))
	ui.LogInfo(fmt.Sprintf("  Task: %s", entry.TaskTitle))
	if entry.Pipeline != "" {
		ui.LogInfo(fmt.Sprintf("  Pipeline: %s", entry.Pipeline))
	}
	ui.LogInfo(fmt.Sprintf("  Files: %s", strings.Join(entry.ConflictedFiles, ", ")))
	if entry.AIAttempted {
		ui.LogInfo(fmt.Sprintf("  AI attempted: yes (%s)", entry.AIError))
	} else {
		ui.LogInfo("  AI attempted: no (disabled by config)")
	}
	if len(entry.BlockedTasks) > 0 {
		ui.LogWarn(fmt.Sprintf("  Blocking %d subsequent task(s)", len(entry.BlockedTasks)))
	}
}

// Event type constants used in this file (matching events.EventType values).
const (
	EventConflictDetected = "merge.conflict_detected"
	EventConflictResolved = "merge.conflict_resolved"
)

// BuildBranchMeta creates BranchMeta from a task and branch name.
// Convenience helper for callers constructing MergeOptions.
func BuildBranchMeta(branch string, task tasks.Task) BranchMeta {
	return BranchMeta{
		Branch:    branch,
		TaskTitle: task.Title,
		TaskID:    task.ID,
		Pipeline:  task.Pipeline,
	}
}
