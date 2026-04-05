package execution

import (
	"encoding/json"
)

// ParseStreamLine parses a JSONL line from the engine subprocess into
// dashboard events. Mirrors the old monitor's parseLine logic.
func ParseStreamLine(agentID, line string) {
	var obj map[string]any
	if err := json.Unmarshal([]byte(line), &obj); err != nil {
		return
	}

	msgType, _ := obj["type"].(string)

	if msgType == "assistant" {
		message, ok := obj["message"].(map[string]any)
		if !ok {
			return
		}
		content, ok := message["content"].([]any)
		if !ok {
			// Check for usage on message without content blocks.
			emitUsage(agentID, message)
			return
		}

		for _, blockIface := range content {
			block, ok := blockIface.(map[string]any)
			if !ok {
				continue
			}
			blockType, _ := block["type"].(string)

			switch blockType {
			case "tool_use":
				emitEvent("stream.tool_use", map[string]any{
					"agentId": agentID,
					"tool":    block["name"],
					"toolId":  block["id"],
					"input":   block["input"],
				})
			case "text":
				if text, ok := block["text"].(string); ok && text != "" {
					emitEvent("stream.text", map[string]any{
						"agentId": agentID,
						"text":    text,
					})
				}
			case "thinking":
				if thinking, ok := block["thinking"].(string); ok && thinking != "" {
					emitEvent("stream.thinking", map[string]any{
						"agentId": agentID,
						"text":    thinking,
					})
				}
			}
		}

		// Check for usage after content blocks.
		emitUsage(agentID, message)
		return
	}

	if msgType == "result" {
		result, _ := obj["result"].(string)
		inputTokens := getIntField(obj, "input_tokens")
		outputTokens := getIntField(obj, "output_tokens")
		if result != "" || inputTokens > 0 {
			emitEvent("stream.tool_result", map[string]any{
				"agentId": agentID,
				"result":  truncate(result, 500),
			})
		}
		if inputTokens > 0 || outputTokens > 0 {
			emitEvent("stream.usage", map[string]any{
				"agentId":      agentID,
				"inputTokens":  inputTokens,
				"outputTokens": outputTokens,
			})
		}
	}
}

func emitUsage(agentID string, message map[string]any) {
	usage, ok := message["usage"].(map[string]any)
	if !ok {
		return
	}
	input := getIntField(usage, "input_tokens")
	output := getIntField(usage, "output_tokens")
	if input > 0 || output > 0 {
		emitEvent("stream.usage", map[string]any{
			"agentId":      agentID,
			"inputTokens":  input,
			"outputTokens": output,
			"cacheRead":    getIntField(usage, "cache_read_input_tokens"),
		})
	}
}

func getIntField(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
