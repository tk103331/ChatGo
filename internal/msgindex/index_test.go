package msgindex

import (
	"path/filepath"
	"testing"

	"chatgo/pkg/models"
)

func TestIndexSearchUpdateAndRemove(t *testing.T) {
	ix, err := Open(filepath.Join(t.TempDir(), "messages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	conv := &models.Conversation{
		ID: "c1", Title: "部署手册",
		Messages: []models.Message{
			{ID: "m1", Role: "user", Content: "如何在生产环境部署服务？"},
			{ID: "m2", Role: "assistant", Content: "使用 kubernetes 滚动更新，注意健康检查。"},
		},
	}
	if err := ix.IndexConversation(conv); err != nil {
		t.Fatal(err)
	}
	hits, err := ix.Search("kubernetes", 10)
	if err != nil || len(hits) != 1 || hits[0].ConvID != "c1" || hits[0].MsgID != "m2" {
		t.Fatalf("search hits = %+v, err=%v", hits, err)
	}
	hits, _ = ix.Search("部署", 10)
	if len(hits) != 1 {
		t.Fatalf("title/content CJK search failed: %+v", hits)
	}
	// Re-indexing replaces old rows instead of duplicating.
	conv.Messages[1].Content = "改用 docker compose"
	if err := ix.IndexConversation(conv); err != nil {
		t.Fatal(err)
	}
	if hits, _ := ix.Search("kubernetes", 10); len(hits) != 0 {
		t.Fatalf("stale content still indexed: %+v", hits)
	}
	if hits, _ := ix.Search("docker", 10); len(hits) != 1 {
		t.Fatalf("updated content missing: %+v", hits)
	}
	if n, _ := ix.Count(); n != 3 {
		t.Fatalf("row count = %d, want 3 (title + 2 messages)", n)
	}
	if err := ix.RemoveConversation("c1"); err != nil {
		t.Fatal(err)
	}
	if hits, _ := ix.Search("docker", 10); len(hits) != 0 {
		t.Fatalf("removed conversation still matched: %+v", hits)
	}
}
