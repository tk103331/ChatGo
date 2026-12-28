package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTreeCreatesWithoutOverwriteAndKeepsEditors(t *testing.T) {
	w := testWindow()
	dir := t.TempDir()
	w.newDirIn(dir)
	w.input.action("src/sub")
	sub := filepath.Join(dir, "src", "sub")
	file := filepath.Join(sub, "notes.txt")
	w.newFileIn(sub)
	w.input.action("notes.txt")
	tab := w.center.activeTab()
	if tab == nil || tab.Path != file || tab.Edit == nil {
		t.Fatalf("new file not open: %+v", tab)
	}
	tab.Edit.st.Buffer.Set("original")
	w.saveEditorTab(tab)
	w.newFileIn(sub)
	w.input.action("notes.txt")
	if b, err := os.ReadFile(file); err != nil || string(b) != "original" {
		t.Fatalf("new file overwrote data %q %v", b, err)
	}
	other := filepath.Join(sub, "other.txt")
	if err := os.WriteFile(other, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	w.renamePath(file)
	w.input.action("other.txt")
	if b, err := os.ReadFile(other); err != nil || string(b) != "other" {
		t.Fatalf("renamed over existing file %q %v", b, err)
	}
	w.newFileIn(sub)
	w.input.action("../escape")
	if _, err := os.Stat(filepath.Join(dir, "src", "escape")); !os.IsNotExist(err) {
		t.Fatal("created outside target")
	}
	tab.Edit.st.Buffer.Set("unsaved")
	w.renamePath(filepath.Join(dir, "src"))
	w.input.action("dest")
	newPath := filepath.Join(dir, "dest", "sub", "notes.txt")
	if tab.Path != newPath || !tab.dirty() || tab.ID != "editor:"+newPath {
		t.Fatalf("editor lost after rename: %+v", tab)
	}
	w.saveEditorTab(tab)
	if b, err := os.ReadFile(newPath); err != nil || string(b) != "unsaved" {
		t.Fatalf("save wrong %q %v", b, err)
	}
}

func TestEditorExternalChangeConfirmation(t *testing.T) {
	w := testWindow()
	file := filepath.Join(t.TempDir(), "notes.txt")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("one\r\ntwo\r\n")
	w.openEditor(file)
	tab := w.center.activeTab()
	buf := tab.Edit.st.Buffer
	buf.Set("new\r\ntext\r\n")
	write("outside")
	w.saveEditorTab(tab)
	if !w.confirm.open || !tab.dirty() {
		t.Fatal("missing conflict warning")
	}
	write("changed again")
	w.confirm.action()
	if b, _ := os.ReadFile(file); string(b) != "changed again" {
		t.Fatal("stale confirmation overwrote newer edit")
	}
	w.confirm.action()
	if b, _ := os.ReadFile(file); string(b) != "new\r\ntext\r\n" || tab.dirty() {
		t.Fatalf("lost line endings: %q", b)
	}
	write("external")
	buf.Set("unsaved")
	w.reloadEditorTab(tab)
	if buf.String() != "unsaved" {
		t.Fatal("discarded without confirmation")
	}
	w.confirm.action()
	if buf.String() != "external" || tab.dirty() {
		t.Fatal("reload did not reset state")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	buf.Set("replacement")
	w.saveEditorTab(tab)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("recreated deleted file without asking")
	}
	w.confirm.action()
	if b, _ := os.ReadFile(file); string(b) != "replacement" {
		t.Fatal("did not recreate after confirmation")
	}
}
