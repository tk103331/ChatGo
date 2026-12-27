// Package board is a small persistent task board for ChatGo: cards move
// between todo, doing, review and done, and a card started by the UI links to
// the conversation it runs in. It stores one JSON file under
// ~/.chatgo/board/board.json.
package board

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	ColumnTodo   = "todo"
	ColumnDoing  = "doing"
	ColumnReview = "review"
	ColumnDone   = "done"
)

// Columns lists the board columns in display order.
var Columns = []string{ColumnTodo, ColumnDoing, ColumnReview, ColumnDone}

// Card is one task card.
type Card struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body,omitempty"`
	Column    string    `json:"column"`
	Workspace string    `json:"workspace,omitempty"`
	Agent     string    `json:"agent,omitempty"`
	ConvID    string    `json:"conversation_id,omitempty"`
	LastReply string    `json:"last_reply,omitempty"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Board is the persisted document.
type Board struct {
	Version  int    `json:"version"`
	Parallel int    `json:"parallel,omitempty"` // >0 auto-starts todo cards in the background
	Cards    []Card `json:"cards"`
}

// Store is a mutex-protected JSON board store.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore returns a store rooted at path.
func NewStore(path string) *Store { return &Store{path: path} }

// DefaultPath returns ~/.chatgo/board/board.json.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo", "board", "board.json"), nil
}

// DefaultStore opens the default board file.
func DefaultStore() *Store {
	p, err := DefaultPath()
	if err != nil {
		return NewStore(filepath.Join(os.TempDir(), "chatgo-board.json"))
	}
	return NewStore(p)
}

// Load reads the board; a missing file is an empty board.
func (s *Store) Load() (Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *Store) loadLocked() (Board, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return Board{Version: 1}, nil
	}
	if err != nil {
		return Board{}, err
	}
	var b Board
	if err := json.Unmarshal(data, &b); err != nil {
		return Board{}, err
	}
	if b.Version == 0 {
		b.Version = 1
	}
	for i := range b.Cards {
		if !validColumn(b.Cards[i].Column) {
			b.Cards[i].Column = ColumnTodo
		}
	}
	return b, nil
}

func (s *Store) saveLocked(b Board) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b.Version = 1
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".board-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(name, 0o644)
	return os.Rename(name, s.path)
}

func validColumn(c string) bool {
	for _, col := range Columns {
		if c == col {
			return true
		}
	}
	return false
}

func newID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%d-%s", time.Now().UnixNano(), hex.EncodeToString(b[:]))
}

// AddCard appends a new todo card.
func (s *Store) AddCard(title, body, workspace, agent string) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.loadLocked()
	if err != nil {
		return Card{}, err
	}
	now := time.Now()
	c := Card{
		ID: newID(), Title: title, Body: body, Column: ColumnTodo,
		Workspace: workspace, Agent: agent, CreatedAt: now, UpdatedAt: now,
	}
	b.Cards = append(b.Cards, c)
	if err := s.saveLocked(b); err != nil {
		return Card{}, err
	}
	return c, nil
}

// Update applies fn to the card with id and saves it.
func (s *Store) Update(id string, fn func(*Card)) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.loadLocked()
	if err != nil {
		return Card{}, err
	}
	for i := range b.Cards {
		if b.Cards[i].ID != id {
			continue
		}
		fn(&b.Cards[i])
		if !validColumn(b.Cards[i].Column) {
			b.Cards[i].Column = ColumnTodo
		}
		b.Cards[i].UpdatedAt = time.Now()
		if err := s.saveLocked(b); err != nil {
			return Card{}, err
		}
		return b.Cards[i], nil
	}
	return Card{}, os.ErrNotExist
}

// Move changes a card's column.
func (s *Store) Move(id, column string) (Card, error) {
	if !validColumn(column) {
		return Card{}, fmt.Errorf("未知看板列 %q", column)
	}
	return s.Update(id, func(c *Card) { c.Column = column })
}

// Delete removes a card.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.loadLocked()
	if err != nil {
		return err
	}
	out := b.Cards[:0]
	found := false
	for _, c := range b.Cards {
		if c.ID == id {
			found = true
			continue
		}
		out = append(out, c)
	}
	if !found {
		return os.ErrNotExist
	}
	b.Cards = out
	return s.saveLocked(b)
}

// Clear removes every card.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(Board{Version: 1})
}

// SetParallel updates the auto-run concurrency (0 disables auto-run).
func (s *Store) SetParallel(n int) error {
	if n < 0 {
		n = 0
	}
	if n > 20 {
		n = 20
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.loadLocked()
	if err != nil {
		return err
	}
	b.Parallel = n
	return s.saveLocked(b)
}
