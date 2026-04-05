package execution

import (
	"os/exec"
	"runtime"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/ui"
)

// checkBrowserInstalled is the default implementation that checks for agent-browser.
// Replaceable in tests.
var checkBrowserInstalled = func() bool {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("where", "agent-browser")
	} else {
		cmd = exec.Command("which", "agent-browser")
	}
	return cmd.Run() == nil
}

// IsAgentBrowserInstalled checks if the agent-browser CLI is available.
func IsAgentBrowserInstalled() bool {
	return checkBrowserInstalled()
}

// IsBrowserAvailable checks if browser automation should be enabled.
func IsBrowserAvailable(browserEnabled config.BrowserMode) bool {
	if browserEnabled == config.BrowserModeFalse {
		return false
	}

	if browserEnabled == config.BrowserModeTrue {
		if !IsAgentBrowserInstalled() {
			ui.LogWarn("--browser flag used but agent-browser CLI not found")
			ui.LogWarn("Install from: https://agent-browser.dev")
			return false
		}
		return true
	}

	// auto mode: check if available
	return IsAgentBrowserInstalled()
}

// GetBrowserInstructions returns the browser instructions for prompt injection.
func GetBrowserInstructions() string {
	return "## Browser Automation (agent-browser)\n" +
		"You have access to browser automation via the `agent-browser` CLI.\n" +
		"\n" +
		"**Key Commands:**\n" +
		"- `agent-browser open <url>` - Open a URL in the browser\n" +
		"- `agent-browser snapshot` - Get accessibility tree with element refs (@e1, @e2, etc.)\n" +
		"- `agent-browser click @e1` - Click an element by reference\n" +
		"- `agent-browser type @e1 \"text\"` - Type text into an input field\n" +
		"- `agent-browser screenshot <file.png>` - Capture screenshot\n" +
		"- `agent-browser content` - Get page text content\n" +
		"- `agent-browser close` - Close browser session\n" +
		"\n" +
		"**Workflow:**\n" +
		"1. Use `open` to navigate to a URL\n" +
		"2. Use `snapshot` to see available elements (returns refs like @e1, @e2)\n" +
		"3. Use `click`/`type` with element refs to interact\n" +
		"4. Use `screenshot` for visual verification\n" +
		"\n" +
		"**Use browser automation for:**\n" +
		"- Testing web UI after implementing features\n" +
		"- Verifying deployments\n" +
		"- Filling forms or checking workflows\n" +
		"- Visual regression testing"
}
