package config

// Environment Variables Reference
//
// This table cross-references all environment variables read by the yara binary
// to their original TypeScript source locations in the Yara CLI.
//
// | Variable            | Purpose                          | Default | TS Source                              |
// |---------------------|----------------------------------|---------|----------------------------------------|
// | GITHUB_TOKEN        | GitHub API authentication        | ""      | cli/src/tasks/github.ts:43             |
// | PORT                | Monitor server port              | "3456"  | cli/src/cli/commands/monitor.ts:8      |
// | (build-time)        | CLI version for telemetry        | "0.0.0" | set via -ldflags at build time         |
//
// Note: The TypeScript implementation also spreads process.env when spawning
// subprocesses (engines/base.ts), which passes all environment variables to
// child processes. This behavior is maintained in the Go implementation.

import (
	"os"
)

// GetGitHubToken returns the GITHUB_TOKEN environment variable for GitHub API authentication.
// Returns empty string if not set.
func GetGitHubToken() string {
	return os.Getenv("GITHUB_TOKEN")
}

// GetMonitorPort returns the PORT environment variable for the monitor server.
// Defaults to "3456" if not set, matching Yara's behavior.
func GetMonitorPort() string {
	port := os.Getenv("PORT")
	if port == "" {
		return "3456"
	}
	return port
}

// Version is set at build time via -ldflags "-X github.com/Elsayed91/yara/internal/config.Version=x.y.z".
var Version = "0.0.0"

// GetCLIVersion returns the CLI version for telemetry.
func GetCLIVersion() string {
	return Version
}
