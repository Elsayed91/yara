package execution

import (
	"fmt"
	"strings"

	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/git"
	"github.com/Elsayed91/yara/internal/ui"
)

// getConflictedFilesFunc and completeMergeFunc are overridable for testing.
var getConflictedFilesFunc = git.GetConflictedFiles
var completeMergeFunc = git.CompleteMerge

// BuildConflictResolutionPrompt builds a prompt for AI-assisted conflict resolution.
func BuildConflictResolutionPrompt(conflictedFiles []string, branchName string) string {
	var items []string
	for _, f := range conflictedFiles {
		items = append(items, "  - "+f)
	}
	fileList := strings.Join(items, "\n")

	return fmt.Sprintf(`You are resolving a git merge conflict. The following files have conflicts after merging branch "%s":

%s

For each conflicted file:
1. Read the file to see the conflict markers (<<<<<<, =======, >>>>>>>)
2. Understand what both versions are trying to do
3. Edit the file to resolve the conflict by combining both changes appropriately
4. Remove ALL conflict markers - the file should be valid code with no markers remaining
5. Make sure the resulting code is syntactically valid and logically correct

After resolving all conflicts in all files:
1. Run 'git add' on each resolved file to stage it
2. Run 'git commit --no-edit' to complete the merge

Important: Do not create new commits for individual file resolutions. Only run 'git commit --no-edit' once at the very end after ALL files are resolved and staged.`, branchName, fileList)
}

// ResolveConflictsWithAI attempts to resolve merge conflicts using AI.
// Returns true if conflicts were successfully resolved.
func ResolveConflictsWithAI(
	eng engine.AIEngine,
	conflictedFiles []string,
	branchName string,
	workDir string,
	modelOverride string,
	engineArgs []string,
) (bool, error) {
	if len(conflictedFiles) == 0 {
		return true, nil
	}

	ui.LogInfo(fmt.Sprintf("Attempting AI-assisted conflict resolution for %d file(s)...", len(conflictedFiles)))
	ui.LogDebug(fmt.Sprintf("Conflicted files: %s", strings.Join(conflictedFiles, ", ")))

	prompt := BuildConflictResolutionPrompt(conflictedFiles, branchName)
	opts := &engine.EngineOptions{}
	if modelOverride != "" {
		opts.ModelOverride = modelOverride
	}
	if len(engineArgs) > 0 {
		opts.EngineArgs = engineArgs
	}

	result, err := eng.Execute(prompt, workDir, opts)
	if err != nil {
		ui.LogError(fmt.Sprintf("AI conflict resolution error: %s", err.Error()))
		return false, nil
	}

	if result.Success {
		// Check if AI successfully resolved all conflicts
		remainingConflicts, err := getConflictedFilesFunc(workDir)
		if err != nil {
			ui.LogError(fmt.Sprintf("AI conflict resolution error: %s", err.Error()))
			return false, nil
		}
		if len(remainingConflicts) > 0 {
			ui.LogError(fmt.Sprintf("AI did not resolve all conflicts. Remaining: %s", strings.Join(remainingConflicts, ", ")))
			return false, nil
		}

		// Try to complete the merge (AI may have staged but not committed)
		completed := completeMergeFunc(workDir, conflictedFiles)
		if completed {
			ui.LogInfo("AI successfully resolved merge conflicts")
			return true, nil
		}

		// If CompleteMerge returned false but no conflicts remain,
		// the AI likely already committed
		ui.LogDebug("Merge appears to be already completed by AI")
		return true, nil
	}

	errMsg := result.Error
	if errMsg == "" {
		errMsg = "Unknown error"
	}
	ui.LogError(fmt.Sprintf("AI conflict resolution failed: %s", errMsg))
	return false, nil
}
