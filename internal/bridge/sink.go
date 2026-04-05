package bridge

import (
	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
)

// EventSink is the interface the execution layer uses to push events
// and receive control commands. Implementations: Noop (no server),
// Client (remote server), InProcess (same process as server).
type EventSink interface {
	Emit(evt events.Event)
	CommandChan() <-chan daemon.LoopCommand
	Close()
}
