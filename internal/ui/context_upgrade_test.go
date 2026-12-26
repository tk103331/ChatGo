package ui

import (
	"strings"
	"testing"
	"time"

	"chatgo/internal/llm"
	"chatgo/pkg/models"
)

func TestActiveWorkAndSummaryArchive(t *testing.T) {
	conv := &models.Conversation{ID: "c1"}
	conv.Plan = []models.PlanEntry{
		{Content: "写测试", Status: models.PlanInProgress},
		{Content: "改代码", Status: models.PlanCompleted},
		{Content: "开 PR", Status: models.PlanPending},
	}
	aw := buildActiveWork(conv, strPtr("修复登录"))
	if !strings.Contains(aw, "修复登录") || !strings.Contains(aw, "进行中：写测试") || !strings.Contains(aw, "改代码") || !strings.Contains(aw, "开 PR") {
		t.Fatalf("active work = %s", aw)
	}
	conv.ContextSummary = "old summary"
	conv.ContextSummaryThrough = 4
	conv.ContextSummaryLastID = "m4"
	applySummaryToConv(conv, "new summary", llm.CompactionInput{ThroughSeq: 8, LastID: "m8"})
	if conv.ContextSummary != "new summary" || len(conv.ContextSummaryArchive) != 1 || conv.ContextSummaryArchive[0].Summary != "old summary" {
		t.Fatalf("archive failed: %+v", conv)
	}
	// Archive is bounded.
	for i := 0; i < 15; i++ {
		applySummaryToConv(conv, "s"+string(rune('a'+i)), llm.CompactionInput{ThroughSeq: 10 + i, LastID: "m"})
	}
	if len(conv.ContextSummaryArchive) > 10 {
		t.Fatalf("archive not bounded: %d", len(conv.ContextSummaryArchive))
	}
}

func TestContextUsageEstimate(t *testing.T) {
	cw := testWindow()
	cw.cfg.Context.Ensure()
	conv := &models.Conversation{ID: "c1", Provider: "OpenAI", Model: "gpt-4"}
	conv.Messages = append(conv.Messages, conv.NewHumanMessage("u1", strings.Repeat("hello ", 100), time.Now()))
	used, limit, threshold := cw.contextUsage(conv)
	if used <= 0 || limit <= 0 || threshold == 0 {
		t.Fatalf("usage = %d/%d threshold=%d", used, limit, threshold)
	}
	// Memoized result matches.
	used2, _, _ := cw.contextUsage(conv)
	if used2 != used {
		t.Fatalf("memo mismatch: %d vs %d", used2, used)
	}
}

func strPtr(s string) *string { return &s }
