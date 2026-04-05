package signals

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// CleanupFunc is a function that performs cleanup
type CleanupFunc func() error

// Handler manages signal handling and cleanup
type Handler struct {
	mu        sync.Mutex
	cleanups  []CleanupFunc
	ctx       context.Context
	cancel    context.CancelFunc
	sigChan   chan os.Signal
	setupOnce sync.Once
}

// NewHandler creates a new signal handler
func NewHandler() *Handler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Handler{
		cleanups: make([]CleanupFunc, 0),
		ctx:      ctx,
		cancel:   cancel,
		sigChan:  make(chan os.Signal, 1),
	}
}

// Register adds a cleanup function to be called on shutdown
func (h *Handler) Register(fn CleanupFunc) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cleanups = append(h.cleanups, fn)
}

// Setup initializes signal handling (should be called once)
func (h *Handler) Setup() {
	h.setupOnce.Do(func() {
		signal.Notify(h.sigChan, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)
		go h.handleSignals()
	})
}

// Context returns the handler's context
func (h *Handler) Context() context.Context {
	return h.ctx
}

// handleSignals listens for signals and triggers cleanup
func (h *Handler) handleSignals() {
	sig := <-h.sigChan
	fmt.Fprintf(os.Stderr, "\n\nReceived signal %v, cleaning up...\n", sig)
	h.Cleanup()
	os.Exit(130) // Standard exit code for SIGINT
}

// Cleanup runs all registered cleanup functions
func (h *Handler) Cleanup() {
	h.cancel() // Cancel the context first to signal goroutines to stop

	h.mu.Lock()
	defer h.mu.Unlock()

	// Run cleanups in reverse order (LIFO)
	for i := len(h.cleanups) - 1; i >= 0; i-- {
		if err := h.cleanups[i](); err != nil {
			fmt.Fprintf(os.Stderr, "Cleanup error: %v\n", err)
		}
	}
}

// globalHandler is the default signal handler
var (
	globalHandler     *Handler
	globalHandlerOnce sync.Once
)

// Global returns the global signal handler instance
func Global() *Handler {
	globalHandlerOnce.Do(func() {
		globalHandler = NewHandler()
		globalHandler.Setup()
	})
	return globalHandler
}

// Register adds a cleanup function to the global handler
func Register(fn CleanupFunc) {
	Global().Register(fn)
}

// Context returns the global handler's context
func Context() context.Context {
	return Global().Context()
}

// Cleanup runs all registered cleanup functions on the global handler
func Cleanup() {
	Global().Cleanup()
}
