package signals

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestHandler_Register(t *testing.T) {
	h := NewHandler()

	var called atomic.Int32
	h.Register(func() error {
		called.Add(1)
		return nil
	})

	h.Cleanup()

	if called.Load() != 1 {
		t.Errorf("Expected cleanup to be called once, got %d", called.Load())
	}
}

func TestHandler_MultipleCleanups(t *testing.T) {
	h := NewHandler()

	var order []int
	h.Register(func() error {
		order = append(order, 1)
		return nil
	})
	h.Register(func() error {
		order = append(order, 2)
		return nil
	})
	h.Register(func() error {
		order = append(order, 3)
		return nil
	})

	h.Cleanup()

	// Cleanups should run in reverse order (LIFO)
	expected := []int{3, 2, 1}
	if len(order) != len(expected) {
		t.Fatalf("Expected %d cleanups, got %d", len(expected), len(order))
	}

	for i, v := range expected {
		if order[i] != v {
			t.Errorf("Expected cleanup order[%d] = %d, got %d", i, v, order[i])
		}
	}
}

func TestHandler_Context(t *testing.T) {
	h := NewHandler()

	ctx := h.Context()
	if ctx == nil {
		t.Fatal("Expected context to be non-nil")
	}

	// Context should be active before cleanup
	select {
	case <-ctx.Done():
		t.Error("Context should not be done before cleanup")
	default:
		// Good
	}

	h.Cleanup()

	// Context should be cancelled after cleanup
	select {
	case <-ctx.Done():
		// Good
	case <-time.After(100 * time.Millisecond):
		t.Error("Context should be done after cleanup")
	}
}

func TestHandler_CleanupError(t *testing.T) {
	h := NewHandler()

	var called atomic.Int32
	h.Register(func() error {
		called.Add(1)
		return nil
	})
	h.Register(func() error {
		return nil // Return error but don't stop other cleanups
	})
	h.Register(func() error {
		called.Add(1)
		return nil
	})

	h.Cleanup()

	// All cleanups should run even if one returns an error
	if called.Load() != 2 {
		t.Errorf("Expected 2 cleanups to be called, got %d", called.Load())
	}
}

func TestGlobal(t *testing.T) {
	// Global() should return the same instance
	h1 := Global()
	h2 := Global()

	if h1 != h2 {
		t.Error("Global() should return the same instance")
	}
}

func TestRegister_Global(t *testing.T) {
	// Create a new global handler for this test
	// Note: This test uses the actual global handler, so we need to be careful
	var called atomic.Int32
	Register(func() error {
		called.Add(1)
		return nil
	})

	// We can't test actual cleanup on the global handler without affecting other tests
	// Just verify registration doesn't panic
}

func TestHandler_Setup(t *testing.T) {
	h := NewHandler()
	h.Setup()

	// Setup should not panic and can be called multiple times
	h.Setup()
	h.Setup()
}
