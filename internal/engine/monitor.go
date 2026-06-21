package engine

// streamLineCallback is called for every JSONL line from the engine subprocess.
// Used by the dashboard bridge to emit streaming events in real-time.
// The callback receives (agentID, jsonLine).
var streamLineCallback func(agentID, line string)

// SetStreamLineCallback registers a callback for every streaming JSONL line.
// Called by the dashboard bridge wiring in main.go.
func SetStreamLineCallback(cb func(agentID, line string)) {
	streamLineCallback = cb
}

// notifyStreamLine forwards a streaming line to the registered callback.
func notifyStreamLine(agentID, line string) {
	if streamLineCallback != nil && agentID != "" {
		streamLineCallback(agentID, line)
	}
}
