package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/ui"
)

// RunTrack registers the current project in dashboard.db for webapp discovery.
func RunTrack(workDir string) error {
	if workDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("failed to get current directory: %w", err)
		}
		workDir = cwd
	}

	initialized, err := config.IsInitialized(workDir)
	if err != nil {
		return fmt.Errorf("failed to check initialization status: %w", err)
	}
	if !initialized {
		ui.LogError("No .yara/ directory found. Run 'yara --init' first.")
		return nil
	}

	profile := config.LoadProfile(workDir)
	name := filepath.Base(workDir)
	if profile != nil && profile.Project.Name != "" {
		name = profile.Project.Name
	}

	dbPath, err := config.GetDBPath()
	if err != nil {
		return fmt.Errorf("failed to get dashboard DB path: %w", err)
	}

	store, err := daemon.NewStore(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open dashboard DB: %w", err)
	}
	defer func() { _ = store.Close() }()

	if err := store.TrackProject(name, workDir); err != nil {
		return fmt.Errorf("failed to track project: %w", err)
	}

	ui.LogSuccess(fmt.Sprintf("Tracking project %q at %s", name, workDir))
	return nil
}

// RunUntrack removes the current project from dashboard.db.
func RunUntrack(workDir string) error {
	if workDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("failed to get current directory: %w", err)
		}
		workDir = cwd
	}

	dbPath, err := config.GetDBPath()
	if err != nil {
		return fmt.Errorf("failed to get dashboard DB path: %w", err)
	}

	store, err := daemon.NewStore(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open dashboard DB: %w", err)
	}
	defer func() { _ = store.Close() }()

	// Find project by path
	project, err := store.GetProjectByPath(workDir)
	if err != nil {
		return fmt.Errorf("failed to look up project: %w", err)
	}
	if project == nil {
		ui.LogWarn("This project is not being tracked.")
		return nil
	}

	if err := store.UntrackProject(project.Name, project.RepoPath); err != nil {
		return fmt.Errorf("failed to untrack project: %w", err)
	}

	ui.LogSuccess(fmt.Sprintf("Untracked project %q", project.Name))
	return nil
}
