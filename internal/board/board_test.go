package board

import (
	"path/filepath"
	"testing"
)

func TestStoreLifecycle(t *testing.T) {
	st := NewStore(filepath.Join(t.TempDir(), "board.json"))
	c, err := st.AddCard("fix bug", "details", "/work", "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Column != ColumnTodo || c.ID == "" {
		t.Fatalf("unexpected card: %+v", c)
	}
	if _, err := st.Update(c.ID, func(x *Card) { x.ConvID = "conv1"; x.LastReply = "done" }); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Move(c.ID, ColumnDoing); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Move(c.ID, "bogus"); err == nil {
		t.Fatal("unknown column should fail")
	}
	// Reload from disk.
	got, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cards) != 1 || got.Cards[0].Column != ColumnDoing || got.Cards[0].ConvID != "conv1" {
		t.Fatalf("reload wrong: %+v", got)
	}
	if err := st.Delete(c.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = st.Load()
	if len(got.Cards) != 0 {
		t.Fatalf("card not deleted: %+v", got)
	}
}

func TestSetParallelPersists(t *testing.T) {
	st := NewStore(filepath.Join(t.TempDir(), "board.json"))
	if err := st.SetParallel(3); err != nil {
		t.Fatal(err)
	}
	b, err := st.Load()
	if err != nil || b.Parallel != 3 {
		t.Fatalf("parallel = %d err=%v", b.Parallel, err)
	}
}
