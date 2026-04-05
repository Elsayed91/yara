package bridge

import (
	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
)

// InProcess publishes directly to the event bus within the same process.
// Used when `yara server` starts a loop internally (no network hop).
type InProcess struct {
	bus    *events.Bus
	loopID string
	cmdCh  <-chan daemon.LoopCommand
}

var _ EventSink = (*InProcess)(nil)

// NewInProcess creates a sink that publishes directly to the bus.
func NewInProcess(bus *events.Bus, loopID string, cmdCh <-chan daemon.LoopCommand) *InProcess {
	return &InProcess{
		bus:    bus,
		loopID: loopID,
		cmdCh:  cmdCh,
	}
}

func (ip *InProcess) Emit(evt events.Event) {
	evt.LoopID = ip.loopID
	ip.bus.Publish(evt)
}

func (ip *InProcess) CommandChan() <-chan daemon.LoopCommand {
	return ip.cmdCh
}

func (ip *InProcess) Close() {}
