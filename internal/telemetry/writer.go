package telemetry

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultOutputDir = ".yara/telemetry"
	sessionsFile     = "sessions.jsonl"
	toolCallsFile    = "tool_calls.jsonl"
)

// Writer writes telemetry data to files
type Writer struct {
	outputDir   string
	initialized bool
}

// NewWriter creates a new telemetry writer
func NewWriter(outputDir string) *Writer {
	if outputDir == "" {
		outputDir = defaultOutputDir
	}
	return &Writer{
		outputDir: outputDir,
	}
}

// GetOutputDir returns the output directory
func (w *Writer) GetOutputDir() string {
	return w.outputDir
}

// ensureDir creates the output directory if it doesn't exist
func (w *Writer) ensureDir() error {
	if w.initialized {
		return nil
	}

	if err := os.MkdirAll(w.outputDir, 0755); err != nil {
		return err
	}

	w.initialized = true
	return nil
}

// WriteSession appends a session record to sessions.jsonl
func (w *Writer) WriteSession(session interface{}) error {
	if err := w.ensureDir(); err != nil {
		return err
	}

	path := filepath.Join(w.outputDir, sessionsFile)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	if _, err := f.Write(data); err != nil {
		return err
	}
	if _, err := f.WriteString("\n"); err != nil {
		return err
	}

	return nil
}

// WriteToolCalls appends tool call records to tool_calls.jsonl
func (w *Writer) WriteToolCalls(toolCalls []ToolCall) error {
	if len(toolCalls) == 0 {
		return nil
	}

	if err := w.ensureDir(); err != nil {
		return err
	}

	path := filepath.Join(w.outputDir, toolCallsFile)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	for _, call := range toolCalls {
		data, err := json.Marshal(call)
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			return err
		}
		if _, err := f.WriteString("\n"); err != nil {
			return err
		}
	}

	return nil
}

// Write writes session and tool call data to files
func (w *Writer) Write(session interface{}, toolCalls []ToolCall) error {
	if err := w.WriteSession(session); err != nil {
		return err
	}
	return w.WriteToolCalls(toolCalls)
}

// ReadSessions reads all sessions from the JSONL file
func (w *Writer) ReadSessions() ([]interface{}, error) {
	path := filepath.Join(w.outputDir, sessionsFile)

	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return []interface{}{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var sessions []interface{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// Try to unmarshal as SessionFull first, then Session
		var sessionFull SessionFull
		if err := json.Unmarshal([]byte(line), &sessionFull); err == nil {
			// Check if it has full mode fields
			if sessionFull.Prompt != "" || sessionFull.Response != "" || len(sessionFull.FilePaths) > 0 {
				sessions = append(sessions, sessionFull)
			} else {
				sessions = append(sessions, sessionFull.Session)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return sessions, nil
}

// ReadToolCalls reads all tool calls from the JSONL file
func (w *Writer) ReadToolCalls() ([]ToolCall, error) {
	path := filepath.Join(w.outputDir, toolCallsFile)

	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return []ToolCall{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var calls []ToolCall
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var call ToolCall
		if err := json.Unmarshal([]byte(line), &call); err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return calls, nil
}

// ReadSessionToolCalls reads tool calls for a specific session
func (w *Writer) ReadSessionToolCalls(sessionID string) ([]ToolCall, error) {
	allCalls, err := w.ReadToolCalls()
	if err != nil {
		return nil, err
	}

	var sessionCalls []ToolCall
	for _, call := range allCalls {
		if call.SessionID == sessionID {
			sessionCalls = append(sessionCalls, call)
		}
	}

	return sessionCalls, nil
}

// HasData checks if telemetry data exists
func (w *Writer) HasData() (bool, error) {
	path := filepath.Join(w.outputDir, sessionsFile)
	_, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// Stats holds statistics about collected data
type Stats struct {
	SessionCount    int
	ToolCallCount   int
	TotalTokensIn   int
	TotalTokensOut  int
	OldestTimestamp *int64
	NewestTimestamp *int64
}

// GetStats returns stats about collected data
func (w *Writer) GetStats() (*Stats, error) {
	sessions, err := w.ReadSessions()
	if err != nil {
		return nil, err
	}

	if len(sessions) == 0 {
		return &Stats{
			SessionCount:   0,
			ToolCallCount:  0,
			TotalTokensIn:  0,
			TotalTokensOut: 0,
		}, nil
	}

	stats := &Stats{}
	var oldestTimestamp, newestTimestamp int64

	for i, s := range sessions {
		var session Session
		// Try to extract Session fields from either Session or SessionFull
		switch v := s.(type) {
		case Session:
			session = v
		case SessionFull:
			session = v.Session
		default:
			continue
		}

		stats.TotalTokensIn += session.TotalTokensIn
		stats.TotalTokensOut += session.TotalTokensOut

		// Count tool calls from summaries
		for _, tc := range session.ToolCalls {
			stats.ToolCallCount += tc.CallCount
		}

		// Track oldest/newest timestamps
		if i == 0 {
			oldestTimestamp = session.Timestamp
			newestTimestamp = session.Timestamp
		} else {
			if session.Timestamp < oldestTimestamp {
				oldestTimestamp = session.Timestamp
			}
			if session.Timestamp > newestTimestamp {
				newestTimestamp = session.Timestamp
			}
		}
	}

	stats.SessionCount = len(sessions)
	stats.OldestTimestamp = &oldestTimestamp
	stats.NewestTimestamp = &newestTimestamp

	return stats, nil
}

// ListExports lists available export files
func (w *Writer) ListExports() ([]string, error) {
	exportsDir := filepath.Join(w.outputDir, "exports")

	entries, err := os.ReadDir(exportsDir)
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}

	var exports []string
	for _, entry := range entries {
		if !entry.IsDir() {
			name := entry.Name()
			if strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".jsonl") {
				exports = append(exports, name)
			}
		}
	}

	return exports, nil
}
