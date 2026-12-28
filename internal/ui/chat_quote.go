package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/capture"
	"chatgo/internal/ui/icons"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/pkg/models"
)

type chatQuote struct {
	index                     int
	id, author, text, preview string
}

func (cw *ChatWindow) quoteMessage(i int, msg models.Message) {
	if cw.draftQuotes == nil {
		cw.draftQuotes = make(map[string]chatQuote)
	}
	text := capture.ClipText(strings.TrimSpace(messageCopyText(msg)), quickQuoteLimit)
	cw.draftQuotes[cw.cur.ID] = chatQuote{
		index: i, id: msg.ID, author: cw.messageNameLabel(msg, roleOf(msg)),
		text: text, preview: quotePreview(text),
	}
}

// Regenerating or editing a previous turn can remove the quoted message.
func (cw *ChatWindow) draftQuote() (chatQuote, bool) {
	if cw.cur == nil {
		return chatQuote{}, false
	}
	q, ok := cw.draftQuotes[cw.cur.ID]
	if ok && (q.index < 0 || q.index >= len(cw.cur.Messages) || cw.cur.Messages[q.index].ID != q.id) {
		delete(cw.draftQuotes, cw.cur.ID)
		return chatQuote{}, false
	}
	if ok && q.author == "" && q.text == "" {
		cw.quoteMessage(q.index, cw.cur.Messages[q.index])
		q = cw.draftQuotes[cw.cur.ID]
	}
	return q, ok
}

func (cw *ChatWindow) chatQuoteBar(c *mgo.Context, list *chatListState, q chatQuote) {
	u, k := mcore.Unit(c), mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Row(c).Key("draft-quote").FillWidth().Shrink(0).Padding(0, 0, u, 0).Gap(u).AlignItems(mgo.Center).Children(func() {
		b := mgo.ButtonBase(c).Label("定位引用消息").Tooltip("定位引用消息").Grow(1).MinWidth(0).
			Radius(mtheme.ControlRadius).Background(k.Surface).Height(mtheme.MinHitSize).
			AlignItems(mgo.Center).Gap(2*u).Padding(0, 2*u)
		if b.Hovered() {
			b.Background(k.SurfaceHover)
		}
		b.Children(func() {
			mgo.Icon(c, icons.Must("reply")).Size(14, 14).Shrink(0).TextColor(k.Accent)
			mgo.Text(c, q.author).FontSize(caption).TextColor(k.Accent).SingleLine().MaxWidth(96).Ellipsis("…")
			mgo.Text(c, q.preview).FontSize(caption).TextColor(k.TextMuted).SingleLine().Grow(1).MinWidth(0).Ellipsis("…")
			if utf8.RuneCountInString(q.text) > quickQuoteLimit {
				mgo.Text(c, fmt.Sprintf("截取前 %d 字", quickQuoteLimit)).FontSize(caption).SingleLine().Shrink(0).TextColor(k.TextMuted)
			}
		})
		if b.Clicked() {
			list.jumpTo(c, q.index, q.id)
		}
		if mcore.IconAction(c, icons.Must("x"), "移除引用").Tooltip("移除引用").Clicked() {
			delete(cw.draftQuotes, cw.cur.ID)
			list.focusComposer = true
		}
	})
}
