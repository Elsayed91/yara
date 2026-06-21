package commands

import (
	"fmt"
	"os"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/ui"
	"github.com/fatih/color"
)

// RunInit handles the --init command.
// It initializes the .yara directory with profile and tasks.
func RunInit(workDir string) error {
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

	if initialized {
		ui.LogWarn(".yara/ already exists")
		fmt.Println("To overwrite, delete .yara/ and run again")
		return nil
	}

	detected, err := config.InitConfig(workDir)
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	// Register project in dashboard.db
	trackProject(detected.Name, workDir)

	bold := color.New(color.Bold)
	cyan := color.CyanString

	fmt.Println()
	fmt.Println(bold.Sprint("Detected:"))
	fmt.Printf("  Project:   %s\n", cyan(detected.Name))
	if detected.Language != "" {
		fmt.Printf("  Language:  %s\n", cyan(detected.Language))
	}
	if detected.Framework != "" {
		fmt.Printf("  Framework: %s\n", cyan(detected.Framework))
	}
	if detected.TestCmd != "" {
		fmt.Printf("  Test:      %s\n", cyan(detected.TestCmd))
	}
	if detected.LintCmd != "" {
		fmt.Printf("  Lint:      %s\n", cyan(detected.LintCmd))
	}
	if detected.BuildCmd != "" {
		fmt.Printf("  Build:     %s\n", cyan(detected.BuildCmd))
	}
	fmt.Println()

	ui.LogSuccess("Created .yara/")
	fmt.Println()
	fmt.Printf("  %s  - Project configuration\n", cyan(".yara/profile.yaml"))
	fmt.Printf("  %s       - Task files for loops\n", cyan(".yara/tasks/"))
	fmt.Println()
	fmt.Println(bold.Sprint("Next steps:"))
	fmt.Printf("  1. Add rules:  %s\n", cyan(`yara --add-rule "your rule here"`))
	fmt.Printf("  2. Or edit:    %s\n", cyan(".yara/profile.yaml"))
	fmt.Printf("  3. Run:        %s or %s\n", cyan(`yara "your task"`), cyan("yara --tasks tasks.yaml"))

	return nil
}

// trackProject registers a project in dashboard.db. Best-effort — does not fail init.
func trackProject(name, repoPath string) {
	dbPath, err := config.GetDBPath()
	if err != nil {
		return
	}
	store, err := daemon.NewStore(dbPath)
	if err != nil {
		return
	}
	defer func() { _ = store.Close() }()
	_ = store.TrackProject(name, repoPath)
}
