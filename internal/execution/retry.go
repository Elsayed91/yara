package execution

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/Elsayed91/yara/internal/ui"
)

// RetryOptions configures retry behavior for WithRetry.
type RetryOptions struct {
	// MaxRetries is the maximum number of attempts.
	MaxRetries int
	// RetryDelay is the base delay in seconds.
	RetryDelay float64
	// OnRetry is called after each failed attempt (attempt is 1-based).
	OnRetry func(attempt int, errMsg string, nextDelayMs int)
	// ExponentialBackoff enables exponential backoff (default: true).
	ExponentialBackoff *bool
	// MaxDelay is the maximum delay in seconds (default: 60).
	MaxDelay *float64
	// Jitter adds random jitter to delay (default: true).
	Jitter *bool
	// QuotaWait, when true, makes WithRetry loop indefinitely on quota/rate-limit
	// errors (classified by IsQuotaError) using a fixed QuotaCheckInterval instead
	// of consuming attempts against MaxRetries. Transient errors keep bounded retry
	// behavior. IsQuotaError must be non-nil when QuotaWait is true, otherwise the
	// quota path is skipped and errors fall through to standard retry.
	QuotaWait bool
	// QuotaCheckInterval is the seconds between quota-wait retries (default 1800 = 30min).
	QuotaCheckInterval float64
	// IsQuotaError classifies errors as quota-specific. Injected by the caller
	// (engine.IsQuotaError) to keep this package free of engine imports.
	IsQuotaError func(errMsg string) bool
}

func retryOptQuotaCheckInterval(opts RetryOptions) float64 {
	if opts.QuotaCheckInterval > 0 {
		return opts.QuotaCheckInterval
	}
	return 1800 // 30 minutes
}

func retryOptExponentialBackoff(opts RetryOptions) bool {
	if opts.ExponentialBackoff != nil {
		return *opts.ExponentialBackoff
	}
	return true
}

func retryOptMaxDelay(opts RetryOptions) float64 {
	if opts.MaxDelay != nil {
		return *opts.MaxDelay
	}
	return 60
}

func retryOptJitter(opts RetryOptions) bool {
	if opts.Jitter != nil {
		return *opts.Jitter
	}
	return true
}

// sleepFunc is overridable for testing.
var sleepFunc = time.Sleep

// Sleep pauses the current goroutine for the given duration.
func Sleep(d time.Duration) {
	sleepFunc(d)
}

// CalculateBackoffDelay computes delay with exponential backoff and optional jitter.
// attempt is 1-based, baseDelayMs and maxDelayMs are in milliseconds.
// Jitter adds 0-25% of the delay.
func CalculateBackoffDelay(attempt int, baseDelayMs float64, maxDelayMs float64, useJitter bool) int {
	// Exponential backoff: baseDelay * 2^(attempt-1)
	delay := baseDelayMs * math.Pow(2, float64(attempt-1))

	// Cap at maximum delay
	delay = math.Min(delay, maxDelayMs)

	// Add jitter (0-25% of delay) to prevent thundering herd
	if useJitter {
		jitter := delay * 0.25 * rand.Float64()
		delay += jitter
	}

	return int(math.Floor(delay))
}

// WithRetry executes fn with retry logic and exponential backoff.
func WithRetry[T any](fn func() (T, error), opts RetryOptions) (T, error) {
	exponentialBackoff := retryOptExponentialBackoff(opts)
	maxDelay := retryOptMaxDelay(opts)
	jitter := retryOptJitter(opts)

	baseDelayMs := opts.RetryDelay * 1000
	maxDelayMs := maxDelay * 1000
	var lastErr error

	quotaWaitEnabled := opts.QuotaWait && opts.IsQuotaError != nil
	quotaIntervalMs := int(retryOptQuotaCheckInterval(opts) * 1000)

	// MaxRetries is the attempt count, not a retry count. <=0 means "run once,
	// no retries" — never "don't run at all". The CLI floors its flag to 3, but
	// a profile/task file can set 0 directly (run.go applies file config raw),
	// which would otherwise skip the engine and fail every task.
	maxRetries := opts.MaxRetries
	if maxRetries < 1 {
		maxRetries = 1
	}

	for attempt := 1; attempt <= maxRetries; attempt++ {
		result, err := fn()
		if err == nil {
			return result, nil
		}

		lastErr = err
		errorMsg := lastErr.Error()

		// Quota-wait path: don't count against MaxRetries — wait the fixed
		// interval and retry indefinitely until the provider quota clears.
		if quotaWaitEnabled && opts.IsQuotaError(errorMsg) {
			ui.LogWarn(fmt.Sprintf("Provider quota hit, waiting %.0fs before retry: %s",
				float64(quotaIntervalMs)/1000, errorMsg))
			if opts.OnRetry != nil {
				opts.OnRetry(attempt, errorMsg, quotaIntervalMs)
			}
			Sleep(time.Duration(quotaIntervalMs) * time.Millisecond)
			attempt-- // don't consume a retry slot for quota waits
			continue
		}

		if attempt < maxRetries {
			// Calculate delay with exponential backoff
			var delayMs int
			if exponentialBackoff {
				delayMs = CalculateBackoffDelay(attempt, baseDelayMs, maxDelayMs, jitter)
			} else {
				delayMs = int(baseDelayMs)
			}

			delaySecs := fmt.Sprintf("%.1f", float64(delayMs)/1000)
			ui.LogWarn(fmt.Sprintf("Attempt %d/%d failed: %s", attempt, maxRetries, errorMsg))
			if opts.OnRetry != nil {
				opts.OnRetry(attempt, errorMsg, delayMs)
			}

			ui.LogDebug(fmt.Sprintf("Waiting %ss before retry (exponential backoff)...", delaySecs))
			Sleep(time.Duration(delayMs) * time.Millisecond)
		}
	}

	if lastErr != nil {
		return *new(T), lastErr
	}
	return *new(T), fmt.Errorf("all retry attempts failed")
}
