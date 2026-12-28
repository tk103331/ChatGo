// Package memory is ChatGo's local long-term memory store. Memories are
// scoped by workspace and agent, kept in a pure-Go SQLite database under
// ~/.chatgo/memory/memory.db, and retrieved with keyword overlap. It stays
// CGO-free and needs no embedding service.
package memory

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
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
	use_count    INTEGER NOT NULL DEFAULT 0,
	importance   REAL NOT NULL DEFAULT 0.5,
	durability   TEXT NOT NULL DEFAULT 'permanent',
	tags         TEXT NOT NULL DEFAULT '[]',
	embedding    BLOB,
	embed_model  TEXT NOT NULL DEFAULT ''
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
	Importance float64   `json:"importance"`
	Durability string    `json:"durability"` // permanent | temporary
	Tags       []string  `json:"tags,omitempty"`
	Embedding  []float32 `json:"-"`
	EmbedModel string    `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	LastUsedAt time.Time `json:"last_used_at,omitempty"`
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
	// Lightweight migrations for databases created before these columns.
	for _, stmt := range []string{
		`ALTER TABLE memories ADD COLUMN importance REAL NOT NULL DEFAULT 0.5`,
		`ALTER TABLE memories ADD COLUMN durability TEXT NOT NULL DEFAULT 'permanent'`,
		`ALTER TABLE memories ADD COLUMN tags TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE memories ADD COLUMN embedding BLOB`,
		`ALTER TABLE memories ADD COLUMN embed_model TEXT NOT NULL DEFAULT ''`,
	} {
		_, _ = conn.Exec(stmt)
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

// Remember stores content in scope with defaults derived from kind.
func (s *Store) Remember(workspace, agent, content, kind, sourceConv string) (Memory, error) {
	return s.RememberFull(workspace, agent, content, kind, sourceConv, 0, "", nil)
}

// RememberFull stores content with explicit importance (0..1), durability
// ("permanent" or "temporary") and tags. Zero values fall back to defaults.
func (s *Store) RememberFull(workspace, agent, content, kind, sourceConv string, importance float64, durability string, tags []string) (Memory, error) {
	content = normalizeContent(content)
	if content == "" {
		return Memory{}, fmt.Errorf("记忆内容为空")
	}
	ws := filepath.Clean(workspace)
	if workspace == "" {
		ws = ""
	}
	ag := strings.TrimSpace(agent)
	if importance <= 0 {
		switch kind {
		case "preference", "project":
			importance = 0.7
		case "decision":
			importance = 0.6
		default:
			importance = 0.5
		}
	}
	if importance > 1 {
		importance = 1
	}
	durability = strings.ToLower(strings.TrimSpace(durability))
	if durability != "temporary" {
		durability = "permanent"
	}
	tags = normalizeTags(tags)
	tagsJSON, _ := json.Marshal(tags)
	now := time.Now()
	var existingID string
	// Exact duplicates anywhere in the same workspace may still be owned by a
	// different agent; match within the exact scope first.
	err := s.conn.QueryRow(`SELECT id FROM memories WHERE workspace=? AND agent=? AND lower(trim(content))=lower(?) LIMIT 1`,
		ws, ag, content).Scan(&existingID)
	if err == nil && existingID != "" {
		_, err = s.conn.Exec(`UPDATE memories SET updated_at=?, kind=CASE WHEN ?<>'' THEN ? ELSE kind END,
			importance=MAX(importance, ?), durability=?, tags=? WHERE id=?`,
			now.Unix(), kind, kind, importance, durability, string(tagsJSON), existingID)
		if err != nil {
			return Memory{}, err
		}
		return s.Get(existingID)
	}
	id := newID()
	_, err = s.conn.Exec(`INSERT INTO memories(id, content, kind, workspace, agent, source_conv, created_at, updated_at, importance, durability, tags)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		id, content, kind, ws, ag, sourceConv, now.Unix(), now.Unix(), importance, durability, string(tagsJSON))
	if err != nil {
		return Memory{}, err
	}
	return Memory{ID: id, Content: content, Kind: kind, Workspace: ws, Agent: ag, SourceConv: sourceConv,
		Importance: importance, Durability: durability, Tags: tags, CreatedAt: now, UpdatedAt: now}, nil
}

// Get loads one memory by id.
func (s *Store) Get(id string) (Memory, error) {
	var m Memory
	var created, updated int64
	var importance float64
	var durability, tags string
	var emb []byte
	err := s.conn.QueryRow(`SELECT id, content, kind, workspace, agent, source_conv, created_at, updated_at, importance, durability, tags, embedding, embed_model
		FROM memories WHERE id=?`, id).
		Scan(&m.ID, &m.Content, &m.Kind, &m.Workspace, &m.Agent, &m.SourceConv, &created, &updated, &importance, &durability, &tags, &emb, &m.EmbedModel)
	if err != nil {
		return Memory{}, err
	}
	m.CreatedAt = time.Unix(created, 0)
	m.UpdatedAt = time.Unix(updated, 0)
	m.Importance = importance
	m.Durability = durability
	m.Tags = parseTags(tags)
	m.Embedding = decodeEmbedding(emb)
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
	rows, err := s.conn.Query(`SELECT id, content, kind, workspace, agent, source_conv, created_at, updated_at, importance, durability, tags, embedding, embed_model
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
		var importance float64
		var durability, tags string
		var emb []byte
		if err := rows.Scan(&m.ID, &m.Content, &m.Kind, &m.Workspace, &m.Agent, &m.SourceConv, &created, &updated, &importance, &durability, &tags, &emb, &m.EmbedModel); err != nil {
			return nil, err
		}
		m.CreatedAt = time.Unix(created, 0)
		m.UpdatedAt = time.Unix(updated, 0)
		m.Importance = importance
		m.Durability = durability
		m.Tags = parseTags(tags)
		m.Embedding = decodeEmbedding(emb)
		out = append(out, m)
	}
	return out, rows.Err()
}

// Search returns the memories most relevant to query in scope, ranked by
// keyword overlap, importance, durability and recency.
func (s *Store) Search(workspace, agent, query string, limit int) ([]Memory, error) {
	return s.search(workspace, agent, query, nil, 0, limit)
}

// SearchHybrid ranks memories by keyword match plus vector cosine similarity
// when qvec is provided. Vectors softer than minSim only contribute if the
// keyword match also exists; a vector-only match is kept when minSim > 0.
func (s *Store) SearchHybrid(workspace, agent, query string, qvec []float32, minSim float64, limit int) ([]Memory, error) {
	return s.search(workspace, agent, query, qvec, minSim, limit)
}

func (s *Store) search(workspace, agent, query string, qvec []float32, minSim float64, limit int) ([]Memory, error) {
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
		kwScore := 0.0
		matched := false
		if len(tokens) > 0 {
			hay := strings.ToLower(m.Content + " " + strings.Join(m.Tags, " "))
			hits := 0
			for _, tk := range tokens {
				if strings.Contains(hay, tk) {
					hits++
				}
			}
			if hits > 0 {
				kwScore += float64(hits) / float64(len(tokens)) * 4
				matched = true
			}
		}
		vecScore := 0.0
		if len(qvec) > 0 && len(m.Embedding) == len(qvec) {
			cos := cosine(qvec, m.Embedding)
			if cos >= minSim {
				matched = true
			}
			if cos > 0 {
				vecScore = cos * 6
			}
		}
		if (len(tokens) > 0 || len(qvec) > 0) && !matched {
			continue
		}
		score := kwScore + vecScore + m.Importance
		if m.Durability == "permanent" {
			score += 0.2
		}
		ageDays := float64(now-m.UpdatedAt.Unix()) / 86400
		if ageDays < 0 {
			ageDays = 0
		}
		score += 0.3 / (1 + ageDays/30)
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

// SetEmbedding stores a memory's vector and the model that produced it.
func (s *Store) SetEmbedding(id, model string, vec []float32) error {
	_, err := s.conn.Exec(`UPDATE memories SET embedding=?, embed_model=? WHERE id=?`, encodeEmbedding(vec), model, id)
	return err
}

// MissingEmbedding returns memories in scope that have no vector for model.
func (s *Store) MissingEmbedding(workspace, agent, model string, limit int) ([]Memory, error) {
	all, err := s.scoped(workspace, agent)
	if err != nil {
		return nil, err
	}
	var out []Memory
	for _, m := range all {
		if m.EmbedModel == model && len(m.Embedding) > 0 {
			continue
		}
		out = append(out, m)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func encodeEmbedding(v []float32) []byte {
	if len(v) == 0 {
		return nil
	}
	buf := make([]byte, len(v)*4)
	for i, f := range v {
		u := math.Float32bits(f)
		buf[i*4] = byte(u)
		buf[i*4+1] = byte(u >> 8)
		buf[i*4+2] = byte(u >> 16)
		buf[i*4+3] = byte(u >> 24)
	}
	return buf
}

func decodeEmbedding(b []byte) []float32 {
	if len(b) == 0 || len(b)%4 != 0 {
		return nil
	}
	v := make([]float32, len(b)/4)
	for i := range v {
		u := uint32(b[i*4]) | uint32(b[i*4+1])<<8 | uint32(b[i*4+2])<<16 | uint32(b[i*4+3])<<24
		v[i] = math.Float32frombits(u)
	}
	return v
}

func cosine(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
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

// ClearAll removes every memory across all workspaces and agents.
func (s *Store) ClearAll() error {
	if s == nil || s.conn == nil {
		return nil
	}
	_, err := s.conn.Exec(`DELETE FROM memories`)
	return err
}

// Count returns the number of memories in scope.
func (s *Store) Count(workspace, agent string) (int, error) {
	all, err := s.scoped(workspace, agent)
	return len(all), err
}

// All returns every memory regardless of workspace, newest first.
func (s *Store) All(limit int) ([]Memory, error) {
	return s.all(limit, true)
}

// ForManagement omits the potentially large embedding blobs from the editor.
func (s *Store) ForManagement() ([]Memory, error) { return s.all(0, false) }

func (s *Store) all(limit int, vectors bool) ([]Memory, error) {
	if s == nil {
		return nil, nil
	}
	cols := "NULL, ''"
	if vectors {
		cols = "embedding, embed_model"
	}
	rows, err := s.conn.Query(`SELECT id, content, kind, workspace, agent, source_conv, created_at, updated_at, importance, durability, tags, ` + cols + `
		FROM memories ORDER BY updated_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Memory
	for rows.Next() {
		var m Memory
		var created, updated int64
		var importance float64
		var durability, tags string
		var emb []byte
		if err := rows.Scan(&m.ID, &m.Content, &m.Kind, &m.Workspace, &m.Agent, &m.SourceConv, &created, &updated, &importance, &durability, &tags, &emb, &m.EmbedModel); err != nil {
			return nil, err
		}
		m.CreatedAt = time.Unix(created, 0)
		m.UpdatedAt = time.Unix(updated, 0)
		m.Importance = importance
		m.Durability = durability
		m.Tags = parseTags(tags)
		m.Embedding = decodeEmbedding(emb)
		out = append(out, m)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, rows.Err()
}

// Edit checks the original values inside the transaction because timestamps
// have second precision. A nil replacement deletes the reviewed version.
func (s *Store) Edit(original Memory, replacement *Memory) error {
	tx, err := s.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var content, durability, tags string
	var importance float64
	err = tx.QueryRow(`SELECT content, importance, durability, tags FROM memories WHERE id=?`, original.ID).Scan(&content, &importance, &durability, &tags)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == sql.ErrNoRows || content != original.Content || importance != original.Importance || durability != original.Durability || !slices.Equal(parseTags(tags), original.Tags) {
		return fmt.Errorf("记忆已被修改或删除，请刷新后重试")
	}
	if replacement == nil {
		_, err = tx.Exec(`DELETE FROM memories WHERE id=?`, original.ID)
	} else {
		text := normalizeContent(replacement.Content)
		if text == "" {
			return fmt.Errorf("记忆内容不能为空")
		}
		if text != content {
			var duplicate bool
			err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM memories WHERE workspace=? AND agent=? AND id<>? AND lower(trim(content))=lower(?))`, original.Workspace, original.Agent, original.ID, text).Scan(&duplicate)
			if err != nil {
				return err
			}
			if duplicate {
				return fmt.Errorf("相同范围内已有这条记忆")
			}
			if _, err = tx.Exec(`UPDATE memories SET embedding=NULL, embed_model='' WHERE id=?`, original.ID); err != nil {
				return err
			}
		}
		data, _ := json.Marshal(normalizeTags(replacement.Tags))
		dur := "permanent"
		if replacement.Durability == "temporary" {
			dur = "temporary"
		}
		_, err = tx.Exec(`UPDATE memories SET content=?, importance=?, durability=?, tags=?, updated_at=? WHERE id=?`, text, max(0, min(1, replacement.Importance)), dur, string(data), time.Now().Unix(), original.ID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// SetEmbeddingFor discards late results if the source text has changed.
func (s *Store) SetEmbeddingFor(m Memory, model string, vec []float32) error {
	_, err := s.conn.Exec(`UPDATE memories SET embedding=?, embed_model=? WHERE id=? AND content=?`, encodeEmbedding(vec), model, m.ID, m.Content)
	return err
}

// SetMeta updates a memory's importance, durability and tags.
func (s *Store) SetMeta(id string, importance float64, durability string, tags []string) error {
	if importance < 0 {
		importance = 0
	}
	if importance > 1 {
		importance = 1
	}
	durability = strings.ToLower(strings.TrimSpace(durability))
	if durability != "temporary" {
		durability = "permanent"
	}
	data, _ := json.Marshal(normalizeTags(tags))
	_, err := s.conn.Exec(`UPDATE memories SET importance=?, durability=?, tags=?, updated_at=? WHERE id=?`,
		importance, durability, string(data), time.Now().Unix(), id)
	return err
}

// Consolidate runs a lightweight "sleep" pass: temporary memories older than
// ttlDays are removed and near-duplicate memories in the same scope are
// merged (Jaccard similarity of token sets >= 0.75), keeping the higher
// importance/newer survivor and unioning tags.
func (s *Store) Consolidate(now time.Time, ttlDays int) (expired, merged int, err error) {
	if s == nil {
		return 0, 0, nil
	}
	if ttlDays <= 0 {
		ttlDays = 30
	}
	all, err := s.All(0)
	if err != nil {
		return 0, 0, err
	}
	cutoff := now.AddDate(0, 0, -ttlDays).Unix()
	dead := map[string]bool{}
	for _, m := range all {
		if m.Durability == "temporary" && m.UpdatedAt.Unix() < cutoff {
			if e := s.Delete(m.ID); e == nil {
				expired++
				dead[m.ID] = true
			}
		}
	}
	var alive []Memory
	for _, m := range all {
		if !dead[m.ID] {
			alive = append(alive, m)
		}
	}
	type key struct{ ws, ag string }
	byScope := map[key][]Memory{}
	for _, m := range alive {
		k := key{m.Workspace, m.Agent}
		byScope[k] = append(byScope[k], m)
	}
	for _, list := range byScope {
		removed := map[string]bool{}
		for i := 0; i < len(list); i++ {
			if removed[list[i].ID] {
				continue
			}
			for j := i + 1; j < len(list); j++ {
				if removed[list[j].ID] {
					continue
				}
				if jaccard(memoryTokens(list[i].Content), memoryTokens(list[j].Content)) < 0.75 {
					continue
				}
				keep, drop := list[i], list[j]
				if drop.Importance > keep.Importance ||
					(drop.Importance == keep.Importance && drop.UpdatedAt.After(keep.UpdatedAt)) {
					keep, drop = drop, keep
				}
				tags := keep.Tags
				for _, t := range drop.Tags {
					if !containsString(tags, t) {
						tags = append(tags, t)
					}
				}
				if err := s.SetMeta(keep.ID, keep.Importance, keep.Durability, tags); err != nil {
					return expired, merged, err
				}
				if err := s.Delete(drop.ID); err != nil {
					return expired, merged, err
				}
				removed[drop.ID] = true
				merged++
				if keep.ID == list[i].ID {
					list[i].Tags = tags
				}
			}
		}
	}
	return expired, merged, nil
}

func normalizeTags(tags []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		out = append(out, t)
	}
	return out
}

func parseTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var tags []string
	if json.Unmarshal([]byte(raw), &tags) != nil {
		return nil
	}
	return tags
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func memoryTokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, tk := range queryTokens(s) {
		out[tk] = true
	}
	return out
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// AllMissingEmbedding returns memories across all scopes that lack a vector
// for model.
func (s *Store) AllMissingEmbedding(model string, limit int) ([]Memory, error) {
	all, err := s.All(0)
	if err != nil {
		return nil, err
	}
	var out []Memory
	for _, m := range all {
		if m.EmbedModel == model && len(m.Embedding) > 0 {
			continue
		}
		out = append(out, m)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

// MergeMemories replaces keepID's content and folds dropID into it (union
// tags, higher importance, newer durability), then deletes dropID.
func (s *Store) MergeMemories(keepID, dropID, content string) error {
	keep, err := s.Get(keepID)
	if err != nil {
		return err
	}
	drop, err := s.Get(dropID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(content) == "" {
		content = keep.Content
	}
	tags := keep.Tags
	for _, t := range drop.Tags {
		if !containsString(tags, t) {
			tags = append(tags, t)
		}
	}
	imp := keep.Importance
	if drop.Importance > imp {
		imp = drop.Importance
	}
	dur := keep.Durability
	if drop.Durability == "permanent" {
		dur = "permanent"
	}
	data, _ := json.Marshal(normalizeTags(tags))
	_, err = s.conn.Exec(`UPDATE memories SET content=?, importance=?, durability=?, tags=?, updated_at=? WHERE id=?`,
		normalizeContent(content), imp, dur, string(data), time.Now().Unix(), keepID)
	if err != nil {
		return err
	}
	return s.Delete(dropID)
}

// ConsolidateWithLLM behaves like Consolidate and additionally asks merge for
// borderline near-duplicate pairs (Jaccard similarity 0.45..0.75). When merge
// returns ok the two memories are replaced with the synthesized content.
func (s *Store) ConsolidateWithLLM(ctx context.Context, now time.Time, ttlDays int, merge func(ctx context.Context, a, b Memory) (string, bool)) (expired, merged int, err error) {
	if merge == nil {
		return s.Consolidate(now, ttlDays)
	}
	if ttlDays <= 0 {
		ttlDays = 30
	}
	// First run deterministic cleanup/merge (>= 0.75).
	expired, merged, err = s.Consolidate(now, ttlDays)
	if err != nil {
		return expired, merged, err
	}
	all, err := s.All(0)
	if err != nil {
		return expired, merged, err
	}
	type key struct{ ws, ag string }
	byScope := map[key][]Memory{}
	for _, m := range all {
		k := key{m.Workspace, m.Agent}
		byScope[k] = append(byScope[k], m)
	}
	attempts := 0
	for _, list := range byScope {
		removed := map[string]bool{}
		for i := 0; i < len(list) && attempts < 30; i++ {
			if removed[list[i].ID] {
				continue
			}
			for j := i + 1; j < len(list) && attempts < 30; j++ {
				if removed[list[j].ID] {
					continue
				}
				sim := jaccard(memoryTokens(list[i].Content), memoryTokens(list[j].Content))
				if sim < 0.45 || sim >= 0.75 {
					continue
				}
				if ctx.Err() != nil {
					return expired, merged, ctx.Err()
				}
				attempts++
				if text, ok := merge(ctx, list[i], list[j]); ok && strings.TrimSpace(text) != "" {
					keep, drop := list[i], list[j]
					if drop.Importance > keep.Importance {
						keep, drop = drop, keep
					}
					if err := s.MergeMemories(keep.ID, drop.ID, text); err == nil {
						removed[drop.ID] = true
						merged++
						list[i].Content = normalizeContent(text)
					}
				}
			}
		}
	}
	return expired, merged, nil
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
