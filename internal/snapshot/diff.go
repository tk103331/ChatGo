package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Diff lists the file changes in the workspace relative to a snapshot.
type Diff struct {
	Added    []string `json:"added,omitempty"`
	Modified []string `json:"modified,omitempty"`
	Deleted  []string `json:"deleted,omitempty"`
}

// Empty reports whether there are no changes.
func (d Diff) Empty() bool { return len(d.Added) == 0 && len(d.Modified) == 0 && len(d.Deleted) == 0 }

// Diff compares snapshot id with the current workspace.
func (s *Store) Diff(id string) (Diff, error) {
	snap, err := s.Load(id)
	if err != nil {
		return Diff{}, err
	}
	want := make(map[string]string, len(snap.Files))
	for _, f := range snap.Files {
		want[filepath.FromSlash(f.Path)] = f.Hash
	}
	have := map[string]string{}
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
		if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxFileSize {
			return nil
		}
		rel, err := filepath.Rel(s.Root, path)
		if err != nil {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		sum := sha256.Sum256(data)
		have[rel] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return Diff{}, err
	}
	var diff Diff
	for rel, hash := range want {
		got, ok := have[rel]
		if !ok {
			diff.Deleted = append(diff.Deleted, filepath.ToSlash(rel))
		} else if got != hash {
			diff.Modified = append(diff.Modified, filepath.ToSlash(rel))
		}
	}
	for rel := range have {
		if _, ok := want[rel]; !ok {
			diff.Added = append(diff.Added, filepath.ToSlash(rel))
		}
	}
	sort.Strings(diff.Added)
	sort.Strings(diff.Modified)
	sort.Strings(diff.Deleted)
	return diff, nil
}

// safeRel validates a snapshot-relative path and resolves it under root.
func safeRel(root, rel string) (string, error) {
	rel = filepath.FromSlash(strings.TrimSpace(rel))
	if rel == "" || filepath.IsAbs(rel) || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("非法文件路径: %q", rel)
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
		return "", fmt.Errorf("非法文件路径: %q", rel)
	}
	target := filepath.Join(root, rel)
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if absTarget != absRoot && !strings.HasPrefix(absTarget, absRoot+string(filepath.Separator)) {
		return "", fmt.Errorf("路径越界: %q", rel)
	}
	return target, nil
}

// RestoreFile restores a single file from snapshot id, or removes it when
// remove is true (used for files added after the snapshot). Other files are
// left untouched.
func (s *Store) RestoreFile(id, rel string, remove bool) error {
	snap, err := s.Load(id)
	if err != nil {
		return err
	}
	target, err := safeRel(s.Root, rel)
	if err != nil {
		return err
	}
	if remove {
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	wantRel := filepath.FromSlash(strings.TrimSpace(rel))
	var entry *FileEntry
	for i := range snap.Files {
		if filepath.FromSlash(snap.Files[i].Path) == wantRel {
			entry = &snap.Files[i]
			break
		}
	}
	if entry == nil {
		return fmt.Errorf("快照中没有文件 %s", rel)
	}
	data, err := os.ReadFile(filepath.Join(s.objects, entry.Hash))
	if err != nil {
		return fmt.Errorf("快照对象缺失 %s: %w", entry.Hash, err)
	}
	mode := fs.FileMode(entry.Mode)
	if mode == 0 {
		mode = 0o644
	}
	return writeFileAtomic(target, data, mode)
}
