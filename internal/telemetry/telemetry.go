package telemetry

// Global state
var (
	collector *Collector
	writer    *Writer
	isEnabled bool
)

// Init initializes telemetry for a session
func Init(engine, mode string, options *TelemetryOptions) {
	if options == nil {
		options = &TelemetryOptions{}
	}

	isEnabled = options.Enabled != nil && *options.Enabled

	if !isEnabled {
		collector = nil
		writer = nil
		return
	}

	collector = NewCollector(engine, mode, options)
	writer = NewWriter(options.OutputDir)
}

// IsTelemetryEnabled checks if telemetry is enabled
func IsTelemetryEnabled() bool {
	return isEnabled && collector != nil
}

// GetSessionID returns the current session ID
func GetSessionID() *string {
	if collector == nil {
		return nil
	}
	return collector.GetSessionID()
}

// RecordTaskStart records the start of a task
func RecordTaskStart() {
	if collector != nil {
		collector.RecordTaskStart()
	}
}

// RecordTaskComplete records task completion
func RecordTaskComplete(success bool, tokensIn, tokensOut int, costUSD float64, prompt, response *string) {
	if collector != nil {
		collector.RecordTaskComplete(success, tokensIn, tokensOut, costUSD, prompt, response)
	}
}

// StartToolCall starts tracking a tool call
func StartToolCall(toolName string, parameters map[string]interface{}) {
	if collector != nil {
		collector.StartToolCall(toolName, parameters)
	}
}

// EndToolCall completes the current tool call
func EndToolCall(success bool, errorType string, result *string) {
	if collector != nil {
		collector.EndToolCall(success, errorType, result)
	}
}

// TrackToolCallOptions contains options for TrackToolCall
type TrackToolCallOptions struct {
	ErrorType     string
	ParameterKeys []string
	Parameters    map[string]interface{}
	Result        *string
}

// TrackToolCall records a complete tool call (start + end combined)
func TrackToolCall(toolName string, durationMs int, success bool, options *TrackToolCallOptions) {
	if collector != nil {
		opts := &ToolCallOptions{}
		if options != nil {
			opts.ErrorType = options.ErrorType
			opts.ParameterKeys = options.ParameterKeys
			opts.Parameters = options.Parameters
			opts.Result = options.Result
		}
		collector.RecordToolCall(toolName, durationMs, success, opts)
	}
}

// AddTags adds tags to the current session
func AddTags(tags []string) {
	if collector != nil {
		collector.AddTags(tags)
	}
}

// GetMetrics returns current session metrics
func GetMetrics() *Metrics {
	if collector == nil {
		return nil
	}
	return collector.GetMetrics()
}

// EndResult contains the result of ending telemetry
type EndResult struct {
	Session   interface{} // Session or SessionFull
	ToolCalls []ToolCall
	OutputDir string
}

// End ends the telemetry session and writes data to files
func End() *EndResult {
	if collector == nil || writer == nil {
		return nil
	}

	session, toolCalls := collector.EndSession()
	_ = writer.Write(session, toolCalls)

	result := &EndResult{
		Session:   session,
		ToolCalls: toolCalls,
		OutputDir: writer.GetOutputDir(),
	}

	// Reset state
	collector = nil
	writer = nil
	isEnabled = false

	return result
}

// ExportOptions contains options for export operations
type ExportOptions struct {
	OutputDir  string
	OutputPath string
}

// ExportTelemetry exports telemetry data to the specified format
func ExportTelemetry(format ExportFormat, options *ExportOptions) (string, error) {
	outputDir := ""
	outputPath := ""
	if options != nil {
		outputDir = options.OutputDir
		outputPath = options.OutputPath
	}

	exporter := NewExporter(outputDir)
	return exporter.Export(format, outputPath)
}

// ExportAllResult contains paths to all exported files
type ExportAllResult struct {
	DeepEval string
	OpenAI   string
	Raw      string
}

// ExportAllFormats exports telemetry data to all formats
func ExportAllFormats(options *ExportOptions) (*ExportAllResult, error) {
	outputDir := ""
	if options != nil {
		outputDir = options.OutputDir
	}

	exporter := NewExporter(outputDir)
	result, err := exporter.ExportAll()
	if err != nil {
		return nil, err
	}

	return &ExportAllResult{
		DeepEval: result["deepeval"],
		OpenAI:   result["openai"],
		Raw:      result["raw"],
	}, nil
}

// Summary contains telemetry summary statistics
type Summary struct {
	SessionCount   int
	ToolCallCount  int
	Engines        []string
	Modes          []string
	ToolsUsed      []string
	TotalTokensIn  int
	TotalTokensOut int
	SuccessRate    float64
}

// GetTelemetrySummary returns telemetry summary statistics
func GetTelemetrySummary(options *ExportOptions) (*Summary, error) {
	outputDir := ""
	if options != nil {
		outputDir = options.OutputDir
	}

	exporter := NewExporter(outputDir)
	return exporter.GetSummary()
}

// HasTelemetryData checks if telemetry data exists
func HasTelemetryData(options *ExportOptions) (bool, error) {
	outputDir := ""
	if options != nil {
		outputDir = options.OutputDir
	}

	w := NewWriter(outputDir)
	return w.HasData()
}
