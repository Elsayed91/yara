package notifications

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Elsayed91/yara/internal/config"
)

// roundTripFunc adapts a function to the http.RoundTripper interface.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// mockHTTPClient returns an *http.Client that uses fn for every request.
func mockHTTPClient(fn roundTripFunc) *http.Client {
	return &http.Client{Transport: fn}
}

// --- BuildMessage tests ---

func TestBuildMessage_NilResult(t *testing.T) {
	tests := []struct {
		status SessionStatus
		want   string
	}{
		{StatusCompleted, "Yara session completed"},
		{StatusFailed, "Yara session failed"},
	}
	for _, tt := range tests {
		got := BuildMessage(tt.status, nil)
		if got != tt.want {
			t.Errorf("BuildMessage(%q, nil) = %q, want %q", tt.status, got, tt.want)
		}
	}
}

func TestBuildMessage_WithResult(t *testing.T) {
	tests := []struct {
		status SessionStatus
		result *NotificationResult
		want   string
	}{
		{
			StatusCompleted,
			&NotificationResult{TasksCompleted: 3, TasksFailed: 0},
			"Yara session completed: 3/3 tasks succeeded",
		},
		{
			StatusFailed,
			&NotificationResult{TasksCompleted: 2, TasksFailed: 1},
			"Yara session failed: 2/3 tasks succeeded, 1 failed",
		},
		{
			StatusCompleted,
			&NotificationResult{TasksCompleted: 5, TasksFailed: 2},
			"Yara session completed: 5/7 tasks succeeded",
		},
	}
	for _, tt := range tests {
		got := BuildMessage(tt.status, tt.result)
		if got != tt.want {
			t.Errorf("BuildMessage(%q, %+v) = %q, want %q", tt.status, tt.result, got, tt.want)
		}
	}
}

// --- Discord payload tests ---

func TestSendDiscordNotification_Payload(t *testing.T) {
	origClient := HTTPClient
	origTimeNow := TimeNow
	defer func() {
		HTTPClient = origClient
		TimeNow = origTimeNow
	}()

	fixedTime := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	TimeNow = func() time.Time { return fixedTime }

	var captured map[string]any
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(body, &captured)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	result := &NotificationResult{TasksCompleted: 3, TasksFailed: 1}
	err := sendDiscordNotification("http://example.com/discord", StatusFailed, result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	embeds, ok := captured["embeds"].([]any)
	if !ok || len(embeds) != 1 {
		t.Fatalf("expected 1 embed, got %v", captured["embeds"])
	}
	embed := embeds[0].(map[string]any)

	if embed["title"] != "Session Failed" {
		t.Errorf("title = %v, want Session Failed", embed["title"])
	}
	if embed["description"] != "3/4 tasks succeeded, 1 failed" {
		t.Errorf("description = %v, want '3/4 tasks succeeded, 1 failed'", embed["description"])
	}
	// 0xef4444 = 15680580
	if embed["color"] != float64(15680580) {
		t.Errorf("color = %v, want %v", embed["color"], 15680580)
	}
	footer := embed["footer"].(map[string]any)
	if footer["text"] != "Yara" {
		t.Errorf("footer.text = %v, want Yara", footer["text"])
	}
	if embed["timestamp"] != "2025-01-15T12:00:00Z" {
		t.Errorf("timestamp = %v, want 2025-01-15T12:00:00Z", embed["timestamp"])
	}
}

func TestSendDiscordNotification_Success(t *testing.T) {
	origClient := HTTPClient
	origTimeNow := TimeNow
	defer func() {
		HTTPClient = origClient
		TimeNow = origTimeNow
	}()

	TimeNow = func() time.Time { return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) }

	var captured map[string]any
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(body, &captured)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	err := sendDiscordNotification("http://example.com/discord", StatusCompleted, &NotificationResult{TasksCompleted: 5, TasksFailed: 0})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	embeds := captured["embeds"].([]any)
	embed := embeds[0].(map[string]any)
	if embed["title"] != "Session Completed" {
		t.Errorf("title = %v, want Session Completed", embed["title"])
	}
	// 0x22c55e = 2278750
	if embed["color"] != float64(2278750) {
		t.Errorf("color = %v, want %v", embed["color"], 2278750)
	}
}

func TestSendDiscordNotification_NilResult(t *testing.T) {
	origClient := HTTPClient
	origTimeNow := TimeNow
	defer func() {
		HTTPClient = origClient
		TimeNow = origTimeNow
	}()

	TimeNow = func() time.Time { return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) }

	var captured map[string]any
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(body, &captured)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	err := sendDiscordNotification("http://example.com/discord", StatusCompleted, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	embeds := captured["embeds"].([]any)
	embed := embeds[0].(map[string]any)
	if embed["description"] != "Session completed" {
		t.Errorf("description = %v, want 'Session completed'", embed["description"])
	}
}

// --- Slack payload tests ---

func TestSendSlackNotification_Payload(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	var captured map[string]string
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(body, &captured)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	result := &NotificationResult{TasksCompleted: 2, TasksFailed: 1}
	err := sendSlackNotification("http://example.com/slack", StatusFailed, result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "Yara session failed: 2/3 tasks succeeded, 1 failed"
	if captured["text"] != want {
		t.Errorf("text = %q, want %q", captured["text"], want)
	}
}

// --- Custom payload tests ---

func TestSendCustomNotification_Payload(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	var captured map[string]any
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(body, &captured)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	result := &NotificationResult{TasksCompleted: 4, TasksFailed: 0}
	err := sendCustomNotification("http://example.com/custom", StatusCompleted, result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if captured["event"] != "session_complete" {
		t.Errorf("event = %v, want session_complete", captured["event"])
	}
	if captured["status"] != "completed" {
		t.Errorf("status = %v, want completed", captured["status"])
	}
	if captured["message"] != "Yara session completed: 4/4 tasks succeeded" {
		t.Errorf("message = %v", captured["message"])
	}
	if captured["tasks_completed"] != float64(4) {
		t.Errorf("tasks_completed = %v, want 4", captured["tasks_completed"])
	}
	if captured["tasks_failed"] != float64(0) {
		t.Errorf("tasks_failed = %v, want 0", captured["tasks_failed"])
	}
}

func TestSendCustomNotification_NilResult(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	var captured map[string]any
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(body, &captured)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	err := sendCustomNotification("http://example.com/custom", StatusFailed, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if captured["tasks_completed"] != float64(0) {
		t.Errorf("tasks_completed = %v, want 0", captured["tasks_completed"])
	}
	if captured["tasks_failed"] != float64(0) {
		t.Errorf("tasks_failed = %v, want 0", captured["tasks_failed"])
	}
}

// --- HTTP error handling ---

func TestPostJSON_NonOKStatus(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 400,
			Body:       io.NopCloser(strings.NewReader("bad request")),
		}, nil
	})

	err := sendSlackNotification("http://example.com/slack", StatusCompleted, nil)
	if err == nil {
		t.Fatal("expected error for non-OK status")
	}
	if !strings.Contains(err.Error(), "Slack webhook failed: 400") {
		t.Errorf("error = %q, want to contain 'Slack webhook failed: 400'", err.Error())
	}
	if !strings.Contains(err.Error(), "bad request") {
		t.Errorf("error = %q, want to contain 'bad request'", err.Error())
	}
}

func TestPostJSON_NonOKStatusEmptyBody(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 500,
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})

	err := sendSlackNotification("http://example.com/slack", StatusCompleted, nil)
	if err == nil {
		t.Fatal("expected error for non-OK status")
	}
	want := "Slack webhook failed: 500"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestPostJSON_ContentType(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	var capturedContentType string
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		capturedContentType = req.Header.Get("Content-Type")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	_ = sendSlackNotification("http://example.com/slack", StatusCompleted, nil)
	if capturedContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", capturedContentType)
	}
}

// --- SendNotifications integration tests ---

func TestSendNotifications_NilConfig(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	called := false
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	SendNotifications(nil, StatusCompleted, nil)
	if called {
		t.Error("expected no HTTP calls for nil config")
	}
}

func TestSendNotifications_EmptyWebhooks(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	called := false
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	cfg := &config.Profile{}
	SendNotifications(cfg, StatusCompleted, nil)
	if called {
		t.Error("expected no HTTP calls for empty webhooks")
	}
}

func TestSendNotifications_WhitespaceWebhooks(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	called := false
	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	cfg := &config.Profile{
		Notifications: config.Notifications{
			DiscordWebhook: "   ",
			SlackWebhook:   "  ",
			CustomWebhook:  " ",
		},
	}
	SendNotifications(cfg, StatusCompleted, nil)
	if called {
		t.Error("expected no HTTP calls for whitespace-only webhooks")
	}
}

func TestSendNotifications_AllWebhooks(t *testing.T) {
	origClient := HTTPClient
	origTimeNow := TimeNow
	defer func() {
		HTTPClient = origClient
		TimeNow = origTimeNow
	}()

	TimeNow = func() time.Time { return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) }

	var mu sync.Mutex
	var urls []string

	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		urls = append(urls, req.URL.String())
		mu.Unlock()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	cfg := &config.Profile{
		Notifications: config.Notifications{
			DiscordWebhook: "http://example.com/discord",
			SlackWebhook:   "http://example.com/slack",
			CustomWebhook:  "http://example.com/custom",
		},
	}

	SendNotifications(cfg, StatusCompleted, &NotificationResult{TasksCompleted: 1, TasksFailed: 0})

	mu.Lock()
	defer mu.Unlock()
	if len(urls) != 3 {
		t.Fatalf("expected 3 webhook calls, got %d: %v", len(urls), urls)
	}

	// Check all URLs are present (order is non-deterministic due to goroutines)
	urlSet := make(map[string]bool)
	for _, u := range urls {
		urlSet[u] = true
	}
	for _, want := range []string{
		"http://example.com/discord",
		"http://example.com/slack",
		"http://example.com/custom",
	} {
		if !urlSet[want] {
			t.Errorf("missing expected URL %q in %v", want, urls)
		}
	}
}

func TestSendNotifications_PartialWebhooks(t *testing.T) {
	origClient := HTTPClient
	defer func() { HTTPClient = origClient }()

	var mu sync.Mutex
	var urls []string

	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		urls = append(urls, req.URL.String())
		mu.Unlock()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})

	cfg := &config.Profile{
		Notifications: config.Notifications{
			SlackWebhook: "http://example.com/slack",
		},
	}

	SendNotifications(cfg, StatusFailed, nil)

	mu.Lock()
	defer mu.Unlock()
	if len(urls) != 1 {
		t.Fatalf("expected 1 webhook call, got %d: %v", len(urls), urls)
	}
	if urls[0] != "http://example.com/slack" {
		t.Errorf("url = %q, want http://example.com/slack", urls[0])
	}
}

func TestSendNotifications_WebhookErrorDoesNotPanic(t *testing.T) {
	origClient := HTTPClient
	origTimeNow := TimeNow
	defer func() {
		HTTPClient = origClient
		TimeNow = origTimeNow
	}()

	TimeNow = func() time.Time { return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) }

	HTTPClient = mockHTTPClient(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 500,
			Body:       io.NopCloser(strings.NewReader("server error")),
		}, nil
	})

	cfg := &config.Profile{
		Notifications: config.Notifications{
			DiscordWebhook: "http://example.com/discord",
			SlackWebhook:   "http://example.com/slack",
		},
	}

	// Should not panic — errors are logged, not returned
	SendNotifications(cfg, StatusFailed, &NotificationResult{TasksCompleted: 0, TasksFailed: 1})
}
