// Package diaglog provides persistent diagnostic logging for debugging
// event delivery, connection lifecycle, and state transitions.
//
// Logs go to ~/.yara/yara.log (auto-rotated at 10MB).
// This does NOT log AI content (stream text, thinking, tool outputs) —
// only lifecycle events, connection state, and errors.
package diaglog

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	logger   *slog.Logger
	file     *os.File
	initOnce sync.Once
	noop     = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError + 1})) // discards everything
)

const maxLogSize = 10 * 1024 * 1024 // 10 MB

// Init sets up the diagnostic logger. Safe to call multiple times.
func Init() {
	initOnce.Do(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		dir := filepath.Join(home, ".yara")
		os.MkdirAll(dir, 0o755)
		logPath := filepath.Join(dir, "yara.log")

		// Rotate if too large.
		if info, err := os.Stat(logPath); err == nil && info.Size() > maxLogSize {
			os.Rename(logPath, logPath+".old")
		}

		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return
		}
		file = f

		logger = slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		}))

		logger.Info("=== yara diagnostic log started ===", "pid", os.Getpid())
	})
}

// Close flushes and closes the log file.
func Close() {
	if file != nil {
		file.Sync()
		file.Close()
	}
}

// L returns the diagnostic logger. Returns a noop logger if Init wasn't called.
func L() *slog.Logger {
	if logger == nil {
		return noop
	}
	return logger
}

// --- Convenience functions for common diagnostic events ---

// Connection logs a connection lifecycle event.
func Connection(action string, attrs ...any) {
	L().Info("CONN "+action, attrs...)
}

// Event logs an event lifecycle (emitted, received, persisted, broadcast).
func Event(action string, eventType string, loopID string, attrs ...any) {
	base := []any{"event", eventType, "loop", loopID}
	L().Debug("EVT "+action, append(base, attrs...)...)
}

// Lifecycle logs a task/loop lifecycle transition.
func Lifecycle(action string, attrs ...any) {
	L().Info("LIFE "+action, attrs...)
}

// Err logs an error with context.
func Err(action string, err error, attrs ...any) {
	base := []any{"error", err.Error()}
	L().Error("ERR "+action, append(base, attrs...)...)
}

// State logs a state change.
func State(entity string, from string, to string, attrs ...any) {
	base := []any{"entity", entity, "from", from, "to", to}
	L().Info("STATE "+action(from, to), append(base, attrs...)...)
}

func action(from, to string) string {
	return fmt.Sprintf("%s→%s", from, to)
}

// Metric logs a periodic metric snapshot.
func Metric(name string, attrs ...any) {
	L().Info("METRIC "+name, attrs...)
}

// Stamp logs a simple timestamped message.
func Stamp(msg string, attrs ...any) {
	L().Info(msg, append([]any{"ts", time.Now().Format(time.RFC3339)}, attrs...)...)
}
