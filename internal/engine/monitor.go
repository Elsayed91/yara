package engine

import (
	"os"
	"path/filepath"
)

// monitorDir is the active monitor directory. Empty means monitoring is disabled.
// Set via SetMonitorDir when starting a session with monitoring enabled.
var monitorDir string

// streamLineCallback is called for every JSONL line from the engine subprocess.
// Used by the dashboard bridge to emit streaming events in real-time.
// The callback receives (agentID, jsonLine).
var streamLineCallback func(agentID, line string)

// SetMonitorDir enables monitor output to the given directory.
// Called by the monitor module during session initialization.
func SetMonitorDir(dir string) {
	monitorDir = dir
}

// SetStreamLineCallback registers a callback for every streaming JSONL line.
// Called by the dashboard bridge wiring in main.go.
func SetStreamLineCallback(cb func(agentID, line string)) {
	streamLineCallback = cb
}

// writeMonitorOutput writes complete output for an agent (non-streaming execCommand).
// Matches TS writeAgentOutput(agentId, output) behavior.
func writeMonitorOutput(agentID, output string) {
	if monitorDir == "" || agentID == "" {
		return
	}
	_ = os.WriteFile(filepath.Join(monitorDir, "agent-"+agentID+".jsonl"), []byte(output), 0644)
}

// appendMonitorLine appends a single line to an agent's JSONL file (streaming).
// Also calls the stream line callback if registered (for dashboard bridge).
// Matches TS appendAgentLine(agentId, line) behavior.
func appendMonitorLine(agentID, line string) {
	if monitorDir != "" && agentID != "" {
		f, err := os.OpenFile(filepath.Join(monitorDir, "agent-"+agentID+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err == nil {
			f.WriteString(line + "\n")
			f.Close()
		}
	}

	// Forward to dashboard bridge callback.
	if streamLineCallback != nil && agentID != "" {
		streamLineCallback(agentID, line)
	}
}
