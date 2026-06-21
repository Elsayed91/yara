package hitl

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

func setupTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	db, err := sqlx.Open("sqlite", dbPath+"?_pragma=journal_mode(wal)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		_ = db.Close()
		_ = os.RemoveAll(tmpDir)
	})
	return db
}

func TestAuditLogCreateAndQuery(t *testing.T) {
	db := setupTestDB(t)
	audit, err := NewAuditLog(db)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()

	// Log a question entry.
	err = audit.Log(AuditEntry{
		ID:         "a-1",
		LoopID:     "loop-1",
		QuestionID: "q-1",
		Type:       "question",
		Content:    "Should I proceed?",
		Timestamp:  now,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Log a response entry.
	err = audit.Log(AuditEntry{
		ID:          "a-2",
		LoopID:      "loop-1",
		QuestionID:  "q-1",
		Type:        "response",
		Content:     "Yes, proceed",
		Decision:    "approve",
		RespondedBy: "dashboard",
		Timestamp:   now.Add(30 * time.Second),
		LatencyMs:   30000,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Query by loop.
	entries, err := audit.QueryByLoop("loop-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	// Query by question.
	entries, err = audit.QueryByQuestion("q-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries for q-1, got %d", len(entries))
	}
	if entries[0].Type != "question" {
		t.Fatalf("expected first entry to be question, got %s", entries[0].Type)
	}
	if entries[1].Type != "response" {
		t.Fatalf("expected second entry to be response, got %s", entries[1].Type)
	}
	if entries[1].LatencyMs != 30000 {
		t.Fatalf("expected latency 30000ms, got %d", entries[1].LatencyMs)
	}
}

func TestAuditLogEmptyQuery(t *testing.T) {
	db := setupTestDB(t)
	audit, err := NewAuditLog(db)
	if err != nil {
		t.Fatal(err)
	}

	entries, err := audit.QueryByLoop("nonexistent", 10)
	if err != nil {
		t.Fatal(err)
	}
	if entries != nil {
		t.Fatalf("expected nil entries for nonexistent loop, got %d", len(entries))
	}
}
