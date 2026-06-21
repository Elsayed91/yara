package bridge

import (
	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
)

// Noop is used when no server is running. All methods are silent no-ops.
type Noop struct{}

var _ EventSink = (*Noop)(nil)

func (n *Noop) Emit(_ events.Event)                    {}
func (n *Noop) CommandChan() <-chan daemon.LoopCommand { return nil }
func (n *Noop) Close()                                 {}
