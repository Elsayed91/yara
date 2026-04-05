package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	YarDir      = ".yara" // used for both project-local (<project>/.yara/) and global (~/.yara/)
	ProfileFile = "profile.yaml"
	TasksDir    = "tasks"
	DBFile      = "yara.db"
)

// GetDBPath returns the path to the global yara database.
func GetDBPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, YarDir, DBFile), nil
}

// resolveWorkDir returns workDir if non-empty, otherwise the current working directory.
func resolveWorkDir(workDir string) (string, error) {
	if workDir != "" {
		return workDir, nil
	}
	return os.Getwd()
}

// GetYarDir returns the full path to the .yara directory.
func GetYarDir(workDir string) (string, error) {
	wd, err := resolveWorkDir(workDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(wd, YarDir), nil
}

// GetProfilePath returns the full path to the profile file.
func GetProfilePath(workDir string) (string, error) {
	wd, err := resolveWorkDir(workDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(wd, YarDir, ProfileFile), nil
}

// GetTasksDir returns the full path to the tasks directory.
func GetTasksDir(workDir string) (string, error) {
	wd, err := resolveWorkDir(workDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(wd, YarDir, TasksDir), nil
}

// IsInitialized checks if yara is initialized in the directory.
func IsInitialized(workDir string) (bool, error) {
	profilePath, err := GetProfilePath(workDir)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(profilePath)
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

// defaultProfile returns a Profile with all zero-value defaults and non-nil slices.
func defaultProfile() *Profile {
	return &Profile{
		Rules:      []string{},
		Boundaries: []string{},
	}
}

// ensureProfileDefaults ensures nil slices are replaced with empty slices.
func ensureProfileDefaults(p *Profile) {
	if p.Rules == nil {
		p.Rules = []string{}
	}
	if p.Boundaries == nil {
		p.Boundaries = []string{}
	}
}

// LoadProfile reads and parses the profile from .yara/profile.yaml.
// Returns nil if the profile file does not exist.
// On parse error, warns to stderr and returns a default profile.
func LoadProfile(workDir string) *Profile {
	profilePath, err := GetProfilePath(workDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to resolve profile path: %v\n", err)
		return defaultProfile()
	}

	data, err := os.ReadFile(profilePath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to read profile at %s: %v\n", profilePath, err)
		return defaultProfile()
	}

	var p Profile
	if err := yaml.Unmarshal(data, &p); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to parse profile at %s: %v\n", profilePath, err)
		return defaultProfile()
	}

	ensureProfileDefaults(&p)
	return &p
}

// LoadRules returns the rules from the profile.
func LoadRules(workDir string) []string {
	p := LoadProfile(workDir)
	if p == nil {
		return []string{}
	}
	return p.Rules
}

// LoadBoundaries returns the boundary paths from the profile.
func LoadBoundaries(workDir string) []string {
	p := LoadProfile(workDir)
	if p == nil {
		return []string{}
	}
	return p.Boundaries
}

// LoadProjectContext returns project name and description as a formatted string.
func LoadProjectContext(workDir string) string {
	p := LoadProfile(workDir)
	if p == nil {
		return ""
	}

	var parts []string
	if p.Project.Name != "" {
		parts = append(parts, "Project: "+p.Project.Name)
	}
	if p.Project.Description != "" {
		parts = append(parts, "Description: "+p.Project.Description)
	}

	return strings.Join(parts, "\n")
}
