// Package msgindex maintains a SQLite FTS5 index of conversation titles and
// message text under ~/.chatgo/index/messages.db. It uses the same CJK
// bigram segmentation as the knowledge base and contentless FTS5 rows keyed
// by rowid, so replacing one conversation's messages is O(size of that
// conversation), not a full FTS scan.
package msgindex

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"

	"chatgo/internal/kb"
	"chatgo/pkg/models"
)

const schema = `
CREATE TABLE IF NOT EXISTS messages (
	rowid   INTEGER PRIMARY KEY AUTOINCREMENT,
	conv_id TEXT NOT NULL,
	msg_id  TEXT NOT NULL,
	role    TEXT NOT NULL,
	text    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS messages_conv ON messages(conv_id);
CREATE VIRTUAL TABLE IF NOT EXISTS messages_fts USING fts5(
	text,
	tokenize = 'unicode61 remove_diacritics 2'
);
`

// Hit is one search match.
type Hit struct {
	ConvID string
	MsgID  string
	Role   string
	Text   string
	Score  float64
	Title  bool
}

// Index is the SQLite FTS index.
type Index struct {
	mu   sync.Mutex
	conn *sql.DB
	path string
}

// Open opens (and migrates) the index at path.
func Open(path string) (*Index, error) {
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
		return nil, fmt.Errorf("初始化消息索引失败: %w", err)
	}
	return &Index{conn: conn, path: path}, nil
}

// OpenDefault opens ~/.chatgo/index/messages.db.
func OpenDefault() (*Index, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return Open(filepath.Join(home, ".chatgo", "index", "messages.db"))
}

// Close closes the database.
func (ix *Index) Close() error {
	if ix == nil || ix.conn == nil {
		return nil
	}
	return ix.conn.Close()
}

// IndexConversation replaces all indexed rows of one conversation.
func (ix *Index) IndexConversation(conv *models.Conversation) error {
	if ix == nil || ix.conn == nil || conv == nil {
		return nil
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	tx, err := ix.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT rowid FROM messages WHERE conv_id=?`, conv.ID)
	if err != nil {
		return err
	}
	var oldIDs []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			oldIDs = append(oldIDs, id)
		}
	}
	rows.Close()
	for _, id := range oldIDs {
		if _, err := tx.Exec(`DELETE FROM messages_fts WHERE rowid=?`, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM messages WHERE conv_id=?`, conv.ID); err != nil {
		return err
	}
	insert := func(msgID, role, text string) error {
		text = strings.TrimSpace(text)
		if text == "" {
			return nil
		}
		if r := []rune(text); len(r) > 20000 {
			text = string(r[:20000])
		}
		res, err := tx.Exec(`INSERT INTO messages(conv_id, msg_id, role, text) VALUES(?,?,?,?)`,
			conv.ID, msgID, role, text)
		if err != nil {
			return err
		}
		rowid, err := res.LastInsertId()
		if err != nil {
			return err
		}
		seg := kb.Segment(text)
		if seg == "" {
			seg = text
		}
		_, err = tx.Exec(`INSERT INTO messages_fts(rowid, text) VALUES(?,?)`, rowid, seg)
		return err
	}
	if strings.TrimSpace(conv.Title) != "" {
		if err := insert("title", "title", conv.Title); err != nil {
			return err
		}
	}
	for _, m := range conv.Messages {
		role := m.Role
		if role == "system" {
			continue
		}
		text := m.Content
		if strings.TrimSpace(text) == "" {
			continue
		}
		if err := insert(m.ID, role, text); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RemoveConversation deletes one conversation's rows.
func (ix *Index) RemoveConversation(convID string) error {
	if ix == nil || ix.conn == nil {
		return nil
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	rows, err := ix.conn.Query(`SELECT rowid FROM messages WHERE conv_id=?`, convID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if _, err := ix.conn.Exec(`DELETE FROM messages_fts WHERE rowid=?`, id); err != nil {
			return err
		}
	}
	_, err = ix.conn.Exec(`DELETE FROM messages WHERE conv_id=?`, convID)
	return err
}

// SyncAll replaces the whole index with convs.
func (ix *Index) SyncAll(convs []models.Conversation) error {
	if ix == nil || ix.conn == nil {
		return nil
	}
	for i := range convs {
		if err := ix.IndexConversation(&convs[i]); err != nil {
			return err
		}
	}
	return nil
}

// Count returns the number of indexed rows.
func (ix *Index) Count() (int, error) {
	if ix == nil || ix.conn == nil {
		return 0, nil
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	var n int
	err := ix.conn.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&n)
	return n, err
}

// Search returns the best matching message per conversation, ordered by
// relevance.
func (ix *Index) Search(query string, limit int) ([]Hit, error) {
	if ix == nil || ix.conn == nil || strings.TrimSpace(query) == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 30
	}
	fields := strings.Fields(kb.Segment(query))
	if len(fields) == 0 {
		return nil, nil
	}
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		parts = append(parts, `"`+strings.ReplaceAll(f, `"`, `""`)+`"`)
	}
	match := strings.Join(parts, " OR ")
	ix.mu.Lock()
	defer ix.mu.Unlock()
	rows, err := ix.conn.Query(`
		SELECT m.conv_id, m.msg_id, m.role, m.text, bm25(messages_fts) AS score
		FROM messages_fts JOIN messages m ON m.rowid = messages_fts.rowid
		WHERE messages_fts MATCH ?
		ORDER BY score
		LIMIT ?`, match, limit*4)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var out []Hit
	for rows.Next() {
		var h Hit
		var score float64
		if err := rows.Scan(&h.ConvID, &h.MsgID, &h.Role, &h.Text, &score); err != nil {
			return nil, err
		}
		if seen[h.ConvID] {
			continue
		}
		seen[h.ConvID] = true
		h.Title = h.Role == "title"
		h.Score = -score
		out = append(out, h)
		if len(out) >= limit {
			break
		}
	}
	return out, rows.Err()
}
