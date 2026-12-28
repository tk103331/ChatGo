package ui

import (
	"fmt"
	"strings"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/pkg/models"
)

// Each pane owns its reading position and its search, even when two panes
// display the same conversation.
type chatListState struct {
	kit.MessageListState
	convID        string
	find          chatFind
	nav           chatNav
	edit          *chatEdit
	focusComposer bool
	jumpID        string
	jumpUntil     time.Time
}

type chatFind struct {
	open, focus   bool
	focusDelay    int
	query, needle string
	historyQuery  string
	rows          []findRow
	hits          []int
	current, step int
	questions     []int
	question      int
	questionList  mgo.ListState
}

// A brief highlight identifies the destination even when the last few rows
// are too close to the bottom to align the chosen row with the top.
func (s *chatListState) jumpTo(c *mgo.Context, i int, id string) {
	s.ScrollToMessage(i)
	s.jumpID = id
	s.jumpUntil = c.Now().Add(1500 * time.Millisecond)
	c.After(1500 * time.Millisecond)
}

type findRow struct {
	text    string
	match   bool
	excerpt string
}

func (f *chatFind) selected() int {
	if len(f.hits) == 0 {
		return -1
	}
	return f.hits[f.current]
}

// Search the same Markdown that Copy returns. Recheck only changed bodies
// while a reply streams, keeping the current hit when new matches arrive.
func (f *chatFind) update(msgs []models.Message) bool {
	needle := strings.ToLower(strings.TrimSpace(f.query))
	changed := needle != f.needle
	old := f.selected()
	f.needle = needle
	f.hits = f.hits[:0]
	f.current = 0
	if needle == "" {
		f.rows = nil
		return false
	}
	if len(msgs) < len(f.rows) {
		clear(f.rows[len(msgs):])
		f.rows = f.rows[:len(msgs)]
	}
	for i := range msgs {
		if i == len(f.rows) {
			f.rows = append(f.rows, findRow{})
		}
		r := &f.rows[i]
		if text := messageCopyText(msgs[i]); changed || text != r.text {
			*r = findRow{text: text, match: strings.Contains(strings.ToLower(text), needle)}
		}
		if r.match {
			if !changed && i == old {
				f.current = len(f.hits)
			}
			f.hits = append(f.hits, i)
		}
	}
	return f.selected() >= 0 && (changed || old != f.selected())
}

func (s *chatListState) findButton(c *mgo.Context) bool {
	b := mcore.IconAction(c, icons.Must("search"), "查找对话").Tooltip("查找对话与提问记录 (Cmd/Ctrl+F)")
	if s.find.open {
		b.Background(mcore.Tokens(c).Selection).TextColor(mcore.Tokens(c).Accent)
	}
	if b.Clicked() {
		s.find.open, s.find.focus, s.find.focusDelay = true, true, 1
		return true
	}
	return false
}

func (s *chatListState) findBar(c *mgo.Context, msgs []models.Message, active bool, history func(string)) {
	f := &s.find
	if active && c.Shortcut(mgo.Cmd, mgo.KeyF) {
		f.open, f.focus, f.focusDelay = true, true, 1
	}
	if !f.open {
		return
	}
	k, u := mcore.Tokens(c), mcore.Unit(c)
	bar := mgo.Row(c).Key("chat-find").FillWidth().Shrink(0).AlignItems(mgo.Center).
		Padding(2*u, 4*u).Gap(u).BorderWidth(0, 0, mtheme.BorderWidth, 0).BorderColor(k.Border)
	bar.Children(func() {
		in := kit.TextInput(c, &f.query, kit.TextInputOptions{Label: "查找消息", Placeholder: "查找当前对话"})
		in.Element.Grow(1).MinWidth(0)
		if f.focus {
			// Let the field commit its state and finish any overlay focus
			// restoration before treating focus as settled.
			if f.focusDelay > 0 {
				f.focusDelay--
				c.Invalidate()
			} else if f.focusDelay < 0 && in.Input.Focused() {
				f.focus = false
				c.Invalidate()
			} else {
				in.Input.Focus()
				f.focusDelay = -1
				c.Invalidate()
			}
		}
		in.Input.HandleInput(func(ev mgo.InputEvent) bool {
			if ev.Kind != mgo.InputKeyDown {
				return false
			}
			switch {
			case ev.Mods == 0 && ev.Key == mgo.KeyDown:
				f.step = 1
			case ev.Mods == 0 && ev.Key == mgo.KeyUp, ev.Mods == mgo.Shift && ev.Key == mgo.KeyEnter:
				f.step = -1
			case ev.Mods == 0 && ev.Key == mgo.KeyEnter:
				if strings.TrimSpace(f.query) == "" {
					return false // Submit the selected question.
				}
				f.step = 1
			default:
				return false
			}
			return true
		})
		jump := f.update(msgs)
		if in.Changed() {
			s.jumpID = ""
			f.question = 0
			f.questionList.ScrollTo(0, mgo.Start)
		}
		n := len(f.hits)
		if f.needle == "" {
			f.questions = f.questions[:0]
			for i := len(msgs) - 1; i >= 0; i-- {
				if msgs[i].Role == "user" && strings.TrimSpace(msgs[i].Content) != "" {
					f.questions = append(f.questions, i)
				}
			}
			n = len(f.questions)
			if n > 0 {
				mgo.Text(c, fmt.Sprintf("%d 条提问", n)).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted).SingleLine()
			}
		} else if n > 0 {
			mgo.Text(c, fmt.Sprintf("%d / %d", f.current+1, n)).FontFeatures("tnum").
				FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted).SingleLine()
		} else if f.needle != "" {
			mgo.Text(c, "无结果").FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted).SingleLine()
		}
		if f.historyQuery != "" && mcore.IconAction(c, icons.Must("history"), "返回搜索结果").Tooltip("返回历史搜索结果").Clicked() {
			history(f.historyQuery)
		}
		if mcore.IconAction(c, icons.Must("arrow-up"), "上一条匹配").Tooltip("上一条 (↑)").Disabled(n == 0).Clicked() {
			f.step = -1
		}
		if mcore.IconAction(c, icons.Must("arrow-down"), "下一条匹配").Tooltip("下一条 (↓)").Disabled(n == 0).Clicked() {
			f.step = 1
		}
		if mcore.IconAction(c, icons.Must("x"), "关闭查找").Tooltip("关闭查找 (Esc)").Clicked() || bar.Shortcut(0, mgo.KeyEscape) {
			*f = chatFind{}
			s.focusComposer = true
			return
		}
		if f.step != 0 && n > 0 {
			if f.needle == "" {
				f.question = (f.question + f.step + n) % n
				f.questionList.ScrollIntoView(f.question)
			} else {
				f.current = (f.current + f.step + n) % n
				jump = true
			}
			in.Input.Focus()
			c.Invalidate()
		}
		f.step = 0
		if f.needle == "" && n > 0 && in.Submitted() {
			s.chooseQuestion(c, msgs, min(f.question, n-1))
			return
		}
		if jump {
			s.ScrollToMessage(f.selected())
		}
	})
	if f.needle == "" && len(f.questions) > 0 {
		s.questionHistory(c, msgs)
	}
	// A match may be several screens below the top of a long reply.
	if i := f.selected(); i >= 0 && len(f.rows[i].text) > 160 {
		r := &f.rows[i]
		if r.excerpt == "" {
			r.excerpt = snippet(r.text, f.needle)
		}
		mgo.Text(c, r.excerpt).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted).
			SingleLine().Ellipsis("…").Padding(u, 4*u).Tooltip(r.excerpt)
	}
}

func (s *chatListState) chooseQuestion(c *mgo.Context, msgs []models.Message, row int) {
	i := s.find.questions[row]
	s.jumpTo(c, i, msgs[i].ID)
	s.find = chatFind{}
	s.focusComposer = true
	c.Invalidate()
}

func (s *chatListState) questionHistory(c *mgo.Context, msgs []models.Message) {
	f := &s.find
	k, u := mcore.Tokens(c), mcore.Unit(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	h := mcore.Density(c).ControlHeight()
	_, height := c.Size()
	n := len(f.questions)
	visible := min(n, 4, max(1, int(height/(4*h))))
	f.question = min(f.question, n-1)
	chosen := -1
	mgo.List(c, &f.questionList, n, func(row int) {
		msg := msgs[f.questions[row]]
		label := quotePreview(msg.Content)
		b := mgo.ButtonBase(c).Label(label).Height(h).FillWidth().AlignItems(mgo.Center).
			Gap(2*u).Padding(0, 4*u).Selected(row == f.question)
		if row == f.question {
			b.Background(k.Accent.Alpha(0.12))
		} else if b.Hovered() {
			b.Background(k.SurfaceHover)
		}
		b.Children(func() {
			mgo.Text(c, fmt.Sprintf("#%d", n-row)).FontSize(caption).FontFeatures("tnum").TextColor(k.Accent).Shrink(0)
			mgo.Text(c, label).TextColor(k.Text).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Tooltip(label)
			if !msg.Timestamp.IsZero() {
				mgo.Text(c, msg.Timestamp.Format("01-02 15:04")).FontSize(caption).FontFeatures("tnum").TextColor(k.TextMuted).Shrink(0)
			}
		})
		if b.Clicked() {
			chosen = row
		}
	}).Label("提问记录").Height(h*float32(visible)+mtheme.BorderWidth).Shrink(0).
		BorderWidth(0, 0, mtheme.BorderWidth, 0).BorderColor(k.Border)
	if chosen >= 0 {
		s.chooseQuestion(c, msgs, chosen)
	}
}
