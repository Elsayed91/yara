package execution

import (
	"errors"
	"math"
	"testing"
	"time"
)

func boolPtr(b bool) *bool          { return &b }
func float64Ptr(f float64) *float64 { return &f }

func TestCalculateBackoffDelay_NoJitter(t *testing.T) {
	tests := []struct {
		name      string
		attempt   int
		baseMs    float64
		maxMs     float64
		wantDelay int
	}{
		{"attempt 1, base 1000ms", 1, 1000, 60000, 1000},
		{"attempt 2, base 1000ms", 2, 1000, 60000, 2000},
		{"attempt 3, base 1000ms", 3, 1000, 60000, 4000},
		{"attempt 4, base 1000ms", 4, 1000, 60000, 8000},
		{"attempt 5, base 1000ms", 5, 1000, 60000, 16000},
		{"attempt 6, base 1000ms", 6, 1000, 60000, 32000},
		{"attempt 7 capped at max", 7, 1000, 60000, 60000},
		{"attempt 10 capped at max", 10, 1000, 60000, 60000},
		{"attempt 1, base 5000ms", 1, 5000, 60000, 5000},
		{"attempt 2, base 5000ms", 2, 5000, 60000, 10000},
		{"attempt 3, base 5000ms capped", 3, 5000, 15000, 15000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateBackoffDelay(tt.attempt, tt.baseMs, tt.maxMs, false)
			if got != tt.wantDelay {
				t.Errorf("CalculateBackoffDelay(%d, %.0f, %.0f, false) = %d, want %d",
					tt.attempt, tt.baseMs, tt.maxMs, got, tt.wantDelay)
			}
		})
	}
}

func TestCalculateBackoffDelay_WithJitter(t *testing.T) {
	base := 1000.0
	maxD := 60000.0

	for attempt := 1; attempt <= 5; attempt++ {
		noJitter := CalculateBackoffDelay(attempt, base, maxD, false)
		for i := 0; i < 20; i++ {
			withJitter := CalculateBackoffDelay(attempt, base, maxD, true)
			// Jitter adds 0-25%, so result should be in [noJitter, noJitter*1.25]
			if withJitter < noJitter || withJitter > int(math.Ceil(float64(noJitter)*1.25)) {
				t.Errorf("attempt %d: jitter delay %d outside expected range [%d, %d]",
					attempt, withJitter, noJitter, int(math.Ceil(float64(noJitter)*1.25)))
			}
		}
	}
}

func TestCalculateBackoffDelay_ExponentialFormula(t *testing.T) {
	// Verify formula: baseDelay * 2^(attempt-1)
	base := 2000.0
	maxD := 1000000.0
	for attempt := 1; attempt <= 6; attempt++ {
		got := CalculateBackoffDelay(attempt, base, maxD, false)
		want := int(base * math.Pow(2, float64(attempt-1)))
		if got != want {
			t.Errorf("attempt %d: got %d, want %d", attempt, got, want)
		}
	}
}

func TestWithRetry_SuccessOnFirstAttempt(t *testing.T) {
	sleepFunc = func(d time.Duration) {} // no-op
	defer func() { sleepFunc = time.Sleep }()

	calls := 0
	result, err := WithRetry(func() (string, error) {
		calls++
		return "ok", nil
	}, RetryOptions{MaxRetries: 3, RetryDelay: 1})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "ok" {
		t.Errorf("got %q, want %q", result, "ok")
	}
	if calls != 1 {
		t.Errorf("fn called %d times, want 1", calls)
	}
}

func TestWithRetry_SuccessOnRetry(t *testing.T) {
	sleepFunc = func(d time.Duration) {} // no-op
	defer func() { sleepFunc = time.Sleep }()

	calls := 0
	result, err := WithRetry(func() (int, error) {
		calls++
		if calls < 3 {
			return 0, errors.New("temporary error")
		}
		return 42, nil
	}, RetryOptions{MaxRetries: 5, RetryDelay: 0.01})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != 42 {
		t.Errorf("got %d, want 42", result)
	}
	if calls != 3 {
		t.Errorf("fn called %d times, want 3", calls)
	}
}

func TestWithRetry_AllAttemptsFail(t *testing.T) {
	sleepFunc = func(d time.Duration) {} // no-op
	defer func() { sleepFunc = time.Sleep }()

	calls := 0
	_, err := WithRetry(func() (string, error) {
		calls++
		return "", errors.New("persistent error")
	}, RetryOptions{MaxRetries: 3, RetryDelay: 0.01})

	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != "persistent error" {
		t.Errorf("got error %q, want %q", err.Error(), "persistent error")
	}
	if calls != 3 {
		t.Errorf("fn called %d times, want 3", calls)
	}
}

func TestWithRetry_OnRetryCallback(t *testing.T) {
	sleepFunc = func(d time.Duration) {} // no-op
	defer func() { sleepFunc = time.Sleep }()

	var retryAttempts []int
	var retryErrors []string

	_, err := WithRetry(func() (bool, error) {
		return false, errors.New("fail")
	}, RetryOptions{
		MaxRetries: 3,
		RetryDelay: 0.01,
		OnRetry: func(attempt int, errMsg string, nextDelayMs int) {
			retryAttempts = append(retryAttempts, attempt)
			retryErrors = append(retryErrors, errMsg)
		},
	})

	if err == nil {
		t.Fatal("expected error")
	}
	// OnRetry is called for attempts 1 and 2 (not the last attempt)
	if len(retryAttempts) != 2 {
		t.Fatalf("OnRetry called %d times, want 2", len(retryAttempts))
	}
	if retryAttempts[0] != 1 || retryAttempts[1] != 2 {
		t.Errorf("retry attempts = %v, want [1, 2]", retryAttempts)
	}
	if retryErrors[0] != "fail" || retryErrors[1] != "fail" {
		t.Errorf("retry errors = %v, want [fail, fail]", retryErrors)
	}
}

func TestWithRetry_NoExponentialBackoff(t *testing.T) {
	var sleepDurations []time.Duration
	sleepFunc = func(d time.Duration) {
		sleepDurations = append(sleepDurations, d)
	}
	defer func() { sleepFunc = time.Sleep }()

	_, _ = WithRetry(func() (string, error) {
		return "", errors.New("fail")
	}, RetryOptions{
		MaxRetries:         4,
		RetryDelay:         1,
		ExponentialBackoff: boolPtr(false),
		Jitter:             boolPtr(false),
	})

	// With no backoff, all delays should be baseDelay (1s = 1000ms)
	if len(sleepDurations) != 3 {
		t.Fatalf("sleep called %d times, want 3", len(sleepDurations))
	}
	for i, d := range sleepDurations {
		if d != 1000*time.Millisecond {
			t.Errorf("sleep[%d] = %v, want 1000ms", i, d)
		}
	}
}

func TestWithRetry_ExponentialBackoffDelays(t *testing.T) {
	var sleepDurations []time.Duration
	sleepFunc = func(d time.Duration) {
		sleepDurations = append(sleepDurations, d)
	}
	defer func() { sleepFunc = time.Sleep }()

	_, _ = WithRetry(func() (string, error) {
		return "", errors.New("fail")
	}, RetryOptions{
		MaxRetries: 4,
		RetryDelay: 1,
		Jitter:     boolPtr(false),
	})

	// Exponential: 1s, 2s, 4s (for attempts 1, 2, 3; attempt 4 is last)
	if len(sleepDurations) != 3 {
		t.Fatalf("sleep called %d times, want 3", len(sleepDurations))
	}
	expected := []time.Duration{1000 * time.Millisecond, 2000 * time.Millisecond, 4000 * time.Millisecond}
	for i, d := range sleepDurations {
		if d != expected[i] {
			t.Errorf("sleep[%d] = %v, want %v", i, d, expected[i])
		}
	}
}

func TestWithRetry_MaxRetries1(t *testing.T) {
	sleepFunc = func(d time.Duration) {} // no-op
	defer func() { sleepFunc = time.Sleep }()

	calls := 0
	_, err := WithRetry(func() (string, error) {
		calls++
		return "", errors.New("fail")
	}, RetryOptions{MaxRetries: 1, RetryDelay: 1})

	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Errorf("fn called %d times, want 1", calls)
	}
}

func TestWithRetry_MaxRetriesZeroRunsOnce(t *testing.T) {
	// A user setting max_retries: 0 in a profile/task file means "run once, no
	// retries" — not "never run the engine". MaxRetries<=0 must still invoke fn
	// once. Regression guard for the file-config path that bypasses the CLI floor.
	sleepFunc = func(d time.Duration) {}
	defer func() { sleepFunc = time.Sleep }()

	calls := 0
	got, err := WithRetry(func() (string, error) {
		calls++
		return "ok", nil
	}, RetryOptions{MaxRetries: 0, RetryDelay: 0.01})

	if calls != 1 {
		t.Fatalf("fn called %d times, want 1 (MaxRetries=0 must run once)", calls)
	}
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if got != "ok" {
		t.Errorf("got %q, want %q", got, "ok")
	}
}

func TestRetryOptionsDefaults(t *testing.T) {
	opts := RetryOptions{}
	if retryOptExponentialBackoff(opts) != true {
		t.Error("default exponentialBackoff should be true")
	}
	if retryOptMaxDelay(opts) != 60 {
		t.Errorf("default maxDelay should be 60, got %f", retryOptMaxDelay(opts))
	}
	if retryOptJitter(opts) != true {
		t.Error("default jitter should be true")
	}
}

func TestRetryOptionsOverrides(t *testing.T) {
	opts := RetryOptions{
		ExponentialBackoff: boolPtr(false),
		MaxDelay:           float64Ptr(120),
		Jitter:             boolPtr(false),
	}
	if retryOptExponentialBackoff(opts) != false {
		t.Error("exponentialBackoff should be false")
	}
	if retryOptMaxDelay(opts) != 120 {
		t.Errorf("maxDelay should be 120, got %f", retryOptMaxDelay(opts))
	}
	if retryOptJitter(opts) != false {
		t.Error("jitter should be false")
	}
}

// TestWithRetry_QuotaWait_LoopsBeyondMaxRetries verifies that quota errors do
// NOT consume retry attempts when QuotaWait is enabled — the loop must keep
// retrying until the quota clears, even when MaxRetries would otherwise have
// been exhausted. Guards the "wait for Opus quota to reset" use case.
func TestWithRetry_QuotaWait_LoopsBeyondMaxRetries(t *testing.T) {
	sleepFunc = func(d time.Duration) {} // no-op
	defer func() { sleepFunc = time.Sleep }()

	calls := 0
	// Succeeds on the 10th call — far beyond MaxRetries=2.
	fn := func() (string, error) {
		calls++
		if calls < 10 {
			return "", errors.New("rate limit exceeded")
		}
		return "ok", nil
	}

	result, err := WithRetry(fn, RetryOptions{
		MaxRetries:         2,
		RetryDelay:         0.001,
		QuotaWait:          true,
		QuotaCheckInterval: 0.001,
		IsQuotaError:       func(msg string) bool { return msg == "rate limit exceeded" },
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "ok" {
		t.Errorf("result = %q, want %q", result, "ok")
	}
	if calls != 10 {
		t.Errorf("fn called %d times, want 10 (quota waits should not consume retry slots)", calls)
	}
}

// TestWithRetry_QuotaWait_TransientErrorsStillBounded verifies that non-quota
// retryable errors (network, timeout) remain bounded by MaxRetries even when
// QuotaWait is enabled. QuotaWait only affects quota-classified errors.
func TestWithRetry_QuotaWait_TransientErrorsStillBounded(t *testing.T) {
	sleepFunc = func(d time.Duration) {} // no-op
	defer func() { sleepFunc = time.Sleep }()

	calls := 0
	fn := func() (string, error) {
		calls++
		return "", errors.New("connection refused")
	}

	_, err := WithRetry(fn, RetryOptions{
		MaxRetries:         3,
		RetryDelay:         0.001,
		QuotaWait:          true,
		QuotaCheckInterval: 0.001,
		IsQuotaError:       func(msg string) bool { return msg == "rate limit exceeded" },
	})
	if err == nil {
		t.Fatal("expected error after MaxRetries, got nil")
	}
	if calls != 3 {
		t.Errorf("fn called %d times, want 3 (transient errors must remain bounded)", calls)
	}
}

func TestRetryOptQuotaCheckInterval(t *testing.T) {
	if got := retryOptQuotaCheckInterval(RetryOptions{}); got != 1800 {
		t.Errorf("default quotaCheckInterval = %f, want 1800", got)
	}
	if got := retryOptQuotaCheckInterval(RetryOptions{QuotaCheckInterval: 60}); got != 60 {
		t.Errorf("override quotaCheckInterval = %f, want 60", got)
	}
}
