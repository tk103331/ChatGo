package usage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestUsageRecordAndRead(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	if err := st.Record(Entry{Purpose: "title", Provider: "p", Model: "m", ConversationID: "c1", Input: 10, Output: 3, Cached: 2, Reasoning: 1, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := st.Record(Entry{Purpose: "compaction", Provider: "p", Model: "m", Input: 100, Output: 20}); err != nil {
		t.Fatal(err)
	}
	if err := st.Record(Entry{Purpose: "ignored"}); err != nil {
		t.Fatal(err)
	}
	entries, err := st.Entries(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %+v", entries)
	}
	if entries[0].Purpose != "title" || entries[0].Cached != 2 || entries[0].Reasoning != 1 {
		t.Fatalf("entry wrong: %+v", entries[0])
	}
	if err := st.Clear(); err != nil {
		t.Fatal(err)
	}
	entries, _ = st.Entries(0)
	if len(entries) != 0 {
		t.Fatalf("clear failed: %+v", entries)
	}
}
