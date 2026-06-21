package hitl

import (
	"context"
	"fmt"
	"time"

	"github.com/Elsayed91/yara/internal/events"
)

// BridgeMessage represents a human response received from the server via WebSocket.
type BridgeMessage struct {
	QuestionID string
	Response   string
	Decision   string
}

// BridgeEmitter abstracts event emission over the bridge (bridge.Client implements this).
type BridgeEmitter interface {
	Emit(evt events.Event)
}

// BridgeHumanSource provides human response messages from the bridge WebSocket.
type BridgeHumanSource interface {
	// ReadHumanResponse blocks until a human response is available or done is closed.
	ReadHumanResponse(done <-chan struct{}) (BridgeMessage, bool)
}

// BridgeService implements InteractionService for the CLI process,
// emitting questions via the bridge and receiving responses over WebSocket.
type BridgeService struct {
	emitter BridgeEmitter
	humanCh <-chan BridgeMessage
	loopID  string
}

var _ InteractionService = (*BridgeService)(nil)

// NewBridgeService creates a bridge-backed interaction service.
func NewBridgeService(emitter BridgeEmitter, humanCh <-chan BridgeMessage, loopID string) *BridgeService {
	return &BridgeService{
		emitter: emitter,
		humanCh: humanCh,
		loopID:  loopID,
	}
}

// AskQuestion emits a human-question event and blocks until the dashboard
// returns a response or the question times out.
func (b *BridgeService) AskQuestion(ctx context.Context, q Question) (Response, error) {
	questionID := q.ID
	if questionID == "" {
		questionID = fmt.Sprintf("q-%d", time.Now().UnixNano())
	}

	// Emit the question event — server will materialize it in the registry.
	b.emitter.Emit(events.Event{
		ID:        fmt.Sprintf("human.question-%d", time.Now().UnixNano()),
		Type:      events.EventHumanQuestion,
		LoopID:    b.loopID,
		Timestamp: time.Now(),
		Payload: events.HumanQuestionPayload{
			QuestionID: questionID,
			LoopID:     b.loopID,
			TaskID:     q.TaskID,
			TaskTitle:  q.TaskTitle,
			Question:   q.Text,
			Options:    q.Options,
			Urgency:    string(q.Urgency),
			Timeout:    int(q.Timeout.Seconds()),
			Context:    q.Context,
		},
	})

	// Set up timeout.
	var cancel context.CancelFunc
	waitCtx := ctx
	if q.Timeout > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, q.Timeout)
		defer cancel()
	}

	// Block until response arrives via WebSocket or timeout.
	for {
		select {
		case msg, ok := <-b.humanCh:
			if !ok {
				return Response{}, fmt.Errorf("bridge closed")
			}
			if msg.QuestionID == questionID {
				return Response{
					QuestionID: questionID,
					Text:       msg.Response,
					Decision:   Decision(msg.Decision),
				}, nil
			}
			// Not our question — keep draining.
		case <-waitCtx.Done():
			return Response{}, fmt.Errorf("question %s timed out", questionID)
		}
	}
}

// SendCheckin is a no-op for the bridge service (check-ins are dashboard-driven).
func (b *BridgeService) SendCheckin(_ context.Context, _ Checkin) error { return nil }

// InjectGuidance returns no guidance; the bridge delivers guidance over WebSocket.
func (b *BridgeService) InjectGuidance() []Guidance { return nil }

// Start is a no-op; the bridge is started by its owning client.
func (b *BridgeService) Start(_ context.Context) error { return nil }

// Stop is a no-op; the bridge is closed by its owning client.
func (b *BridgeService) Stop() error { return nil }
