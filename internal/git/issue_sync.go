package git

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Elsayed91/yara/internal/ui"
)

// SyncPrdToIssue syncs PRD file content to a GitHub issue body.
// This allows tracking task progress in a GitHub issue as documentation.
// Returns true if sync succeeded, false otherwise.
func SyncPrdToIssue(prdFile string, issueNumber int, workDir string) bool {
	// Check if gh CLI is available
	if !IsGhAvailable() {
		ui.LogWarn("Cannot sync: gh CLI not installed or not authenticated")
		return false
	}

	// Read PRD file content
	prdPath := prdFile
	if !filepath.IsAbs(prdFile) {
		prdPath = filepath.Join(workDir, prdFile)
	}

	prdContent, err := os.ReadFile(prdPath)
	if err != nil {
		ui.LogWarn(fmt.Sprintf("Cannot sync: %s not found", prdFile))
		return false
	}

	// Update issue body using gh CLI
	ui.LogDebug(fmt.Sprintf("Syncing %s to issue #%d", prdFile, issueNumber))

	_, exitCode, stderr := runCommand(workDir, "gh", "issue", "edit", fmt.Sprintf("%d", issueNumber), "--body", string(prdContent))
	if exitCode == 0 {
		ui.LogSuccess(fmt.Sprintf("Synced PRD -> GitHub issue #%d", issueNumber))
		return true
	}

	ui.LogWarn(fmt.Sprintf("Failed to sync PRD to issue #%d: %s", issueNumber, stderr))
	return false
}
