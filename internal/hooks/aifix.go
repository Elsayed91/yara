package hooks

import (
	"fmt"
	"strings"
)

// MaxOutputForPrompt limits hook output included in AI-fix prompts.
const MaxOutputForPrompt = 4000

// BuildAIFixPrompt creates a prompt that tells the AI to fix its changes
// based on hook failure output.
func BuildAIFixPrompt(taskTitle string, hookResult RunResult, filesChanged []string, attempt int, maxAttempts int) string {
	var sb strings.Builder

	sb.WriteString("Your previous changes caused validation failures. Fix them.\n\n")
	fmt.Fprintf(&sb, "This is fix attempt %d of %d.\n\n", attempt, maxAttempts)

	// Include each failed hook's output
	for _, hr := range hookResult.Results {
		if hr.ExitCode != 0 || hr.Err != nil {
			fmt.Fprintf(&sb, "Hook command: %s\n", hr.Command)
			fmt.Fprintf(&sb, "Exit code: %d\n", hr.ExitCode)
			output := hr.Output
			if len(output) > MaxOutputForPrompt {
				output = output[len(output)-MaxOutputForPrompt:]
				output = "...(truncated)\n" + output
			}
			fmt.Fprintf(&sb, "Output:\n```\n%s\n```\n\n", strings.TrimSpace(output))
		}
	}

	if len(filesChanged) > 0 {
		sb.WriteString("Files you changed:\n")
		for _, f := range filesChanged {
			fmt.Fprintf(&sb, "- %s\n", f)
		}
		sb.WriteString("\n")
	}

	sb.WriteString("Fix the issues above. Do not introduce new problems. Keep your changes minimal and focused on the failing validations.\n")

	return sb.String()
}
