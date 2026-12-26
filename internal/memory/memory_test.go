package memory

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreRememberDedupeScopeAndSearch(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	m1, err := st.Remember("/work/a", "agent:Review", "以后请使用中文回答", "preference", "c1")
	if err != nil {
		t.Fatal(err)
	}
	if m1.ID == "" {
		t.Fatal("missing id")
	}
	m2, err := st.Remember("/work/a", "agent:Review", "  以后请使用中文回答  ", "preference", "c2")
	if err != nil {
		t.Fatal(err)
	}
	if m2.ID != m1.ID {
		t.Fatalf("exact duplicate should dedupe: %s vs %s", m1.ID, m2.ID)
	}
	if _, err := st.Remember("/work/b", "", "这个项目使用 Go 和 MyGo", "project", "c3"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Remember("", "", "我的名字是张三", "fact", "c4"); err != nil {
		t.Fatal(err)
	}

	got, err := st.Search("/work/a", "agent:Review", "中文", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != m1.ID {
		t.Fatalf("search wrong: %+v", got)
	}
	// A's scope sees global memories too, but not B's project memory.
	all, err := st.Search("/work/a", "agent:Review", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if strings.Contains(m.Content, "MyGo") {
			t.Fatalf("leaked another workspace's memory: %+v", all)
		}
	}
	// B sees its own project memory.
	bgot, _ := st.Search("/work/b", "", "Go MyGo", 5)
	if len(bgot) == 0 || !strings.Contains(bgot[0].Content, "MyGo") {
		t.Fatalf("project memory not found: %+v", bgot)
	}
	if err := st.Delete(m1.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = st.Search("/work/a", "agent:Review", "中文", 5)
	if len(got) != 0 {
		t.Fatalf("deleted memory still returned: %+v", got)
	}
}

func TestExtractCandidates(t *testing.T) {
	user := "记住：部署目录是 /srv/app\n以后请用中文回答\n这个项目使用 Go 和 SQLite\n我决定采用方案 B 而不是 A"
	cands := ExtractCandidates(user, "好的，已记住部署目录。")
	if len(cands) < 3 {
		t.Fatalf("expected several candidates, got %+v", cands)
	}
	var kinds []string
	for _, c := range cands {
		kinds = append(kinds, c.Kind)
		if len([]rune(c.Content)) < 6 || len([]rune(c.Content)) > 300 {
			t.Fatalf("bad candidate length: %q", c.Content)
		}
	}
	joined := strings.Join(kinds, ",")
	for _, want := range []string{"fact", "preference", "project"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing kind %s in %+v", want, cands)
		}
	}
}
