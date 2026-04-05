package hitl

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// WebhookService implements InteractionService by sending questions as POST
// requests to a configured URL and receiving responses via a callback endpoint.
type WebhookService struct {
	url          string
	callbackPath string
	secret       string // HMAC-SHA256 signing secret

	client     *http.Client
	responseCh map[string]chan Response
	mu         sync.Mutex

	guidanceMu sync.Mutex
	guidance   []Guidance

	callbackSrv *http.Server
}

var _ InteractionService = (*WebhookService)(nil)

// NewWebhookService creates a generic webhook-based interaction service.
func NewWebhookService(url, callbackPath, secret string) *WebhookService {
	return &WebhookService{
		url:          url,
		callbackPath: callbackPath,
		secret:       secret,
		client:       &http.Client{Timeout: 10 * time.Second},
		responseCh:   make(map[string]chan Response),
	}
}

// webhookPayload is the JSON sent to the configured webhook URL.
type webhookPayload struct {
	Type       string            `json:"type"` // question, checkin
	QuestionID string            `json:"questionId,omitempty"`
	LoopID     string            `json:"loopId"`
	TaskID     string            `json:"taskId,omitempty"`
	TaskTitle  string            `json:"taskTitle,omitempty"`
	Text       string            `json:"text"`
	Options    []string          `json:"options,omitempty"`
	Urgency    string            `json:"urgency,omitempty"`
	Timeout    int               `json:"timeout,omitempty"`
	Context    map[string]string `json:"context,omitempty"`
	Callback   string            `json:"callbackUrl,omitempty"`
}

// webhookResponse is the JSON received at the callback endpoint.
type webhookResponse struct {
	QuestionID  string `json:"questionId"`
	Response    string `json:"response"`
	Decision    string `json:"decision,omitempty"`
	RespondedBy string `json:"respondedBy,omitempty"`
}

func (w *WebhookService) Start(_ context.Context) error {
	// No-op if no callback path — responses come via REST API.
	return nil
}

func (w *WebhookService) Stop() error {
	if w.callbackSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return w.callbackSrv.Shutdown(ctx)
	}
	return nil
}

func (w *WebhookService) AskQuestion(ctx context.Context, q Question) (Response, error) {
	questionID := q.ID
	if questionID == "" {
		questionID = fmt.Sprintf("q-%d", time.Now().UnixNano())
	}

	// Register response channel.
	ch := make(chan Response, 1)
	w.mu.Lock()
	w.responseCh[questionID] = ch
	w.mu.Unlock()

	// Build and send webhook payload.
	payload := webhookPayload{
		Type:       "question",
		QuestionID: questionID,
		LoopID:     q.LoopID,
		TaskID:     q.TaskID,
		TaskTitle:  q.TaskTitle,
		Text:       q.Text,
		Options:    q.Options,
		Urgency:    string(q.Urgency),
		Timeout:    int(q.Timeout.Seconds()),
		Context:    q.Context,
		Callback:   w.callbackPath,
	}

	body, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, "POST", w.url, bytes.NewReader(body))
	if err != nil {
		return Response{}, fmt.Errorf("create webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	// Sign the payload if secret is set.
	if w.secret != "" {
		mac := hmac.New(sha256.New, []byte(w.secret))
		mac.Write(body)
		sig := hex.EncodeToString(mac.Sum(nil))
		req.Header.Set("X-Yara-Signature", sig)
	}

	resp, err := w.client.Do(req)
	if err != nil {
		w.mu.Lock()
		delete(w.responseCh, questionID)
		w.mu.Unlock()
		return Response{}, fmt.Errorf("send webhook: %w", err)
	}
	resp.Body.Close()

	if resp.StatusCode >= 400 {
		w.mu.Lock()
		delete(w.responseCh, questionID)
		w.mu.Unlock()
		return Response{}, fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}

	// Wait for response via callback.
	var cancel context.CancelFunc
	waitCtx := ctx
	if q.Timeout > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, q.Timeout)
		defer cancel()
	}

	select {
	case r := <-ch:
		w.mu.Lock()
		delete(w.responseCh, questionID)
		w.mu.Unlock()
		return r, nil
	case <-waitCtx.Done():
		w.mu.Lock()
		delete(w.responseCh, questionID)
		w.mu.Unlock()
		return Response{}, fmt.Errorf("question %s timed out", questionID)
	}
}

func (w *WebhookService) SendCheckin(ctx context.Context, checkin Checkin) error {
	payload := webhookPayload{
		Type:   "checkin",
		LoopID: checkin.LoopID,
		Text: fmt.Sprintf("Progress: %s | Current: %s | Cost: %s | Duration: %s",
			checkin.TaskProgress, checkin.CurrentTask, checkin.CostSoFar,
			checkin.Duration.Round(time.Second).String()),
	}

	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", w.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	if w.secret != "" {
		mac := hmac.New(sha256.New, []byte(w.secret))
		mac.Write(body)
		sig := hex.EncodeToString(mac.Sum(nil))
		req.Header.Set("X-Yara-Signature", sig)
	}

	resp, err := w.client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (w *WebhookService) InjectGuidance() []Guidance {
	w.guidanceMu.Lock()
	defer w.guidanceMu.Unlock()

	if len(w.guidance) == 0 {
		return nil
	}
	result := w.guidance
	w.guidance = nil
	return result
}

// HandleCallback processes incoming webhook callback responses.
// This should be mounted on the yara server's HTTP mux.
func (w *WebhookService) HandleCallback(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(rw, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(rw, "read error", http.StatusBadRequest)
		return
	}

	// Verify HMAC signature if secret is set.
	if w.secret != "" {
		sig := r.Header.Get("X-Yara-Signature")
		mac := hmac.New(sha256.New, []byte(w.secret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(sig), []byte(expected)) {
			http.Error(rw, "invalid signature", http.StatusUnauthorized)
			return
		}
	}

	var resp webhookResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		http.Error(rw, "invalid json", http.StatusBadRequest)
		return
	}

	w.mu.Lock()
	ch, ok := w.responseCh[resp.QuestionID]
	w.mu.Unlock()

	if !ok {
		slog.Debug("webhook: callback for unknown question", "questionId", resp.QuestionID)
		http.Error(rw, "question not found", http.StatusNotFound)
		return
	}

	select {
	case ch <- Response{
		QuestionID:  resp.QuestionID,
		Text:        resp.Response,
		Decision:    Decision(resp.Decision),
		RespondedBy: resp.RespondedBy,
	}:
	default:
	}

	rw.WriteHeader(http.StatusOK)
	json.NewEncoder(rw).Encode(map[string]bool{"ok": true})
}
