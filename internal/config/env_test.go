package config

import (
	"os"
	"testing"
)

func TestGetGitHubToken(t *testing.T) {
	tests := []struct {
		name     string
		envValue string
		want     string
	}{
		{
			name:     "reads GITHUB_TOKEN from environment",
			envValue: "ghp_test123token",
			want:     "ghp_test123token",
		},
		{
			name:     "returns empty string when not set",
			envValue: "",
			want:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Set up env
			if tt.envValue != "" {
				_ = os.Setenv("GITHUB_TOKEN", tt.envValue)
				defer func() { _ = os.Unsetenv("GITHUB_TOKEN") }()
			} else {
				_ = os.Unsetenv("GITHUB_TOKEN")
			}

			got := GetGitHubToken()
			if got != tt.want {
				t.Errorf("GetGitHubToken() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetCLIVersion(t *testing.T) {
	t.Run("returns default 0.0.0 when not set via ldflags", func(t *testing.T) {
		// Reset to default
		old := Version
		Version = "0.0.0"
		defer func() { Version = old }()

		got := GetCLIVersion()
		if got != "0.0.0" {
			t.Errorf("GetCLIVersion() = %q, want %q", got, "0.0.0")
		}
	})

	t.Run("returns version set via ldflags", func(t *testing.T) {
		old := Version
		Version = "1.2.3"
		defer func() { Version = old }()

		got := GetCLIVersion()
		if got != "1.2.3" {
			t.Errorf("GetCLIVersion() = %q, want %q", got, "1.2.3")
		}
	})
}
