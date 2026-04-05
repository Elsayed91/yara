package commands

import (
	"fmt"
	"strings"

	"github.com/Elsayed91/yara/internal/telemetry"
	"github.com/Elsayed91/yara/internal/ui"
	"github.com/fatih/color"
)

// ExportTelemetryOptions contains options for export-telemetry command
type ExportTelemetryOptions struct {
	OutputDir  string
	OutputPath string
	All        bool
}

// ExportTelemetryCommand handles export-telemetry command
func ExportTelemetryCommand(format string, options *ExportTelemetryOptions) error {
	outputDir := ".yara/telemetry"
	if options != nil && options.OutputDir != "" {
		outputDir = options.OutputDir
	}

	// Check if telemetry data exists
	hasData, err := telemetry.HasTelemetryData(&telemetry.ExportOptions{
		OutputDir: outputDir,
	})
	if err != nil {
		return err
	}

	if !hasData {
		ui.LogWarn("No telemetry data found.")
		ui.LogInfo("Run a session with --telemetry flag to collect data.")
		return nil
	}

	// Export all formats
	if options != nil && options.All {
		ui.LogInfo("Exporting telemetry to all formats...")
		paths, err := telemetry.ExportAllFormats(&telemetry.ExportOptions{
			OutputDir: outputDir,
		})
		if err != nil {
			ui.LogError(fmt.Sprintf("Export failed: %v", err))
			return nil
		}
		ui.LogSuccess("Exported telemetry data:")
		fmt.Printf("  DeepEval: %s\n", paths.DeepEval)
		fmt.Printf("  OpenAI:   %s\n", paths.OpenAI)
		fmt.Printf("  Raw:      %s\n", paths.Raw)
		return nil
	}

	// Single format export
	exportFormat := validateFormat(format)
	if exportFormat == "" {
		// If no format or empty format, default to raw
		if format == "" {
			exportFormat = "raw"
		} else {
			// Invalid format
			ui.LogError(fmt.Sprintf("Invalid format: %s", format))
			ui.LogInfo("Valid formats: deepeval, openai, raw")
			return nil
		}
	}

	ui.LogInfo(fmt.Sprintf("Exporting telemetry to %s format...", exportFormat))

	outputPath := ""
	if options != nil {
		outputPath = options.OutputPath
	}

	path, err := telemetry.ExportTelemetry(telemetry.ExportFormat(exportFormat), &telemetry.ExportOptions{
		OutputDir:  outputDir,
		OutputPath: outputPath,
	})
	if err != nil {
		ui.LogError(fmt.Sprintf("Export failed: %v", err))
		return nil
	}

	ui.LogSuccess(fmt.Sprintf("Exported: %s", path))
	return nil
}

// ShowTelemetryStats shows telemetry summary/stats
func ShowTelemetryStats(outputDir string) error {
	dir := outputDir
	if dir == "" {
		dir = ".yara/telemetry"
	}

	hasData, err := telemetry.HasTelemetryData(&telemetry.ExportOptions{
		OutputDir: dir,
	})
	if err != nil {
		return err
	}

	if !hasData {
		ui.LogWarn("No telemetry data found.")
		ui.LogInfo("Run a session with --telemetry flag to collect data.")
		return nil
	}

	summary, err := telemetry.GetTelemetrySummary(&telemetry.ExportOptions{
		OutputDir: dir,
	})
	if err != nil {
		ui.LogError(fmt.Sprintf("Failed to get summary: %v", err))
		return nil
	}

	fmt.Println()
	bold := color.New(color.Bold)
	fmt.Println(bold.Sprint("Telemetry Summary"))
	fmt.Println()
	fmt.Printf("  Sessions:     %d\n", summary.SessionCount)
	fmt.Printf("  Tool Calls:   %d\n", summary.ToolCallCount)
	fmt.Printf("  Success Rate: %.0f%%\n", summary.SuccessRate)
	fmt.Println()
	fmt.Printf("  Tokens In:    %s\n", formatNumber(summary.TotalTokensIn))
	fmt.Printf("  Tokens Out:   %s\n", formatNumber(summary.TotalTokensOut))
	fmt.Println()

	enginesStr := "(none)"
	if len(summary.Engines) > 0 {
		enginesStr = joinStrings(summary.Engines)
	}
	modesStr := "(none)"
	if len(summary.Modes) > 0 {
		modesStr = joinStrings(summary.Modes)
	}
	toolsStr := "(none)"
	if len(summary.ToolsUsed) > 0 {
		toolsStr = joinStrings(summary.ToolsUsed)
	}

	fmt.Printf("  Engines:      %s\n", enginesStr)
	fmt.Printf("  Modes:        %s\n", modesStr)
	fmt.Printf("  Tools Used:   %s\n", toolsStr)
	fmt.Println()

	return nil
}

// validateFormat validates export format
func validateFormat(format string) string {
	if format == "deepeval" || format == "openai" || format == "raw" {
		return format
	}
	return ""
}

// formatNumber formats an integer with thousand separators (like toLocaleString)
func formatNumber(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	// Simple thousand separator formatting
	s := fmt.Sprintf("%d", n)
	var result strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result.WriteByte(',')
		}
		result.WriteRune(c)
	}
	return result.String()
}

// joinStrings joins strings with ", "
func joinStrings(strs []string) string {
	if len(strs) == 0 {
		return ""
	}
	var result strings.Builder
	result.WriteString(strs[0])
	for i := 1; i < len(strs); i++ {
		result.WriteString(", ")
		result.WriteString(strs[i])
	}
	return result.String()
}
