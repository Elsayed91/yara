package engine

import "fmt"

// CheckEngineEnabled returns nil if name is an enabled engine. It distinguishes
// a demoted-but-built engine from a genuinely unknown one so the error tells the
// user whether to re-enable it or fix a typo. Call this at engine-selection points
// (CreateEngine itself stays a pure factory so the dormant adapters keep working).
func CheckEngineEnabled(name string) error {
	if ValidEngineName(name) {
		return nil
	}
	for _, d := range demotedEngineNames {
		if string(d) == name {
			return fmt.Errorf("engine %q is built but not enabled (Claude only for now); see internal/engine/types.go to re-enable", name)
		}
	}
	return fmt.Errorf("unknown engine %q", name)
}

// CreateEngine creates an AI engine by name.
func CreateEngine(name AIEngineName) (AIEngine, error) {
	switch name {
	case EngineNameClaude:
		return NewClaudeEngine(), nil
	case EngineNameCCSClaude:
		return NewCcsClaudeEngine(), nil
	case EngineNameOpenCode:
		return NewOpenCodeEngine(), nil
	case EngineNameCursor:
		return NewCursorEngine(), nil
	case EngineNameCodex:
		return NewCodexEngine(), nil
	case EngineNameQwen:
		return NewQwenEngine(), nil
	case EngineNameDroid:
		return NewDroidEngine(), nil
	case EngineNameCopilot:
		return NewCopilotEngine(), nil
	case EngineNameGemini:
		return NewGeminiEngine(), nil
	default:
		return nil, fmt.Errorf("Unknown AI engine: %s", name)
	}
}

// GetEngineName returns the display name for an engine.
func GetEngineName(name AIEngineName) (string, error) {
	eng, err := CreateEngine(name)
	if err != nil {
		return "", err
	}
	return eng.Name(), nil
}

// IsEngineAvailable checks if an engine is available (CLI installed).
func IsEngineAvailable(name AIEngineName) (bool, error) {
	eng, err := CreateEngine(name)
	if err != nil {
		return false, err
	}
	return eng.IsAvailable()
}
