package git

import (
	"fmt"
	"sort"
	"strings"
)

// MergeResult is the result of a merge operation.
type MergeResult struct {
	Success                bool
	HasConflicts           bool
	ConflictedFiles        []string
	PotentialConflictFiles []string
	Error                  string
}

// PreMergeAnalysis is the result of analyzing a branch before merging.
type PreMergeAnalysis struct {
	Branch       string
	FilesChanged []string
	FileCount    int
}

func parseGitFileList(output string) []string {
	var files []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, line)
		}
	}
	return files
}

func getPotentialConflictFiles(branchName, targetBranch, workDir string) []string {
	mergeBaseOut, err := RunGit(workDir, "merge-base", targetBranch, branchName)
	if err != nil {
		return nil
	}
	mergeBase := strings.TrimSpace(mergeBaseOut)
	if mergeBase == "" {
		return nil
	}

	branchDiff, err := RunGit(workDir, "diff", "--name-only", mergeBase+".."+branchName)
	if err != nil {
		return nil
	}
	targetDiff, err := RunGit(workDir, "diff", "--name-only", mergeBase+".."+targetBranch)
	if err != nil {
		return nil
	}

	branchFiles := make(map[string]bool)
	for _, f := range parseGitFileList(branchDiff) {
		branchFiles[f] = true
	}

	var overlap []string
	for _, f := range parseGitFileList(targetDiff) {
		if branchFiles[f] {
			overlap = append(overlap, f)
		}
	}
	return overlap
}

// MergeAgentBranch merges an agent branch into a target branch.
// Matches the TS reference: always returns a result, never returns a Go error.
func MergeAgentBranch(branchName, targetBranch, workDir string) MergeResult {
	potentialConflictFiles := getPotentialConflictFiles(branchName, targetBranch, workDir)
	var potentialConflicts []string
	if len(potentialConflictFiles) > 0 {
		potentialConflicts = potentialConflictFiles
	}

	// Checkout target branch
	if _, err := RunGit(workDir, "checkout", targetBranch); err != nil {
		return MergeResult{
			Success:                false,
			HasConflicts:           false,
			PotentialConflictFiles: potentialConflicts,
			Error:                  err.Error(),
		}
	}

	// Attempt merge
	_, mergeErr := RunGit(workDir, "merge", branchName, "--no-ff", "-m",
		fmt.Sprintf("Merge %s into %s", branchName, targetBranch))
	if mergeErr == nil {
		return MergeResult{
			Success:                true,
			HasConflicts:           false,
			PotentialConflictFiles: potentialConflicts,
		}
	}

	// Check if we have conflicts
	conflictedFiles, err := GetConflictedFiles(workDir)
	if err != nil {
		return MergeResult{
			Success:                false,
			HasConflicts:           false,
			PotentialConflictFiles: potentialConflicts,
			Error:                  err.Error(),
		}
	}
	if len(conflictedFiles) > 0 {
		return MergeResult{
			Success:                false,
			HasConflicts:           true,
			ConflictedFiles:        conflictedFiles,
			PotentialConflictFiles: potentialConflicts,
		}
	}

	// Some other merge error
	return MergeResult{
		Success:                false,
		HasConflicts:           false,
		PotentialConflictFiles: potentialConflicts,
		Error:                  mergeErr.Error(),
	}
}

// CreateIntegrationBranch creates an integration branch for a parallel group.
func CreateIntegrationBranch(groupNum int, baseBranch, workDir string) (string, error) {
	branchName := fmt.Sprintf("yara/integration-group-%d", groupNum)

	if _, err := RunGit(workDir, "checkout", baseBranch); err != nil {
		return "", fmt.Errorf("git checkout %s: %w", baseBranch, err)
	}

	// Delete the branch if it exists
	_, _ = RunGit(workDir, "branch", "-D", branchName)

	// Create new branch from base
	if _, err := RunGit(workDir, "checkout", "-b", branchName); err != nil {
		return "", fmt.Errorf("create branch %s: %w", branchName, err)
	}

	return branchName, nil
}

// MergeIntoBranch merges multiple source branches into a target branch.
// Matches the TS reference: returns succeeded, failed, conflicted lists.
func MergeIntoBranch(sourceBranches []string, targetBranch, workDir string) (succeeded, failed, conflicted []string) {
	for _, branch := range sourceBranches {
		result := MergeAgentBranch(branch, targetBranch, workDir)
		if result.Success {
			succeeded = append(succeeded, branch)
		} else if result.HasConflicts {
			conflicted = append(conflicted, branch)
		} else {
			failed = append(failed, branch)
		}
	}
	return succeeded, failed, conflicted
}

// GetConflictedFiles returns files with merge conflicts.
func GetConflictedFiles(workDir string) ([]string, error) {
	out, err := RunGit(workDir, "-c", "core.quotepath=false", "status", "--porcelain")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		if len(line) < 3 {
			continue
		}
		x, y := line[0], line[1]
		// Conflict statuses: UU, AA, DD, AU, UA, DU, UD
		isConflict := x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D')
		if isConflict {
			file := strings.TrimSpace(line[3:])
			if file != "" {
				files = append(files, file)
			}
		}
	}
	return files, nil
}

// AbortMerge aborts an in-progress merge. Ignores errors (no merge in progress).
func AbortMerge(workDir string) {
	_, _ = RunGit(workDir, "merge", "--abort")
}

// DeleteLocalBranch deletes a local branch. Returns false if deletion fails.
func DeleteLocalBranch(branchName, workDir string, force bool) bool {
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err := RunGit(workDir, "branch", flag, branchName)
	return err == nil
}

// CompleteMerge stages the resolved files and commits the merge.
// Returns false if conflicts remain or if staging/commit fails.
func CompleteMerge(workDir string, resolvedFiles []string) bool {
	remaining, err := GetConflictedFiles(workDir)
	if err != nil || len(remaining) > 0 {
		return false
	}

	for _, file := range resolvedFiles {
		if _, err := RunGit(workDir, "add", file); err != nil {
			return false
		}
	}

	_, err = RunGit(workDir, "commit", "--no-edit")
	return err == nil
}

// IsMergeInProgress returns true if a merge is currently in progress.
func IsMergeInProgress(workDir string) (bool, error) {
	files, err := GetConflictedFiles(workDir)
	if err != nil {
		return false, err
	}
	if len(files) > 0 {
		return true, nil
	}
	// Check for MERGING state in branch status
	out, err := RunGit(workDir, "status", "--porcelain", "-b")
	if err != nil {
		return false, err
	}
	return strings.Contains(out, "MERGING"), nil
}

// BranchExists returns true if a local branch exists.
func BranchExists(branchName, workDir string) (bool, error) {
	out, err := RunGit(workDir, "branch", "--list", branchName)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// AnalyzePreMerge analyzes a branch before merging to predict potential conflicts.
// Uses three-dot diff notation to show changes since the branches diverged.
func AnalyzePreMerge(branch, targetBranch, workDir string) PreMergeAnalysis {
	out, err := RunGit(workDir, "diff", targetBranch+"..."+branch, "--name-only")
	if err != nil {
		return PreMergeAnalysis{Branch: branch}
	}
	filesChanged := parseGitFileList(out)
	return PreMergeAnalysis{
		Branch:       branch,
		FilesChanged: filesChanged,
		FileCount:    len(filesChanged),
	}
}

// CalculateConflictScore calculates the conflict likelihood for a branch relative to others.
// Returns a score where higher means more likely to conflict.
func CalculateConflictScore(branchAnalysis PreMergeAnalysis, allAnalyses []PreMergeAnalysis) int {
	conflictScore := 0
	branchFiles := make(map[string]bool, len(branchAnalysis.FilesChanged))
	for _, f := range branchAnalysis.FilesChanged {
		branchFiles[f] = true
	}

	for _, other := range allAnalyses {
		if other.Branch == branchAnalysis.Branch {
			continue
		}
		for _, file := range other.FilesChanged {
			if branchFiles[file] {
				conflictScore++
			}
		}
	}
	return conflictScore
}

// SortByConflictLikelihood sorts branches by conflict likelihood (lowest first).
// Secondary sort by file count (ascending) — simpler changes merge first.
func SortByConflictLikelihood(analyses []PreMergeAnalysis) []PreMergeAnalysis {
	type withScore struct {
		analysis PreMergeAnalysis
		score    int
	}
	withScores := make([]withScore, len(analyses))
	for i, a := range analyses {
		withScores[i] = withScore{analysis: a, score: CalculateConflictScore(a, analyses)}
	}

	sort.SliceStable(withScores, func(i, j int) bool {
		if withScores[i].score != withScores[j].score {
			return withScores[i].score < withScores[j].score
		}
		return withScores[i].analysis.FileCount < withScores[j].analysis.FileCount
	})

	result := make([]PreMergeAnalysis, len(analyses))
	for i, ws := range withScores {
		result[i] = ws.analysis
	}
	return result
}
