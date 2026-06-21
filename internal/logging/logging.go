// Package logging configures structured logging for yara.
//
// Call Init() at startup to enable dual output:
//   - stderr: Info+ (operator-visible, text format)
//   - ~/.yara/yara.log: Debug+ (persistent diagnostics, text format, auto-rotated at 10MB)
//
// If Init() is not called, slog uses its default handler (stderr, Info level).
package logging

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

const maxLogSize = 10 * 1024 * 1024 // 10 MB

var (
	file     *os.File
	initOnce sync.Once
)

// Init configures slog with a multi-handler that writes to both stderr and
// the diagnostic log file. Safe to call multiple times — only the first call
// takes effect.
func Init() {
	initOnce.Do(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		dir := filepath.Join(home, ".yara")
		_ = os.MkdirAll(dir, 0o755)
		logPath := filepath.Join(dir, "yara.log")

		// Rotate if too large.
		if info, err := os.Stat(logPath); err == nil && info.Size() > maxLogSize {
			_ = os.Rename(logPath, logPath+".old")
		}

		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return
		}
		file = f

		stderrHandler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})
		fileHandler := slog.NewTextHandler(f, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})

		slog.SetDefault(slog.New(&multiHandler{
			handlers: []slog.Handler{stderrHandler, fileHandler},
		}))

		slog.Info("yara diagnostic log started", "pid", os.Getpid())
	})
}

// Close flushes and closes the log file.
func Close() {
	if file != nil {
		_ = file.Sync()
		_ = file.Close()
	}
}

// multiHandler fans out log records to multiple slog.Handlers.
// Each handler independently decides whether to process a record based on its level.
type multiHandler struct {
	handlers []slog.Handler
}

func (m *multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, r slog.Record) error {
	for _, h := range m.handlers {
		if h.Enabled(ctx, r.Level) {
			if err := h.Handle(ctx, r.Clone()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	handlers := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		handlers[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{handlers: handlers}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	handlers := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		handlers[i] = h.WithGroup(name)
	}
	return &multiHandler{handlers: handlers}
}
