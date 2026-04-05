package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultTelemetryDir = ".yara/telemetry"
	exportsSubdir       = "exports"
	deepEvalFilename    = "deepeval-dataset.json"
	openAIFilename      = "openai-evals.jsonl"
	rawFilename         = "raw-telemetry.jsonl"
)

// Exporter exports telemetry data to various formats
type Exporter struct {
	outputDir  string
	exportsDir string
	writer     *Writer
}

// NewExporter creates a new telemetry exporter
func NewExporter(outputDir string) *Exporter {
	if outputDir == "" {
		outputDir = defaultTelemetryDir
	}
	exportsDir := filepath.Join(outputDir, exportsSubdir)
	return &Exporter{
		outputDir:  outputDir,
		exportsDir: exportsDir,
		writer:     NewWriter(outputDir),
	}
}

// ensureExportsDir creates the exports directory if it doesn't exist
func (e *Exporter) ensureExportsDir() error {
	return os.MkdirAll(e.exportsDir, 0755)
}

// ExportDeepEval exports to DeepEval JSON format
func (e *Exporter) ExportDeepEval(outputPath string) (string, error) {
	sessions, err := e.writer.ReadSessions()
	if err != nil {
		return "", err
	}

	toolCalls, err := e.writer.ReadToolCalls()
	if err != nil {
		return "", err
	}

	// Group tool calls by session
	callsBySession := make(map[string][]ToolCall)
	for _, call := range toolCalls {
		callsBySession[call.SessionID] = append(callsBySession[call.SessionID], call)
	}

	// Build test cases
	testCases := make([]DeepEvalTestCase, 0, len(sessions))
	for _, s := range sessions {
		session := getSession(s)
		sessionCalls := callsBySession[session.SessionID]

		// Extract unique tool names
		toolNames := make(map[string]bool)
		for _, call := range sessionCalls {
			toolNames[call.ToolName] = true
		}
		tools := make([]string, 0, len(toolNames))
		for name := range toolNames {
			tools = append(tools, name)
		}

		// Determine input and output
		input := "[" + session.Engine + "] Task session"
		actualOutput := "Task failed"
		context := []string{}

		if fullSession, ok := isFullSession(s); ok {
			if fullSession.Prompt != "" {
				input = fullSession.Prompt
			}
			if fullSession.Response != "" {
				actualOutput = fullSession.Response
			} else if session.SuccessCount > 0 {
				actualOutput = "Task completed successfully"
			}
			if len(fullSession.FilePaths) > 0 {
				context = fullSession.FilePaths
			}
		} else if session.SuccessCount > 0 {
			actualOutput = "Task completed successfully"
		}

		testCase := DeepEvalTestCase{
			Input:        input,
			ActualOutput: actualOutput,
			Context:      context,
			Tools:        tools,
			Metadata: DeepEvalMetadata{
				SessionID:  session.SessionID,
				Engine:     session.Engine,
				TokensIn:   session.TotalTokensIn,
				TokensOut:  session.TotalTokensOut,
				Success:    session.SuccessCount > 0 && session.FailedCount == 0,
				DurationMs: session.TotalDurationMs,
			},
		}

		testCases = append(testCases, testCase)
	}

	exportData := DeepEvalExport{
		TestCases: testCases,
	}

	// Write to file
	if err := e.ensureExportsDir(); err != nil {
		return "", err
	}

	if outputPath == "" {
		outputPath = filepath.Join(e.exportsDir, deepEvalFilename)
	}

	data, err := json.MarshalIndent(exportData, "", "  ")
	if err != nil {
		return "", err
	}

	if err := os.WriteFile(outputPath, data, 0644); err != nil {
		return "", err
	}

	return outputPath, nil
}

// ExportOpenAI exports to OpenAI Evals JSONL format
func (e *Exporter) ExportOpenAI(outputPath string) (string, error) {
	sessions, err := e.writer.ReadSessions()
	if err != nil {
		return "", err
	}

	toolCalls, err := e.writer.ReadToolCalls()
	if err != nil {
		return "", err
	}

	// Group tool calls by session
	callsBySession := make(map[string][]ToolCall)
	for _, call := range toolCalls {
		callsBySession[call.SessionID] = append(callsBySession[call.SessionID], call)
	}

	// Build entries
	lines := make([]string, 0, len(sessions))
	for _, s := range sessions {
		session := getSession(s)
		sessionCalls := callsBySession[session.SessionID]

		// Extract unique tool names
		toolNames := make(map[string]bool)
		for _, call := range sessionCalls {
			toolNames[call.ToolName] = true
		}
		tools := make([]string, 0, len(toolNames))
		for name := range toolNames {
			tools = append(tools, name)
		}

		entry := OpenAIEvalsEntry{
			Metadata: OpenAIEvalsMetadata{
				SessionID:  session.SessionID,
				Engine:     session.Engine,
				Mode:       session.Mode,
				ToolsUsed:  tools,
				TokensIn:   session.TotalTokensIn,
				TokensOut:  session.TotalTokensOut,
				Success:    session.SuccessCount > 0 && session.FailedCount == 0,
				DurationMs: session.TotalDurationMs,
				TaskCount:  session.TaskCount,
				Platform:   session.Platform,
			},
		}

		// Add full mode fields
		if fullSession, ok := isFullSession(s); ok {
			if fullSession.Prompt != "" {
				entry.Input = []OpenAIEvalsMessage{
					{Role: "system", Content: "AI coding assistant"},
					{Role: "user", Content: fullSession.Prompt},
				}
			}
			if fullSession.Response != "" {
				entry.Ideal = fullSession.Response
			}
		}

		jsonData, err := json.Marshal(entry)
		if err != nil {
			return "", err
		}
		lines = append(lines, string(jsonData))
	}

	// Write to file
	if err := e.ensureExportsDir(); err != nil {
		return "", err
	}

	if outputPath == "" {
		outputPath = filepath.Join(e.exportsDir, openAIFilename)
	}

	content := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(outputPath, []byte(content), 0644); err != nil {
		return "", err
	}

	return outputPath, nil
}

// ExportRaw exports to raw JSONL format
func (e *Exporter) ExportRaw(outputPath string) (string, error) {
	sessions, err := e.writer.ReadSessions()
	if err != nil {
		return "", err
	}

	toolCalls, err := e.writer.ReadToolCalls()
	if err != nil {
		return "", err
	}

	// Combine into entries with timestamps
	type entryWithTime struct {
		entry     RawExportEntry
		timestamp int64
	}

	entries := make([]entryWithTime, 0, len(sessions)+len(toolCalls))

	// Add sessions
	for _, s := range sessions {
		session := getSession(s)
		entries = append(entries, entryWithTime{
			entry: RawExportEntry{
				Type: RawExportEntryTypeSession,
				Data: s,
			},
			timestamp: session.Timestamp,
		})
	}

	// Add tool calls
	for _, call := range toolCalls {
		entries = append(entries, entryWithTime{
			entry: RawExportEntry{
				Type: RawExportEntryTypeToolCall,
				Data: call,
			},
			timestamp: call.Timestamp,
		})
	}

	// Sort by timestamp
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[j].timestamp < entries[i].timestamp {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}

	// Build JSONL
	lines := make([]string, 0, len(entries))
	for _, e := range entries {
		jsonData, err := json.Marshal(e.entry)
		if err != nil {
			return "", err
		}
		lines = append(lines, string(jsonData))
	}

	// Write to file
	if err := e.ensureExportsDir(); err != nil {
		return "", err
	}

	if outputPath == "" {
		outputPath = filepath.Join(e.exportsDir, rawFilename)
	}

	content := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(outputPath, []byte(content), 0644); err != nil {
		return "", err
	}

	return outputPath, nil
}

// Export exports telemetry data to the specified format
func (e *Exporter) Export(format ExportFormat, outputPath string) (string, error) {
	switch format {
	case ExportFormatDeepEval:
		return e.ExportDeepEval(outputPath)
	case ExportFormatOpenAI:
		return e.ExportOpenAI(outputPath)
	case ExportFormatRaw:
		return e.ExportRaw(outputPath)
	default:
		return "", &ExportError{Format: string(format)}
	}
}

// ExportError represents an export error
type ExportError struct {
	Format string
}

func (e *ExportError) Error() string {
	return "Unknown export format: " + e.Format
}

// ExportAll exports telemetry data to all formats
func (e *Exporter) ExportAll() (map[string]string, error) {
	result := make(map[string]string)

	deepeval, err := e.ExportDeepEval("")
	if err != nil {
		return nil, err
	}
	result["deepeval"] = deepeval

	openai, err := e.ExportOpenAI("")
	if err != nil {
		return nil, err
	}
	result["openai"] = openai

	raw, err := e.ExportRaw("")
	if err != nil {
		return nil, err
	}
	result["raw"] = raw

	return result, nil
}

// GetSummary returns telemetry summary statistics
func (e *Exporter) GetSummary() (*Summary, error) {
	sessions, err := e.writer.ReadSessions()
	if err != nil {
		return nil, err
	}

	toolCalls, err := e.writer.ReadToolCalls()
	if err != nil {
		return nil, err
	}

	engines := make(map[string]bool)
	modes := make(map[string]bool)
	tools := make(map[string]bool)

	totalTokensIn := 0
	totalTokensOut := 0
	totalSuccess := 0
	totalFailed := 0

	for _, s := range sessions {
		session := getSession(s)
		engines[session.Engine] = true
		modes[session.Mode] = true
		totalTokensIn += session.TotalTokensIn
		totalTokensOut += session.TotalTokensOut
		totalSuccess += session.SuccessCount
		totalFailed += session.FailedCount

		for _, tc := range session.ToolCalls {
			tools[tc.ToolName] = true
		}
	}

	// Convert maps to slices
	engineList := make([]string, 0, len(engines))
	for e := range engines {
		engineList = append(engineList, e)
	}

	modeList := make([]string, 0, len(modes))
	for m := range modes {
		modeList = append(modeList, m)
	}

	toolList := make([]string, 0, len(tools))
	for t := range tools {
		toolList = append(toolList, t)
	}

	// Calculate success rate
	totalTasks := totalSuccess + totalFailed
	successRate := 0.0
	if totalTasks > 0 {
		successRate = float64(totalSuccess) / float64(totalTasks) * 100.0
		// Round to 2 decimal places
		successRate = float64(int(successRate*100)) / 100.0
	}

	return &Summary{
		SessionCount:   len(sessions),
		ToolCallCount:  len(toolCalls),
		Engines:        engineList,
		Modes:          modeList,
		ToolsUsed:      toolList,
		TotalTokensIn:  totalTokensIn,
		TotalTokensOut: totalTokensOut,
		SuccessRate:    successRate,
	}, nil
}
