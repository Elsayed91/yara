package hitl

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Elsayed91/yara/internal/daemon"
	"github.com/Elsayed91/yara/internal/events"
)

// EventEmitter abstracts event emission so the dashboard service can work with
// both bridge.Client (remote) and bridge.InProcess (same-process) sinks.
type EventEmitter interface {
	Emit(evt events.Event)
}

// DashboardService implements InteractionService using the existing
// WebSocket/REST infrastructure (event bus + Registry blocking channels).
type DashboardService struct {
	registry *daemon.Registry
	emitter  EventEmitter
	loopID   string

	guidanceMu sync.Mutex
	guidance   []Guidance
}

var _ InteractionService = (*DashboardService)(nil)

// NewDashboardService creates a dashboard-backed interaction service.
func NewDashboardService(registry *daemon.Registry, emitter EventEmitter, loopID string) *DashboardService {
	return &DashboardService{
		registry: registry,
		emitter:  emitter,
		loopID:   loopID,
	}
}

func (d *DashboardService) AskQuestion(ctx context.Context, q Question) (Response, error) {
	questionID := q.ID
	if questionID == "" {
		questionID = fmt.Sprintf("q-%d", time.Now().UnixNano())
	}

	pq := daemon.PendingQuestion{
		QuestionID: questionID,
		LoopID:     d.loopID,
		TaskID:     q.TaskID,
		TaskTitle:  q.TaskTitle,
		Question:   q.Text,
		Urgency:    string(q.Urgency),
		AskedAt:    time.Now(),
	}

	// Register the blocking channel in the registry.
	ch := d.registry.RegisterQuestion(questionID, pq)

	// Emit the question event so the dashboard UI can display it.
	d.emitter.Emit(events.Event{
		ID:        fmt.Sprintf("human.question-%d", time.Now().UnixNano()),
		Type:      events.EventHumanQuestion,
		LoopID:    d.loopID,
		Timestamp: time.Now(),
		Payload: events.HumanQuestionPayload{
			QuestionID: questionID,
			LoopID:     d.loopID,
			TaskID:     q.TaskID,
			TaskTitle:  q.TaskTitle,
			Question:   q.Text,
			Options:    q.Options,
			Urgency:    string(q.Urgency),
			Timeout:    int(q.Timeout.Seconds()),
			Context:    q.Context,
		},
	})

	// Set up timeout context if specified.
	var cancel context.CancelFunc
	waitCtx := ctx
	if q.Timeout > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, q.Timeout)
		defer cancel()
	}

	// Block until response, timeout, or context cancellation.
	select {
	case resp := <-ch:
		// Emit response event.
		d.emitter.Emit(events.Event{
			ID:        fmt.Sprintf("human.response-%d", time.Now().UnixNano()),
			Type:      events.EventHumanResponse,
			LoopID:    d.loopID,
			Timestamp: time.Now(),
			Payload: events.HumanResponsePayload{
				QuestionID:  questionID,
				Response:    resp.Response,
				Decision:    resp.Decision,
				RespondedBy: resp.RespondedBy,
			},
		})
		return Response{
			QuestionID:  resp.QuestionID,
			Text:        resp.Response,
			Decision:    Decision(resp.Decision),
			RespondedBy: resp.RespondedBy,
		}, nil
	case <-waitCtx.Done():
		// Timeout or cancellation — clean up channel and pending entry, then emit event.
		d.registry.CleanupQuestion(questionID)
		d.emitter.Emit(events.Event{
			ID:        fmt.Sprintf("human.timeout-%d", time.Now().UnixNano()),
			Type:      events.EventHumanTimeout,
			LoopID:    d.loopID,
			Timestamp: time.Now(),
			Payload: events.HumanTimeoutPayload{
				QuestionID: questionID,
				LoopID:     d.loopID,
				Question:   q.Text,
			},
		})
		return Response{}, fmt.Errorf("question %s timed out", questionID)
	}
}

func (d *DashboardService) SendCheckin(ctx context.Context, checkin Checkin) error {
	d.emitter.Emit(events.Event{
		ID:        fmt.Sprintf("human.checkin-%d", time.Now().UnixNano()),
		Type:      events.EventHumanCheckin,
		LoopID:    d.loopID,
		Timestamp: time.Now(),
		Payload: events.HumanCheckinPayload{
			LoopID:       d.loopID,
			Iteration:    checkin.Iteration,
			TaskProgress: checkin.TaskProgress,
			CurrentTask:  checkin.CurrentTask,
			CostSoFar:    checkin.CostSoFar,
			DurationSecs: int64(checkin.Duration.Seconds()),
		},
	})
	return nil
}

func (d *DashboardService) InjectGuidance() []Guidance {
	d.guidanceMu.Lock()
	defer d.guidanceMu.Unlock()

	if len(d.guidance) == 0 {
		return nil
	}
	result := d.guidance
	d.guidance = nil
	return result
}

// AccumulateGuidance adds a guidance message (called when the server receives
// a message from the dashboard UI or Telegram bot).
func (d *DashboardService) AccumulateGuidance(g Guidance) {
	d.guidanceMu.Lock()
	defer d.guidanceMu.Unlock()
	d.guidance = append(d.guidance, g)
}

func (d *DashboardService) Start(_ context.Context) error {
	return nil // Dashboard service is passive — driven by events and REST calls.
}

func (d *DashboardService) Stop() error {
	return nil
}
