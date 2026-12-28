package memory

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestMemoryMetaAndConsolidate(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a, err := st.RememberFull("/w", "", "部署服务使用 docker compose 配置", "project", "c1", 0.6, "permanent", []string{"deploy"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Importance != 0.6 || len(a.Tags) != 1 {
		t.Fatalf("meta lost: %+v", a)
	}
	// Near duplicate in same scope should merge during consolidation.
	b, err := st.RememberFull("/w", "", "部署服务使用 docker compose 配置文件", "project", "c2", 0.9, "permanent", []string{"ops"})
	if err != nil {
		t.Fatal(err)
	}
	old, err := st.RememberFull("/w", "", "临时旧记忆内容很多很多", "fact", "c3", 0.3, "temporary", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Backdate the temporary memory beyond the TTL.
	if _, err := st.conn.Exec(`UPDATE memories SET updated_at=? WHERE id=?`, time.Now().AddDate(0, 0, -40).Unix(), old.ID); err != nil {
		t.Fatal(err)
	}
	expired, merged, err := st.Consolidate(time.Now(), 30)
	if err != nil {
		t.Fatal(err)
	}
	if expired != 1 {
		t.Fatalf("expired = %d, want 1", expired)
	}
	if merged != 1 {
		t.Fatalf("merged = %d, want 1 (a,b near duplicates), a=%+v b=%+v", merged, a, b)
	}
	all, _ := st.All(0)
	if len(all) != 1 {
		t.Fatalf("remaining = %+v", all)
	}
	if all[0].ID != b.ID || !containsString(all[0].Tags, "deploy") {
		t.Fatalf("survivor/tags wrong: %+v", all[0])
	}
	if err := st.SetMeta(b.ID, 0.2, "temporary", []string{"x"}); err != nil {
		t.Fatal(err)
	}
	got, _ := st.Get(b.ID)
	if got.Importance != 0.2 || got.Durability != "temporary" || len(got.Tags) != 1 {
		t.Fatalf("set meta failed: %+v", got)
	}
}

func TestHybridVectorSearch(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a, _ := st.RememberFull("/w", "", "部署服务使用 docker compose", "project", "c1", 0.6, "permanent", nil)
	b, _ := st.RememberFull("/w", "", "今天天气很好", "fact", "c2", 0.5, "permanent", nil)
	if err := st.SetEmbedding(a.ID, "emb", []float32{1, 0}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetEmbedding(b.ID, "emb", []float32{0, 1}); err != nil {
		t.Fatal(err)
	}
	missing, err := st.AllMissingEmbedding("emb", 10)
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing = %+v err=%v", missing, err)
	}
	items, err := st.SearchHybrid("/w", "", "完全无关的查询", []float32{1, 0}, 0.5, 5)
	if err != nil || len(items) == 0 || items[0].ID != a.ID {
		t.Fatalf("hybrid = %+v err=%v", items, err)
	}
	// Mixed query: keyword matches b, vector matches a; both should rank.
	items, err = st.SearchHybrid("/w", "", "天气", []float32{1, 0}, 0.5, 5)
	if err != nil || len(items) < 2 {
		t.Fatalf("hybrid mixed = %+v err=%v", items, err)
	}
	// MergeMemories keeps one row with union tags.
	_ = st.SetMeta(a.ID, 0.6, "permanent", []string{"deploy"})
	_ = st.SetMeta(b.ID, 0.8, "permanent", []string{"ops"})
	if err := st.MergeMemories(a.ID, b.ID, "合并后的记忆"); err != nil {
		t.Fatal(err)
	}
	merged, err := st.Get(a.ID)
	if err != nil || merged.Content != "合并后的记忆" || len(merged.Tags) != 2 || merged.Importance != 0.8 {
		t.Fatalf("merged = %+v err=%v", merged, err)
	}
	if _, err := st.Get(b.ID); err == nil {
		t.Fatal("drop row should be deleted")
	}
}

func TestClearAllMemories(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_, _ = st.RememberFull("/w", "", "工作区记忆", "project", "", 0.5, "permanent", nil)
	_, _ = st.RememberFull("", "", "全局记忆", "fact", "", 0.5, "permanent", nil)
	if err := st.ClearAll(); err != nil {
		t.Fatal(err)
	}
	items, err := st.All(10)
	if err != nil || len(items) != 0 {
		t.Fatalf("after ClearAll: %+v err=%v", items, err)
	}
}

func TestForManagementAndEdit(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Exceed the old 500-item UI cap and confirm vectors are omitted.
	for i := 0; i < 515; i++ {
		m, err := st.RememberFull("/ws", "coder", fmt.Sprintf("第 %03d 条记忆内容", i), "fact", "", 0.6, "permanent", []string{"batch"})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := st.SetEmbedding(m.ID, "emb-v1", []float32{1, 0}); err != nil {
				t.Fatal(err)
			}
		}
	}
	all, err := st.ForManagement()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 515 {
		t.Fatalf("ForManagement returned %d items, want 515", len(all))
	}
	if all[0].Content != "第 514 条记忆内容" || all[len(all)-1].Content != "第 000 条记忆内容" {
		t.Fatalf("unexpected ordering: first=%q last=%q", all[0].Content, all[len(all)-1].Content)
	}
	for _, m := range all {
		if len(m.Embedding) != 0 || m.EmbedModel != "" {
			t.Fatalf("ForManagement should omit embeddings, got %+v", m)
		}
	}

	// Metadata-only edit preserves existing embedding.
	first := all[len(all)-1]
	metaOnly := first
	metaOnly.Importance = 0.9
	metaOnly.Durability = "temporary"
	metaOnly.Tags = []string{"alpha", "beta"}
	if err := st.Edit(first, &metaOnly); err != nil {
		t.Fatalf("metadata edit failed: %v", err)
	}
	loaded, err := st.Get(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Importance != 0.9 || loaded.Durability != "temporary" || len(loaded.Tags) != 2 || len(loaded.Embedding) != 2 || loaded.EmbedModel != "emb-v1" {
		t.Fatalf("metadata edit state = %+v", loaded)
	}

	// Editing with stale original values must fail instead of overwriting.
	if err := st.Edit(first, &metaOnly); err == nil {
		t.Fatal("stale edit should have been rejected")
	}

	// Content edit rejects duplicates in the same scope.
	dup := loaded
	dup.Content = "第 001 条记忆内容"
	if err := st.Edit(loaded, &dup); err == nil {
		t.Fatal("duplicate content edit should have been rejected")
	}

	// Changing content clears stale embedding; SetEmbeddingFor drops stale text.
	edited := loaded
	edited.Content = "更新后的第 000 条记忆"
	if err := st.Edit(loaded, &edited); err != nil {
		t.Fatalf("content edit failed: %v", err)
	}
	after, err := st.Get(loaded.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Content != edited.Content || len(after.Embedding) != 0 || after.EmbedModel != "" {
		t.Fatalf("content edit should clear embedding, got %+v", after)
	}
	if err := st.SetEmbeddingFor(loaded, "emb-v1", []float32{0.5, 0.5}); err != nil {
		t.Fatal(err)
	}
	afterStaleVec, _ := st.Get(loaded.ID)
	if len(afterStaleVec.Embedding) != 0 {
		t.Fatalf("stale embedding must be discarded, got %+v", afterStaleVec.Embedding)
	}
	if err := st.SetEmbeddingFor(after, "emb-v2", []float32{0.2, 0.8}); err != nil {
		t.Fatal(err)
	}
	afterFreshVec, _ := st.Get(loaded.ID)
	if len(afterFreshVec.Embedding) != 2 || afterFreshVec.EmbedModel != "emb-v2" {
		t.Fatalf("fresh embedding not stored: %+v", afterFreshVec)
	}

	// Deleting with stale version fails; deleting with current version succeeds.
	if err := st.Edit(loaded, nil); err == nil {
		t.Fatal("stale delete should fail")
	}
	if err := st.Edit(afterFreshVec, nil); err != nil {
		t.Fatalf("current delete failed: %v", err)
	}
	if _, err := st.Get(loaded.ID); err == nil {
		t.Fatal("deleted memory still exists")
	}
}
