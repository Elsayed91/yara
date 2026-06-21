package hitl

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TelegramRole defines what a chat ID is allowed to do.
type TelegramRole string

const (
	TelegramRoleOperator TelegramRole = "operator"
	TelegramRoleObserver TelegramRole = "observer"
)

// TelegramService implements InteractionService using Telegram Bot API.
type TelegramService struct {
	token           string
	authorizedChats map[int64]TelegramRole
	serverURL       string // yara server REST base URL for bot commands

	pendingMu      sync.Mutex
	pendingByMsgID map[int]string // messageID -> questionID
	pendingByQID   map[string]int // questionID -> messageID
	responseCh     map[string]chan Response

	guidanceMu sync.Mutex
	guidance   []Guidance

	loopRouting map[int64]string // chatID -> default loopID

	client *http.Client
	cancel context.CancelFunc
	wg     sync.WaitGroup
	done   chan struct{}
	offset int
}

var _ InteractionService = (*TelegramService)(nil)

// NewTelegramService creates a Telegram-based interaction service.
func NewTelegramService(token string, authorizedChats map[int64]TelegramRole, serverURL string) *TelegramService {
	return &TelegramService{
		token:           token,
		authorizedChats: authorizedChats,
		serverURL:       serverURL,
		pendingByMsgID:  make(map[int]string),
		pendingByQID:    make(map[string]int),
		responseCh:      make(map[string]chan Response),
		guidance:        nil,
		loopRouting:     make(map[int64]string),
		client:          &http.Client{Timeout: 30 * time.Second},
		done:            make(chan struct{}),
	}
}

// --- Telegram Bot API types (minimal subset) ---

type tgUpdate struct {
	UpdateID      int              `json:"update_id"`
	Message       *tgMessage       `json:"message,omitempty"`
	CallbackQuery *tgCallbackQuery `json:"callback_query,omitempty"`
}

type tgMessage struct {
	MessageID      int        `json:"message_id"`
	Chat           tgChat     `json:"chat"`
	Text           string     `json:"text"`
	ReplyToMessage *tgMessage `json:"reply_to_message,omitempty"`
}

type tgChat struct {
	ID int64 `json:"id"`
}

type tgCallbackQuery struct {
	ID      string     `json:"id"`
	Message *tgMessage `json:"message,omitempty"`
	Data    string     `json:"data"`
	From    tgUser     `json:"from"`
}

type tgUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

type tgResponse struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
}

type tgSendResult struct {
	MessageID int `json:"message_id"`
}

// --- InteractionService implementation ---

func (t *TelegramService) Start(ctx context.Context) error {
	ctx, t.cancel = context.WithCancel(ctx)
	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		t.pollUpdates(ctx)
	}()
	return nil
}

func (t *TelegramService) Stop() error {
	if t.cancel != nil {
		t.cancel()
	}
	t.wg.Wait()
	return nil
}

func (t *TelegramService) AskQuestion(ctx context.Context, q Question) (Response, error) {
	questionID := q.ID
	if questionID == "" {
		questionID = fmt.Sprintf("q-%d", time.Now().UnixNano())
	}

	// Build message text.
	var sb strings.Builder
	urgencyIcon := urgencyEmoji(q.Urgency)
	fmt.Fprintf(&sb, "%s <b>Question</b> [%s]\n\n", urgencyIcon, questionID[:min(8, len(questionID))])
	if q.TaskTitle != "" {
		fmt.Fprintf(&sb, "<b>Task:</b> %s\n", escapeHTML(q.TaskTitle))
	}
	fmt.Fprintf(&sb, "\n%s", escapeHTML(q.Text))

	if len(q.Context) > 0 {
		sb.WriteString("\n\n<i>Context:</i>")
		for k, v := range q.Context {
			fmt.Fprintf(&sb, "\n  %s: %s", escapeHTML(k), escapeHTML(v))
		}
	}

	if q.Timeout > 0 {
		fmt.Fprintf(&sb, "\n\n<i>Timeout: %s</i>", q.Timeout.String())
	}

	// Register response channel.
	ch := make(chan Response, 1)
	t.pendingMu.Lock()
	t.responseCh[questionID] = ch
	t.pendingMu.Unlock()

	// Build inline keyboard for options using encoding/json for safety.
	replyMarkup := buildInlineKeyboard(questionID, q.Options)

	// Send to all operator chats, collecting message IDs first
	// to avoid a race where a fast callback arrives while we're
	// still iterating and cleanupQuestion runs concurrently.
	type sentMsg struct {
		chatID int64
		msgID  int
	}
	var sentMsgs []sentMsg
	for chatID, role := range t.authorizedChats {
		if role != TelegramRoleOperator {
			continue
		}
		msgID, err := t.sendMessage(chatID, sb.String(), replyMarkup)
		if err != nil {
			slog.Warn("telegram: failed to send question", "chatId", chatID, "error", err)
			continue
		}
		sentMsgs = append(sentMsgs, sentMsg{chatID: chatID, msgID: msgID})
	}
	// Register all mappings in a single locked section.
	t.pendingMu.Lock()
	for _, sm := range sentMsgs {
		t.pendingByMsgID[sm.msgID] = questionID
		t.pendingByQID[questionID] = sm.msgID
	}
	t.pendingMu.Unlock()

	// Set up timeout.
	var cancel context.CancelFunc
	waitCtx := ctx
	if q.Timeout > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, q.Timeout)
		defer cancel()
	}

	select {
	case resp := <-ch:
		t.cleanupQuestion(questionID)
		return resp, nil
	case <-waitCtx.Done():
		t.cleanupQuestion(questionID)
		// Notify chats about timeout.
		for chatID, role := range t.authorizedChats {
			if role == TelegramRoleOperator {
				_, _ = t.sendMessage(chatID, fmt.Sprintf("Question %s timed out.", questionID[:min(8, len(questionID))]), "")
			}
		}
		return Response{}, fmt.Errorf("question %s timed out", questionID)
	}
}

func (t *TelegramService) SendCheckin(_ context.Context, checkin Checkin) error {
	msg := fmt.Sprintf(
		"<b>Check-in</b> [%s]\n\nProgress: %s\nCurrent: %s\nCost: %s\nDuration: %s",
		escapeHTML(checkin.LoopID[:min(8, len(checkin.LoopID))]),
		escapeHTML(checkin.TaskProgress),
		escapeHTML(checkin.CurrentTask),
		escapeHTML(checkin.CostSoFar),
		checkin.Duration.Round(time.Second).String(),
	)

	for chatID := range t.authorizedChats {
		if _, err := t.sendMessage(chatID, msg, ""); err != nil {
			slog.Warn("telegram: failed to send checkin", "chatId", chatID, "error", err)
		}
	}
	return nil
}

func (t *TelegramService) InjectGuidance() []Guidance {
	t.guidanceMu.Lock()
	defer t.guidanceMu.Unlock()

	if len(t.guidance) == 0 {
		return nil
	}
	result := t.guidance
	t.guidance = nil
	return result
}

// --- Polling and message handling ---

func (t *TelegramService) pollUpdates(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		updates, err := t.getUpdates(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Debug("telegram: poll error", "error", redactToken(err.Error(), t.token))
			time.Sleep(2 * time.Second)
			continue
		}

		for _, update := range updates {
			t.offset = update.UpdateID + 1
			t.handleUpdate(update)
		}
	}
}

func (t *TelegramService) handleUpdate(update tgUpdate) {
	if update.CallbackQuery != nil {
		t.handleCallback(update.CallbackQuery)
		return
	}

	if update.Message == nil {
		return
	}

	msg := update.Message
	chatID := msg.Chat.ID

	// Check authorization.
	role, authorized := t.authorizedChats[chatID]
	if !authorized {
		_, _ = t.sendMessage(chatID, "Unauthorized. Your chat ID is not in the authorized list.", "")
		return
	}

	text := strings.TrimSpace(msg.Text)

	// Handle bot commands.
	if strings.HasPrefix(text, "/") {
		t.handleCommand(chatID, role, text)
		return
	}

	// Handle reply-to (answer to a pending question).
	if msg.ReplyToMessage != nil {
		t.pendingMu.Lock()
		qid, ok := t.pendingByMsgID[msg.ReplyToMessage.MessageID]
		ch := t.responseCh[qid]
		t.pendingMu.Unlock()

		if ok && ch != nil {
			select {
			case ch <- Response{
				QuestionID:  qid,
				Text:        text,
				Decision:    DecisionFreeform,
				RespondedBy: fmt.Sprintf("telegram:%d", chatID),
			}:
			default:
			}
			_, _ = t.sendMessage(chatID, fmt.Sprintf("Response recorded for question %s.", qid[:min(8, len(qid))]), "")
			return
		}
	}

	// Handle @loop-name prefix routing.
	if strings.HasPrefix(text, "@") {
		parts := strings.SplitN(text, " ", 2)
		if len(parts) == 2 {
			loopPrefix := strings.TrimPrefix(parts[0], "@")
			t.guidanceMu.Lock()
			t.guidance = append(t.guidance, Guidance{
				LoopID:    loopPrefix,
				Text:      parts[1],
				Source:    fmt.Sprintf("telegram:%d", chatID),
				Timestamp: time.Now(),
			})
			t.guidanceMu.Unlock()
			_, _ = t.sendMessage(chatID, fmt.Sprintf("Guidance sent to loop %s.", loopPrefix), "")
			return
		}
	}

	// Free text without reply or prefix: treat as guidance for the default/most-recent loop.
	if role == TelegramRoleOperator {
		t.guidanceMu.Lock()
		t.guidance = append(t.guidance, Guidance{
			LoopID:    "", // will be routed to the most recent running loop
			Text:      text,
			Source:    fmt.Sprintf("telegram:%d", chatID),
			Timestamp: time.Now(),
		})
		t.guidanceMu.Unlock()
		_, _ = t.sendMessage(chatID, "Guidance queued.", "")
	}
}

func (t *TelegramService) handleCallback(cb *tgCallbackQuery) {
	// Answer the callback to remove loading indicator.
	t.answerCallbackQuery(cb.ID, "")

	data := cb.Data
	// Format: "answer:<questionID>:<decision>"
	if !strings.HasPrefix(data, "answer:") {
		return
	}

	parts := strings.SplitN(data, ":", 3)
	if len(parts) < 3 {
		return
	}

	questionID := parts[1]
	decision := parts[2]

	t.pendingMu.Lock()
	ch, ok := t.responseCh[questionID]
	t.pendingMu.Unlock()

	if !ok {
		return
	}

	respondedBy := fmt.Sprintf("telegram:%s", cb.From.Username)
	if cb.From.Username == "" {
		respondedBy = fmt.Sprintf("telegram:%d", cb.From.ID)
	}

	dec := DecisionFreeform
	switch decision {
	case "approve":
		dec = DecisionApprove
	case "reject":
		dec = DecisionReject
	}

	select {
	case ch <- Response{
		QuestionID:  questionID,
		Text:        decision,
		Decision:    dec,
		RespondedBy: respondedBy,
	}:
	default:
	}
}

func (t *TelegramService) handleCommand(chatID int64, role TelegramRole, text string) {
	parts := strings.Fields(text)
	cmd := parts[0]

	switch cmd {
	case "/help":
		_, _ = t.sendMessage(chatID, `<b>Yara Bot Commands:</b>
/status — Server status
/loops — List active loops
/tasks &lt;loopId&gt; — Show loop task progress
/pause &lt;loopId&gt; — Pause a loop
/resume &lt;loopId&gt; — Resume a loop
/stop &lt;loopId&gt; — Stop a loop
/answer &lt;questionId&gt; &lt;text&gt; — Answer a pending question
/help — Show this message

<i>Reply to a question message to answer it directly.</i>`, "")

	case "/status":
		t.handleStatusCmd(chatID)

	case "/loops":
		t.handleLoopsCmd(chatID)

	case "/tasks":
		if len(parts) < 2 {
			_, _ = t.sendMessage(chatID, "Usage: /tasks &lt;loopId&gt;", "")
			return
		}
		t.handleTasksCmd(chatID, parts[1])

	case "/pause":
		if role != TelegramRoleOperator {
			_, _ = t.sendMessage(chatID, "Only operators can pause loops.", "")
			return
		}
		if len(parts) < 2 {
			_, _ = t.sendMessage(chatID, "Usage: /pause &lt;loopId&gt;", "")
			return
		}
		t.handleControlCmd(chatID, parts[1], "pause")

	case "/resume":
		if role != TelegramRoleOperator {
			_, _ = t.sendMessage(chatID, "Only operators can resume loops.", "")
			return
		}
		if len(parts) < 2 {
			_, _ = t.sendMessage(chatID, "Usage: /resume &lt;loopId&gt;", "")
			return
		}
		t.handleControlCmd(chatID, parts[1], "resume")

	case "/stop":
		if role != TelegramRoleOperator {
			_, _ = t.sendMessage(chatID, "Only operators can stop loops.", "")
			return
		}
		if len(parts) < 2 {
			_, _ = t.sendMessage(chatID, "Usage: /stop &lt;loopId&gt;", "")
			return
		}
		t.handleControlCmd(chatID, parts[1], "stop")

	case "/answer":
		if role != TelegramRoleOperator {
			_, _ = t.sendMessage(chatID, "Only operators can answer questions.", "")
			return
		}
		if len(parts) < 3 {
			_, _ = t.sendMessage(chatID, "Usage: /answer &lt;questionId&gt; &lt;text&gt;", "")
			return
		}
		qid := parts[1]
		answerText := strings.Join(parts[2:], " ")
		t.handleAnswerCmd(chatID, qid, answerText)

	default:
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Unknown command: %s. Use /help for available commands.", cmd), "")
	}
}

// --- Bot command handlers (call yara server REST API) ---

func (t *TelegramService) handleStatusCmd(chatID int64) {
	resp, err := t.client.Get(t.serverURL + "/api/v1/server/status")
	if err != nil {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Error: %s", err), "")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	var status struct {
		Status       string `json:"status"`
		Uptime       int64  `json:"uptime"`
		TotalLoops   int    `json:"totalLoops"`
		RunningLoops int    `json:"runningLoops"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Error parsing response: %s", err), "")
		return
	}

	_, _ = t.sendMessage(chatID, fmt.Sprintf(
		"<b>Server Status</b>\nStatus: %s\nUptime: %ds\nTotal Loops: %d\nRunning: %d",
		status.Status, status.Uptime, status.TotalLoops, status.RunningLoops,
	), "")
}

func (t *TelegramService) handleLoopsCmd(chatID int64) {
	resp, err := t.client.Get(t.serverURL + "/api/v1/loops")
	if err != nil {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Error: %s", err), "")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	var loops []struct {
		ID          string `json:"id"`
		ProjectName string `json:"projectName"`
		State       string `json:"state"`
		TasksDone   int    `json:"tasksDone"`
		TasksTotal  int    `json:"tasksTotal"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&loops); err != nil {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Error parsing response: %s", err), "")
		return
	}

	if len(loops) == 0 {
		_, _ = t.sendMessage(chatID, "No active loops.", "")
		return
	}

	var sb strings.Builder
	sb.WriteString("<b>Active Loops</b>\n\n")
	for _, l := range loops {
		fmt.Fprintf(&sb, "<code>%s</code> %s [%s] %d/%d\n",
			l.ID[:min(12, len(l.ID))], l.ProjectName, l.State, l.TasksDone, l.TasksTotal)
	}
	_, _ = t.sendMessage(chatID, sb.String(), "")
}

func (t *TelegramService) handleTasksCmd(chatID int64, loopID string) {
	resp, err := t.client.Get(t.serverURL + "/api/v1/loops/" + loopID + "/events")
	if err != nil {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Error: %s", err), "")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	var evts []struct {
		Type    string         `json:"type"`
		Payload map[string]any `json:"payload"`
	}
	if err := json.Unmarshal(body, &evts); err != nil {
		_, _ = t.sendMessage(chatID, "Error parsing events.", "")
		return
	}

	completed := 0
	failed := 0
	var current string
	for _, e := range evts {
		switch e.Type {
		case "task.completed":
			completed++
		case "task.failed":
			failed++
		case "task.started":
			if title, ok := e.Payload["taskTitle"].(string); ok {
				current = title
			}
		}
	}

	_, _ = t.sendMessage(chatID, fmt.Sprintf(
		"<b>Loop %s</b>\nCompleted: %d\nFailed: %d\nCurrent: %s",
		loopID[:min(12, len(loopID))], completed, failed, escapeHTML(current),
	), "")
}

func (t *TelegramService) handleControlCmd(chatID int64, loopID string, action string) {
	url := fmt.Sprintf("%s/api/v1/loops/%s/%s", t.serverURL, loopID, action)
	req, _ := http.NewRequest("POST", url, nil)
	resp, err := t.client.Do(req)
	if err != nil {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Error: %s", err), "")
		return
	}
	_ = resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Loop %s: %s command sent.", loopID[:min(12, len(loopID))], action), "")
	} else {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Failed to %s loop (HTTP %d).", action, resp.StatusCode), "")
	}
}

func (t *TelegramService) handleAnswerCmd(chatID int64, questionID string, text string) {
	t.pendingMu.Lock()
	ch, ok := t.responseCh[questionID]
	t.pendingMu.Unlock()

	if ok && ch != nil {
		select {
		case ch <- Response{
			QuestionID:  questionID,
			Text:        text,
			Decision:    DecisionFreeform,
			RespondedBy: fmt.Sprintf("telegram:%d", chatID),
		}:
			_, _ = t.sendMessage(chatID, fmt.Sprintf("Answer recorded for %s.", questionID[:min(8, len(questionID))]), "")
		default:
			_, _ = t.sendMessage(chatID, "Question already answered.", "")
		}
		return
	}

	// Try REST API (question may be managed by dashboard service).
	url := fmt.Sprintf("%s/api/v1/questions/%s/answer", t.serverURL, questionID)
	bodyPayload := map[string]string{
		"response":    text,
		"decision":    "freeform",
		"respondedBy": fmt.Sprintf("telegram:%d", chatID),
	}
	bodyBytes, _ := json.Marshal(bodyPayload)
	req, _ := http.NewRequest("POST", url, strings.NewReader(string(bodyBytes)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Error: %s", err), "")
		return
	}
	_ = resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Answer recorded for %s.", questionID[:min(8, len(questionID))]), "")
	} else {
		_, _ = t.sendMessage(chatID, fmt.Sprintf("Question %s not found.", questionID[:min(8, len(questionID))]), "")
	}
}

// --- Telegram Bot API helpers ---

func (t *TelegramService) getUpdates(ctx context.Context) ([]tgUpdate, error) {
	url := fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?offset=%d&timeout=25&allowed_updates=[\"message\",\"callback_query\"]", t.token, t.offset)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := t.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var result struct {
		OK     bool       `json:"ok"`
		Result []tgUpdate `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if !result.OK {
		return nil, fmt.Errorf("telegram API returned not OK")
	}
	return result.Result, nil
}

func (t *TelegramService) sendMessage(chatID int64, text string, replyMarkup string) (int, error) {
	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", t.token)

	payload := map[string]any{
		"chat_id":    chatID,
		"text":       text,
		"parse_mode": "HTML",
	}
	if replyMarkup != "" {
		var rm json.RawMessage = []byte(replyMarkup)
		payload["reply_markup"] = rm
	}

	body, _ := json.Marshal(payload)
	resp, err := t.client.Post(url, "application/json", strings.NewReader(string(body)))
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	var result tgResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, err
	}
	if !result.OK {
		return 0, fmt.Errorf("telegram sendMessage failed")
	}

	var sent tgSendResult
	_ = json.Unmarshal(result.Result, &sent)
	return sent.MessageID, nil
}

func (t *TelegramService) answerCallbackQuery(callbackID string, text string) {
	url := fmt.Sprintf("https://api.telegram.org/bot%s/answerCallbackQuery", t.token)
	payload := map[string]any{
		"callback_query_id": callbackID,
	}
	if text != "" {
		payload["text"] = text
	}
	body, _ := json.Marshal(payload)
	resp, err := t.client.Post(url, "application/json", strings.NewReader(string(body)))
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

func (t *TelegramService) cleanupQuestion(questionID string) {
	t.pendingMu.Lock()
	defer t.pendingMu.Unlock()

	if msgID, ok := t.pendingByQID[questionID]; ok {
		delete(t.pendingByMsgID, msgID)
	}
	delete(t.pendingByQID, questionID)
	delete(t.responseCh, questionID)
}

// --- Helpers ---

func urgencyEmoji(u Urgency) string {
	switch u {
	case UrgencyCritical:
		return "\xF0\x9F\x94\xB4" // red circle
	case UrgencyHigh:
		return "\xF0\x9F\x9F\xA0" // orange circle
	case UrgencyNormal:
		return "\xF0\x9F\x9F\xA1" // yellow circle
	case UrgencyLow:
		return "\xF0\x9F\x9F\xA2" // green circle
	default:
		return "\xF0\x9F\x9F\xA1"
	}
}

func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// redactToken replaces a bot token in a string with "REDACTED".
func redactToken(s, token string) string {
	if token == "" {
		return s
	}
	return strings.ReplaceAll(s, token, "REDACTED")
}

// inlineButton is a Telegram inline keyboard button for JSON marshalling.
type inlineButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data"`
}

// inlineKeyboard is the reply_markup structure for Telegram inline keyboards.
type inlineKeyboard struct {
	InlineKeyboard [][]inlineButton `json:"inline_keyboard"`
}

// buildInlineKeyboard produces a JSON-encoded reply_markup for Telegram.
// Uses encoding/json instead of manual string formatting to correctly
// handle special characters (newlines, quotes, control chars) in option text.
func buildInlineKeyboard(questionID string, options []string) string {
	var buttons []inlineButton
	if len(options) > 0 {
		for _, opt := range options {
			buttons = append(buttons, inlineButton{
				Text:         opt,
				CallbackData: fmt.Sprintf("answer:%s:%s", questionID, opt),
			})
		}
	} else {
		buttons = []inlineButton{
			{Text: "Approve", CallbackData: fmt.Sprintf("answer:%s:approve", questionID)},
			{Text: "Reject", CallbackData: fmt.Sprintf("answer:%s:reject", questionID)},
		}
	}
	kb := inlineKeyboard{InlineKeyboard: [][]inlineButton{buttons}}
	data, _ := json.Marshal(kb)
	return string(data)
}

// NewTelegramServiceFromEnv creates a TelegramService from environment variables.
// Returns nil if YARA_TELEGRAM_TOKEN is not set.
func NewTelegramServiceFromEnv(serverURL string) *TelegramService {
	token := os.Getenv("YARA_TELEGRAM_TOKEN")
	if token == "" {
		return nil
	}

	chats := make(map[int64]TelegramRole)
	// Parse YARA_TELEGRAM_CHATS="12345:operator,67890:observer"
	chatStr := os.Getenv("YARA_TELEGRAM_CHATS")
	if chatStr != "" {
		for _, entry := range strings.Split(chatStr, ",") {
			parts := strings.SplitN(strings.TrimSpace(entry), ":", 2)
			if len(parts) == 2 {
				id, err := strconv.ParseInt(parts[0], 10, 64)
				if err == nil {
					chats[id] = TelegramRole(parts[1])
				}
			}
		}
	}

	return NewTelegramService(token, chats, serverURL)
}
