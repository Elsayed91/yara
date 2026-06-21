package notifications

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/ui"
)

// SessionStatus represents the outcome of a session.
type SessionStatus string

const (
	StatusCompleted SessionStatus = "completed"
	StatusFailed    SessionStatus = "failed"
)

// NotificationResult holds task completion counts.
type NotificationResult struct {
	TasksCompleted int
	TasksFailed    int
}

// HTTPClient is the interface used for sending HTTP requests.
// Defaults to http.DefaultClient but can be replaced in tests.
var HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
} = http.DefaultClient

// TimeNow is used to get the current time. Replaceable in tests.
var TimeNow = time.Now

// BuildMessage constructs a human-readable notification message.
func BuildMessage(status SessionStatus, result *NotificationResult) string {
	if result == nil {
		if status == StatusCompleted {
			return "Yara session completed"
		}
		return "Yara session failed"
	}

	total := result.TasksCompleted + result.TasksFailed
	if status == StatusCompleted {
		return fmt.Sprintf("Yara session completed: %d/%d tasks succeeded", result.TasksCompleted, total)
	}
	return fmt.Sprintf("Yara session failed: %d/%d tasks succeeded, %d failed", result.TasksCompleted, total, result.TasksFailed)
}

// sendDiscordNotification sends a Discord webhook with an embed payload.
func sendDiscordNotification(webhookURL string, status SessionStatus, result *NotificationResult) error {
	isSuccess := status == StatusCompleted
	total := 0
	if result != nil {
		total = result.TasksCompleted + result.TasksFailed
	}

	var description string
	if result != nil {
		description = fmt.Sprintf("%d/%d tasks succeeded", result.TasksCompleted, total)
		if result.TasksFailed > 0 {
			description += fmt.Sprintf(", %d failed", result.TasksFailed)
		}
	} else {
		description = fmt.Sprintf("Session %s", status)
	}

	title := "Session Failed"
	if isSuccess {
		title = "Session Completed"
	}
	colour := 0xef4444
	if isSuccess {
		colour = 0x22c55e
	}

	embed := map[string]any{
		"title":       title,
		"description": description,
		"color":       colour,
		"footer":      map[string]string{"text": "Yara"},
		"timestamp":   TimeNow().UTC().Format(time.RFC3339),
	}

	body, err := json.Marshal(map[string]any{"embeds": []any{embed}})
	if err != nil {
		return fmt.Errorf("marshal discord payload: %w", err)
	}

	return postJSON(webhookURL, body, "Discord")
}

// sendSlackNotification sends a Slack webhook with a text payload.
func sendSlackNotification(webhookURL string, status SessionStatus, result *NotificationResult) error {
	message := BuildMessage(status, result)

	body, err := json.Marshal(map[string]string{"text": message})
	if err != nil {
		return fmt.Errorf("marshal slack payload: %w", err)
	}

	return postJSON(webhookURL, body, "Slack")
}

// sendCustomNotification sends a custom webhook with a structured payload.
func sendCustomNotification(webhookURL string, status SessionStatus, result *NotificationResult) error {
	message := BuildMessage(status, result)

	tasksCompleted := 0
	tasksFailed := 0
	if result != nil {
		tasksCompleted = result.TasksCompleted
		tasksFailed = result.TasksFailed
	}

	payload := map[string]any{
		"event":           "session_complete",
		"status":          string(status),
		"message":         message,
		"tasks_completed": tasksCompleted,
		"tasks_failed":    tasksFailed,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal custom payload: %w", err)
	}

	return postJSON(webhookURL, body, "Custom")
}

// postJSON sends an HTTP POST with JSON body and checks the response status.
func postJSON(url string, body []byte, label string) error {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		text, _ := io.ReadAll(resp.Body)
		errMsg := fmt.Sprintf("%s webhook failed: %d", label, resp.StatusCode)
		if len(text) > 0 {
			errMsg += " - " + string(text)
		}
		return fmt.Errorf("%s", errMsg)
	}

	return nil
}

// SendNotifications sends notifications to all configured webhooks concurrently.
// Errors from individual webhooks are logged but do not cause SendNotifications to fail.
func SendNotifications(cfg *config.Profile, status SessionStatus, result *NotificationResult) {
	if cfg == nil {
		return
	}

	n := cfg.Notifications
	if n.DiscordWebhook == "" && n.SlackWebhook == "" && n.CustomWebhook == "" {
		return
	}

	var wg sync.WaitGroup

	if strings.TrimSpace(n.DiscordWebhook) != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := sendDiscordNotification(n.DiscordWebhook, status, result); err != nil {
				ui.LogError(fmt.Sprintf("Discord notification failed: %s", err.Error()))
			}
		}()
	}

	if strings.TrimSpace(n.SlackWebhook) != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := sendSlackNotification(n.SlackWebhook, status, result); err != nil {
				ui.LogError(fmt.Sprintf("Slack notification failed: %s", err.Error()))
			}
		}()
	}

	if strings.TrimSpace(n.CustomWebhook) != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := sendCustomNotification(n.CustomWebhook, status, result); err != nil {
				ui.LogError(fmt.Sprintf("Custom webhook notification failed: %s", err.Error()))
			}
		}()
	}

	wg.Wait()
	ui.LogDebug("Webhook notifications sent")
}
