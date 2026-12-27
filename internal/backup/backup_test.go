package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportImportRoundTrip(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "conversations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "config.yaml"), []byte("providers: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "conversations", "c1.json"), []byte(`{"id":"c1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "board", "board.json"), []byte(`{"cards":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "backup.zip")
	res, err := Export(src, zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if res.Exported < 3 {
		t.Fatalf("exported too few files: %+v", res)
	}

	dst := t.TempDir()
	if err := os.WriteFile(filepath.Join(dst, "config.yaml"), []byte("old: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dst, "conversations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "conversations", "c1.json"), []byte(`{"id":"old"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Import(dst, zipPath, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped == 0 || len(res.BackedUp) == 0 {
		t.Fatalf("expected skip of existing conversation and config backup: %+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "config.yaml")); string(b) != "providers: []\n" {
		t.Fatalf("config not imported: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "conversations", "c1.json")); string(b) != `{"id":"old"}` {
		t.Fatalf("existing conversation overwritten without flag: %q", b)
	}
	res, err = Import(dst, zipPath, true)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "conversations", "c1.json")); string(b) != `{"id":"c1"}` {
		t.Fatalf("overwrite import failed: %q", b)
	}
	for _, bak := range res.BackedUp {
		if !strings.Contains(bak, ".bak-") {
			t.Fatalf("bad backup name %s", bak)
		}
	}
}

func TestAutoBackupDirPrunes(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "config.yaml"), []byte("a: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for i := 0; i < 3; i++ {
		if _, err := AutoBackupDir(src, dir, 2); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(dir)
	count := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "chatgo-auto-") {
			count++
		}
	}
	if count > 2 {
		t.Fatalf("kept %d backups, want <= 2", count)
	}
}
