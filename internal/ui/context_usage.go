package ui

import (
	"fmt"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/llm"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/pkg/models"
)

type ctxUsageMemo struct {
	key   string
	used  int
	limit int
	thr   int
}

// contextUsage estimates the active conversation's context usage against the
// model window, using the same projection the model receives. Results are
// memoized by message count, summary state and model.
func (cw *ChatWindow) contextUsage(conv *models.Conversation) (used, limit, thresholdPct int) {
	if conv == nil {
		return 0, 0, 80
	}
	_, threshold, _, _ := cw.compactConfig()
	provider, model := turnProvider(conv), turnModel(conv)
	key := fmt.Sprintf("%s|%s|%s|%d|%d|%d|%d", conv.ID, provider, model,
		len(conv.Messages), conv.ContextSummaryThrough, conv.ContextSummaryUpdatedAt, threshold)
	if cw.ctxUsageCache != nil {
		if m, ok := cw.ctxUsageCache[conv.ID]; ok && m.key == key {
			return m.used, m.limit, m.thr
		}
	}
	msgs := buildMessages(conv, len(conv.Messages))
	tokens := llm.EstimateMessagesTokens(msgs)
	if cw.systemPrompt != "" {
		tokens += llm.EstimateTextTokens(cw.systemPrompt)
	}
	if skills := cw.skillPrompt(); skills != "" {
		tokens += llm.EstimateTextTokens(skills)
	}
	limit = cw.contextWindowFor(provider, model)
	if cw.ctxUsageCache == nil {
		cw.ctxUsageCache = map[string]ctxUsageMemo{}
	}
	cw.ctxUsageCache[conv.ID] = ctxUsageMemo{key: key, used: tokens, limit: limit, thr: threshold}
	return tokens, limit, threshold
}

// contextUsageBadge shows a compact token usage indicator in the composer
// toolbar, colored when approaching the compaction threshold; clicking it
// runs /compact.
func (cw *ChatWindow) contextUsageBadge(c *mgo.Context) {
	if cw.cur == nil || cw.cfg == nil {
		return
	}
	used, limit, threshold := cw.contextUsage(cw.cur)
	if limit <= 0 {
		return
	}
	pct := used * 100 / limit
	if pct < 0 {
		pct = 0
	}
	k := mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	color := k.TextMuted
	if pct >= 100 {
		color = k.Danger
	} else if pct >= threshold {
		color = k.Warning
	}
	label := fmt.Sprintf("上下文 %d%%", pct)
	b := mgo.ButtonBase(c).Padding(0, 4).Radius(mtheme.ControlRadius).Label(label).Shrink(0)
	b.Tooltip(fmt.Sprintf("约 %d / %d tokens（压缩阈值 %d%%），点击立即压缩", used, limit, threshold))
	b.Children(func() { mgo.Text(c, label).FontSize(caption).TextColor(color).SingleLine() })
	if b.Clicked() {
		cw.compactConversationNow()
	}
}
