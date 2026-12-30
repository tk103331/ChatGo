package ui

import (
	"fmt"

	cdisp "github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/llm"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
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

// contextUsageBadge renders a ring-only context gauge button in the composer
// toolbar; clicking it opens a popover with detailed token stats and a compact
// action button.
func (cw *ChatWindow) contextUsageBadge(c *mgo.Context) {
	if cw.cur == nil || cw.cfg == nil {
		return
	}
	used, limit, threshold := cw.contextUsage(cw.cur)
	if limit <= 0 {
		return
	}
	autoOn, _, _, _ := cw.compactConfig()
	pct := used * 100 / limit
	if pct < 0 {
		pct = 0
	}
	k := mcore.Tokens(c)
	d := mcore.Density(c)
	u := d.Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)

	ringColor := k.Accent
	statusText := "充足"
	statusLive := true
	if pct >= 100 {
		ringColor = k.Danger
		statusText = "已超限"
		statusLive = false
	} else if pct >= threshold {
		ringColor = k.Warning
		statusText = "接近阈值"
		statusLive = false
	}
	frac := min(max(float32(pct)/100, 0), 1)
	btnH := d.ControlHeight()
	label := fmt.Sprintf("上下文 %d%%", pct)

	b := mgo.ButtonBase(c).Size(btnH, btnH).Center().
		Radius(mtheme.ControlRadius).Background(k.Background).
		Border(mtheme.BorderWidth, k.Border).
		Label(label).Cursor(mgo.CursorPointer).Shrink(0).
		Transition(mcore.ColorFade)
	mcore.Ring(b, k.Focus, mtheme.ControlRadius)
	open := mgo.Local(b, "composer-ctx-usage", func() bool { return false })
	if b.Hovered() || *open {
		b.Background(k.SurfaceHover).BorderColor(k.Border.Mix(ringColor, 0.45))
	}
	b.Tooltip(fmt.Sprintf("上下文占用 %d%%（约 %s / %s tokens），点击查看详情", pct, formatTokenNumber(used), formatTokenNumber(limit)))
	arc := b.AnimateTo("ctx.arc", frac, mgo.Smooth)
	trackColor := k.Border
	b.Children(func() {
		drawContextRing(c, 18, 2.4, arc, trackColor, ringColor)
	})
	if b.Clicked() {
		*open = !*open
		if *open {
			sound.Play(sound.Open)
		}
	}

	kit.Popover(c, b, open, kit.PopoverOptions{
		Title: "上下文占用", Width: 292, Up: true,
	}, func() {
		remaining := max(0, limit-used)
		thrFrac := min(max(float32(threshold)/100, 0), 1)
		mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u * 2).Children(func() {
				drawContextRing(c, 36, 3.2, arc, trackColor, ringColor)
				mgo.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
						mgo.Text(c, fmt.Sprintf("%d%%", pct)).
							FontSize(mcore.FontSize(c, mtheme.H3Size)).FontWeight(600).
							TextColor(ringColor).FontFeatures("tnum").SingleLine()
						mgo.Spacer(c)
						cdisp.StatusBadge(c, statusText, statusLive)
					})
					mgo.Text(c, fmt.Sprintf("约 %s / %s tokens", formatTokenNumber(used), formatTokenNumber(limit))).
						FontSize(caption).TextColor(k.TextMuted).FontFeatures("tnum").SingleLine()
				})
			})

			// Linear progress bar with auto-compaction threshold tick.
			mgo.Box(c).FillWidth().Height(6).Radius(3).Background(k.Border.Alpha(0.65)).
				Draw(func(p *mgo.Painter, r mgo.Rect) {
					if arc > 0 {
						p.Fill(mgo.Rect{X: r.X, Y: r.Y, W: r.W * arc, H: r.H}, ringColor, 3)
					}
					if thrFrac > 0 && thrFrac < 1 {
						tx := r.X + r.W*thrFrac
						p.Fill(mgo.Rect{X: tx - 1, Y: r.Y - 1, W: 2, H: r.H + 2}, k.TextMuted.Alpha(0.75), 1)
					}
				})

			mgo.Column(c).FillWidth().Gap(u).Padding(u*1.5, u*2).
				Radius(mtheme.ControlRadius).Background(k.Background).
				Border(mtheme.BorderWidth, k.Border).Children(func() {
				ctxDetailRow(c, "剩余可用", fmt.Sprintf("约 %s tokens", formatTokenNumber(remaining)))
				msgSummary := fmt.Sprintf("%d 条", len(cw.cur.Messages))
				if cw.cur.ContextSummaryThrough > 0 {
					msgSummary = fmt.Sprintf("%d 条（前 %d 条已摘要）", len(cw.cur.Messages), cw.cur.ContextSummaryThrough)
				}
				ctxDetailRow(c, "当前消息", msgSummary)
				autoText := fmt.Sprintf("关闭（阈值 %d%%）", threshold)
				if autoOn {
					autoText = fmt.Sprintf("开启（阈值 %d%%）", threshold)
				}
				ctxDetailRow(c, "自动压缩", autoText)
			})

			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
				if kit.Button(c, "立即压缩", kit.ButtonOptions{
					Variant:  kit.Primary,
					Icon:     icons.Must("refresh-cw"),
					Disabled: len(cw.cur.Messages) == 0,
				}).Grow(1).Clicked() {
					*open = false
					cw.compactConversationNow()
				}
				if kit.Button(c, "设置", kit.ButtonOptions{
					Variant: kit.Ghost,
					Icon:    icons.Must("settings"),
				}).Clicked() {
					*open = false
					cw.openSettingsTab("context")
				}
			})
		})
	})
}

func drawContextRing(c *mgo.Context, size, stroke, arc float32, trackColor, ringColor mgo.Color) {
	mgo.Box(c).Size(size, size).Shrink(0).Draw(func(p *mgo.Painter, r mgo.Rect) {
		cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, r.W/2-stroke
		if rad < 2 {
			rad = 2
		}
		var track, fill mgo.Path
		p.StrokePath(track.Circle(cx, cy, rad), stroke, trackColor)
		if arc > 0 {
			p.Transform(mgo.Rotation(-90), cx, cy, func() {
				p.StrokePath(fill.Circle(cx, cy, rad).Trim(0, arc), stroke, ringColor)
			})
		}
	})
}

func ctxDetailRow(c *mgo.Context, label, value string) {
	k := mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(mcore.Density(c).Unit()).Children(func() {
		mgo.Text(c, label).FontSize(caption).TextColor(k.TextMuted).Shrink(0)
		mgo.Spacer(c)
		mgo.Text(c, value).FontSize(caption).FontWeight(500).TextColor(k.Text).
			FontFeatures("tnum").SingleLine().Ellipsis("…")
	})
}

func formatTokenNumber(n int) string {
	if n < 0 {
		n = 0
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
	}
	for i := rem; i < len(s); i += 3 {
		if len(out) > 0 {
			out = append(out, ',')
		}
		out = append(out, s[i:i+3]...)
	}
	return string(out)
}
