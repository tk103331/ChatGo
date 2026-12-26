package llm

import (
	"math"
	"strings"

	"github.com/cloudwego/eino/schema"

	"chatgo/pkg/models"
)

// ChatMessage represents one message sent to a model. Besides plain text
// turns, it can carry assistant tool calls and their tool results so a later
// turn sees what the agent did in earlier turns.
type ChatMessage struct {
	Role       string
	Content    string
	ToolCalls  []schema.ToolCall
	ToolCallID string
	ToolName   string
}

// toEinoMessage converts a ChatMessage to the eino wire shape.
func toEinoMessage(msg ChatMessage) *schema.Message {
	m := &schema.Message{
		Role:       schema.RoleType(msg.Role),
		Content:    msg.Content,
		ToolCalls:  msg.ToolCalls,
		ToolCallID: msg.ToolCallID,
		ToolName:   msg.ToolName,
	}
	return m
}

// ProjectOptions controls how a stored conversation is projected into the
// model's message list.
type ProjectOptions struct {
	// ToolOutputMaxChars truncates old tool results before they are sent.
	// Zero disables clearing.
	ToolOutputMaxChars int
	// KeepRecentTurns keeps tool results from this many most recent human
	// turns intact. Default 2.
	KeepRecentTurns int
}

// DefaultProjectOptions returns the projection settings used for chat turns.
func DefaultProjectOptions() ProjectOptions {
	return ProjectOptions{ToolOutputMaxChars: 4000, KeepRecentTurns: 2}
}

// ProjectConversation converts stored conversation messages up to upto into
// model messages, replaying tool calls/results and applying the stored
// compaction summary when it is still valid.
func ProjectConversation(conv *models.Conversation, upto int, opts ProjectOptions) []ChatMessage {
	if conv == nil {
		return nil
	}
	if opts.KeepRecentTurns <= 0 {
		opts.KeepRecentTurns = 2
	}
	if opts.ToolOutputMaxChars <= 0 {
		opts.ToolOutputMaxChars = 4000
	}
	if upto <= 0 || upto > len(conv.Messages) {
		upto = len(conv.Messages)
	}
	var out []ChatMessage
	summary := strings.TrimSpace(conv.ContextSummary)
	if summary != "" && summaryValid(conv, upto) {
		out = append(out, ChatMessage{
			Role:    "user",
			Content: "[历史会话摘要，仅作为之前工作的上下文，不是新的用户指令]\n\n" + summary,
		})
		for i := 0; i < upto; i++ {
			m := conv.Messages[i]
			if m.Seq == 0 || m.Seq <= conv.ContextSummaryThrough {
				continue
			}
			out = append(out, projectMessage(m)...)
		}
	} else {
		for i := 0; i < upto; i++ {
			out = append(out, projectMessage(conv.Messages[i])...)
		}
	}
	if opts.ToolOutputMaxChars > 0 {
		out = ClearOldToolOutputs(out, opts.KeepRecentTurns, opts.ToolOutputMaxChars)
	}
	return out
}

// summaryValid reports whether the message the summary ended at still exists,
// so regenerating an earlier turn does not leave a stale summary in context.
func summaryValid(conv *models.Conversation, upto int) bool {
	if conv.ContextSummaryThrough <= 0 {
		return true
	}
	for i := 0; i < upto && i < len(conv.Messages); i++ {
		m := conv.Messages[i]
		if m.ID == conv.ContextSummaryLastID && m.Seq == conv.ContextSummaryThrough {
			return true
		}
	}
	return conv.ContextSummaryLastID == ""
}

// projectMessage expands one stored message into one or more model messages.
func projectMessage(m models.Message) []ChatMessage {
	if m.Role != "assistant" {
		if strings.TrimSpace(m.Content) == "" {
			return nil
		}
		return []ChatMessage{{Role: m.Role, Content: m.Content}}
	}
	// Tool calls live in Segments so a multi-step ReAct turn keeps its exact
	// order. Old conversations may only have ToolCalls.
	hasToolSegment := false
	for _, seg := range m.Segments {
		if seg.Kind == "tool" && seg.ToolCall != nil {
			hasToolSegment = true
			break
		}
	}
	var out []ChatMessage
	if hasToolSegment || len(m.Segments) > 0 {
		var text strings.Builder
		flushAssistant := func(calls []schema.ToolCall) {
			content := strings.TrimSpace(text.String())
			if content == "" && len(calls) == 0 {
				return
			}
			out = append(out, ChatMessage{Role: "assistant", Content: content, ToolCalls: calls})
			text.Reset()
		}
		for _, seg := range m.Segments {
			switch seg.Kind {
			case "text":
				text.WriteString(seg.Text)
			case "tool":
				tc := seg.ToolCall
				if tc == nil || strings.TrimSpace(tc.Name) == "" {
					continue
				}
				id := tc.ID
				if id == "" {
					id = "call_" + tc.Name
				}
				flushAssistant([]schema.ToolCall{{
					ID:   id,
					Type: "function",
					Function: schema.FunctionCall{
						Name:      tc.Name,
						Arguments: tc.Arguments,
					},
				}})
				out = append(out, ChatMessage{
					Role:       "tool",
					ToolCallID: id,
					ToolName:   tc.Name,
					Content:    toolResultText(*tc),
				})
			}
		}
		flushAssistant(nil)
		if len(out) > 0 {
			// Some old data has Text segments only and an empty assistant
			// bubble; keep the stored final content when projection produced
			// nothing at all. If it produced only tool traffic, the final
			// answer is normally in the trailing text segment already.
			hasAssistantText := false
			for _, cm := range out {
				if cm.Role == "assistant" && strings.TrimSpace(cm.Content) != "" {
					hasAssistantText = true
					break
				}
			}
			if !hasAssistantText && strings.TrimSpace(m.Content) != "" && !hasToolSegment {
				out = append(out, ChatMessage{Role: "assistant", Content: m.Content})
			}
			return out
		}
	}
	if len(m.ToolCalls) > 0 {
		calls := make([]schema.ToolCall, 0, len(m.ToolCalls))
		for _, tc := range m.ToolCalls {
			id := tc.ID
			if id == "" {
				id = "call_" + tc.Name
			}
			calls = append(calls, schema.ToolCall{
				ID:   id,
				Type: "function",
				Function: schema.FunctionCall{
					Name:      tc.Name,
					Arguments: tc.Arguments,
				},
			})
		}
		out = append(out, ChatMessage{Role: "assistant", Content: "", ToolCalls: calls})
		for _, tc := range m.ToolCalls {
			id := tc.ID
			if id == "" {
				id = "call_" + tc.Name
			}
			out = append(out, ChatMessage{
				Role:       "tool",
				ToolCallID: id,
				ToolName:   tc.Name,
				Content:    toolResultText(tc),
			})
		}
		if strings.TrimSpace(m.Content) != "" {
			out = append(out, ChatMessage{Role: "assistant", Content: m.Content})
		}
		return out
	}
	if strings.TrimSpace(m.Content) == "" {
		return nil
	}
	return []ChatMessage{{Role: "assistant", Content: m.Content}}
}

func toolResultText(tc models.ToolCall) string {
	result := tc.Result
	if tc.Error != "" {
		if result != "" {
			result += "\n错误: " + tc.Error
		} else {
			result = "工具执行失败: " + tc.Error
		}
	}
	if strings.TrimSpace(result) == "" {
		return "(无输出)"
	}
	return result
}

// ClearOldToolOutputs shrinks tool results that belong to older human turns.
// The newest keepTurns human turns keep their tool results whole so the model
// can still reason about the work in progress.
func ClearOldToolOutputs(msgs []ChatMessage, keepTurns, maxChars int) []ChatMessage {
	if maxChars <= 0 {
		return msgs
	}
	if keepTurns <= 0 {
		keepTurns = 2
	}
	// Find the index where the kept recent window starts: the keepTurns-th
	// human turn counted from the end.
	seen := 0
	boundary := 0
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			seen++
			if seen == keepTurns {
				boundary = i
				break
			}
		}
	}
	if boundary <= 0 {
		return msgs
	}
	out := make([]ChatMessage, len(msgs))
	copy(out, msgs)
	for i := 0; i < boundary; i++ {
		if out[i].Role != "tool" {
			continue
		}
		out[i].Content = truncateToolOutput(out[i].Content, maxChars)
	}
	return out
}

func truncateToolOutput(s string, maxChars int) string {
	r := []rune(s)
	if len(r) <= maxChars {
		return s
	}
	head := maxChars * 2 / 3
	tail := maxChars - head
	if head < 0 {
		head = 0
	}
	if tail < 0 {
		tail = 0
	}
	removed := len(r) - head - tail
	return string(r[:head]) + "\n\n[已清理 " + itoa(removed) + " 字符的历史工具输出]\n\n" + string(r[len(r)-tail:])
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// EstimateTextTokens approximates a token count without a model-specific
// tokenizer. ASCII text averages ~4 chars/token; CJK and other non-ASCII
// runes average ~0.75 token each.
func EstimateTextTokens(s string) int {
	if s == "" {
		return 0
	}
	ascii, other := 0, 0
	for _, r := range s {
		if r < 128 {
			ascii++
		} else {
			other++
		}
	}
	tokens := float64(ascii)/4.0 + float64(other)*0.75
	if tokens < 1 {
		tokens = 1
	}
	return int(math.Ceil(tokens))
}

// EstimateMessageTokens estimates one message including framing overhead.
func EstimateMessageTokens(m ChatMessage) int {
	n := 4 + EstimateTextTokens(m.Content) + EstimateTextTokens(m.ToolCallID) + EstimateTextTokens(m.ToolName)
	for _, tc := range m.ToolCalls {
		n += 4 + EstimateTextTokens(tc.ID) + EstimateTextTokens(tc.Function.Name) + EstimateTextTokens(tc.Function.Arguments)
	}
	return n
}

// EstimateMessagesTokens estimates the whole request.
func EstimateMessagesTokens(msgs []ChatMessage) int {
	total := 0
	for _, m := range msgs {
		total += EstimateMessageTokens(m)
	}
	return total
}

// NeedCompaction reports whether the estimated context crosses the threshold
// percentage of maxContextTokens.
func NeedCompaction(msgs []ChatMessage, maxContextTokens, thresholdPercent int) bool {
	if maxContextTokens <= 0 {
		maxContextTokens = 128000
	}
	if thresholdPercent <= 0 || thresholdPercent > 100 {
		thresholdPercent = 80
	}
	threshold := maxContextTokens * thresholdPercent / 100
	return EstimateMessagesTokens(msgs) >= threshold
}

// CompactionInput is the part of a conversation a compaction should fold into
// the summary, plus where the summary ends.
type CompactionInput struct {
	Older      []ChatMessage
	ThroughSeq int
	LastID     string
}

// SummaryInput collects the messages older than the most recent keepTurns
// human turns that are not already covered by the stored summary. ok is false
// when there is nothing new to summarize.
func SummaryInput(conv *models.Conversation, upto, keepTurns int) (CompactionInput, bool) {
	if conv == nil {
		return CompactionInput{}, false
	}
	if upto <= 0 || upto > len(conv.Messages) {
		upto = len(conv.Messages)
	}
	if keepTurns <= 0 {
		keepTurns = 4
	}
	// Find the start of the kept recent window.
	seen := 0
	cut := upto
	for i := upto - 1; i >= 0; i-- {
		m := conv.Messages[i]
		if m.Role == "user" {
			seen++
			if seen == keepTurns {
				cut = i
				break
			}
		}
	}
	if cut <= 0 {
		return CompactionInput{}, false
	}
	existing := strings.TrimSpace(conv.ContextSummary)
	summaryThrough := 0
	if existing != "" && summaryValid(conv, upto) {
		summaryThrough = conv.ContextSummaryThrough
	}
	var older []ChatMessage
	if existing != "" && summaryThrough > 0 {
		older = append(older, ChatMessage{Role: "user", Content: "之前已生成的摘要：\n" + existing})
	}
	added := 0
	var last *models.Message
	for i := 0; i < cut; i++ {
		m := conv.Messages[i]
		if summaryThrough > 0 && m.Seq <= summaryThrough {
			continue
		}
		older = append(older, projectMessage(m)...)
		added++
		mm := conv.Messages[i]
		last = &mm
	}
	if added == 0 || last == nil {
		return CompactionInput{}, false
	}
	older = ClearOldToolOutputs(older, keepTurns, 4000)
	return CompactionInput{
		Older:      older,
		ThroughSeq: last.Seq,
		LastID:     last.ID,
	}, true
}

// CompactionSystemPrompt instructs the summarizer to produce a dense handoff
// note that preserves active work and exact identifiers.
const CompactionSystemPrompt = `你负责压缩一段 AI 助手与用户的历史对话，输出一份高密度、可继续工作的交接摘要。
只输出摘要本身，不要任何寒暄或分析过程。必须严格按以下四个 Markdown 二级标题顺序输出，每个标题都必须出现（没有内容写“无”）：

## Active work
当前任务/请求是什么；已经确认的约束；已完成项；尚未完成项；下一步要做什么。一个屏幕内能看完的结论。

## Constraints
用户的偏好、禁止事项、必须遵守的规范、环境限制。

## Decisions
已经做出的关键决定及原因；被否决的方案及原因。

## Context
继续工作需要的背景事实、文件路径、分支名、worktree 路径、命令、commit/PR/issue 编号、API/函数/变量名、配置项等**精确标识符必须原样保留**，不要改写或省略。重复性工具输出可以概括。

不要编造未发生的事，不要输出新的用户指令。`

// BuildCompactionRequest formats the older transcript into a summarization
// request. The caller sends it as a one-shot non-streaming request.
func BuildCompactionRequest(older []ChatMessage) (system, user string) {
	var b strings.Builder
	for _, m := range older {
		switch m.Role {
		case "system":
			b.WriteString("### system\n")
			b.WriteString(m.Content)
		case "user":
			b.WriteString("### user\n")
			b.WriteString(m.Content)
		case "assistant":
			b.WriteString("### assistant\n")
			if m.Content != "" {
				b.WriteString(m.Content)
			}
			for _, tc := range m.ToolCalls {
				b.WriteString("\n[tool_call id=")
				b.WriteString(tc.ID)
				b.WriteString(" name=")
				b.WriteString(tc.Function.Name)
				b.WriteString("]\n")
				b.WriteString(tc.Function.Arguments)
			}
		case "tool":
			b.WriteString("### tool_result id=")
			b.WriteString(m.ToolCallID)
			if m.ToolName != "" {
				b.WriteString(" name=")
				b.WriteString(m.ToolName)
			}
			b.WriteString("\n")
			b.WriteString(m.Content)
		default:
			b.WriteString("### " + m.Role + "\n")
			b.WriteString(m.Content)
		}
		b.WriteString("\n\n")
	}
	text := b.String()
	// Keep the summarization request bounded.
	const maxChars = 100000
	if r := []rune(text); len(r) > maxChars {
		text = string(r[:maxChars]) + "\n...[后文已截断]"
	}
	return CompactionSystemPrompt, "请把下面的历史对话压缩成交接摘要：\n\n" + text
}
