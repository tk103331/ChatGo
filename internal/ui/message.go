package ui

import (
	"fmt"
	"strings"
	"time"

	cfdbk "github.com/ELY-Open-Source/CrychicUI/feedback"
	cmotion "github.com/ELY-Open-Source/CrychicUI/motion"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/snapshot"
	"chatgo/internal/ui/assets"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"

	"chatgo/pkg/models"
)

// messageRow renders one message as a flat, frameless row - the same
// immersive layout the rooms use - with the human on the right and the
// assistant on the left, actions appearing in the header on hover.
func (cw *ChatWindow) messageRow(c *mgo.Context, list *chatListState, i int, msg models.Message) {
	if e := list.edit; e != nil && e.index == i && e.id == msg.ID {
		cw.editMessage(c, list, i, msg)
		return
	}
	streaming := cw.streamingMsg(msg.ID)
	role := roleOf(msg)
	u := mcore.Density(c).Unit()
	user := role == kit.MessageUser
	avatar := func() {
		mgo.Box(c).Shrink(0).Children(func() {
			if user {
				cw.roomUserMark(c, 24)
			} else {
				cw.agentAvatar(c)()
			}
		})
	}
	row := mgo.Row(c).FillWidth().Gap(u*2).AlignItems(mgo.Start).
		Padding(u, u*2).Role(mgo.RoleGroup).Label(msg.Role)
	if list.find.selected() == i || (list.jumpID != "" && list.jumpID == msg.ID && c.Now().Before(list.jumpUntil)) {
		row.Radius(mtheme.ControlRadius).Background(mcore.Tokens(c).Selection)
	}
	if user {
		row.Justify(mgo.End)
	}
	row.Children(func() {
		if !user {
			avatar()
		}
		col := mgo.Column(c).MinWidth(0).Gap(u)
		if user {
			col.AlignItems(mgo.End).MaxWidth(720).Shrink(1)
		} else {
			col.Grow(1)
		}
		col.Children(func() {
			messageHeader(c, cw.messageNameLabel(msg, role), msg.Timestamp, user, msg.Source, func(width float32) {
				if !streaming && (row.Hovered() || row.FocusWithin()) {
					cw.messageActions(c, list, i, msg, width)
				}
			})
			failed := msg.Role == "assistant" && !msg.Stopped && msg.ReplyError == "" && roomIsError(msg)
			switch {
			case failed:
				cw.roomErrorBlock(c, msg)
			case len(msg.Segments) > 0:
				cw.messageSegments(c, msg, streaming)
			default:
				cw.messageLegacy(c, msg, streaming)
			}
			if msg.Role == "assistant" && !streaming {
				if msg.ReplyError != "" {
					cw.roomErrorBlock(c, models.Message{ID: msg.ID, Content: msg.ReplyError})
				}
				_, height := c.Size()
				long := col.Bounds().H > height/2 && !failed && strings.TrimSpace(messageCopyText(msg)) != ""
				cw.replyFooter(c, list, i, msg, long, failed || msg.ReplyError != "" || msg.Stopped)
			}
		})
		if user {
			avatar()
		}
	})
}

// Keep copy and quote within reach at the end of a long answer. Retrying
// an earlier turn would discard later messages, so only offer it at the end.
func (cw *ChatWindow) replyFooter(c *mgo.Context, list *chatListState, i int, msg models.Message, long, interrupted bool) {
	retry := interrupted && i > 0 && i == len(cw.messages())-1 && !cw.streamingCur()
	if !long && !msg.Stopped && !retry {
		return
	}
	k, u := mcore.Tokens(c), mcore.Unit(c)
	mgo.Row(c).Key("reply-footer").FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
		if msg.Stopped {
			icons.DrawKubai(c, "square", 13, k.TextMuted, false, false).Shrink(0)
			mgo.Text(c, "已停止").FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted).SingleLine()
		}
		if retry {
			if kit.Button(c, "重试", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("refresh-cw")}).Clicked() {
				cw.regenerate(i)
			}
		}
		if long {
			mgo.Spacer(c)
			cw.copyQuoteActions(c, list, i, msg)
			if mcore.IconAction(c, icons.Must("arrow-up"), "回到回复开头").Tooltip("回到回复开头").Clicked() {
				list.jumpTo(c, i, msg.ID)
			}
		}
	})
}

// Keep the time next to the user's avatar when the actions appear. A long
// name gives up space before any buttons do, including in split panes.
func messageHeader(c *mgo.Context, name string, at time.Time, user bool, src *models.MessageSource, actions func(float32)) {
	u, k := mcore.Unit(c), mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	header := mgo.Row(c).Gap(2 * u).AlignItems(mgo.Center).MinHeight(mtheme.MinHitSize).MinWidth(0)
	if !user {
		header.FillWidth()
	}
	header.Children(func() {
		if user {
			actions(header.Bounds().W)
			if src != nil && strings.TrimSpace(src.Label) != "" {
				messageSourceBadge(c, src)
			}
		}
		mgo.Text(c, name).FontWeight(600).SingleLine().MinWidth(0).Shrink(1).
			Ellipsis("…").Tooltip(name).FontSize(caption)
		if !at.IsZero() {
			mgo.Text(c, at.Format("15:04")).SingleLine().Shrink(0).FontFeatures("tnum").
				TextColor(k.TextMuted).FontSize(caption).Tooltip(at.Format("2006-01-02 15:04:05"))
		}
		if !user {
			mgo.Spacer(c)
			actions(header.Bounds().W)
		}
	})
}

// messageSourceBadge draws a compact pill identifying where a non-UI user
// message came from (source app, IM channel, remote client, protocol, etc.).
func messageSourceBadge(c *mgo.Context, src *models.MessageSource) {
	if src == nil {
		return
	}
	label := strings.TrimSpace(src.Label)
	if label == "" {
		return
	}
	k := mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	tip := messageSourceTooltip(src)
	mgo.Row(c).Gap(4).AlignItems(mgo.Center).Shrink(0).
		Padding(1.5, 7).Radius(999).
		Background(k.Surface).Border(mtheme.BorderWidth, k.Border.Alpha(0.75)).
		Tooltip(tip).Children(func() {
		if src.Kind == models.SourceChannel {
			if logo := assets.ChannelLogo(src.Detail); logo != nil {
				mgo.Image(c, logo).Size(12, 12).Radius(3).Shrink(0)
			} else {
				icons.DrawKubai(c, "channels", 12, k.TextMuted, false, false).Shrink(0)
			}
		} else {
			icons.DrawKubai(c, messageSourceIcon(src.Kind), 12, k.TextMuted, false, false).Shrink(0)
		}
		mgo.Text(c, label).FontSize(max(10, caption-1)).FontWeight(500).
			TextColor(k.TextMuted).SingleLine().MaxWidth(140).Ellipsis("…")
	})
}

func messageSourceIcon(kind string) string {
	switch kind {
	case models.SourceSelection:
		return "monitor"
	case models.SourceQuick:
		return "command"
	case models.SourceChannel:
		return "channels"
	case models.SourceWeb:
		return "globe"
	case models.SourceMobile:
		return "remote"
	case models.SourceMCP:
		return "mcp"
	case models.SourceA2A, models.SourceAGUI:
		return "bot"
	case models.SourceAutoTask:
		return "clock"
	case models.SourceBoard:
		return "board"
	case models.SourceSubagent:
		return "git-fork"
	default:
		return "sparkles"
	}
}

func messageSourceTooltip(src *models.MessageSource) string {
	if src == nil {
		return ""
	}
	label := strings.TrimSpace(src.Label)
	detail := strings.TrimSpace(src.Detail)
	switch src.Kind {
	case models.SourceSelection:
		if detail != "" {
			return "来自 " + label + " (" + detail + ")"
		}
		return "来自 " + label
	case models.SourceChannel:
		return "来自渠道 · " + label
	case models.SourceWeb:
		return "来自 Web 端"
	case models.SourceMobile:
		return "来自移动端"
	case models.SourceMCP, models.SourceA2A, models.SourceAGUI:
		return "来自外部协议 · " + label
	case models.SourceAutoTask:
		if detail != "" {
			return "来自定时任务 · " + detail
		}
		return "来自定时任务"
	case models.SourceBoard:
		if detail != "" {
			return "来自看板卡片 · " + detail
		}
		return "来自看板"
	case models.SourceSubagent:
		return "来自父会话子代理派发"
	default:
		return "来自 " + label
	}
}

// messageNameLabel names the speaker shown above a message's body.
func (cw *ChatWindow) messageNameLabel(msg models.Message, role kit.MessageRole) string {
	name := strings.TrimSpace(msg.AuthorName)
	switch role {
	case kit.MessageUser:
		if name != "" && !strings.EqualFold(name, "user") && !strings.EqualFold(name, "human") {
			return name
		}
		return "我"
	case kit.MessageSystem:
		if name != "" {
			return name
		}
		return "系统"
	}
	if name != "" {
		return name
	}
	if m := cw.turnModelLabel(msg); m != "" {
		return m
	}
	return "助手"
}

// messageCopyText is the body a message shows, without hidden intermediate
// steps: the last visible text segment when there is one, else Content.
func messageCopyText(msg models.Message) string {
	if i := finalTextIndex(msg.Segments); i >= 0 {
		return msg.Segments[i].Text
	}
	return msg.Content
}

func finalTextIndex(segs []models.Segment) int {
	for i := len(segs) - 1; i >= 0; i-- {
		seg := segs[i]
		if seg.Kind == "text" && strings.TrimSpace(seg.Text) != "" {
			return i
		}
	}
	return -1
}

// messageSegments renders an assistant reply as one foldable execution
// process plus the final answer. While the turn runs the process timeline is
// open, listing every thinking block, tool call and intermediate message —
// each thinking and tool row folded to its one-line summary. When the turn
// ends the process collapses to its counts — thought N times, called M tools
// — leaving the last text as the only message body.
func (cw *ChatWindow) messageSegments(c *mgo.Context, msg models.Message, streaming bool) {
	segs := msg.Segments
	final := finalTextIndex(segs)
	// Keep the answer's timestamp for timing the preceding thinking block.
	proc := segmentRound{segments: segs, final: final}
	thinking, tools := proc.counts()
	duration := cw.turnDuration(msg, streaming)
	if thinking > 0 || tools > 0 {
		// The fold follows the whole stream: it stays open while the answer
		// is still being written and folds itself away when the turn ends,
		// so a finished reply reads as the answer with every layer of
		// process closed.
		fold := mgo.Local(c.Root(), "process:"+msg.ID, func() reasoningFold { return reasoningFold{} })
		fold.follow(streaming)
		live := streaming && (final < 0 || final < len(segs)-1)
		cw.processTimeline(c, &fold.open, msg, proc, live, thinking, tools, duration)
	} else if duration != "" {
		mgo.Text(c, "用时 "+duration).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
			TextColor(mcore.Tokens(c).TextMuted)
	}
	text := msg.Content
	if final >= 0 {
		text = segs[final].Text
	}
	if strings.TrimSpace(text) != "" {
		kit.MarkdownView(c, text, kit.MarkdownViewOptions{WrapCode: true})
	}
	cw.a2uiMessage(c, msg)
	if streaming && strings.TrimSpace(text) == "" && cw.emptySegments(msg) {
		kit.TypingIndicator(c, "Assistant")
	}
}

// segmentRound keeps the original sequence, skipping the final answer only
// when drawing timeline entries.
type segmentRound struct {
	segments []models.Segment
	final    int
}

func (r segmentRound) counts() (thinking, tools int) {
	for _, s := range r.segments {
		if s.Kind == "reasoning" && strings.TrimSpace(s.Text) != "" {
			thinking++
		}
		if s.Kind == "tool" && s.ToolCall != nil {
			tools++
		}
	}
	return thinking, tools
}

func (r segmentRound) lastProcessIndex() int {
	for i := len(r.segments) - 1; i >= 0; i-- {
		s := r.segments[i]
		if s.Kind == "reasoning" && strings.TrimSpace(s.Text) != "" {
			return i
		}
		if s.Kind == "tool" && s.ToolCall != nil {
			return i
		}
	}
	return -1
}

// turnDuration reports how long the turn that produced msg has been running,
// or ran when it finished.
func (cw *ChatWindow) turnDuration(msg models.Message, streaming bool) string {
	t, ok := cw.turnFor(msg)
	if !ok || t.StartedAt.IsZero() {
		return ""
	}
	end := t.EndedAt
	if end.IsZero() {
		if !streaming {
			return ""
		}
		end = time.Now()
	}
	if end.Before(t.StartedAt) {
		return ""
	}
	return kit.AgentDuration(end.Sub(t.StartedAt))
}

// processTimeline is the message's whole execution process behind one fold.
// The header counts the thinking blocks and tool calls and how long the turn
// ran, spinning while the process is still going; the body is a timeline of
// rows — every thinking block and tool call as a collapsed row carrying its
// one-line summary, the intermediate messages in place — so a long ReAct turn
// can be followed live and reads as a single summary line once it is done.
func (cw *ChatWindow) processTimeline(c *mgo.Context, open *bool, msg models.Message, proc segmentRound, live bool, thinking, tools int, duration string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	b := mgo.ButtonBase(c).FillWidth().Justify(mgo.Start).Gap(u*2).AlignItems(mgo.Center).
		Padding(u/2, u/2).Radius(mtheme.ControlRadius).
		Role(mgo.RoleGroup).Label("执行过程")
	if b.Hovered() {
		b.Background(k.SurfaceHover)
	}
	b.Children(func() {
		// The master fold shows its chevron at rest: it is the one control
		// that opens the whole trace.
		name := "chevron-right"
		if *open {
			name = "chevron-down"
		}
		mgo.Icon(c, icons.Must(name)).Size(14, 14).Shrink(0).TextColor(k.TextMuted)
		procTitle := fmt.Sprintf("思考 %d 次 · 工具调用 %d 次", thinking, tools)
		if live && !c.Preferences().ReduceMotion {
			cmotion.TextShimmer(c, procTitle).FontSize(caption)
		} else {
			mgo.Text(c, procTitle).FontSize(caption).TextColor(k.TextMuted)
		}
		if duration != "" {
			mgo.Text(c, "用时 "+duration).FontSize(caption).TextColor(k.TextMuted)
		}
		if live {
			mcore.Spinner(c, mcore.SpinnerOptions{Size: 10})
		}
	})
	if b.Clicked() {
		*open = !*open
		cw.holdChatPlace()
	}
	if !*open {
		return
	}
	if live {
		cfdbk.IndeterminateBar(c, "执行中").Height(2.5)
	}
	mgo.Column(c).FillWidth().Children(func() {
		last := proc.lastProcessIndex()
		for j, seg := range proc.segments {
			if j == proc.final {
				continue
			}
			// One timeline entry: a rail holding this entry's stretch of
			// the vertical thread, and the row itself beside it. Entries
			// stack without gaps, so the thread reads as one line running
			// through the whole trace.
			mgo.Row(c).FillWidth().Children(func() {
				rail := mgo.Box(c).Width(u * 2).FillHeight().Shrink(0)
				rail.Draw(func(p *mgo.Painter, r mgo.Rect) {
					p.Line(r.X+r.W/2, r.Y, r.X+r.W/2, r.Y+r.H, 1, k.Border)
				})
				mgo.Column(c).Grow(1).MinWidth(0).Children(func() {
					switch {
					case seg.Kind == "reasoning" && strings.TrimSpace(seg.Text) != "":
						segLive := live && j == last
						// A thinking row starts folded — even the one being
						// written: its summary carries the newest thought,
						// and opening the body is a deliberate act.
						fold := mgo.Local(c.Root(), fmt.Sprintf("reason:%s:%d", msg.ID, j),
							func() reasoningFold { return reasoningFold{} })
						cw.reasoningBlock(c, &fold.open, seg.Text,
							cw.reasoningDuration(msg, proc, j, segLive), segLive)
					case seg.Kind == "tool" && seg.ToolCall != nil:
						cw.toolCalls(c, msg, []models.ToolCall{*seg.ToolCall})
					case seg.Kind == "text" && strings.TrimSpace(seg.Text) != "":
						// An intermediate message: shown in place while the
						// turn runs, and kept inside the fold once it ends.
						mgo.Box(c).FillWidth().Padding(u/2, 0).Children(func() {
							kit.MarkdownView(c, seg.Text, kit.MarkdownViewOptions{WrapCode: true})
						})
					}
				})
			})
		}
	})
}

// messageLegacy renders a message that predates segments. Its reasoning has
// no start time to be measured against, so the fold shows a summary only.
func (cw *ChatWindow) messageLegacy(c *mgo.Context, msg models.Message, streaming bool) {
	if msg.Role == "assistant" && strings.TrimSpace(msg.Reasoning) != "" {
		fold := mgo.Local(c.Root(), "reason:"+msg.ID, func() reasoningFold { return reasoningFold{} })
		fold.follow(streaming)
		cw.reasoningBlock(c, &fold.open, msg.Reasoning, "", streaming)
	}
	if len(msg.ToolCalls) > 0 {
		cw.toolCalls(c, msg, msg.ToolCalls)
	}
	switch {
	case strings.TrimSpace(msg.Content) != "":
		kit.MarkdownView(c, msg.Content, kit.MarkdownViewOptions{WrapCode: true})
	case streaming:
		kit.TypingIndicator(c, "Assistant")
	}
	cw.a2uiMessage(c, msg)
}

// emptySegments reports whether a message has no visible text, thinking or tool
// content yet.
func (cw *ChatWindow) emptySegments(msg models.Message) bool {
	if len(msg.A2UI) > 0 {
		return false
	}
	for _, s := range msg.Segments {
		if s.Kind == "tool" && s.ToolCall != nil {
			return false
		}
		if strings.TrimSpace(s.Text) != "" {
			return false
		}
	}
	return true
}

type reasoningFold struct {
	open bool
	live bool
}

func (f *reasoningFold) follow(live bool) {
	if live != f.live {
		f.open = live
	}
	f.live = live
}

// reasoningSummary picks the thinking's newest non-empty line as the fold's
// one-line summary: while streaming it is the thought being written, and
// once done it reads as where the thinking ended up.
func reasoningSummary(text string) string {
	summary := ""
	for _, line := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			summary = t
		}
	}
	return truncate(summary, 48)
}

// reasoningDuration times one thinking block: from its own start to the
// next segment's, to the turn's end, or to now while the block still streams.
// Empty when the segment predates start times, so old conversations show a
// summary without a made-up number.
func (cw *ChatWindow) reasoningDuration(msg models.Message, round segmentRound, j int, live bool) string {
	if j >= len(round.segments) {
		return ""
	}
	start := round.segments[j].At
	if start.IsZero() {
		return ""
	}
	var end time.Time
	if j+1 < len(round.segments) {
		// The next block's start is where this thinking stopped, whether
		// what followed was a tool call or the answer itself.
		end = round.segments[j+1].At
	} else if t, ok := cw.turnFor(msg); ok && !t.EndedAt.IsZero() {
		end = t.EndedAt
	} else if live {
		end = time.Now()
	}
	if end.IsZero() || end.Before(start) {
		return ""
	}
	return kit.AgentDuration(end.Sub(start))
}

// reasoningBlock shows the model's thinking as a fold, with the same icon
// behaviour as a tool row: a brain mark at rest, the fold arrow under the
// pointer, and the arrow kept once open so the way back is always visible.
// The title carries the thinking's newest line as a summary and how long the
// block ran, so the fold answers "what did it think" without opening it.
func (cw *ChatWindow) reasoningBlock(c *mgo.Context, open *bool, reasoning string, duration string, live bool) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	b := mgo.ButtonBase(c).FillWidth().Justify(mgo.Start).Gap(u*2).AlignItems(mgo.Center).
		Padding(u/2, u/2).Radius(mtheme.ControlRadius).
		Role(mgo.RoleGroup).Label("思考过程")
	if b.Hovered() {
		b.Background(k.SurfaceHover)
	}
	b.Children(func() {
		if b.Hovered() || *open {
			name := "chevron-right"
			if *open {
				name = "chevron-down"
			}
			icons.DrawKubai(c, name, 14, k.TextMuted, false, b.Hovered()).Shrink(0)
		} else {
			icons.DrawKubai(c, "brain", 15, k.Accent, false, false).Shrink(0)
		}
		if live && !c.Preferences().ReduceMotion {
			cmotion.TextShimmer(c, "思考过程").FontSize(caption)
		} else {
			mgo.Text(c, "思考过程").FontSize(caption).TextColor(k.TextMuted)
		}
		if summary := reasoningSummary(reasoning); summary != "" {
			mgo.Text(c, summary).FontSize(caption).TextColor(k.TextMuted).
				Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		}
		if duration != "" {
			mgo.Text(c, duration).FontSize(caption).TextColor(k.TextMuted).Shrink(0)
		}
		if live {
			// The reasoning segment is still growing: the title marks it
			// with a spinner so an all-thinking stream does not look stalled.
			mcore.Spinner(c, mcore.SpinnerOptions{Size: 10})
		}
	})
	if b.Clicked() {
		*open = !*open
		cw.holdChatPlace()
	}
	if *open {
		// A framed body sets the thinking apart from the reply itself; the
		// height cap keeps a long trace from pushing the answer away. The copy
		// action floats over the frame instead of taking a row of its own.
		body := mgo.Box(c).FillWidth().Shrink(0)
		body.Children(func() {
			mgo.Scroll(c).FillWidth().Shrink(0).MaxHeight(caption * 1.6 * toolDetailLines).
				Children(func() {
					mgo.Column(c).FillWidth().Padding(u).Radius(mtheme.ControlRadius).
						Background(k.Surface).Border(mtheme.BorderWidth, k.Border).Children(func() {
						kit.MarkdownView(c, reasoning, kit.MarkdownViewOptions{WrapCode: true})
					})
				})
			if body.Hovered() {
				mgo.Row(c).Absolute().Top(u / 2).Right(u / 2).Padding(u / 2).
					Radius(mtheme.ControlRadius).Background(k.Surface).Children(func() {
					if mcore.IconAction(c, icons.Must("copy"), "复制思考过程").Clicked() {
						c.WriteClipboard(reasoning)
						cw.toast("已复制", mcore.SeveritySuccess)
					}
				})
			}
		})
	}
}

func (cw *ChatWindow) copyQuoteActions(c *mgo.Context, list *chatListState, i int, msg models.Message) {
	text := messageCopyText(msg)
	if strings.TrimSpace(text) == "" {
		return
	}
	if mcore.IconAction(c, icons.Must("copy"), "复制").Tooltip("复制").Clicked() {
		c.WriteClipboard(text)
		cw.toast("已复制到剪贴板", mcore.SeveritySuccess)
	}
	if msg.Role != "system" && mcore.IconAction(c, icons.Must("reply"), "引用回复").Tooltip("引用回复").Clicked() {
		cw.quoteMessage(i, msg)
		list.focusComposer = true
	}
}

func (cw *ChatWindow) messageActions(c *mgo.Context, list *chatListState, i int, msg models.Message, width float32) {
	u := mcore.Density(c).Unit()
	mgo.Row(c).Shrink(0).Gap(u).AlignItems(mgo.Center).Children(func() {
		if t, ok := cw.turnFor(msg); ok && t.Total > 0 && width >= 350 {
			label := tokenLabel(t)
			if width < 460 {
				label = formatCount(t.Total) + " tokens"
			}
			mgo.Text(c, label).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
				TextColor(mcore.Tokens(c).TextMuted).SingleLine().MaxWidth(180).Ellipsis("…").Tooltip(tokenLabel(t))
		}
		if cw.cur != nil {
			if idx, total := cw.cur.VersionInfo(msg.ID); total > 1 {
				if mcore.IconAction(c, icons.Must("chevron-left"), "上一个版本").Clicked() {
					cw.switchMessageVersion(msg.ID, -1)
				}
				mgo.Text(c, fmt.Sprintf("%d/%d", idx, total)).
					FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).TextMuted).Shrink(0)
				if mcore.IconAction(c, icons.Must("chevron-right"), "下一个版本").Clicked() {
					cw.switchMessageVersion(msg.ID, 1)
				}
			}
			if mcore.IconAction(c, icons.Must("git-branch"), "从此分支").Tooltip("从此消息分支新会话").Clicked() {
				cw.branchFromMessage(i, false)
				return
			}
			if mcore.IconAction(c, icons.Must("message-square"), "旁路对话").Tooltip("从此消息开启旁路对话").Clicked() {
				cw.branchFromMessage(i, true)
				return
			}
		}
		cw.copyQuoteActions(c, list, i, msg)
		if msg.Role == "user" {
			if mcore.IconAction(c, icons.Must("pencil"), "编辑").Tooltip("编辑").Clicked() {
				list.edit = &chatEdit{index: i, id: msg.ID, draft: msg.Content}
			}
			return
		}
		if msg.Role == "assistant" && strings.TrimSpace(msg.Content) != "" {
			if mcore.IconAction(c, icons.Must("play"), "朗读").Tooltip("朗读这条回复").Clicked() {
				cw.speakMessage(msg.Content)
				return
			}
		}
		if msg.Role == "assistant" && i > 0 && mcore.IconAction(c, icons.Must("refresh-cw"), "重新生成").Tooltip("重新生成").Clicked() {
			cw.regenerate(i)
		}
		if msg.SnapshotID != "" && msg.Role == "assistant" {
			if mcore.IconAction(c, icons.Must("file-text"), "查看快照改动").Tooltip("查看快照改动").Clicked() {
				cw.openSnapshotDialog(cw.cur.Workspace, msg.SnapshotID)
			}
		}
		if (cw.checkpointEnabled() || msg.SnapshotID != "") && msg.Role == "assistant" && msg.ID != "" {
			if mcore.IconAction(c, icons.Must("history"), "回退到此点").Tooltip("回退到此点").Clicked() {
				if msg.SnapshotID != "" {
					cw.askConfirmAs("回退到此快照",
						"将把工作区文件恢复到该回复开始前的快照，此回复之后的所有文件改动都会丢失，且不可撤销。",
						"回退", func() { cw.revertToSnapshot(msg.ID) })
				} else {
					cw.askConfirmAs("回退到此点",
						"将把代码回退到该回复完成时的 checkpoint。此回复之后的所有改动都会丢失，且不可撤销。",
						"回退", func() { cw.revertToMessage(msg.ID) })
				}
			}
		}
	})
}

// revertToMessage resets the conversation workspace to the checkpoint of the
// reply with the given message ID, discarding every change after it.
func (cw *ChatWindow) revertToMessage(msgID string) {
	if cw.cur == nil {
		return
	}
	dir := cw.cur.Workspace
	if dir == "" {
		cw.toast("该会话没有工作区", mcore.SeverityWarning)
		return
	}
	sha := findCheckpointCommit(dir, msgID)
	if sha == "" {
		cw.toast("该回复没有 checkpoint", mcore.SeverityWarning)
		return
	}
	if err := resetToCheckpoint(dir, sha); err != nil {
		cw.toast("回退失败："+err.Error(), mcore.SeverityError)
		return
	}
	cw.toast("已回退到该 checkpoint", mcore.SeveritySuccess)
	cw.invalidate()
}

// revertToSnapshot restores the workspace to the snapshot taken before the
// reply with the given message ID.
func (cw *ChatWindow) revertToSnapshot(msgID string) {
	if cw.cur == nil {
		return
	}
	dir := cw.cur.Workspace
	if dir == "" {
		cw.toast("该会话没有工作区", mcore.SeverityWarning)
		return
	}
	var snapID string
	for i := range cw.cur.Messages {
		if cw.cur.Messages[i].ID == msgID {
			snapID = cw.cur.Messages[i].SnapshotID
			break
		}
	}
	if snapID == "" {
		cw.toast("该回复没有可用快照", mcore.SeverityWarning)
		return
	}
	st, err := snapshot.Open(dir, "")
	if err != nil {
		cw.toast("打开快照失败："+err.Error(), mcore.SeverityError)
		return
	}
	if err := st.Restore(snapID); err != nil {
		cw.toast("回退失败："+err.Error(), mcore.SeverityError)
		return
	}
	cw.toast("已回退到该快照", mcore.SeveritySuccess)
	cw.invalidate()
}

// turnFor returns the turn whose reply is msg.
func (cw *ChatWindow) turnFor(msg models.Message) (models.Turn, bool) {
	if cw.cur == nil {
		return models.Turn{}, false
	}
	if t := turnOf(cw.cur, msg.ID); t != nil {
		return *t, true
	}
	return models.Turn{}, false
}

// turnModelLabel names the model a turn was generated with.
func (cw *ChatWindow) turnModelLabel(msg models.Message) string {
	t, ok := cw.turnFor(msg)
	if !ok || (t.Model == "" && t.Provider == "") {
		return ""
	}
	return modelLabel(modelRef(t.Provider, t.Model))
}

// tokenLabel formats a turn's usage as "↑input ↓output = total".
func tokenLabel(t models.Turn) string {
	return fmt.Sprintf("↑%s ↓%s = %s tokens", formatCount(t.Input), formatCount(t.Output), formatCount(t.Total))
}

func roleOf(msg models.Message) kit.MessageRole {
	switch msg.Role {
	case "user":
		return kit.MessageUser
	case "system":
		return kit.MessageSystem
	default:
		return kit.MessageAssistant
	}
}

// toolCalls renders a message's tool calls, one row each: merging them
// under a "N 次工具调用" group hides which tool did what, which a long ReAct
// turn needs when it is being followed.
func (cw *ChatWindow) toolCalls(c *mgo.Context, msg models.Message, calls []models.ToolCall) {
	cw.toolCallRows(c, msg, calls)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

type chatEdit struct {
	index     int
	id, draft string
}

// editMessage edits a sent user message in place.
func (cw *ChatWindow) editMessage(c *mgo.Context, list *chatListState, i int, msg models.Message) {
	r := kit.MessageEditor(c, &list.edit.draft, kit.MessageEditorOptions{Original: msg.Content})
	switch {
	case r.Saved():
		if cw.applyEdit(i, list.edit.draft) {
			list.edit = nil
		}
	case r.Canceled():
		list.edit = nil
	}
}

// applyEdit edits a sent message as a new version (the old branch stays
// restorable through the version switcher) and re-answers.
func (cw *ChatWindow) applyEdit(i int, draft string) bool {
	conv := cw.cur
	if cw.streamingCur() || !cw.retainLocalRun(conv.ID) {
		cw.toast("会话正在运行，请先等待当前回复完成", mcore.SeverityInfo)
		return false
	}
	cw.dropA2UIMessages(conv.Messages[i+1:])
	if !conv.BranchEdit(i, draft) {
		return false
	}
	cw.resendFromReserved(conv, i+1)
	return true
}

// regenerate replaces an assistant reply with a new version, keeping the old
// reply (and its following messages) in the conversation's branch stash.
func (cw *ChatWindow) regenerate(i int) {
	if cw.cur == nil || i <= 0 || i >= len(cw.cur.Messages) || cw.cur.Messages[i].Role != "assistant" {
		return
	}
	conv := cw.cur
	if cw.streamingCur() || !cw.retainLocalRun(conv.ID) {
		cw.toast("会话正在运行，请先等待当前回复完成", mcore.SeverityInfo)
		return
	}
	prev := conv.Messages[i]
	cw.dropA2UIMessages(conv.Messages[i:])
	// The replaced reply's author stands: regenerating asks the same agent
	// again, not whichever one the window happens to have selected now.
	reply := conv.NewAgentMessage(cw.newID(), prev.AuthorID, prev.AuthorName, time.Now())
	if reply.AuthorName == "" {
		reply.AuthorID, reply.AuthorName = conv.Agent, authorNameOf(conv.Agent)
	}
	conv.BranchRegenerate(i, reply)
	if prevUser, ok := userMessageBefore(conv, i); ok {
		cw.appendTurn(conv, prevUser, reply)
	}
	if !isRemoteAgentRef(conv.Agent) {
		cw.applyTurnModelFor(conv, reply.ID)
	}
	cw.streamFrom(conv, i)
}

// userMessageBefore returns the nearest human message before idx.
func userMessageBefore(conv *models.Conversation, idx int) (models.Message, bool) {
	for i := idx - 1; i >= 0 && i < len(conv.Messages); i-- {
		if conv.Messages[i].IsHuman() {
			return conv.Messages[i], true
		}
	}
	return models.Message{}, false
}

// switchMessageVersion switches a message to its previous/next version and
// persists the conversation.
func (cw *ChatWindow) switchMessageVersion(id string, delta int) {
	if cw.cur == nil || cw.streamingCur() {
		return
	}
	next, ok := cw.cur.NeighborVersion(id, delta)
	if !ok {
		return
	}
	if !cw.cur.SwitchVersion(next.ID) {
		return
	}
	if cw.convManager != nil {
		_ = cw.convManager.SaveConversation(cw.cur)
	}
	cw.invalidate()
}

// branchFromMessage creates a new conversation containing the prefix up to
// and including message index i, and opens it. A side chat uses the same
// branch mechanism with its own title.
func (cw *ChatWindow) branchFromMessage(i int, side bool) {
	if cw.cur == nil || i < 0 || i >= len(cw.cur.Messages) || cw.convManager == nil {
		return
	}
	title := "分支：" + cw.cur.Title
	if side {
		title = "旁路：" + titleFromText(lastHumanBefore(cw.cur, i))
	}
	branch, err := cw.convManager.BranchConversation(cw.cur, i, title)
	if err != nil || branch == nil {
		cw.toast("创建分支失败", mcore.SeverityWarning)
		return
	}
	cw.indexConversationAsync(branch)
	cw.reloadConvs()
	cw.selectConversation(branch.ID)
	cw.toast("已创建分支会话", mcore.SeveritySuccess)
	cw.invalidate()
}

func lastHumanBefore(conv *models.Conversation, i int) string {
	for j := i; j >= 0 && j < len(conv.Messages); j-- {
		if conv.Messages[j].IsHuman() {
			return conv.Messages[j].Content
		}
	}
	return ""
}

// retargetTurn points a turn at a new reply and clears its finished state.
func (cw *ChatWindow) retargetTurn(conv *models.Conversation, oldReplyID, newReplyID string) {
	t := turnOf(conv, oldReplyID)
	if t == nil {
		return
	}
	t.ReplyMsgID = newReplyID
	t.Assistant = ""
	t.Input, t.Output, t.Total = 0, 0, 0
	t.EndedAt = time.Time{}
}

// resendFrom streams a new assistant reply appended at index i.
func (cw *ChatWindow) resendFrom(i int) {
	if cw.cur == nil || i == 0 {
		return
	}
	conv := cw.cur
	if cw.streamingCur() || !cw.retainLocalRun(conv.ID) {
		cw.toast("会话正在运行，请先等待当前回复完成", mcore.SeverityInfo)
		return
	}
	cw.resendFromReserved(conv, i)
}

// resendFromReserved finishes a resend whose shared reservation is already
// held by the caller (resendFrom or applyEdit).
func (cw *ChatWindow) resendFromReserved(conv *models.Conversation, i int) {
	prev := conv.Messages[i-1]
	reply := conv.NewAgentMessage(cw.newID(), conv.Agent, authorNameOf(conv.Agent), time.Now())
	reply.ParentID = prev.ID
	conv.Messages = append(conv.Messages, reply)
	cw.appendTurn(conv, prev, reply)
	cw.streamFrom(conv, i)
}

// appendTurn records a new or edited prompt and its reply.
func (cw *ChatWindow) appendTurn(conv *models.Conversation, userMsg, reply models.Message) {
	turn := models.Turn{
		ID:         cw.newID(),
		UserMsgID:  userMsg.ID,
		ReplyMsgID: reply.ID,
		User:       userMsg.Content,
		Provider:   cw.provider,
		Model:      cw.model,
		StartedAt:  reply.Timestamp,
	}
	if strings.HasPrefix(conv.Agent, "acp:") {
		turn.Provider, turn.Model = strings.TrimPrefix(conv.Agent, "acp:"), ""
	} else if strings.HasPrefix(conv.Agent, "a2a:") {
		turn.Provider, turn.Model = "a2a", ""
	} else if strings.HasPrefix(conv.Agent, "agui:") {
		turn.Provider, turn.Model = "agui", ""
	}
	conv.Turns = append(conv.Turns, turn)
}

// applyTurnModelFor rebuilds the client for the model a turn was recorded with.
func (cw *ChatWindow) applyTurnModelFor(conv *models.Conversation, replyID string) {
	t := turnOf(conv, replyID)
	if t == nil {
		return
	}
	cw.applyModel(t.Provider, t.Model)
}

// applyModel switches the active provider and model, rebuilding the client.
func (cw *ChatWindow) applyModel(provider, model string) {
	if provider == "" && model == "" {
		return
	}
	if provider == cw.provider && model == cw.model {
		return
	}
	if provider != "" {
		cw.provider = provider
	}
	if model != "" {
		cw.model = model
	}
	cw.setupProvider(cw.provider)
}

func lastUserText(conv *models.Conversation, before int) string {
	for j := before - 1; j >= 0; j-- {
		if conv.Messages[j].Role == "user" {
			return conv.Messages[j].Content
		}
	}
	return ""
}
