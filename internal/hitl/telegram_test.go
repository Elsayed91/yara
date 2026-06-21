package hitl

import (
	"os"
	"testing"
)

func TestEscapeHTML(t *testing.T) {
	tests := []struct {
		in, out string
	}{
		{"hello", "hello"},
		{"a < b", "a &lt; b"},
		{"a > b", "a &gt; b"},
		{"a & b", "a &amp; b"},
		{"<script>alert('x')</script>", "&lt;script&gt;alert('x')&lt;/script&gt;"},
	}
	for _, tt := range tests {
		got := escapeHTML(tt.in)
		if got != tt.out {
			t.Errorf("escapeHTML(%q) = %q, want %q", tt.in, got, tt.out)
		}
	}
}

func TestUrgencyEmoji(t *testing.T) {
	tests := []struct {
		urgency Urgency
		want    string
	}{
		{UrgencyCritical, "\xF0\x9F\x94\xB4"},
		{UrgencyHigh, "\xF0\x9F\x9F\xA0"},
		{UrgencyNormal, "\xF0\x9F\x9F\xA1"},
		{UrgencyLow, "\xF0\x9F\x9F\xA2"},
		{Urgency("unknown"), "\xF0\x9F\x9F\xA1"},
	}
	for _, tt := range tests {
		got := urgencyEmoji(tt.urgency)
		if got != tt.want {
			t.Errorf("urgencyEmoji(%q) = %q, want %q", tt.urgency, got, tt.want)
		}
	}
}

func TestNewTelegramServiceFromEnvNoToken(t *testing.T) {
	_ = os.Unsetenv("YARA_TELEGRAM_TOKEN")
	svc := NewTelegramServiceFromEnv("http://localhost:9876")
	if svc != nil {
		t.Fatal("expected nil when no token set")
	}
}

func TestNewTelegramServiceFromEnvWithToken(t *testing.T) {
	t.Setenv("YARA_TELEGRAM_TOKEN", "test-token-123")
	t.Setenv("YARA_TELEGRAM_CHATS", "12345:operator,67890:observer")

	svc := NewTelegramServiceFromEnv("http://localhost:9876")
	if svc == nil {
		t.Fatal("expected non-nil service")
	}
	if svc.token != "test-token-123" {
		t.Fatalf("expected token 'test-token-123', got %q", svc.token)
	}
	if len(svc.authorizedChats) != 2 {
		t.Fatalf("expected 2 authorized chats, got %d", len(svc.authorizedChats))
	}
	if svc.authorizedChats[12345] != TelegramRoleOperator {
		t.Fatalf("expected chat 12345 to be operator, got %s", svc.authorizedChats[12345])
	}
	if svc.authorizedChats[67890] != TelegramRoleObserver {
		t.Fatalf("expected chat 67890 to be observer, got %s", svc.authorizedChats[67890])
	}
}

func TestTelegramCleanupQuestion(t *testing.T) {
	svc := NewTelegramService("token", nil, "http://localhost")

	ch := make(chan Response, 1)
	svc.pendingMu.Lock()
	svc.responseCh["q-1"] = ch
	svc.pendingByMsgID[100] = "q-1"
	svc.pendingByQID["q-1"] = 100
	svc.pendingMu.Unlock()

	svc.cleanupQuestion("q-1")

	svc.pendingMu.Lock()
	defer svc.pendingMu.Unlock()

	if _, ok := svc.responseCh["q-1"]; ok {
		t.Fatal("expected response channel to be cleaned up")
	}
	if _, ok := svc.pendingByMsgID[100]; ok {
		t.Fatal("expected message ID mapping to be cleaned up")
	}
	if _, ok := svc.pendingByQID["q-1"]; ok {
		t.Fatal("expected question ID mapping to be cleaned up")
	}
}

func TestTelegramGuidanceInjection(t *testing.T) {
	svc := NewTelegramService("token", nil, "http://localhost")

	// No guidance initially.
	if g := svc.InjectGuidance(); len(g) != 0 {
		t.Fatalf("expected no guidance, got %d", len(g))
	}

	// Add some guidance.
	svc.guidanceMu.Lock()
	svc.guidance = append(svc.guidance, Guidance{LoopID: "loop-1", Text: "test guidance", Source: "test"})
	svc.guidanceMu.Unlock()

	g := svc.InjectGuidance()
	if len(g) != 1 {
		t.Fatalf("expected 1 guidance, got %d", len(g))
	}
	if g[0].Text != "test guidance" {
		t.Fatalf("expected 'test guidance', got '%s'", g[0].Text)
	}

	// Should be empty after drain.
	if g2 := svc.InjectGuidance(); len(g2) != 0 {
		t.Fatalf("expected guidance drained, got %d", len(g2))
	}
}
