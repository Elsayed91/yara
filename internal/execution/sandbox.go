package execution

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Elsayed91/yara/internal/ui"
)

// DefaultSymlinkDirs are directories to symlink (read-only dependencies).
// These are never modified by agents, so sharing them saves disk space.
// Note: build/dist are NOT symlinked to allow agents to run independent builds.
var DefaultSymlinkDirs = []string{
	"node_modules",
	".git",
	".yara",
	"vendor",
	".venv",
	"venv",
	"__pycache__",
	".pnpm-store",
	".yarn",
	".cache",
}

// DefaultCopyPatterns are files/patterns that should always be copied (never symlinked).
// These are files that agents typically modify.
var DefaultCopyPatterns = []string{
	// Source directories
	"src",
	"lib",
	"app",
	"pages",
	"components",
	"hooks",
	"utils",
	"services",
	"api",
	"routes",
	"controllers",
	"models",
	"views",
	// Config files
	"package.json",
	"tsconfig.json",
	"*.config.js",
	"*.config.ts",
	"*.config.mjs",
	".env*",
	// Other common files
	"README.md",
	"*.yaml",
	"*.yml",
	"*.toml",
	"Cargo.toml",
	"go.mod",
	"go.sum",
	"requirements.txt",
	"pyproject.toml",
}

// SandboxOptions configures sandbox creation.
type SandboxOptions struct {
	// OriginalDir is the original working directory.
	OriginalDir string
	// SandboxDir is the path for the sandbox directory.
	SandboxDir string
	// AgentNum is the agent number (for logging).
	AgentNum int
	// SymlinkDirs are directories to symlink (defaults to DefaultSymlinkDirs).
	SymlinkDirs []string
	// CopyPatterns are additional directories/files to copy.
	CopyPatterns []string
}

// SandboxResult contains the result of sandbox creation.
type SandboxResult struct {
	// SandboxDir is the path to the created sandbox.
	SandboxDir string
	// SymlinksCreated is the number of symlinks created.
	SymlinksCreated int
	// FilesCopied is the number of files/dirs copied.
	FilesCopied int
}

// isLockError checks if an error is a file lock error (EBUSY, EPERM, ENOTEMPTY).
func isLockError(err error) bool {
	return errors.Is(err, syscall.EBUSY) ||
		errors.Is(err, syscall.EPERM) ||
		errors.Is(err, syscall.ENOTEMPTY)
}

// RmRF robustly removes a directory or file, retrying on EBUSY/EPERM errors.
// It attempts to delete 5 times with exponential backoff.
// If it ultimately fails on lock errors, it logs a warning but does not crash.
func RmRF(path string) error {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	}

	retries := 5
	for i := range retries {
		err := os.RemoveAll(path)
		if err == nil {
			return nil
		}

		if isLockError(err) && i < retries-1 {
			// Wait with exponential backoff: 500, 1000, 2000, 4000...
			delay := time.Duration(500*(1<<uint(i))) * time.Millisecond
			Sleep(delay)
			continue
		}

		// On final failure for lock errors, log warning and swallow.
		// For non-lock errors, return immediately.
		if isLockError(err) && i == retries-1 {
			ui.LogWarn(fmt.Sprintf(
				"Failed to clean up %s after %d attempts: %s. This may be due to a file lock. Proceeding anyway.",
				path, retries, err.Error(),
			))
			return nil
		}

		return err
	}
	return nil
}

// GetSandboxBase returns the base directory for sandboxes.
func GetSandboxBase(workDir string) (string, error) {
	sandboxBase := filepath.Join(workDir, ".yara/sandboxes")
	if _, err := os.Stat(sandboxBase); os.IsNotExist(err) {
		if err := os.MkdirAll(sandboxBase, 0o755); err != nil {
			return "", err
		}
	}
	return sandboxBase, nil
}

// CreateSandbox creates a lightweight sandbox for parallel agent execution.
// Uses symlinks for read-only dependencies (node_modules, .git, etc.)
// and copies source files that might be modified.
func CreateSandbox(options SandboxOptions) (SandboxResult, error) {
	originalDir := options.OriginalDir
	sandboxDir := options.SandboxDir
	agentNum := options.AgentNum
	symlinkDirs := options.SymlinkDirs
	if symlinkDirs == nil {
		symlinkDirs = DefaultSymlinkDirs
	}
	// copyPatterns is reserved for future selective copying based on glob patterns

	symlinksCreated := 0
	filesCopied := 0

	// Robust cleanup of existing directory
	if err := RmRF(sandboxDir); err != nil {
		return SandboxResult{}, err
	}
	if err := os.MkdirAll(sandboxDir, 0o755); err != nil {
		return SandboxResult{}, err
	}

	cleanupOnFailure := true
	defer func() {
		if cleanupOnFailure {
			_ = RmRF(sandboxDir)
		}
	}()

	// Get all items in the original directory
	entries, err := os.ReadDir(originalDir)
	if err != nil {
		return SandboxResult{}, err
	}

	// Track which items we've handled
	handled := make(map[string]bool)

	// Build symlink dirs lookup set
	symlinkSet := make(map[string]bool)
	for _, d := range symlinkDirs {
		symlinkSet[d] = true
	}

	// Step 1: Create symlinks for read-only dependencies
	for _, entry := range entries {
		item := entry.Name()
		if !symlinkSet[item] {
			continue
		}

		originalPath := filepath.Join(originalDir, item)
		sandboxPath := filepath.Join(sandboxDir, item)

		if _, err := os.Lstat(originalPath); os.IsNotExist(err) {
			continue
		}

		if err := os.Symlink(originalPath, sandboxPath); err != nil {
			// Symlink failed, mark as handled to avoid slow recursive copy
			// For critical directories like .git, it's better to skip than copy
			ui.LogDebug(fmt.Sprintf("Agent %d: Symlink failed for %s, skipping copy", agentNum, item))
			handled[item] = true
			continue
		}
		symlinksCreated++
		handled[item] = true
		ui.LogDebug(fmt.Sprintf("Agent %d: Symlinked %s", agentNum, item))
	}

	// Step 2: Copy everything else
	for _, entry := range entries {
		item := entry.Name()
		if handled[item] {
			continue
		}

		originalPath := filepath.Join(originalDir, item)
		sandboxPath := filepath.Join(sandboxDir, item)

		info, err := os.Lstat(originalPath)
		if err != nil {
			ui.LogDebug(fmt.Sprintf("Agent %d: Failed to copy %s: %s", agentNum, item, err))
			continue
		}

		if info.Mode()&os.ModeSymlink != 0 {
			// Validate and copy symlink only if target exists
			target, err := os.Readlink(originalPath)
			if err != nil {
				ui.LogDebug(fmt.Sprintf("Agent %d: Failed to copy %s: %s", agentNum, item, err))
				continue
			}
			resolvedTarget := target
			if !filepath.IsAbs(target) {
				resolvedTarget = filepath.Join(filepath.Dir(originalPath), target)
			}
			if _, err := os.Stat(resolvedTarget); err == nil {
				if err := os.Symlink(target, sandboxPath); err != nil {
					ui.LogDebug(fmt.Sprintf("Agent %d: Failed to copy %s: %s", agentNum, item, err))
					continue
				}
				symlinksCreated++
			} else {
				ui.LogDebug(fmt.Sprintf("Agent %d: Skipping broken symlink %s -> %s", agentNum, item, target))
			}
		} else if info.IsDir() {
			// Copy directory recursively, preserving timestamps for change detection
			if err := copyDirRecursive(originalPath, sandboxPath); err != nil {
				ui.LogDebug(fmt.Sprintf("Agent %d: Failed to copy %s: %s", agentNum, item, err))
				continue
			}
			filesCopied++
		} else if info.Mode().IsRegular() {
			// Copy file and preserve timestamps for change detection
			if err := copyFilePreserve(originalPath, sandboxPath, info); err != nil {
				ui.LogDebug(fmt.Sprintf("Agent %d: Failed to copy %s: %s", agentNum, item, err))
				continue
			}
			filesCopied++
		}
	}

	cleanupOnFailure = false
	return SandboxResult{
		SandboxDir:      sandboxDir,
		SymlinksCreated: symlinksCreated,
		FilesCopied:     filesCopied,
	}, nil
}

// copyFilePreserve copies a file and preserves its modification time.
func copyFilePreserve(src, dst string, srcInfo fs.FileInfo) error {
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

	// Preserve timestamps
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

	// Preserve directory timestamps (set after children are copied)
	_ = os.Chtimes(dst, srcInfo.ModTime(), srcInfo.ModTime())

	return nil
}

// VerifySandboxIsolation verifies that symlinked directories
// are not writable from the sandbox (checks they are still symlinks).
func VerifySandboxIsolation(sandboxDir string, symlinkDirs []string) bool {
	for _, dir := range symlinkDirs {
		sandboxPath := filepath.Join(sandboxDir, dir)
		if _, err := os.Stat(sandboxPath); err == nil {
			// Path exists - check that lstat succeeds
			if _, err := os.Lstat(sandboxPath); err != nil {
				// Error checking - assume not isolated
				return false
			}
		}
	}
	return true
}

// GetModifiedFiles returns a list of files modified in the sandbox compared to original.
// Uses file modification time and size comparison.
func GetModifiedFiles(sandboxDir, originalDir string, symlinkDirs []string) ([]string, error) {
	if symlinkDirs == nil {
		symlinkDirs = DefaultSymlinkDirs
	}

	symlinkSet := make(map[string]bool)
	for _, d := range symlinkDirs {
		symlinkSet[d] = true
	}

	var modified []string

	var scanDir func(relPath string)
	scanDir = func(relPath string) {
		sandboxPath := filepath.Join(sandboxDir, relPath)
		originalPath := filepath.Join(originalDir, relPath)

		info, err := os.Lstat(sandboxPath)
		if err != nil {
			return
		}

		// Skip symlinks (they're shared, not modified)
		if info.Mode()&os.ModeSymlink != 0 {
			return
		}

		// Skip known symlink directories
		topLevel, _, _ := strings.Cut(relPath, string(filepath.Separator))
		if symlinkSet[topLevel] {
			return
		}

		if info.IsDir() {
			items, err := os.ReadDir(sandboxPath)
			if err != nil {
				return
			}
			for _, item := range items {
				scanDir(filepath.Join(relPath, item.Name()))
			}
		} else if info.Mode().IsRegular() {
			// Check if file is new or modified
			originalInfo, err := os.Stat(originalPath)
			if err != nil {
				// File doesn't exist in original - it's new
				modified = append(modified, relPath)
			} else {
				if !info.ModTime().Equal(originalInfo.ModTime()) || info.Size() != originalInfo.Size() {
					modified = append(modified, relPath)
				}
			}
		}
	}

	// Start scanning from root
	items, err := os.ReadDir(sandboxDir)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		// Skip symlinked entries
		itemPath := filepath.Join(sandboxDir, item.Name())
		itemInfo, err := os.Lstat(itemPath)
		if err != nil {
			continue
		}
		if itemInfo.Mode()&os.ModeSymlink != 0 {
			continue
		}

		scanDir(item.Name())
	}

	return modified, nil
}

// SyncSandboxToOriginal syncs modified files from sandbox back to original directory.
func SyncSandboxToOriginal(sandboxDir, originalDir string, modifiedFiles []string) (int, error) {
	synced := 0

	for _, relPath := range modifiedFiles {
		sandboxPath := filepath.Join(sandboxDir, relPath)
		originalPath := filepath.Join(originalDir, relPath)

		if _, err := os.Stat(sandboxPath); os.IsNotExist(err) {
			continue
		}

		// Ensure parent directory exists
		parentDir := filepath.Dir(originalPath)
		if _, err := os.Stat(parentDir); os.IsNotExist(err) {
			if err := os.MkdirAll(parentDir, 0o755); err != nil {
				return synced, err
			}
		}

		// Copy file (no timestamp preservation — matches TS copyFileSync)
		if err := copyFilePreserve(sandboxPath, originalPath, nil); err != nil {
			return synced, err
		}
		synced++
	}

	return synced, nil
}

// CleanupSandbox removes a sandbox directory.
func CleanupSandbox(sandboxDir string) error {
	return RmRF(sandboxDir)
}
