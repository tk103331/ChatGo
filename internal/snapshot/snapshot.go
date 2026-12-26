// Package snapshot stores content-addressed workspace snapshots outside the
// project directory (under ~/.chatgo/snapshots/<workspace-key>) so every turn
// can be rolled back even when the workspace is not a git repository.
package snapshot

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxFileSize  = 10 << 20
	maxFiles     = 5000
	maxListItems = 100
)

// ignoredDirs are never walked or restored.
var ignoredDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true,
	"node_modules": true, "vendor": true, "target": true,
	"dist": true, "build": true, ".next": true, ".nuxt": true,
	".cache": true, ".idea": true, ".vscode": true, "out": true,
	"coverage": true, "__pycache__": true, ".pytest_cache": true,
	".mypy_cache": true, ".venv": true, "venv": true, ".turbo": true,
	".chatgo-snapshots": true,
}

func ignoredName(name string) bool {
	if ignoredDirs[name] {
		return true
	}
	if name == ".DS_Store" || name == "Thumbs.db" {
		return true
	}
	if strings.HasPrefix(name, ".env") || strings.HasSuffix(name, ".local") {
		return true
	}
	return false
}

// FileEntry is one file inside a snapshot.
type FileEntry struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
	Mode uint32 `json:"mode"`
	Size int64  `json:"size"`
}

// Snapshot is the metadata of one workspace snapshot.
type Snapshot struct {
	ID        string      `json:"id"`
	Label     string      `json:"label,omitempty"`
	MessageID string      `json:"message_id,omitempty"`
	Root      string      `json:"root"`
	CreatedAt time.Time   `json:"created_at"`
	Files     []FileEntry `json:"files"`
	TotalSize int64       `json:"total_size"`
}

// Store manages snapshots for one workspace root.
type Store struct {
	Root    string
	baseDir string
	objects string
	snaps   string
}

// DefaultBase returns ~/.chatgo/snapshots.
func DefaultBase() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo", "snapshots"), nil
}

// Open returns the snapshot store for workspace root, using baseDir (or the
// default under ~/.chatgo/snapshots when empty).
func Open(workspace, baseDir string) (*Store, error) {
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	if baseDir == "" {
		baseDir, err = DefaultBase()
		if err != nil {
			return nil, err
		}
	}
	key := workspaceKey(abs)
	dir := filepath.Join(baseDir, key)
	s := &Store{
		Root:    abs,
		baseDir: dir,
		objects: filepath.Join(dir, "objects"),
		snaps:   filepath.Join(dir, "snapshots"),
	}
	if err := os.MkdirAll(s.objects, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.snaps, 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func workspaceKey(abs string) string {
	sum := sha256.Sum256([]byte(abs))
	return hex.EncodeToString(sum[:8])
}

// Create walks the workspace, stores each file's bytes (content-addressed)
// and writes a snapshot index.
func (s *Store) Create(label, messageID string) (*Snapshot, error) {
	info, err := os.Stat(s.Root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("工作区不是目录: %s", s.Root)
	}
	snap := &Snapshot{
		ID:        newID(),
		Label:     label,
		MessageID: messageID,
		Root:      s.Root,
		CreatedAt: time.Now(),
	}
	count := 0
	err = filepath.WalkDir(s.Root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != s.Root && ignoredName(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if name != "." && ignoredName(name) {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		if fi.Size() > maxFileSize {
			return nil
		}
		count++
		if count > maxFiles {
			return fmt.Errorf("工作区文件超过 %d 个，已跳过快照", maxFiles)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		hash := sha256Hex(data)
		if err := s.writeObject(hash, data); err != nil {
			return err
		}
		rel, err := filepath.Rel(s.Root, path)
		if err != nil {
			return nil
		}
		snap.Files = append(snap.Files, FileEntry{
			Path: filepath.ToSlash(rel), Hash: hash,
			Mode: uint32(fi.Mode().Perm()), Size: int64(len(data)),
		})
		snap.TotalSize += int64(len(data))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(snap.Files, func(i, j int) bool { return snap.Files[i].Path < snap.Files[j].Path })
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeFileAtomic(filepath.Join(s.snaps, snap.ID+".json"), data, 0o644); err != nil {
		return nil, err
	}
	return snap, nil
}

func (s *Store) writeObject(hash string, data []byte) error {
	target := filepath.Join(s.objects, hash)
	if _, err := os.Stat(target); err == nil {
		return nil
	}
	return writeFileAtomic(target, data, 0o644)
}

// List returns snapshots newest first.
func (s *Store) List() ([]Snapshot, error) {
	entries, err := os.ReadDir(s.snaps)
	if err != nil {
		return nil, err
	}
	var out []Snapshot
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.snaps, e.Name()))
		if err != nil {
			continue
		}
		var snap Snapshot
		if json.Unmarshal(data, &snap) == nil {
			out = append(out, snap)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > maxListItems {
		out = out[:maxListItems]
	}
	return out, nil
}

// Load reads one snapshot by id.
func (s *Store) Load(id string) (*Snapshot, error) {
	data, err := os.ReadFile(filepath.Join(s.snaps, id+".json"))
	if err != nil {
		return nil, err
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

// Restore rewinds the workspace to snapshot id: files in the snapshot are
// written back, files created since are removed, and empty directories left
// behind are pruned. Ignored directories (node_modules, .git, ...) are never
// touched.
func (s *Store) Restore(id string) error {
	snap, err := s.Load(id)
	if err != nil {
		return err
	}
	want := make(map[string]FileEntry, len(snap.Files))
	for _, f := range snap.Files {
		want[filepath.FromSlash(f.Path)] = f
	}
	// Remove files not present in the snapshot.
	var dirs []string
	err = filepath.WalkDir(s.Root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != s.Root && ignoredName(name) {
				return filepath.SkipDir
			}
			if path != s.Root {
				dirs = append(dirs, path)
			}
			return nil
		}
		if name != "." && ignoredName(name) {
			return nil
		}
		rel, err := filepath.Rel(s.Root, path)
		if err != nil {
			return nil
		}
		if _, ok := want[rel]; !ok {
			_ = os.Remove(path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Restore files.
	for rel, f := range want {
		data, err := os.ReadFile(filepath.Join(s.objects, f.Hash))
		if err != nil {
			return fmt.Errorf("快照对象缺失 %s: %w", f.Hash, err)
		}
		target := filepath.Join(s.Root, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := writeFileAtomic(target, data, fs.FileMode(f.Mode)); err != nil {
			return err
		}
	}
	// Prune now-empty directories (deepest first).
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		_ = os.Remove(d)
	}
	return nil
}

// Prune removes the oldest snapshots, keeping the newest keep.
func (s *Store) Prune(keep int) error {
	if keep < 0 {
		keep = 0
	}
	list, err := s.List()
	if err != nil {
		return err
	}
	if len(list) <= keep {
		return nil
	}
	for _, snap := range list[keep:] {
		_ = os.Remove(filepath.Join(s.snaps, snap.ID+".json"))
	}
	// Best-effort collect unreferenced objects.
	used := map[string]bool{}
	for _, snap := range list[:keep] {
		for _, f := range snap.Files {
			used[f.Hash] = true
		}
	}
	entries, _ := os.ReadDir(s.objects)
	for _, e := range entries {
		if !used[e.Name()] {
			_ = os.Remove(filepath.Join(s.objects, e.Name()))
		}
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func writeFileAtomic(target string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".chatgo-snap-*.tmp")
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
	if mode == 0 {
		mode = 0o644
	}
	_ = os.Chmod(name, mode)
	return os.Rename(name, target)
}

func newID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%d-%s", time.Now().UnixNano(), hex.EncodeToString(b[:]))
}
