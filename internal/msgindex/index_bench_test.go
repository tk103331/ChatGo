package msgindex

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chatgo/pkg/models"
)

func BenchmarkIndexConversation100(b *testing.B) {
	ix, err := Open(filepath.Join(b.TempDir(), "messages.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer ix.Close()
	conv := &models.Conversation{ID: "bench", Title: "benchmark"}
	now := time.Now()
	for i := 0; i < 100; i++ {
		conv.Messages = append(conv.Messages,
			models.Message{ID: "m", Role: "user", Content: "如何在生产环境部署服务 " + strings.Repeat("word ", 20), Timestamp: now},
			models.Message{ID: "a", Role: "assistant", Content: "使用 kubernetes 滚动更新，注意健康检查 " + strings.Repeat("word ", 30), Timestamp: now},
		)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ix.IndexConversation(conv); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearchIndex(b *testing.B) {
	ix, err := Open(filepath.Join(b.TempDir(), "messages.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer ix.Close()
	for c := 0; c < 50; c++ {
		conv := &models.Conversation{ID: "c" + string(rune('a'+c%26)) + string(rune('a'+c/26)), Title: "部署手册"}
		for i := 0; i < 20; i++ {
			conv.Messages = append(conv.Messages, models.Message{ID: "m", Role: "user", Content: "kubernetes 部署 服务 配置 " + strings.Repeat("x", 50)})
		}
		_ = ix.IndexConversation(conv)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ix.Search("kubernetes", 20)
	}
}
