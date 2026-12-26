package llm

import (
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"

	"chatgo/pkg/models"
)

func TestProjectConversationReplaysToolCallsAndResults(t *testing.T) {
	conv := &models.Conversation{
		ID: "c1",
		Messages: []models.Message{
			{ID: "u1", Role: "user", Content: "read the file", Seq: 1},
			{
				ID: "a1", Role: "assistant", Content: "done", Seq: 2,
				Segments: []models.Segment{
					{Kind: "reasoning", Text: "thinking"},
					{Kind: "text", Text: "let me look"},
					{Kind: "tool", ToolCall: &models.ToolCall{ID: "call_1", Name: "filesystem", Arguments: `{"path":"a.txt"}`, Result: "hello"}},
					{Kind: "text", Text: "the file says hello"},
				},
			},
			{ID: "u2", Role: "user", Content: "thanks", Seq: 3},
		},
	}
	got := ProjectConversation(conv, len(conv.Messages), ProjectOptions{ToolOutputMaxChars: 4000, KeepRecentTurns: 2})
	if len(got) != 5 {
		t.Fatalf("want 5 messages, got %d: %#v", len(got), got)
	}
	if got[0].Role != "user" || got[0].Content != "read the file" {
		t.Fatalf("user message wrong: %#v", got[0])
	}
	if got[1].Role != "assistant" || got[1].Content != "let me look" || len(got[1].ToolCalls) != 1 {
		t.Fatalf("assistant tool call wrong: %#v", got[1])
	}
	if got[1].ToolCalls[0].ID != "call_1" || got[1].ToolCalls[0].Function.Name != "filesystem" {
		t.Fatalf("tool call wrong: %#v", got[1].ToolCalls[0])
	}
	if got[2].Role != "tool" || got[2].ToolCallID != "call_1" || got[2].Content != "hello" {
		t.Fatalf("tool result wrong: %#v", got[2])
	}
	if got[3].Role != "assistant" || got[3].Content != "the file says hello" {
		t.Fatalf("final assistant text wrong: %#v", got[3])
	}
	if got[4].Role != "user" || got[4].Content != "thanks" {
		t.Fatalf("last user wrong: %#v", got[4])
	}
}

func TestProjectConversationLegacyToolCalls(t *testing.T) {
	conv := &models.Conversation{Messages: []models.Message{
		{ID: "u1", Role: "user", Content: "hi", Seq: 1},
		{ID: "a1", Role: "assistant", Content: "answer", Seq: 2, ToolCalls: []models.ToolCall{
			{ID: "t1", Name: "cmd", Arguments: `{"command":"ls"}`, Result: "a.txt", Error: "warn"},
		}},
	}}
	got := ProjectConversation(conv, 2, ProjectOptions{ToolOutputMaxChars: 4000, KeepRecentTurns: 2})
	if len(got) != 4 {
		t.Fatalf("want user, assistant call, tool result, final answer; got %d: %#v", len(got), got)
	}
	if got[1].Role != "assistant" || len(got[1].ToolCalls) != 1 {
		t.Fatalf("tool call missing: %#v", got[1])
	}
	if got[2].Role != "tool" || !strings.Contains(got[2].Content, "a.txt") || !strings.Contains(got[2].Content, "warn") {
		t.Fatalf("tool result wrong: %#v", got[2])
	}
	if got[3].Role != "assistant" || got[3].Content != "answer" {
		t.Fatalf("final answer wrong: %#v", got[3])
	}
}

func TestClearOldToolOutputsKeepsRecentTurns(t *testing.T) {
	large := strings.Repeat("x", 1000)
	msgs := []ChatMessage{
		{Role: "user", Content: "turn 1"},
		{Role: "assistant", ToolCalls: []schema.ToolCall{{ID: "1", Function: schema.FunctionCall{Name: "t"}}}},
		{Role: "tool", ToolCallID: "1", Content: large},
		{Role: "user", Content: "turn 2"},
		{Role: "tool", ToolCallID: "2", Content: large},
		{Role: "user", Content: "turn 3"},
		{Role: "tool", ToolCallID: "3", Content: large},
	}
	got := ClearOldToolOutputs(msgs, 2, 100)
	if got[2].Content == large || !strings.Contains(got[2].Content, "已清理") {
		t.Fatalf("old tool output not cleared: %.80s", got[2].Content)
	}
	if got[4].Content != large {
		t.Fatalf("tool output from a kept recent turn should stay intact")
	}
	if got[6].Content != large {
		t.Fatalf("recent tool output should stay intact")
	}
}

func TestSummaryInputAndProjectionSummary(t *testing.T) {
	conv := &models.Conversation{}
	for i := 0; i < 5; i++ {
		u := conv.NewHumanMessage("u"+string(rune('0'+i)), "question "+string(rune('0'+i)), time.Now())
		a := conv.NewAgentMessage("a"+string(rune('0'+i)), "", "", time.Now())
		a.Content = "answer " + string(rune('0'+i))
		conv.Messages = append(conv.Messages, u, a)
	}
	input, ok := SummaryInput(conv, len(conv.Messages), 2)
	if !ok || len(input.Older) == 0 {
		t.Fatalf("expected older messages, ok=%v", ok)
	}
	if input.ThroughSeq != 6 || input.LastID != "a2" {
		t.Fatalf("cutoff wrong: %+v", input)
	}
	conv.ContextSummary = "summary"
	conv.ContextSummaryThrough = input.ThroughSeq
	conv.ContextSummaryLastID = input.LastID
	conv.ContextSummaryUpdatedAt = time.Now().Unix()
	got := ProjectConversation(conv, len(conv.Messages), DefaultProjectOptions())
	if len(got) == 0 || !strings.Contains(got[0].Content, "summary") {
		t.Fatalf("summary not injected: %#v", got)
	}
	if got[1].Content != "question 3" {
		t.Fatalf("should start from messages after cutoff, got %q", got[1].Content)
	}

	// Regenerating an earlier turn removes the message the summary ended at;
	// the stale summary must be ignored.
	conv.Messages = conv.Messages[:3]
	stale := ProjectConversation(conv, len(conv.Messages), DefaultProjectOptions())
	for _, m := range stale {
		if strings.Contains(m.Content, "summary") {
			t.Fatalf("stale summary must not be used: %#v", stale)
		}
	}
}

func TestNeedCompactionAndEstimate(t *testing.T) {
	if EstimateTextTokens("") != 0 {
		t.Fatal("empty text should be 0 tokens")
	}
	if EstimateTextTokens(strings.Repeat("a", 400)) < 99 {
		t.Fatal("ascii estimate too low")
	}
	if EstimateTextTokens(strings.Repeat("中", 100)) < 70 {
		t.Fatal("cjk estimate too low")
	}
	msgs := []ChatMessage{{Role: "user", Content: strings.Repeat("x", 4000)}}
	if !NeedCompaction(msgs, 1000, 80) {
		t.Fatal("expected compaction needed")
	}
	if NeedCompaction(msgs, 100000, 80) {
		t.Fatal("unexpected compaction needed")
	}
	sys, user := BuildCompactionRequest(msgs)
	if sys == "" || !strings.Contains(user, "xxxx") {
		t.Fatal("compaction request missing content")
	}
}
