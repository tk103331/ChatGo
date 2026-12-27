package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	"chatgo/internal/llm"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/pkg/models"
)

// snapshotConversation copies the conversation fields compaction needs so a
// background summarization never races the UI goroutine mutating conv.
func snapshotConversation(conv *models.Conversation, upto int) models.Conversation {
	snap := *conv
	if upto < 0 || upto > len(conv.Messages) {
		upto = len(conv.Messages)
	}
	snap.Messages = append([]models.Message(nil), conv.Messages[:upto]...)
	snap.Turns = nil
	return snap
}

// contextWindowFor resolves the token window used for compaction thresholds,
// preferring provider override, then model capability table, then fallback.
func (cw *ChatWindow) contextWindowFor(providerName, modelName string) int {
	if cw.cfg != nil {
		if info := cw.modelCapability(providerName, modelName); info.ContextWindow > 0 {
			return info.ContextWindow
		}
		if p, ok := cw.findProvider(providerName); ok && p.ContextWindow > 0 {
			return p.ContextWindow
		}
		return cw.cfg.Context.MaxContextTokens
	}
	return 128000
}

// compactConfig returns the effective compaction settings with defaults.
func (cw *ChatWindow) compactConfig() (auto bool, threshold, keepTurns, maxTokens int) {
	auto = true
	threshold = 80
	keepTurns = 4
	maxTokens = 128000
	if cw.cfg != nil {
		c := cw.cfg.Context
		auto = c.AutoCompactEnabled()
		if c.Threshold > 0 && c.Threshold <= 100 {
			threshold = c.Threshold
		}
		if c.KeepRecentTurns > 0 {
			keepTurns = c.KeepRecentTurns
		}
		if c.MaxContextTokens > 0 {
			maxTokens = c.MaxContextTokens
		}
	}
	return
}

// summarizeOlder runs one summarization request over the messages older than
// the kept recent window and returns the summary plus where it ends.
func (cw *ChatWindow) summarizeOlder(ctx context.Context, conv *models.Conversation, upto int) (summary string, input llm.CompactionInput, ok bool, err error) {
	_, _, keepTurns, _ := cw.compactConfig()
	input, ok = llm.SummaryInput(conv, upto, keepTurns)
	if !ok {
		return "", input, false, nil
	}
	active := strings.TrimSpace(conv.ActiveWork)
	if active == "" {
		active = buildActiveWork(conv, nil)
	}
	system, user := llm.BuildCompactionRequestWithActive(input.Older, active)
	chatCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	resp, err := cw.auxChat(chatCtx, "compaction", conv, []llm.ChatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	})
	if err != nil {
		return "", input, true, err
	}
	if resp == nil || strings.TrimSpace(resp.Content) == "" {
		return "", input, true, errors.New("摘要模型返回空内容")
	}
	summary = strings.TrimSpace(resp.Content)
	summary = llm.EnsureSummarySections(summary)
	summary = llm.EnsureActiveWork(summary, active)
	summary = llm.EnsureIdentifiers(summary, llm.ExtractIdentifiers(input.Older))
	return summary, input, true, nil
}

// buildActiveWork renders the persisted "current work" block from the latest
// user request and the conversation's plan/todo list.
func buildActiveWork(conv *models.Conversation, userText *string) string {
	if conv == nil {
		return ""
	}
	current := ""
	if userText != nil {
		current = strings.TrimSpace(*userText)
	}
	if current == "" {
		for i := len(conv.Messages) - 1; i >= 0; i-- {
			if conv.Messages[i].IsHuman() {
				current = strings.TrimSpace(conv.Messages[i].Content)
				break
			}
		}
	}
	var done, open []string
	for _, e := range conv.Plan {
		line := e.Content
		if e.Priority != "" && e.Priority != "low" {
			line += "（" + e.Priority + "）"
		}
		switch e.Status {
		case models.PlanCompleted:
			done = append(done, line)
		case models.PlanInProgress:
			open = append([]string{"进行中：" + line}, open...)
		default:
			open = append(open, line)
		}
	}
	var b strings.Builder
	b.WriteString("## Active work\n")
	if current != "" {
		b.WriteString("当前任务：" + current + "\n")
	}
	if len(done) > 0 {
		b.WriteString("已完成：\n")
		for _, d := range done {
			b.WriteString("- " + d + "\n")
		}
	}
	if len(open) > 0 {
		b.WriteString("未完成：\n")
		for _, o := range open {
			b.WriteString("- " + o + "\n")
		}
	}
	if len(open) == 0 && len(done) == 0 {
		b.WriteString("下一步：继续处理当前任务并核实结果。\n")
	}
	return strings.TrimSpace(b.String())
}

// refreshActiveWork persists the current task block on the conversation.
func (cw *ChatWindow) refreshActiveWork(conv *models.Conversation, userText string) {
	if conv == nil {
		return
	}
	text := userText
	conv.ActiveWork = buildActiveWork(conv, &text)
}

// applySummaryToConv updates the conversation's compaction state.
func applySummaryToConv(conv *models.Conversation, summary string, input llm.CompactionInput) {
	now := time.Now().Unix()
	if strings.TrimSpace(conv.ContextSummary) != "" && conv.ContextSummary != summary {
		conv.ContextSummaryArchive = append(conv.ContextSummaryArchive, models.SummaryArchiveEntry{
			Summary: conv.ContextSummary, Through: conv.ContextSummaryThrough,
			LastID: conv.ContextSummaryLastID, CreatedAt: conv.ContextSummaryUpdatedAt,
		})
		const maxArchive = 10
		if len(conv.ContextSummaryArchive) > maxArchive {
			conv.ContextSummaryArchive = conv.ContextSummaryArchive[len(conv.ContextSummaryArchive)-maxArchive:]
		}
	}
	conv.ContextSummary = summary
	conv.ContextSummaryThrough = input.ThroughSeq
	conv.ContextSummaryLastID = input.LastID
	conv.ContextSummaryUpdatedAt = now
}

// autoCompactTurn checks whether msgs exceed the context threshold and, if so,
// summarizes older messages before the turn is sent. It returns the messages
// to use for the request and whether compaction happened.
func (cw *ChatWindow) autoCompactTurn(ctx context.Context, conv *models.Conversation, snap models.Conversation, upto int, msgs []llm.ChatMessage) ([]llm.ChatMessage, bool) {
	auto, threshold, _, maxTokens := cw.compactConfig()
	if !auto {
		return msgs, false
	}
	maxTokens = cw.contextWindowFor(turnProvider(&snap), turnModel(&snap))
	if !llm.NeedCompaction(msgs, maxTokens, threshold) {
		return msgs, false
	}
	summary, input, ok, err := cw.summarizeOlder(ctx, &snap, upto)
	if err != nil || !ok {
		return msgs, false
	}
	applySummaryToConv(&snap, summary, input)
	projected := llm.ProjectConversation(&snap, upto, llm.DefaultProjectOptions())
	// Keep the leading system prompt(s) from the original request.
	var sys []llm.ChatMessage
	for _, m := range msgs {
		if m.Role == "system" {
			sys = append(sys, m)
			continue
		}
		break
	}
	next := append(sys, projected...)
	if llm.EstimateMessagesTokens(next) >= llm.EstimateMessagesTokens(msgs) {
		return msgs, false
	}
	cw.postMain(func() {
		applySummaryToConv(conv, summary, input)
		if cw.convManager != nil {
			_ = cw.convManager.SaveConversation(conv)
		}
		cw.emit("context.compacted", map[string]any{
			"conversationId": conv.ID, "throughSeq": input.ThroughSeq,
		})
		cw.toast("已自动压缩历史上下文", mcore.SeverityInfo)
		cw.invalidate()
	})
	return next, true
}

// compactConversationNow is the manual /compact command. It runs in the
// background and reports the result with a toast.
func (cw *ChatWindow) compactConversationNow() {
	if cw.streamingCur() || cw.cur == nil {
		return
	}
	conv := cw.cur
	snap := snapshotConversation(conv, len(conv.Messages))
	go func() {
		summary, input, ok, err := cw.summarizeOlder(context.Background(), &snap, len(snap.Messages))
		cw.postMain(func() {
			if err != nil {
				cw.toast("压缩失败："+err.Error(), mcore.SeverityWarning)
				return
			}
			if !ok {
				cw.toast("没有可压缩的历史消息", mcore.SeverityInfo)
				return
			}
			applySummaryToConv(conv, summary, input)
			if cw.convManager != nil {
				_ = cw.convManager.SaveConversation(conv)
			}
			cw.emit("context.compacted", map[string]any{
				"conversationId": conv.ID, "throughSeq": input.ThroughSeq,
			})
			cw.toast("已压缩历史上下文", mcore.SeveritySuccess)
			cw.invalidate()
		})
	}()
}
