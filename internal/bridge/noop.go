package bridge

import (
	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
)

// Noop is used when no server is running. All methods are silent no-ops.
type Noop struct{}

var _ EventSink = (*Noop)(nil)

// Emit discards the event.
func (n *Noop) Emit(_ events.Event) {}

// CommandChan returns nil — a no-op sink receives no commands.
func (n *Noop) CommandChan() <-chan daemon.LoopCommand { return nil }

// Close is a no-op.
func (n *Noop) Close() {}
