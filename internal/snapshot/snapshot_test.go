package snapshot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotCreateAndRestoreOutsideGit(t *testing.T) {
	ws := t.TempDir()
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "sub", "b.txt"), []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Ignored files must not enter the snapshot.
	if err := os.MkdirAll(filepath.Join(ws, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "node_modules", "x.js"), []byte("ignored"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := Open(ws, base)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := st.Create("before turn", "m1")
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Files) != 2 {
		t.Fatalf("want 2 files, got %+v", snap.Files)
	}
	if len(snap.Files) == 2 && snap.Files[0].Path != "a.txt" {
		t.Fatalf("paths wrong: %+v", snap.Files)
	}

	// Mutate the workspace after the snapshot.
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(ws, "sub", "b.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "new.txt"), []byte("added later"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Ignored dirs stay untouched on restore.
	if err := os.WriteFile(filepath.Join(ws, "node_modules", "y.js"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := st.Restore(snap.ID); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "a.txt")); string(b) != "one" {
		t.Fatalf("a.txt not restored: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "sub", "b.txt")); string(b) != "two" {
		t.Fatalf("b.txt not restored: %q", b)
	}
	if _, err := os.Stat(filepath.Join(ws, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("new file should be removed on restore")
	}
	if _, err := os.Stat(filepath.Join(ws, "node_modules", "y.js")); err != nil {
		t.Fatal("ignored directory must not be touched")
	}

	list, err := st.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := st.Prune(0); err != nil {
		t.Fatal(err)
	}
	list, _ = st.List()
	if len(list) != 0 {
		t.Fatalf("prune failed: %+v", list)
	}
}
