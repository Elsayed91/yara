package engine

// AIResult holds the result from an AI engine execution.
type AIResult struct {
	Success      bool   `json:"success"`
	Response     string `json:"response"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
	// Cost in dollars (if provided by engine) or duration in ms.
	Cost  string `json:"cost,omitempty"`
	Error string `json:"error,omitempty"`
}

// EngineOptions holds options passed to engine execute methods.
type EngineOptions struct {
	// Override the default model.
	ModelOverride string `json:"modelOverride,omitempty"`
	// Additional arguments to pass to the engine CLI.
	EngineArgs []string `json:"engineArgs,omitempty"`
	// Agent ID for web monitor (writes stream-json to ~/.yara/monitor/).
	MonitorAgentID string `json:"monitorAgentId,omitempty"`
}

// ProgressCallback is called with each streaming progress step.
type ProgressCallback func(step string)

// AIEngine is the interface every AI engine adapter must implement.
type AIEngine interface {
	// Name returns the display name of the engine.
	Name() string
	// CLICommand returns the CLI command to invoke.
	CLICommand() string
	// IsAvailable checks if the engine CLI is installed and reachable.
	IsAvailable() (bool, error)
	// Execute runs a prompt and returns the result.
	Execute(prompt string, workDir string, options *EngineOptions) (*AIResult, error)
	// ExecuteStreaming runs a prompt with streaming progress updates.
	// Implementations may return ErrStreamingNotSupported if not supported.
	ExecuteStreaming(prompt string, workDir string, onProgress ProgressCallback, options *EngineOptions) (*AIResult, error)
}

// AIEngineName identifies a supported AI engine.
type AIEngineName string

const (
	EngineNameClaude    AIEngineName = "claude"
	EngineNameCCSClaude AIEngineName = "ccs-claude"
	EngineNameOpenCode  AIEngineName = "opencode"
	EngineNameCursor    AIEngineName = "cursor"
	EngineNameCodex     AIEngineName = "codex"
	EngineNameQwen      AIEngineName = "qwen"
	EngineNameDroid     AIEngineName = "droid"
	EngineNameCopilot   AIEngineName = "copilot"
	EngineNameGemini    AIEngineName = "gemini"
)

// AllEngineNames lists the engines enabled in this build. Claude only for now.
//
// The other adapters (ccs-claude, opencode, cursor, codex, qwen, droid, copilot,
// gemini) still exist and compile — CreateEngine constructs them, their tests
// pass — they're just not selectable. To re-enable one: move its constant from
// demotedEngineNames into this slice and unhide its flag in internal/cli/args.go.
var AllEngineNames = []AIEngineName{
	EngineNameClaude,
}

// demotedEngineNames are defined-but-disabled engines. Kept for easy re-add.
var demotedEngineNames = []AIEngineName{
	EngineNameCCSClaude,
	EngineNameOpenCode,
	EngineNameCursor,
	EngineNameCodex,
	EngineNameQwen,
	EngineNameDroid,
	EngineNameCopilot,
	EngineNameGemini,
}

// ValidEngineName reports whether name is a supported engine.
func ValidEngineName(name string) bool {
	for _, n := range AllEngineNames {
		if string(n) == name {
			return true
		}
	}
	return false
}
