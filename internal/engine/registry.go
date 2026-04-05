package engine

import "fmt"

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
