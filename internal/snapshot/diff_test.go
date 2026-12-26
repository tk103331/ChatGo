package snapshot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotDiffAndRestoreFile(t *testing.T) {
	ws, base := t.TempDir(), t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("keep.txt", "same")
	write("mod.txt", "v1")
	write("del.txt", "gone later")
	st, err := Open(ws, base)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := st.Create("s", "m1")
	if err != nil {
		t.Fatal(err)
	}
	write("mod.txt", "v2")
	if err := os.Remove(filepath.Join(ws, "del.txt")); err != nil {
		t.Fatal(err)
	}
	write("added.txt", "new")

	diff, err := st.Diff(snap.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Modified) != 1 || diff.Modified[0] != "mod.txt" {
		t.Fatalf("modified = %v", diff.Modified)
	}
	if len(diff.Deleted) != 1 || diff.Deleted[0] != "del.txt" {
		t.Fatalf("deleted = %v", diff.Deleted)
	}
	if len(diff.Added) != 1 || diff.Added[0] != "added.txt" {
		t.Fatalf("added = %v", diff.Added)
	}

	// Restore one modified file; other changes stay.
	if err := st.RestoreFile(snap.ID, "mod.txt", false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "mod.txt")); string(b) != "v1" {
		t.Fatalf("mod.txt = %q", b)
	}
	if _, err := os.Stat(filepath.Join(ws, "added.txt")); err != nil {
		t.Fatal("single-file restore should not touch other files")
	}
	// Restore a deleted file.
	if err := st.RestoreFile(snap.ID, "del.txt", false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "del.txt")); string(b) != "gone later" {
		t.Fatalf("del.txt = %q", b)
	}
	// Remove an added file.
	if err := st.RestoreFile(snap.ID, "added.txt", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ws, "added.txt")); !os.IsNotExist(err) {
		t.Fatal("added.txt should be removed")
	}
	// Path traversal must be rejected.
	if err := st.RestoreFile(snap.ID, "../escape.txt", false); err == nil {
		t.Fatal("path traversal should fail")
	}
}
