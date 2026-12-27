package llm

import (
	"strings"
	"testing"
	"time"

	"chatgo/pkg/models"
)

func benchConversation(turns int) *models.Conversation {
	conv := &models.Conversation{ID: "bench"}
	now := time.Now()
	for i := 0; i < turns; i++ {
		u := conv.NewHumanMessage("u", strings.Repeat("question ", 40), now)
		a := conv.NewAgentMessage("a", "", "", now)
		a.Content = strings.Repeat("answer ", 60)
		a.Segments = []models.Segment{
			{Kind: "text", Text: a.Content},
			{Kind: "tool", ToolCall: &models.ToolCall{ID: "c", Name: "filesystem", Arguments: `{"path":"a.txt"}`, Result: strings.Repeat("tool output ", 80)}},
		}
		conv.Messages = append(conv.Messages, u, a)
	}
	return conv
}

func BenchmarkProjectConversation200(b *testing.B) {
	conv := benchConversation(100)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		msgs := ProjectConversation(conv, len(conv.Messages), DefaultProjectOptions())
		if len(msgs) == 0 {
			b.Fatal("empty")
		}
	}
}

func BenchmarkEstimateTokens200(b *testing.B) {
	conv := benchConversation(100)
	msgs := ProjectConversation(conv, len(conv.Messages), DefaultProjectOptions())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EstimateMessagesTokens(msgs)
	}
}

func BenchmarkSummaryInput200(b *testing.B) {
	conv := benchConversation(100)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = SummaryInput(conv, len(conv.Messages), 4)
	}
}
