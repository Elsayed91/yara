package commands

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/Elsayed91/yara/internal/monitor"
)

// RunMonitor starts the Yaraa monitor server and opens it in a browser.
func RunMonitor() error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3456"
	}
	url := fmt.Sprintf("http://localhost:%s", port)

	fmt.Printf("Starting Yara Monitor at %s\n", url)

	// Start server in a goroutine
	errChan := make(chan error, 1)
	go func() {
		errChan <- monitor.StartServer(port)
	}()

	// Give server a moment to bind
	time.Sleep(300 * time.Millisecond)

	// Open browser based on platform
	openBrowserFunc(url)

	// Wait for server to exit or error
	return <-errChan
}

// openBrowserFunc is the browser-opening function, replaceable for testing.
var openBrowserFunc = openBrowser

// openBrowser opens the given URL in the default browser.
func openBrowser(url string) {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	default:
		return
	}

	// Ignore output and errors
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Stdin = nil
	_ = cmd.Run()
}
