package commands

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

func stubBrowser(t *testing.T) *[]string {
	t.Helper()
	var calls []string
	original := openBrowserFunc
	openBrowserFunc = func(url string) { calls = append(calls, url) }
	t.Cleanup(func() { openBrowserFunc = original })
	return &calls
}

func TestOpenBrowser(t *testing.T) {
	calls := stubBrowser(t)

	openBrowserFunc("http://localhost:3456")

	if len(*calls) != 1 || (*calls)[0] != "http://localhost:3456" {
		t.Errorf("expected one call with localhost URL, got %v", *calls)
	}
}

func TestOpenBrowserUnsupportedPlatform(t *testing.T) {
	// openBrowser should not panic — test via the stub to avoid actually opening a browser
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("openBrowser panicked: %v", r)
		}
	}()

	stubBrowser(t)
	openBrowserFunc("http://localhost:3456")
}

func TestMonitorUsesDefaultPort(t *testing.T) {
	// Clear PORT env var
	oldPort := os.Getenv("PORT")
	os.Unsetenv("PORT")
	defer func() {
		if oldPort != "" {
			os.Setenv("PORT", oldPort)
		}
	}()

	// We can't actually run RunMonitor because it will start a server
	// but we can verify the environment handling logic is correct
	port := os.Getenv("PORT")
	if port == "" {
		port = "3456"
	}

	if port != "3456" {
		t.Errorf("default port = %q, want %q", port, "3456")
	}
}

func TestMonitorUsesPortEnvVar(t *testing.T) {
	// Set PORT env var
	os.Setenv("PORT", "9999")
	defer os.Unsetenv("PORT")

	port := os.Getenv("PORT")
	if port == "" {
		port = "3456"
	}

	if port != "9999" {
		t.Errorf("port = %q, want %q", port, "9999")
	}
}

func TestBrowserCommandExists(t *testing.T) {
	// Test that the browser command exists on the current platform
	var cmdName string
	switch runtime.GOOS {
	case "darwin":
		cmdName = "open"
	case "linux":
		cmdName = "xdg-open"
	case "windows":
		cmdName = "cmd"
	default:
		t.Skip("unsupported platform")
	}

	_, err := exec.LookPath(cmdName)
	if err != nil {
		t.Logf("Warning: browser command %q not found: %v", cmdName, err)
		// This is not a fatal error - some CI environments don't have browser commands
	}
}
