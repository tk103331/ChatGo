// Package usage records auxiliary model calls (titles, context summaries,
// memory extraction, ...) that do not belong to a user-visible reply, so the
// stats page reflects real spending and token usage.
package usage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS aux_usage (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	purpose         TEXT NOT NULL,
	provider        TEXT NOT NULL DEFAULT '',
	model           TEXT NOT NULL DEFAULT '',
	conversation_id TEXT NOT NULL DEFAULT '',
	input_tokens    INTEGER NOT NULL DEFAULT 0,
	output_tokens   INTEGER NOT NULL DEFAULT 0,
	cached_tokens   INTEGER NOT NULL DEFAULT 0,
	reasoning_tokens INTEGER NOT NULL DEFAULT 0,
	created_at      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS aux_usage_time ON aux_usage(created_at);
`

// Entry is one recorded auxiliary model call.
type Entry struct {
	Purpose        string
	Provider       string
	Model          string
	ConversationID string
	Input          int
	Output         int
	Cached         int
	Reasoning      int
	CreatedAt      time.Time
}

// Store is the SQLite-backed auxiliary usage log.
type Store struct {
	revision atomic.Uint64
	mu       sync.Mutex
	conn     *sql.DB
	path     string
}

// Open opens (and migrates) the usage store at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	conn, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec(schema); err != nil {
		conn.Close()
		return nil, fmt.Errorf("初始化用量表失败: %w", err)
	}
	return &Store{conn: conn, path: path}, nil
}

// OpenDefault opens ~/.chatgo/usage/usage.db.
func OpenDefault() (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return Open(filepath.Join(home, ".chatgo", "usage", "usage.db"))
}

// Close closes the database.
func (s *Store) Close() error {
	if s == nil || s.conn == nil {
		return nil
	}
	return s.conn.Close()
}

// Record stores one auxiliary call; zero-token calls are ignored.
func (s *Store) Record(e Entry) error {
	if s == nil || s.conn == nil {
		return nil
	}
	if e.Input == 0 && e.Output == 0 && e.Cached == 0 && e.Reasoning == 0 {
		return nil
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.conn.Exec(`INSERT INTO aux_usage(purpose, provider, model, conversation_id, input_tokens, output_tokens, cached_tokens, reasoning_tokens, created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		e.Purpose, e.Provider, e.Model, e.ConversationID, e.Input, e.Output, e.Cached, e.Reasoning, e.CreatedAt.Unix())
	if err == nil {
		s.revision.Add(1)
	}
	return err
}

// Revision changes after successful writes through this store.
func (s *Store) Revision() uint64 {
	if s == nil {
		return 0
	}
	return s.revision.Load()
}

// Entries returns recorded calls, newest last, capped at limit (0 = all).
func (s *Store) Entries(limit int) ([]Entry, error) {
	return s.entries(limit, time.Time{}, time.Time{})
}

// EntriesBetween returns calls in the half-open interval [start, end).
func (s *Store) EntriesBetween(start, end time.Time) ([]Entry, error) {
	return s.entries(0, start, end)
}

func (s *Store) entries(limit int, start, end time.Time) ([]Entry, error) {
	if s == nil || s.conn == nil {
		return nil, nil
	}
	q := `SELECT purpose, provider, model, conversation_id, input_tokens, output_tokens, cached_tokens, reasoning_tokens, created_at FROM aux_usage ORDER BY created_at ASC, id ASC`
	args := []any{}
	if !end.IsZero() {
		q = `SELECT purpose, provider, model, conversation_id, input_tokens, output_tokens, cached_tokens, reasoning_tokens, created_at FROM aux_usage WHERE created_at >= ? AND created_at < ? ORDER BY created_at ASC, id ASC`
		args = append(args, start.Unix(), end.Unix())
	} else if limit > 0 {
		q = `SELECT purpose, provider, model, conversation_id, input_tokens, output_tokens, cached_tokens, reasoning_tokens, created_at FROM (
			SELECT * FROM aux_usage ORDER BY created_at DESC, id DESC LIMIT ?
		) ORDER BY created_at ASC, id ASC`
		args = append(args, limit)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.conn.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		var ts int64
		if err := rows.Scan(&e.Purpose, &e.Provider, &e.Model, &e.ConversationID, &e.Input, &e.Output, &e.Cached, &e.Reasoning, &ts); err != nil {
			return nil, err
		}
		e.CreatedAt = time.Unix(ts, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Clear removes all entries.
func (s *Store) Clear() error {
	if s == nil || s.conn == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.conn.Exec(`DELETE FROM aux_usage`)
	if err == nil {
		s.revision.Add(1)
	}
	return err
}
