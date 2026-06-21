package daemon

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/Elsayed91/yara/internal/events"
	"github.com/jmoiron/sqlx"

	_ "modernc.org/sqlite"
)

// Store persists loop sessions and events to SQLite.
type Store struct {
	db *sqlx.DB
}

// NewStore opens (or creates) a SQLite database at the given path.
func NewStore(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	db, err := sqlx.Open("sqlite", dbPath+"?_pragma=journal_mode(wal)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	// Single connection to avoid SQLite locking issues.
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	// Add task_file column if missing (safe migration for existing DBs).
	_, _ = s.db.Exec(`ALTER TABLE loops ADD COLUMN task_file TEXT NOT NULL DEFAULT ''`)
	// Backfill the dedupe index for existing DBs that predate it.
	_, _ = s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_events_id_loop ON events(id, loop_id)`)

	return s, nil
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS loops (
			id            TEXT PRIMARY KEY,
			project_dir   TEXT NOT NULL DEFAULT '',
			project_name  TEXT NOT NULL DEFAULT '',
			engine        TEXT NOT NULL DEFAULT '',
			mode          TEXT NOT NULL DEFAULT 'sequential',
			max_parallel  INTEGER NOT NULL DEFAULT 0,
			state         TEXT NOT NULL DEFAULT 'running',
			registered_at TEXT NOT NULL DEFAULT '',
			tasks_total   INTEGER NOT NULL DEFAULT 0,
			tasks_done    INTEGER NOT NULL DEFAULT 0,
			tasks_failed  INTEGER NOT NULL DEFAULT 0,
			input_tokens  INTEGER NOT NULL DEFAULT 0,
			output_tokens INTEGER NOT NULL DEFAULT 0,
			disconnected_at TEXT NOT NULL DEFAULT ''
		);

		CREATE TABLE IF NOT EXISTS events (
			id         TEXT NOT NULL,
			loop_id    TEXT NOT NULL,
			type       TEXT NOT NULL,
			timestamp  TEXT NOT NULL,
			payload    TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL DEFAULT (datetime('now')),
			FOREIGN KEY (loop_id) REFERENCES loops(id) ON DELETE CASCADE
		);

		CREATE INDEX IF NOT EXISTS idx_events_loop_id ON events(loop_id);
		CREATE INDEX IF NOT EXISTS idx_events_loop_timestamp ON events(loop_id, timestamp);
		-- Dedupe guard: INSERT OR IGNORE in SaveEvent relies on this. Needed
		-- because events are persisted from two paths (bus.Persister and the
		-- registry subscriber) for resilience.
		CREATE UNIQUE INDEX IF NOT EXISTS idx_events_id_loop ON events(id, loop_id);

		CREATE TABLE IF NOT EXISTS projects (
			name       TEXT PRIMARY KEY,
			repo_path  TEXT UNIQUE NOT NULL,
			tracked_at TEXT NOT NULL DEFAULT (datetime('now'))
		);
	`)
	if err != nil {
		return err
	}

	// Add deleted_at column if missing (soft-delete support).
	_, _ = s.db.Exec(`ALTER TABLE loops ADD COLUMN deleted_at TEXT NOT NULL DEFAULT ''`)

	return nil
}

// SaveLoop inserts or updates a loop session.
func (s *Store) SaveLoop(session *LoopSession) error {
	disconnected := ""
	if !session.DisconnectedAt.IsZero() {
		disconnected = session.DisconnectedAt.Format(time.RFC3339)
	}

	// tasks_total is updated on conflict too — earlier versions omitted it to
	// avoid file-sync races overwriting an authoritative total, but the
	// in-memory invariant (TasksTotal ≥ TasksDone, enforced in
	// SyncFileTaskCounts) now makes that unnecessary. Additionally clamp at
	// the SQL level with MAX(…) so any legacy caller that persists an
	// inconsistent pair cannot produce a "done > total" row on disk.
	_, err := s.db.Exec(`
		INSERT INTO loops (id, project_dir, project_name, engine, mode, max_parallel, state, registered_at, tasks_total, tasks_done, tasks_failed, input_tokens, output_tokens, disconnected_at, task_file)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			state = excluded.state,
			tasks_total = MAX(excluded.tasks_total, excluded.tasks_done),
			tasks_done = excluded.tasks_done,
			tasks_failed = excluded.tasks_failed,
			input_tokens = excluded.input_tokens,
			output_tokens = excluded.output_tokens,
			disconnected_at = excluded.disconnected_at,
			task_file = CASE WHEN excluded.task_file != '' THEN excluded.task_file ELSE loops.task_file END
	`,
		session.ID, session.ProjectDir, session.ProjectName, session.Engine,
		session.Mode, session.MaxParallel, string(session.State),
		session.RegisteredAt.Format(time.RFC3339), session.TasksTotal,
		session.TasksDone, session.TasksFailed, session.InputTokens,
		session.OutputTokens, disconnected, session.TaskFile,
	)
	return err
}

// SaveEvent persists a single event. Idempotent: duplicate (id, loop_id) pairs
// are silently dropped via INSERT OR IGNORE and the unique index on those
// columns. This lets multiple persistence paths (bus persister, registry
// subscriber, replay on reconnect) coexist without creating duplicates.
func (s *Store) SaveEvent(evt events.Event) error {
	payload, err := json.Marshal(evt.Payload)
	if err != nil {
		payload = []byte("{}")
	}

	_, err = s.db.Exec(`
		INSERT OR IGNORE INTO events (id, loop_id, type, timestamp, payload) VALUES (?, ?, ?, ?, ?)
	`, evt.ID, evt.LoopID, string(evt.Type), evt.Timestamp.Format(time.RFC3339Nano), string(payload))
	return err
}

// LoadAllLoops loads all loop sessions from the database.
func (s *Store) LoadAllLoops() ([]*LoopSession, error) {
	rows, err := s.db.Query(`SELECT id, project_dir, project_name, engine, mode, max_parallel, state, registered_at, tasks_total, tasks_done, tasks_failed, input_tokens, output_tokens, disconnected_at, task_file, deleted_at FROM loops ORDER BY registered_at DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var sessions []*LoopSession
	for rows.Next() {
		var (
			id, projectDir, projectName, engine, mode, state, registeredAt, disconnectedAt, taskFile, deletedAt string
			maxParallel, tasksTotal, tasksDone, tasksFailed, inputTokens, outputTokens                          int
		)
		if err := rows.Scan(&id, &projectDir, &projectName, &engine, &mode, &maxParallel, &state, &registeredAt, &tasksTotal, &tasksDone, &tasksFailed, &inputTokens, &outputTokens, &disconnectedAt, &taskFile, &deletedAt); err != nil {
			continue
		}

		session := &LoopSession{
			ID:           id,
			ProjectDir:   projectDir,
			ProjectName:  projectName,
			Engine:       engine,
			Mode:         mode,
			MaxParallel:  maxParallel,
			State:        LoopState(state),
			TasksTotal:   tasksTotal,
			TasksDone:    tasksDone,
			TasksFailed:  tasksFailed,
			InputTokens:  inputTokens,
			OutputTokens: outputTokens,
			TaskFile:     taskFile,
		}
		if t, err := time.Parse(time.RFC3339, registeredAt); err == nil {
			session.RegisteredAt = t
		}
		if disconnectedAt != "" {
			if t, err := time.Parse(time.RFC3339, disconnectedAt); err == nil {
				session.DisconnectedAt = t
			}
		}
		if deletedAt != "" {
			if t, err := time.Parse(time.RFC3339, deletedAt); err == nil {
				session.DeletedAt = t
			}
		}
		sessions = append(sessions, session)
	}
	return sessions, nil
}

// LoadEvents loads events for a specific loop.
func (s *Store) LoadEvents(loopID string, limit int) ([]events.Event, error) {
	if limit <= 0 {
		limit = 5000000
	}

	rows, err := s.db.Query(`SELECT id, loop_id, type, timestamp, payload FROM events WHERE loop_id = ? ORDER BY timestamp ASC LIMIT ?`, loopID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var evts []events.Event
	for rows.Next() {
		var id, loopID, typ, ts, payload string
		if err := rows.Scan(&id, &loopID, &typ, &ts, &payload); err != nil {
			continue
		}

		evt := events.Event{
			ID:     id,
			LoopID: loopID,
			Type:   events.EventType(typ),
		}
		if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
			evt.Timestamp = t
		}

		var p any
		if err := json.Unmarshal([]byte(payload), &p); err == nil {
			evt.Payload = p
		}
		evts = append(evts, evt)
	}
	return evts, nil
}

// DeleteLoop soft-deletes a loop by setting deleted_at. Events are preserved.
func (s *Store) DeleteLoop(loopID string) error {
	_, err := s.db.Exec(`UPDATE loops SET deleted_at = ? WHERE id = ?`,
		time.Now().Format(time.RFC3339), loopID)
	return err
}

// HardDeleteLoop removes a loop and all its events permanently.
func (s *Store) HardDeleteLoop(loopID string) error {
	var eventCount int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM events WHERE loop_id = ?`, loopID).Scan(&eventCount)
	slog.Warn("store: hard-deleting loop and all its events", "loopId", loopID, "eventCount", eventCount)

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	_, _ = tx.Exec(`DELETE FROM events WHERE loop_id = ?`, loopID)
	_, _ = tx.Exec(`DELETE FROM loops WHERE id = ?`, loopID)
	return tx.Commit()
}

// PruneOld removes loops older than maxAge.
func (s *Store) PruneOld(maxAge time.Duration) (int, error) {
	cutoff := time.Now().Add(-maxAge).Format(time.RFC3339)
	result, err := s.db.Exec(`DELETE FROM loops WHERE disconnected_at != '' AND disconnected_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	// Clean orphaned events.
	_, _ = s.db.Exec(`DELETE FROM events WHERE loop_id NOT IN (SELECT id FROM loops)`)

	n, _ := result.RowsAffected()
	return int(n), nil
}

// TrackProject registers a project in the database.
func (s *Store) TrackProject(name, repoPath string) error {
	_, err := s.db.Exec(`
		INSERT INTO projects (name, repo_path) VALUES (?, ?)
		ON CONFLICT(name) DO UPDATE SET repo_path = excluded.repo_path
	`, name, repoPath)
	return err
}

// UntrackProject removes a project and its associated loops/events from the database.
func (s *Store) UntrackProject(name string, repoPath string) error {
	// Delete events belonging to loops for this project.
	_, err := s.db.Exec(`DELETE FROM events WHERE loop_id IN (SELECT id FROM loops WHERE project_dir = ? OR project_name = ?)`, repoPath, name)
	if err != nil {
		return err
	}
	// Delete loops for this project.
	_, err = s.db.Exec(`DELETE FROM loops WHERE project_dir = ? OR project_name = ?`, repoPath, name)
	if err != nil {
		return err
	}
	// Delete the project tracking entry.
	_, err = s.db.Exec(`DELETE FROM projects WHERE name = ?`, name)
	return err
}

// ListProjects returns all tracked projects.
func (s *Store) ListProjects() ([]TrackedProject, error) {
	rows, err := s.db.Query(`SELECT name, repo_path, tracked_at FROM projects ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var projects []TrackedProject
	for rows.Next() {
		var name, repoPath, trackedAt string
		if err := rows.Scan(&name, &repoPath, &trackedAt); err != nil {
			continue
		}
		p := TrackedProject{Name: name, RepoPath: repoPath}
		if t, err := time.Parse("2006-01-02 15:04:05", trackedAt); err == nil {
			p.TrackedAt = t
		}
		projects = append(projects, p)
	}
	return projects, nil
}

// GetProjectByPath looks up a project by its repo path.
func (s *Store) GetProjectByPath(repoPath string) (*TrackedProject, error) {
	var name, path, trackedAt string
	err := s.db.QueryRow(`SELECT name, repo_path, tracked_at FROM projects WHERE repo_path = ?`, repoPath).Scan(&name, &path, &trackedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := &TrackedProject{Name: name, RepoPath: path}
	if t, err := time.Parse("2006-01-02 15:04:05", trackedAt); err == nil {
		p.TrackedAt = t
	}
	return p, nil
}

// Close closes the database.
func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// Ensure sql import is used
var _ = sql.ErrNoRows
