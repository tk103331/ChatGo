// Package backup exports and imports ChatGo's configuration and conversation
// history as a zip archive. It includes config.yaml, conversations/*.json,
// board/board.json and hooks.json. Databases and plugin code are not included.
package backup

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxArchiveBytes = 512 << 20

// Manifest describes an exported archive.
type Manifest struct {
	Version   int       `json:"version"`
	App       string    `json:"app"`
	Exported  time.Time `json:"exported_at"`
	Files     int       `json:"files"`
	ChatGoDir string    `json:"-"`
}

// Result reports what an export or import did.
type Result struct {
	Exported int
	Imported int
	Skipped  int
	BackedUp []string
	Manifest Manifest
}

// Export writes the selected data under chatgoDir into zipPath.
func Export(chatgoDir, zipPath string) (Result, error) {
	var res Result
	if chatgoDir == "" {
		dir, err := DefaultDir()
		if err != nil {
			return res, err
		}
		chatgoDir = dir
	}
	files, err := collectExportFiles(chatgoDir)
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(filepath.Dir(zipPath), 0o755); err != nil {
		return res, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(zipPath), ".chatgo-backup-*.zip")
	if err != nil {
		return res, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	zw := zip.NewWriter(tmp)
	manifest := Manifest{Version: 1, App: "ChatGo", Exported: time.Now().UTC(), Files: len(files)}
	for _, rel := range files {
		src := filepath.Join(chatgoDir, filepath.FromSlash(rel))
		data, err := os.ReadFile(src)
		if err != nil {
			continue
		}
		w, err := zw.Create(rel)
		if err != nil {
			zw.Close()
			tmp.Close()
			return res, err
		}
		if _, err := w.Write(data); err != nil {
			zw.Close()
			tmp.Close()
			return res, err
		}
		res.Exported++
	}
	mdata, _ := json.MarshalIndent(manifest, "", "  ")
	if w, err := zw.Create("manifest.json"); err == nil {
		_, _ = w.Write(mdata)
	}
	if err := zw.Close(); err != nil {
		tmp.Close()
		return res, err
	}
	if err := tmp.Close(); err != nil {
		return res, err
	}
	if err := os.Rename(tmpName, zipPath); err != nil {
		return res, err
	}
	res.Manifest = manifest
	return res, nil
}

func collectExportFiles(chatgoDir string) ([]string, error) {
	var out []string
	for _, rel := range []string{"config.yaml", "hooks.json", "board/board.json"} {
		if info, err := os.Stat(filepath.Join(chatgoDir, filepath.FromSlash(rel))); err == nil && info.Mode().IsRegular() {
			out = append(out, rel)
		}
	}
	convDir := filepath.Join(chatgoDir, "conversations")
	if entries, err := os.ReadDir(convDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			out = append(out, "conversations/"+e.Name())
		}
	}
	return out, nil
}

// Import extracts a backup into chatgoDir. Existing files are backed up with a
// .bak-<timestamp> suffix before being overwritten; existing conversations are
// kept unless overwrite is true.
func Import(chatgoDir, zipPath string, overwrite bool) (Result, error) {
	var res Result
	if chatgoDir == "" {
		dir, err := DefaultDir()
		if err != nil {
			return res, err
		}
		chatgoDir = dir
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return res, err
	}
	defer zr.Close()
	var total int64
	for _, f := range zr.File {
		total += int64(f.UncompressedSize64)
		if total > maxArchiveBytes {
			return res, fmt.Errorf("备份包过大")
		}
	}
	stamp := time.Now().Format("20060102-150405")
	for _, f := range zr.File {
		rel := strings.TrimPrefix(filepath.ToSlash(f.Name), "./")
		if !allowedBackupPath(rel) {
			res.Skipped++
			continue
		}
		if rel == "manifest.json" {
			if rc, err := f.Open(); err == nil {
				data, _ := io.ReadAll(io.LimitReader(rc, 1<<20))
				_ = json.Unmarshal(data, &res.Manifest)
				rc.Close()
			}
			continue
		}
		target := filepath.Join(chatgoDir, filepath.FromSlash(rel))
		if _, err := os.Stat(target); err == nil {
			if !overwrite && strings.HasPrefix(rel, "conversations/") {
				res.Skipped++
				continue
			}
			bak := target + ".bak-" + stamp
			if data, err := os.ReadFile(target); err == nil {
				if os.WriteFile(bak, data, 0o600) == nil {
					res.BackedUp = append(res.BackedUp, bak)
				}
			}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return res, err
		}
		rc, err := f.Open()
		if err != nil {
			return res, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxArchiveBytes))
		rc.Close()
		if err != nil {
			return res, err
		}
		if err := writeAtomic(target, data, 0o600); err != nil {
			return res, err
		}
		res.Imported++
	}
	return res, nil
}

func allowedBackupPath(rel string) bool {
	if rel == "manifest.json" || rel == "config.yaml" || rel == "hooks.json" || rel == "board/board.json" {
		return true
	}
	if strings.HasPrefix(rel, "conversations/") {
		name := strings.TrimPrefix(rel, "conversations/")
		return name != "" && !strings.ContainsAny(name, "/\\") && strings.HasSuffix(name, ".json") &&
			!strings.HasPrefix(name, ".") && !strings.Contains(name, "..")
	}
	return false
}

func writeAtomic(target string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".chatgo-import-*.tmp")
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
	_ = os.Chmod(name, mode)
	return os.Rename(name, target)
}

// DefaultDir returns ~/.chatgo.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo"), nil
}

// AutoBackupDir exports a timestamped backup zip into dir and prunes old
// chatgo-auto-*.zip files, keeping the newest keep (default 14).
func AutoBackupDir(chatgoDir, dir string, keep int) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", fmt.Errorf("自动备份目录为空")
	}
	if keep <= 0 {
		keep = 14
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := "chatgo-auto-" + time.Now().Format("20060102-150405") + ".zip"
	dest := filepath.Join(dir, name)
	// Avoid collisions when called twice in the same second.
	if _, err := os.Stat(dest); err == nil {
		name = "chatgo-auto-" + time.Now().Format("20060102-150405") + fmt.Sprintf("-%03d", time.Now().Nanosecond()/1e6) + ".zip"
		dest = filepath.Join(dir, name)
	}
	if _, err := Export(chatgoDir, dest); err != nil {
		return "", err
	}
	entries, _ := os.ReadDir(dir)
	var zips []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "chatgo-auto-") && strings.HasSuffix(e.Name(), ".zip") {
			zips = append(zips, e.Name())
		}
	}
	// Names contain a sortable timestamp.
	for len(zips) > keep {
		oldest := zips[0]
		for _, n := range zips[1:] {
			if n < oldest {
				oldest = n
			}
		}
		_ = os.Remove(filepath.Join(dir, oldest))
		for i, n := range zips {
			if n == oldest {
				zips = append(zips[:i], zips[i+1:]...)
				break
			}
		}
	}
	return dest, nil
}
