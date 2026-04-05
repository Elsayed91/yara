package monitor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// TimeNow returns the current time. Replaceable in tests.
var TimeNow = time.Now

var (
	monitorDir  string
	initialized bool
)

// sessionData is the JSON structure written to session.json.
type sessionData struct {
	Engine      string `json:"engine"`
	Parallel    bool   `json:"parallel"`
	MaxParallel int    `json:"maxParallel"`
	StartTime   int64  `json:"startTime"`
	Status      string `json:"status"`
}

// agentMeta is the JSON structure written to agent-<id>.meta.json.
type agentMeta struct {
	Task      string `json:"task"`
	Engine    string `json:"engine"`
	Status    string `json:"status"`
	StartTime int64  `json:"startTime"`
	AgentNum  int    `json:"agentNum"`
}

// InitMonitor initializes the monitor directory. Clears previous session data.
func InitMonitor(engine string, parallel bool, maxParallel int) {
	dir, err := os.UserHomeDir()
	if err != nil {
		return
	}
	monitorDir = filepath.Join(dir, ".yara", "monitor")

	os.RemoveAll(monitorDir)
	if err := os.MkdirAll(monitorDir, 0o755); err != nil {
		return
	}

	session := sessionData{
		Engine:      engine,
		Parallel:    parallel,
		MaxParallel: maxParallel,
		StartTime:   TimeNow().Unix(),
		Status:      "running",
	}
	data, err := json.Marshal(session)
	if err != nil {
		return
	}
	if err := os.WriteFile(filepath.Join(monitorDir, "session.json"), data, 0o644); err != nil {
		return
	}
	initialized = true
}

// WriteAgentMeta writes agent metadata (task name, status, etc.).
func WriteAgentMeta(agentID, task, status string, agentNum int, engine string) {
	if !initialized {
		return
	}
	if engine == "" {
		engine = "claude"
	}
	meta := agentMeta{
		Task:      task,
		Engine:    engine,
		Status:    status,
		StartTime: TimeNow().Unix(),
		AgentNum:  agentNum,
	}
	data, err := json.Marshal(meta)
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(monitorDir, "agent-"+agentID+".meta.json"), data, 0o644)
}

// UpdateAgentStatus updates the status field in an existing agent meta file.
func UpdateAgentStatus(agentID, status string) {
	if !initialized {
		return
	}
	metaPath := filepath.Join(monitorDir, "agent-"+agentID+".meta.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return
	}
	var meta agentMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return
	}
	meta.Status = status
	data, err := json.Marshal(meta)
	if err != nil {
		return
	}
	_ = os.WriteFile(metaPath, data, 0o644)
}

// AppendAgentLine appends a line of stream-json output to the agent's .jsonl file.
func AppendAgentLine(agentID, line string) {
	if !initialized {
		return
	}
	f, err := os.OpenFile(filepath.Join(monitorDir, "agent-"+agentID+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line + "\n")
}

// WriteAgentOutput writes complete output for an agent (used by non-streaming execCommand).
func WriteAgentOutput(agentID, output string) {
	if !initialized {
		return
	}
	_ = os.WriteFile(filepath.Join(monitorDir, "agent-"+agentID+".jsonl"), []byte(output), 0o644)
}

// FinalizeMonitor marks the session as completed or interrupted.
func FinalizeMonitor(status string) {
	if !initialized {
		return
	}
	if status == "" {
		status = "completed"
	}
	sessionPath := filepath.Join(monitorDir, "session.json")
	raw, err := os.ReadFile(sessionPath)
	if err != nil {
		return
	}
	var session sessionData
	if err := json.Unmarshal(raw, &session); err != nil {
		return
	}
	session.Status = status
	data, err := json.Marshal(session)
	if err != nil {
		return
	}
	_ = os.WriteFile(sessionPath, data, 0o644)
}

// IsMonitorActive checks if the monitor is initialized.
func IsMonitorActive() bool {
	return initialized
}

// GetMonitorDir returns the monitor directory path.
func GetMonitorDir() string {
	return monitorDir
}

// Reset clears the monitor state. Exported for testing.
func Reset() {
	monitorDir = ""
	initialized = false
}

// SetMonitorDir overrides the monitor directory. Exported for testing.
func SetMonitorDir(dir string) {
	monitorDir = dir
	initialized = true
}
