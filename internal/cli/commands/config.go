package commands

import (
	"fmt"
	"os"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/ui"
	"github.com/fatih/color"
)

// ShowConfig handles the --config command (show configuration).
func ShowConfig(workDir string) error {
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
		ui.LogWarn("No profile found. Run 'yara --init' first.")
		return nil
	}

	profile := config.LoadProfile(workDir)
	if profile == nil {
		ui.LogError("Failed to load profile")
		return nil
	}

	profilePath, err := config.GetProfilePath(workDir)
	if err != nil {
		return fmt.Errorf("failed to get profile path: %w", err)
	}

	bold := color.New(color.Bold)
	dim := color.New(color.Faint)

	fmt.Println()
	fmt.Printf("%s (%s)\n", bold.Sprint("Yara Profile"), profilePath)
	fmt.Println()

	fmt.Println(bold.Sprint("Project:"))
	projectName := profile.Project.Name
	if projectName == "" {
		projectName = "Unknown"
	}
	fmt.Printf("  Name:      %s\n", projectName)

	projectLanguage := profile.Project.Language
	if projectLanguage == "" {
		projectLanguage = "Unknown"
	}
	fmt.Printf("  Language:  %s\n", projectLanguage)

	if profile.Project.Framework != "" {
		fmt.Printf("  Framework: %s\n", profile.Project.Framework)
	}
	if profile.Project.Description != "" {
		fmt.Printf("  About:     %s\n", profile.Project.Description)
	}
	fmt.Println()


	fmt.Println(bold.Sprint("Rules:"))
	if len(profile.Rules) > 0 {
		for _, rule := range profile.Rules {
			fmt.Printf("  • %s\n", rule)
		}
	} else {
		fmt.Printf("  %s\n", dim.Sprint(`(none - add with: yara --add-rule "...")`))
	}
	fmt.Println()

	if len(profile.Boundaries) > 0 {
		fmt.Println(bold.Sprint("Boundaries:"))
		for _, path := range profile.Boundaries {
			fmt.Printf("  • %s\n", path)
		}
		fmt.Println()
	}

	return nil
}

// AddRuleCommand handles the --add-rule command.
func AddRuleCommand(rule string, workDir string) error {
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
		ui.LogError("No profile found. Run 'yara --init' first.")
		return nil
	}

	if err := config.AddRule(rule, workDir); err != nil {
		ui.LogError(fmt.Sprintf("Failed to add rule: %v", err))
		return nil
	}

	ui.LogSuccess(fmt.Sprintf("Added rule: %s", rule))
	return nil
}
