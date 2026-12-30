package ui

import (
	"math"
	"regexp"
	"strings"

	mgo "github.com/egoist/mygo/ui"

	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/pkg/models"
)

const (
	chatNavGutter      float32 = 24
	chatNavRowH        float32 = 10
	chatNavMinRowH     float32 = 4
	chatNavTickWidth   float32 = 14
	chatNavHandleH     float32 = 36
	chatNavHandleHitW  float32 = 14
	chatNavHandleBarW  float32 = 3
	chatNavHandleBarH  float32 = 28
)

// chatNav keeps the compact preview of each question/reply pair. Rows are
// recomputed only when a message body changes, which keeps streaming replies
// cheap while still updating their preview as they grow.
type chatNav struct {
	rows []chatNavRow
}

type chatNavRow struct {
	id, role, text, summary string
}

type chatNavTurn struct {
	index int
	id    string
	title string
	body  string
}

func (n *chatNav) update(msgs []models.Message) []chatNavTurn {
	if len(msgs) < len(n.rows) {
		clear(n.rows[len(msgs):])
		n.rows = n.rows[:len(msgs)]
	}
	for i := range msgs {
		if i == len(n.rows) {
			n.rows = append(n.rows, chatNavRow{})
		}
		r := &n.rows[i]
		text := messageCopyText(msgs[i])
		if r.id == msgs[i].ID && r.role == msgs[i].Role && r.text == text {
			continue
		}
		r.id, r.role, r.text = msgs[i].ID, msgs[i].Role, text
		r.summary = ""
		switch msgs[i].Role {
		case "user":
			r.summary = chatNavTitle(text)
		case "assistant":
			r.summary = chatNavExcerpt(text)
		}
	}

	var turns []chatNavTurn
	for i := range msgs {
		if msgs[i].Role != "user" {
			continue
		}
		title := n.rows[i].summary
		if title == "" {
			continue
		}
		body := ""
		for j := i + 1; j < len(msgs) && msgs[j].Role != "user"; j++ {
			if msgs[j].Role == "assistant" && n.rows[j].summary != "" {
				body = n.rows[j].summary
			}
		}
		turns = append(turns, chatNavTurn{index: i, id: msgs[i].ID, title: title, body: body})
	}
	return turns
}

var (
	chatNavRuleRe   = regexp.MustCompile(`^\s*(?:[-*_]\s*){3,}$`)
	chatNavQuoteRe  = regexp.MustCompile(`^\s*>\s?`)
	chatNavHeadRe   = regexp.MustCompile(`^\s*#{1,6}\s*`)
	chatNavItemRe   = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+`)
	chatNavLinkRe   = regexp.MustCompile(`!?\[([^\]]+)\]\([^)]+\)`)
	chatNavInlineRe = regexp.MustCompile("\\*\\*|__|~~|`")
)

// chatNavPlainLine removes Markdown markers from one line so preview text
// reads like the rendered reply instead of showing syntax characters.
func chatNavPlainLine(line string) string {
	line = strings.TrimSpace(line)
	if line == "" || chatNavRuleRe.MatchString(line) {
		return ""
	}
	line = chatNavQuoteRe.ReplaceAllString(line, "")
	line = chatNavHeadRe.ReplaceAllString(line, "")
	line = chatNavItemRe.ReplaceAllString(line, "")
	line = chatNavLinkRe.ReplaceAllString(line, "$1")
	line = chatNavInlineRe.ReplaceAllString(line, "")
	return strings.Join(strings.Fields(line), " ")
}

func chatNavTitle(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = chatNavPlainLine(line); line != "" {
			return truncate(line, 72)
		}
	}
	return ""
}

func chatNavExcerpt(text string) string {
	var parts []string
	for _, line := range strings.Split(text, "\n") {
		if line = chatNavPlainLine(line); line != "" {
			parts = append(parts, line)
		}
	}
	text = strings.Join(parts, " ")
	if text == "" {
		return ""
	}
	return truncate(text, 280)
}

// chatNavRail floats the question ticks on the left edge of the message area
// without squeezing the message stream's width. It stays collapsed to a slim
// edge indicator by default and expands into the floating tick pill on hover.
func (cw *ChatWindow) chatNavRail(c *mgo.Context, list *chatListState, turns []chatNavTurn) {
	k := mcore.Tokens(c)
	// Full-height pass-through anchor so only the hover zone intercepts input.
	rail := mgo.Column(c).Key("chat-nav").Absolute().Left(0).Top(0).Bottom(0).
		AlignItems(mgo.Start).Justify(mgo.Center).PassThrough()
	height := mgo.Local(rail, "chat-nav-height", func() float32 { return 0 })
	avail := *height
	if avail <= 0 {
		_, winH := c.Size()
		avail = max(float32(80), float32(winH)-220)
	}
	shown, rowH := chatNavRows(len(turns), avail)
	active := chatNavActive(c, list, turns, shown)
	winW, _ := c.Size()
	tipW := min(float32(380), max(float32(220), float32(winW)-100))

	rail.Children(func() {
		zone := mgo.Box(c).Key("chat-nav-zone").Label("消息导航").
			Padding(6, 8, 6, 4).AlignItems(mgo.Start)
		expanded := zone.Hovered()
		zone.Children(func() {
			if !expanded {
				// Slim left-edge indicator; its hit area stays strictly within
				// the expanded pill's bounds to avoid hover flicker.
				mgo.Box(c).Width(chatNavHandleHitW).Height(chatNavHandleH).
					Justify(mgo.Center).AlignItems(mgo.Start).Cursor(mgo.CursorPointer).
					Children(func() {
						mgo.Box(c).Width(chatNavHandleBarW).Height(chatNavHandleBarH).
							Radius(chatNavHandleBarW / 2).Background(k.TextMuted.Alpha(0.32))
					})
				return
			}
			pill := mgo.Column(c).MinHeight(chatNavHandleH).Justify(mgo.Center).
				Padding(6, 2).Radius(12).
				Background(k.Surface).Border(mtheme.BorderWidth, k.Border.Mix(k.Accent, 0.45)).
				Shadow(0, 4, 14, 0, mgo.RGBA(0, 0, 0, 0.08)).
				AlignItems(mgo.Center).Transition(mcore.ColorFade)
			pill.Children(func() {
				for _, i := range shown {
					cw.chatNavTick(c, list, turns[i], rowH, i == active, tipW)
				}
			})
		})
	})
	if b := rail.Bounds(); b.H > 0 {
		*height = max(float32(80), b.H-32)
	}
}

func chatNavRows(n int, avail float32) ([]int, float32) {
	if n <= 0 {
		return nil, chatNavRowH
	}
	if avail < chatNavMinRowH {
		avail = chatNavMinRowH
	}
	if float32(n)*chatNavRowH <= avail {
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out, chatNavRowH
	}
	if float32(n)*chatNavMinRowH <= avail {
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out, avail / float32(n)
	}
	count := max(2, int(avail/chatNavMinRowH))
	count = min(count, n)
	out := make([]int, 0, count)
	for i := 0; i < count; i++ {
		idx := int(math.Round(float64(i) * float64(n-1) / float64(count-1)))
		if len(out) == 0 || out[len(out)-1] != idx {
			out = append(out, idx)
		}
	}
	return out, min(chatNavRowH, avail/float32(len(out)))
}

func chatNavActive(c *mgo.Context, list *chatListState, turns []chatNavTurn, shown []int) int {
	active := -1
	// A jump's highlight stays visible even when the target sits in the last
	// screenful, where the list cannot align it to the top.
	if list.jumpID != "" && c.Now().Before(list.jumpUntil) {
		for _, i := range shown {
			if turns[i].id == list.jumpID {
				return i
			}
		}
	}
	first, _ := list.Visible()
	if first < 0 {
		return -1
	}
	for _, i := range shown {
		if turns[i].index <= first {
			active = i
		} else {
			break
		}
	}
	if active < 0 && len(shown) > 0 {
		active = shown[0]
	}
	return active
}

func (cw *ChatWindow) chatNavTick(c *mgo.Context, list *chatListState, turn chatNavTurn, height float32, active bool, tipW float32) {
	k, u := mcore.Tokens(c), mcore.Unit(c)
	label := "跳转到提问：" + turn.title
	b := mgo.ButtonBase(c).Key("chat-nav:" + turn.id).Width(chatNavGutter).Height(height).Shrink(0).
		Justify(mgo.Center).AlignItems(mgo.Center).
		Label(label).Cursor(mgo.CursorPointer).FocusRing(false).Background(mgo.Transparent)
	color := k.TextMuted.Alpha(0.42)
	if active || b.Hovered() || b.Focused() {
		color = k.Accent
	}
	b.Children(func() {
		mgo.Box(c).Width(chatNavTickWidth).Height(2).Radius(1).Background(color)
	})
	if b.Clicked() {
		list.jumpTo(c, turn.index, turn.id)
	}
	mgo.TooltipBase(c, b, func(tip mgo.Element) {
		tip.AttachTo(b, mgo.AnchorEnd, mgo.AnchorStart).Margin(0, 0, 0, u*2)
		tip.Width(tipW).Padding(u*2, u*3).Gap(u).Background(k.Surface).
			Border(mtheme.BorderWidth, k.Border).Radius(mtheme.PopupRadius).
			Shadow(0, 6, 18, 0, mgo.RGBA(0, 0, 0, 0.16))
		tip.Children(func() {
			mgo.Text(c, turn.title).FontWeight(600).FontSize(mcore.FontSize(c, mtheme.BodySize)).
				SingleLine().Ellipsis("…")
			if turn.body != "" {
				mgo.Text(c, turn.body).FontSize(mcore.FontSize(c, mtheme.BodySize)).TextColor(k.TextMuted).
					MaxLines(3).Ellipsis("…")
			}
		})
	})
}
