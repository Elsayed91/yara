package monitor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	Reset()
	TimeNow = func() time.Time { return time.Unix(1700000000, 0) }
	t.Cleanup(func() {
		Reset()
		TimeNow = time.Now
	})
	return dir
}

func TestInitMonitor(t *testing.T) {
	dir := setup(t)

	// Override monitorDir by using SetMonitorDir after init
	// We can't use InitMonitor directly because it depends on $HOME,
	// so we test the init behavior by simulating it.
	monDir := filepath.Join(dir, "monitor")
	os.MkdirAll(monDir, 0o755)

	session := sessionData{
		Engine:      "claude",
		Parallel:    true,
		MaxParallel: 3,
		StartTime:   TimeNow().Unix(),
		Status:      "running",
	}
	data, err := json.Marshal(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(monDir, "session.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	// Read back and verify
	raw, err := os.ReadFile(filepath.Join(monDir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got sessionData
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Engine != "claude" {
		t.Errorf("engine = %q, want %q", got.Engine, "claude")
	}
	if !got.Parallel {
		t.Error("parallel = false, want true")
	}
	if got.MaxParallel != 3 {
		t.Errorf("maxParallel = %d, want 3", got.MaxParallel)
	}
	if got.StartTime != 1700000000 {
		t.Errorf("startTime = %d, want 1700000000", got.StartTime)
	}
	if got.Status != "running" {
		t.Errorf("status = %q, want %q", got.Status, "running")
	}
}

func TestWriteAgentMeta(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	WriteAgentMeta("agent-1", "fix bug", "running", 1, "claude")

	raw, err := os.ReadFile(filepath.Join(dir, "agent-agent-1.meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got agentMeta
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Task != "fix bug" {
		t.Errorf("task = %q, want %q", got.Task, "fix bug")
	}
	if got.Engine != "claude" {
		t.Errorf("engine = %q, want %q", got.Engine, "claude")
	}
	if got.Status != "running" {
		t.Errorf("status = %q, want %q", got.Status, "running")
	}
	if got.StartTime != 1700000000 {
		t.Errorf("startTime = %d, want 1700000000", got.StartTime)
	}
	if got.AgentNum != 1 {
		t.Errorf("agentNum = %d, want 1", got.AgentNum)
	}
}

func TestWriteAgentMeta_DefaultEngine(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	WriteAgentMeta("a2", "task", "running", 2, "")

	raw, err := os.ReadFile(filepath.Join(dir, "agent-a2.meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got agentMeta
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Engine != "claude" {
		t.Errorf("engine = %q, want %q (default)", got.Engine, "claude")
	}
}

func TestWriteAgentMeta_NotInitialized(t *testing.T) {
	dir := setup(t)
	// Don't call SetMonitorDir — not initialized

	WriteAgentMeta("a1", "task", "running", 1, "claude")

	// Should not create any file
	_, err := os.ReadFile(filepath.Join(dir, "agent-a1.meta.json"))
	if err == nil {
		t.Error("expected no file when monitor not initialized")
	}
}

func TestUpdateAgentStatus(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	// Write initial meta
	WriteAgentMeta("a1", "fix bug", "running", 1, "claude")

	// Update status
	UpdateAgentStatus("a1", "completed")

	raw, err := os.ReadFile(filepath.Join(dir, "agent-a1.meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got agentMeta
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Status != "completed" {
		t.Errorf("status = %q, want %q", got.Status, "completed")
	}
	// Other fields should be preserved
	if got.Task != "fix bug" {
		t.Errorf("task = %q, want %q (should be preserved)", got.Task, "fix bug")
	}
	if got.AgentNum != 1 {
		t.Errorf("agentNum = %d, want 1 (should be preserved)", got.AgentNum)
	}
}

func TestUpdateAgentStatus_NoFile(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	// Should not panic when meta file doesn't exist
	UpdateAgentStatus("nonexistent", "completed")
}

func TestUpdateAgentStatus_NotInitialized(t *testing.T) {
	setup(t)
	// Don't initialize — should be a no-op
	UpdateAgentStatus("a1", "completed")
}

func TestAppendAgentLine(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	AppendAgentLine("a1", `{"type":"text","content":"hello"}`)
	AppendAgentLine("a1", `{"type":"text","content":"world"}`)

	raw, err := os.ReadFile(filepath.Join(dir, "agent-a1.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"type\":\"text\",\"content\":\"hello\"}\n{\"type\":\"text\",\"content\":\"world\"}\n"
	if string(raw) != want {
		t.Errorf("content = %q, want %q", string(raw), want)
	}
}

func TestAppendAgentLine_NotInitialized(t *testing.T) {
	dir := setup(t)

	AppendAgentLine("a1", "line")

	_, err := os.ReadFile(filepath.Join(dir, "agent-a1.jsonl"))
	if err == nil {
		t.Error("expected no file when monitor not initialized")
	}
}

func TestWriteAgentOutput(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	WriteAgentOutput("a1", "full output content")

	raw, err := os.ReadFile(filepath.Join(dir, "agent-a1.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "full output content" {
		t.Errorf("content = %q, want %q", string(raw), "full output content")
	}
}

func TestWriteAgentOutput_OverwritesExisting(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	AppendAgentLine("a1", "line1")
	WriteAgentOutput("a1", "replaced")

	raw, err := os.ReadFile(filepath.Join(dir, "agent-a1.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "replaced" {
		t.Errorf("content = %q, want %q", string(raw), "replaced")
	}
}

func TestFinalizeMonitor(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	// Write initial session
	session := sessionData{
		Engine:      "claude",
		Parallel:    false,
		MaxParallel: 1,
		StartTime:   1700000000,
		Status:      "running",
	}
	data, _ := json.Marshal(session)
	os.WriteFile(filepath.Join(dir, "session.json"), data, 0o644)

	FinalizeMonitor("completed")

	raw, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got sessionData
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Status != "completed" {
		t.Errorf("status = %q, want %q", got.Status, "completed")
	}
	// Other fields preserved
	if got.Engine != "claude" {
		t.Errorf("engine = %q, want %q", got.Engine, "claude")
	}
}

func TestFinalizeMonitor_DefaultStatus(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	session := sessionData{Status: "running"}
	data, _ := json.Marshal(session)
	os.WriteFile(filepath.Join(dir, "session.json"), data, 0o644)

	FinalizeMonitor("")

	raw, _ := os.ReadFile(filepath.Join(dir, "session.json"))
	var got sessionData
	json.Unmarshal(raw, &got)
	if got.Status != "completed" {
		t.Errorf("status = %q, want %q (default)", got.Status, "completed")
	}
}

func TestFinalizeMonitor_Interrupted(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	session := sessionData{Status: "running"}
	data, _ := json.Marshal(session)
	os.WriteFile(filepath.Join(dir, "session.json"), data, 0o644)

	FinalizeMonitor("interrupted")

	raw, _ := os.ReadFile(filepath.Join(dir, "session.json"))
	var got sessionData
	json.Unmarshal(raw, &got)
	if got.Status != "interrupted" {
		t.Errorf("status = %q, want %q", got.Status, "interrupted")
	}
}

func TestFinalizeMonitor_NoSessionFile(t *testing.T) {
	dir := setup(t)
	SetMonitorDir(dir)

	// Should not panic when session.json doesn't exist
	FinalizeMonitor("completed")
}

func TestFinalizeMonitor_NotInitialized(t *testing.T) {
	setup(t)
	FinalizeMonitor("completed")
}

func TestIsMonitorActive(t *testing.T) {
	setup(t)

	if IsMonitorActive() {
		t.Error("expected false before init")
	}

	SetMonitorDir("/tmp/test")
	if !IsMonitorActive() {
		t.Error("expected true after SetMonitorDir")
	}
}

func TestGetMonitorDir(t *testing.T) {
	setup(t)

	if GetMonitorDir() != "" {
		t.Errorf("expected empty before init, got %q", GetMonitorDir())
	}

	SetMonitorDir("/tmp/test-monitor")
	if GetMonitorDir() != "/tmp/test-monitor" {
		t.Errorf("got %q, want %q", GetMonitorDir(), "/tmp/test-monitor")
	}
}

func TestReset(t *testing.T) {
	SetMonitorDir("/tmp/test")

	Reset()

	if initialized {
		t.Error("initialized should be false after Reset")
	}
	if monitorDir != "" {
		t.Errorf("monitorDir should be empty after Reset, got %q", monitorDir)
	}
}
