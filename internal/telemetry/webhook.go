package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// buildWebhookPayload builds the webhook payload from session data
func buildWebhookPayload(session any, level TelemetryLevel) *TelemetryWebhookPayload {
	baseSession := getSession(session)

	sessionData := TelemetryWebhookSessionData{
		SessionID:       baseSession.SessionID,
		Engine:          baseSession.Engine,
		Mode:            baseSession.Mode,
		CLIVersion:      baseSession.CLIVersion,
		Platform:        baseSession.Platform,
		TotalTokensIn:   baseSession.TotalTokensIn,
		TotalTokensOut:  baseSession.TotalTokensOut,
		TotalDurationMs: baseSession.TotalDurationMs,
		TaskCount:       baseSession.TaskCount,
		SuccessCount:    baseSession.SuccessCount,
		FailedCount:     baseSession.FailedCount,
		ToolCalls:       baseSession.ToolCalls,
	}

	if len(baseSession.Tags) > 0 {
		sessionData.Tags = baseSession.Tags
	}

	payload := &TelemetryWebhookPayload{
		Event:     "telemetry_session",
		Version:   "1.0",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Session:   sessionData,
	}

	// Add full details only in full privacy mode
	if level == TelemetryLevelFull {
		if fullSession, ok := isFullSession(session); ok {
			details := &TelemetryWebhookDetails{}
			hasDetails := false

			if fullSession.Prompt != "" {
				details.Prompt = fullSession.Prompt
				hasDetails = true
			}
			if fullSession.Response != "" {
				details.Response = fullSession.Response
				hasDetails = true
			}
			if len(fullSession.FilePaths) > 0 {
				details.FilePaths = fullSession.FilePaths
				hasDetails = true
			}

			if hasDetails {
				payload.Details = details
			}
		}
	}

	return payload
}

// SendTelemetryWebhook sends telemetry data to the configured webhook endpoint
func SendTelemetryWebhook(session any, webhookURL string, level TelemetryLevel, logDebug, logError func(string)) error {
	if webhookURL == "" {
		if logDebug != nil {
			logDebug("No telemetry webhook configured, skipping")
		}
		return nil
	}

	payload := buildWebhookPayload(session, level)

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook payload: %w", err)
	}

	// Create request with 10 second timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", webhookURL, bytes.NewReader(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	// Send request
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			if logError != nil {
				logError("Telemetry webhook timed out after 10 seconds")
			}
			return nil // Don't propagate webhook errors
		}
		if logError != nil {
			logError(fmt.Sprintf("Telemetry webhook failed: %v", err))
		}
		return nil // Don't propagate webhook errors
	}
	defer resp.Body.Close()

	// Check response status
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyText := ""
		if body, err := io.ReadAll(resp.Body); err == nil {
			bodyText = string(body)
		}

		errMsg := fmt.Sprintf("HTTP %d", resp.StatusCode)
		if bodyText != "" {
			errMsg += ": " + bodyText
		}

		if logError != nil {
			logError(fmt.Sprintf("Telemetry webhook failed: %s", errMsg))
		}
		return nil // Don't propagate webhook errors
	}

	if logDebug != nil {
		logDebug(fmt.Sprintf("Telemetry webhook sent successfully to %s", webhookURL))
	}

	return nil
}
