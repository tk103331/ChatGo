package usage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestUsageRangeRevision(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	start := time.Unix(100, 0)
	for i := -1; i <= 2; i++ {
		if err := st.Record(Entry{Input: i + 2, CreatedAt: start.Add(time.Duration(i) * time.Second)}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := st.EntriesBetween(start, start.Add(2*time.Second))
	if err != nil || len(rows) != 2 || rows[0].Input != 2 || rows[1].Input != 3 || st.Revision() != 4 {
		t.Fatal(rows, err, st.Revision())
	}
	if err := st.Clear(); err != nil || st.Revision() != 5 {
		t.Fatal(err, st.Revision())
	}
}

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
