// Package memory is ChatGo's local long-term memory store. Memories are
// scoped by workspace and agent, kept in a pure-Go SQLite database under
// ~/.chatgo/memory/memory.db, and retrieved with keyword overlap. It stays
// CGO-free and needs no embedding service.
package memory

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS memories (
	id           TEXT PRIMARY KEY,
	content      TEXT NOT NULL,
	kind         TEXT NOT NULL DEFAULT '',
	workspace    TEXT NOT NULL DEFAULT '',
	agent        TEXT NOT NULL DEFAULT '',
	source_conv  TEXT NOT NULL DEFAULT '',
	created_at   INTEGER NOT NULL,
	updated_at   INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL DEFAULT 0,
	use_count    INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS memories_scope ON memories(workspace, agent);
CREATE INDEX IF NOT EXISTS memories_updated ON memories(updated_at);
`

// Memory is one stored fact/preference/decision.
type Memory struct {
	ID         string    `json:"id"`
	Content    string    `json:"content"`
	Kind       string    `json:"kind"`
	Workspace  string    `json:"workspace,omitempty"`
	Agent      string    `json:"agent,omitempty"`
	SourceConv string    `json:"source_conv,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Store is the SQLite-backed memory store.
type Store struct {
	conn *sql.DB
	path string
}

// Open opens (and migrates) the memory store at path.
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
		return nil, fmt.Errorf("初始化记忆表结构失败: %w", err)
	}
	return &Store{conn: conn, path: path}, nil
}

// OpenDefault opens ~/.chatgo/memory/memory.db.
func OpenDefault() (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return Open(filepath.Join(home, ".chatgo", "memory", "memory.db"))
}

// Close closes the database.
func (s *Store) Close() error {
	if s == nil || s.conn == nil {
		return nil
	}
	return s.conn.Close()
}

// Path returns the database path.
func (s *Store) Path() string { return s.path }

// Remember stores content in scope. Exact duplicates (after trimming and
// lowercasing) update the existing row instead of creating a second copy.
func (s *Store) Remember(workspace, agent, content, kind, sourceConv string) (Memory, error) {
	content = normalizeContent(content)
	if content == "" {
		return Memory{}, fmt.Errorf("记忆内容为空")
	}
	ws := filepath.Clean(workspace)
	if workspace == "" {
		ws = ""
	}
	ag := strings.TrimSpace(agent)
	now := time.Now()
	var existingID string
	err := s.conn.QueryRow(`SELECT id FROM memories WHERE workspace=? AND agent=? AND lower(trim(content))=lower(?) LIMIT 1`,
		ws, ag, content).Scan(&existingID)
	if err == nil && existingID != "" {
		_, err = s.conn.Exec(`UPDATE memories SET updated_at=?, kind=CASE WHEN ?<>'' THEN ? ELSE kind END WHERE id=?`,
			now.Unix(), kind, kind, existingID)
		if err != nil {
			return Memory{}, err
		}
		return s.Get(existingID)
	}
	id := newID()
	_, err = s.conn.Exec(`INSERT INTO memories(id, content, kind, workspace, agent, source_conv, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		id, content, kind, ws, ag, sourceConv, now.Unix(), now.Unix())
	if err != nil {
		return Memory{}, err
	}
	return Memory{ID: id, Content: content, Kind: kind, Workspace: ws, Agent: ag, SourceConv: sourceConv, CreatedAt: now, UpdatedAt: now}, nil
}

// Get loads one memory by id.
func (s *Store) Get(id string) (Memory, error) {
	var m Memory
	var created, updated int64
	err := s.conn.QueryRow(`SELECT id, content, kind, workspace, agent, source_conv, created_at, updated_at
		FROM memories WHERE id=?`, id).
		Scan(&m.ID, &m.Content, &m.Kind, &m.Workspace, &m.Agent, &m.SourceConv, &created, &updated)
	if err != nil {
		return Memory{}, err
	}
	m.CreatedAt = time.Unix(created, 0)
	m.UpdatedAt = time.Unix(updated, 0)
	return m, nil
}

// scoped loads memories visible from (workspace, agent): memories with the
// same workspace or global, and the same agent or any agent.
func (s *Store) scoped(workspace, agent string) ([]Memory, error) {
	ws := ""
	if workspace != "" {
		ws = filepath.Clean(workspace)
	}
	ag := strings.TrimSpace(agent)
	rows, err := s.conn.Query(`SELECT id, content, kind, workspace, agent, source_conv, created_at, updated_at
		FROM memories
		WHERE (workspace=? OR workspace='')
		  AND (agent=? OR agent='' OR agent='*')
		ORDER BY updated_at DESC`, ws, ag)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Memory
	for rows.Next() {
		var m Memory
		var created, updated int64
		if err := rows.Scan(&m.ID, &m.Content, &m.Kind, &m.Workspace, &m.Agent, &m.SourceConv, &created, &updated); err != nil {
			return nil, err
		}
		m.CreatedAt = time.Unix(created, 0)
		m.UpdatedAt = time.Unix(updated, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}

// Search returns the memories most relevant to query in scope, ranked by
// keyword overlap and recency. An empty query returns the newest memories.
func (s *Store) Search(workspace, agent, query string, limit int) ([]Memory, error) {
	if s == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 5
	}
	all, err := s.scoped(workspace, agent)
	if err != nil {
		return nil, err
	}
	tokens := queryTokens(query)
	type scored struct {
		m     Memory
		score float64
		order int
	}
	ranked := make([]scored, 0, len(all))
	now := time.Now().Unix()
	for i, m := range all {
		score := 0.0
		if len(tokens) > 0 {
			hay := strings.ToLower(m.Content)
			for _, tk := range tokens {
				if strings.Contains(hay, tk) {
					score += 1
				}
			}
		}
		if len(tokens) > 0 && score == 0 {
			continue
		}
		// Recency tie-break (max ~0.5).
		ageDays := float64(now-m.UpdatedAt.Unix()) / 86400
		if ageDays < 0 {
			ageDays = 0
		}
		score += 0.5 / (1 + ageDays/30)
		ranked = append(ranked, scored{m: m, score: score, order: i})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].order < ranked[j].order
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	out := make([]Memory, 0, len(ranked))
	for _, r := range ranked {
		out = append(out, r.m)
		_, _ = s.conn.Exec(`UPDATE memories SET last_used_at=?, use_count=use_count+1 WHERE id=?`, now, r.m.ID)
	}
	return out, nil
}

// List returns all memories in scope (newest first), for a management UI.
func (s *Store) List(workspace string, limit int) ([]Memory, error) {
	if s == nil {
		return nil, nil
	}
	all, err := s.scoped(workspace, "")
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

// Delete removes one memory.
func (s *Store) Delete(id string) error {
	_, err := s.conn.Exec(`DELETE FROM memories WHERE id=?`, id)
	return err
}

// Clear removes all memories in one workspace ("" clears global only).
func (s *Store) Clear(workspace string) error {
	ws := ""
	if workspace != "" {
		ws = filepath.Clean(workspace)
	}
	_, err := s.conn.Exec(`DELETE FROM memories WHERE workspace=?`, ws)
	return err
}

// Count returns the number of memories in scope.
func (s *Store) Count(workspace, agent string) (int, error) {
	all, err := s.scoped(workspace, agent)
	return len(all), err
}

// ExtractCandidates applies conservative heuristics to one user/assistant
// exchange and returns memory candidates worth storing. It deliberately stays
// deterministic: explicit "记住/remember" statements, user preferences and
// project decisions/facts.
func ExtractCandidates(user, assistant string) []Candidate {
	var out []Candidate
	seen := map[string]bool{}
	add := func(kind, text string) {
		text = normalizeContent(text)
		text = strings.Trim(text, "。.!！?？;；,， ")
		r := []rune(text)
		if len(r) < 6 || len(r) > 300 {
			return
		}
		key := strings.ToLower(text)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, Candidate{Kind: kind, Content: text})
	}
	lines := splitLines(user)
	for _, line := range lines {
		low := strings.ToLower(line)
		if idx := indexAnyFold(line, "记住：", "记住:", "请记住", "remember:", "remember：", "remember "); idx >= 0 {
			rest := line[idx:]
			for _, sep := range []string{"记住：", "记住:", "请记住", "remember:", "remember：", "remember "} {
				if i := strings.Index(strings.ToLower(rest), sep); i >= 0 {
					rest = strings.TrimSpace(rest[i+len(sep):])
					break
				}
			}
			add("fact", rest)
			continue
		}
		if containsAny(low, []string{"我喜欢", "我偏好", "我不喜欢", "我习惯", "以后请", "请总是", "请默认", "每次都", "i prefer", "i like", "always use", "don't use"}) {
			add("preference", line)
			continue
		}
		if containsAny(low, []string{"这个项目", "本项目", "该项目", "这个仓库", "本仓库", "技术栈", "项目使用", "仓库使用"}) &&
			containsAny(low, []string{"使用", "采用", "是", "用", "基于", "built with", "uses "}) {
			add("project", line)
			continue
		}
		if containsAny(low, []string{"决定", "结论", "最终选择", "我们采用", "decided to", "we will use"}) {
			add("decision", line)
		}
	}
	// Assistant confirmations of a remembered preference are often where the
	// canonical wording lives; only capture explicit "已记住/好的，以后" lines.
	for _, line := range splitLines(assistant) {
		low := strings.ToLower(line)
		if containsAny(low, []string{"已记住", "记住了", "以后我会默认", "noted for future"}) {
			add("fact", line)
		}
	}
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

// Candidate is one extracted memory candidate.
type Candidate struct {
	Kind    string
	Content string
}

func splitLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "-*•0123456789.、) "))
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func containsAny(s string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

func indexAnyFold(s string, needles ...string) int {
	low := strings.ToLower(s)
	best := -1
	for _, n := range needles {
		if i := strings.Index(low, strings.ToLower(n)); i >= 0 && (best < 0 || i < best) {
			best = i
		}
	}
	return best
}

func normalizeContent(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

func queryTokens(q string) []string {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	var word []rune
	flush := func() {
		if len(word) >= 2 {
			add(string(word))
		}
		word = word[:0]
	}
	for _, r := range q {
		if unicode.Is(unicode.Han, r) {
			flush()
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			word = append(word, r)
		} else {
			flush()
		}
	}
	flush()
	var han []rune
	flushHan := func() {
		if len(han) == 1 {
			add(string(han))
		}
		for i := 0; i+1 < len(han); i++ {
			add(string(han[i : i+2]))
		}
		han = han[:0]
	}
	for _, r := range q {
		if unicode.Is(unicode.Han, r) {
			han = append(han, r)
		} else {
			flushHan()
		}
	}
	flushHan()
	return out
}

func newID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%d-%s", time.Now().UnixNano(), hex.EncodeToString(b[:]))
}
