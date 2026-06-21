package hitl

import (
	"time"

	"github.com/jmoiron/sqlx"
)

// AuditEntry records a HITL interaction for the audit trail.
type AuditEntry struct {
	ID          string    `json:"id" db:"id"`
	LoopID      string    `json:"loopId" db:"loop_id"`
	QuestionID  string    `json:"questionId" db:"question_id"`
	Type        string    `json:"type" db:"type"` // question, response, guidance, timeout
	Content     string    `json:"content" db:"content"`
	Decision    string    `json:"decision" db:"decision"`
	RespondedBy string    `json:"respondedBy" db:"responded_by"`
	Timestamp   time.Time `json:"timestamp" db:"timestamp"`
	LatencyMs   int64     `json:"latencyMs" db:"latency_ms"`
}

// AuditLog persists HITL interactions to SQLite.
type AuditLog struct {
	db *sqlx.DB
}

// NewAuditLog creates an audit log backed by a sqlx.DB connection.
// It creates the hitl_audit table if it does not exist.
func NewAuditLog(db *sqlx.DB) (*AuditLog, error) {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS hitl_audit (
			id           TEXT PRIMARY KEY,
			loop_id      TEXT NOT NULL DEFAULT '',
			question_id  TEXT NOT NULL DEFAULT '',
			type         TEXT NOT NULL DEFAULT '',
			content      TEXT NOT NULL DEFAULT '',
			decision     TEXT NOT NULL DEFAULT '',
			responded_by TEXT NOT NULL DEFAULT '',
			timestamp    TEXT NOT NULL DEFAULT '',
			latency_ms   INTEGER NOT NULL DEFAULT 0
		);
		CREATE INDEX IF NOT EXISTS idx_hitl_audit_loop_id ON hitl_audit(loop_id);
		CREATE INDEX IF NOT EXISTS idx_hitl_audit_question_id ON hitl_audit(question_id);
	`)
	if err != nil {
		return nil, err
	}
	return &AuditLog{db: db}, nil
}

// Log records an audit entry.
func (a *AuditLog) Log(entry AuditEntry) error {
	_, err := a.db.Exec(`
		INSERT INTO hitl_audit (id, loop_id, question_id, type, content, decision, responded_by, timestamp, latency_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, entry.ID, entry.LoopID, entry.QuestionID, entry.Type, entry.Content, entry.Decision, entry.RespondedBy, entry.Timestamp.Format(time.RFC3339Nano), entry.LatencyMs)
	return err
}

// QueryByLoop returns audit entries for a specific loop.
func (a *AuditLog) QueryByLoop(loopID string, limit int) ([]AuditEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := a.db.Query(`
		SELECT id, loop_id, question_id, type, content, decision, responded_by, timestamp, latency_ms
		FROM hitl_audit WHERE loop_id = ? ORDER BY timestamp DESC LIMIT ?
	`, loopID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var entries []AuditEntry
	for rows.Next() {
		var e AuditEntry
		var ts string
		if err := rows.Scan(&e.ID, &e.LoopID, &e.QuestionID, &e.Type, &e.Content, &e.Decision, &e.RespondedBy, &ts, &e.LatencyMs); err != nil {
			continue
		}
		e.Timestamp, _ = time.Parse(time.RFC3339Nano, ts)
		entries = append(entries, e)
	}
	return entries, nil
}

// QueryByQuestion returns audit entries for a specific question.
func (a *AuditLog) QueryByQuestion(questionID string) ([]AuditEntry, error) {
	rows, err := a.db.Query(`
		SELECT id, loop_id, question_id, type, content, decision, responded_by, timestamp, latency_ms
		FROM hitl_audit WHERE question_id = ? ORDER BY timestamp ASC
	`, questionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var entries []AuditEntry
	for rows.Next() {
		var e AuditEntry
		var ts string
		if err := rows.Scan(&e.ID, &e.LoopID, &e.QuestionID, &e.Type, &e.Content, &e.Decision, &e.RespondedBy, &ts, &e.LatencyMs); err != nil {
			continue
		}
		e.Timestamp, _ = time.Parse(time.RFC3339Nano, ts)
		entries = append(entries, e)
	}
	return entries, nil
}
