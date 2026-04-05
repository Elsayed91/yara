package commands

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/ui"
)

// RunProfileShow displays the profile.yaml contents.
func RunProfileShow(workDir string) error {
	if workDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("failed to get current directory: %w", err)
		}
		workDir = cwd
	}

	profilePath, err := config.GetProfilePath(workDir)
	if err != nil {
		return fmt.Errorf("failed to get profile path: %w", err)
	}

	data, err := os.ReadFile(profilePath)
	if os.IsNotExist(err) {
		ui.LogError("No profile found. Run 'yara --init' first.")
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to read profile: %w", err)
	}

	fmt.Print(string(data))
	return nil
}

// RunProfileEdit opens profile.yaml in the user's editor.
func RunProfileEdit(workDir string) error {
	if workDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("failed to get current directory: %w", err)
		}
		workDir = cwd
	}

	profilePath, err := config.GetProfilePath(workDir)
	if err != nil {
		return fmt.Errorf("failed to get profile path: %w", err)
	}

	if _, err := os.Stat(profilePath); os.IsNotExist(err) {
		ui.LogError("No profile found. Run 'yara --init' first.")
		return nil
	}

	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}

	cmd := exec.Command(editor, profilePath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
