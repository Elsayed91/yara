package execution

import (
	"strings"
	"testing"

	"github.com/Elsayed91/yara/internal/config"
)

func withBrowserInstalled(installed bool, fn func()) {
	original := checkBrowserInstalled
	checkBrowserInstalled = func() bool { return installed }
	defer func() { checkBrowserInstalled = original }()
	fn()
}

func TestIsAgentBrowserInstalled_DelegatesToCheck(t *testing.T) {
	withBrowserInstalled(true, func() {
		if !IsAgentBrowserInstalled() {
			t.Error("expected true when checkBrowserInstalled returns true")
		}
	})
	withBrowserInstalled(false, func() {
		if IsAgentBrowserInstalled() {
			t.Error("expected false when checkBrowserInstalled returns false")
		}
	})
}

func TestIsBrowserAvailable_FalseMode(t *testing.T) {
	withBrowserInstalled(true, func() {
		if IsBrowserAvailable(config.BrowserModeFalse) {
			t.Error("expected false when mode is 'false', even if browser is installed")
		}
	})
}

func TestIsBrowserAvailable_TrueMode_Installed(t *testing.T) {
	withBrowserInstalled(true, func() {
		if !IsBrowserAvailable(config.BrowserModeTrue) {
			t.Error("expected true when mode is 'true' and browser is installed")
		}
	})
}

func TestIsBrowserAvailable_TrueMode_NotInstalled(t *testing.T) {
	withBrowserInstalled(false, func() {
		if IsBrowserAvailable(config.BrowserModeTrue) {
			t.Error("expected false when mode is 'true' but browser is not installed")
		}
	})
}

func TestIsBrowserAvailable_AutoMode_Installed(t *testing.T) {
	withBrowserInstalled(true, func() {
		if !IsBrowserAvailable(config.BrowserModeAuto) {
			t.Error("expected true when mode is 'auto' and browser is installed")
		}
	})
}

func TestIsBrowserAvailable_AutoMode_NotInstalled(t *testing.T) {
	withBrowserInstalled(false, func() {
		if IsBrowserAvailable(config.BrowserModeAuto) {
			t.Error("expected false when mode is 'auto' and browser is not installed")
		}
	})
}

func TestGetBrowserInstructions_Content(t *testing.T) {
	instructions := GetBrowserInstructions()

	expected := []string{
		"## Browser Automation (agent-browser)",
		"agent-browser open <url>",
		"agent-browser snapshot",
		"agent-browser click @e1",
		"agent-browser type @e1",
		"agent-browser screenshot <file.png>",
		"agent-browser content",
		"agent-browser close",
	}

	for _, s := range expected {
		if !strings.Contains(instructions, s) {
			t.Errorf("instructions missing %q", s)
		}
	}
}
