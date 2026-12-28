package ui

import (
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/assets"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/pkg/models"
)

// homeView is the welcome page: the brand, the same agent, project and
// worktree pickers the "新会话" tab uses, the composer and recent chats.
func (cw *ChatWindow) homeView(c *mgo.Context) {
	cw.defaultCreateWorkspace()
	k := mcore.Tokens(c)
	u := mcore.Unit(c)
	// The block centers when the window is tall enough and scrolls when it
	// is not.
	viewportCenter(c, "home", func() {
		mgo.Column(c).FillWidth().MaxWidth(800).AlignSelf(mgo.Center).
			AlignItems(mgo.Center).Gap(u*2).Padding(u*6, u*6).Children(func() {
			mgo.Row(c).Gap(u*2).Margin(0, 0, u*4).AlignItems(mgo.Center).Children(func() {
				mgo.Icon(c, assets.BrandMark()).Size(40, 40).TextColor(k.Accent)
				mgo.Text(c, "ChatGo").FontSize(mcore.FontSize(c, mtheme.H1Size)).
					FontWeight(650).TextColor(k.Text)
			})
			cw.createComposer(c)
			cw.createChipRow(c)
			cw.recentConversations(c)
		})
	})
}

// recentConversations lists the ten most recent saved conversations in a
// scrollable area.
func (cw *ChatWindow) recentConversations(c *mgo.Context) {
	if len(cw.convs) == 0 {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Unit(c)
	open := mgo.Local(c.Root(), "home:recent-conversations:open", func() bool { return false })
	mgo.Column(c).FillWidth().Margin(u*5, 0, 0).Gap(u).Children(func() {
		arrow, label := "chevron-right", "展开最近会话"
		if *open {
			arrow, label = "chevron-down", "收起最近会话"
		}
		header := mgo.ButtonBase(c).FillWidth().MinHeight(mcore.Density(c).ControlHeight()).
			AlignItems(mgo.Center).Gap(u*2).Padding(0, u*3).Radius(mtheme.ControlRadius).
			Label(label).Expanded(*open).Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
		mcore.Ring(header, k.Focus, mtheme.ControlRadius)
		if header.Hovered() || header.FocusVisible() {
			header.Background(k.Surface)
		}
		header.Children(func() {
			mgo.Icon(c, icons.Must("history")).Size(16, 16).TextColor(k.TextMuted)
			mgo.Text(c, "最近会话").FontWeight(600).FontSize(mcore.FontSize(c, mtheme.BodySize)).Grow(1)
			mgo.Icon(c, icons.Must(arrow)).Size(16, 16).TextColor(k.TextMuted)
		})
		if header.Clicked() {
			*open = !*open
		}
		if !*open {
			return
		}
		mgo.Box(c).FillWidth().Height(1).Background(k.Border.Alpha(0.6))
		// Size the viewport in whole rows, including at larger text scales.
		rowH := max(mcore.Density(c).ControlHeight()+u*4, mcore.FontSize(c, mtheme.BodySize)*mtheme.LineHeight+u*2)
		mgo.Scroll(c).FillWidth().MaxHeight(rowH * 5).Children(func() {
			mgo.Column(c).FillWidth().Children(func() {
				for _, conv := range cw.convs[:min(10, len(cw.convs))] {
					cw.recentConversationRow(c, conv, rowH)
				}
			})
		})
	})
}

// Keep titles, optional project names and dates aligned across conversations.
func (cw *ChatWindow) recentConversationRow(c *mgo.Context, conv models.Conversation, rowH float32) {
	k := mcore.Tokens(c)
	u := mcore.Unit(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	b := mgo.ButtonBase(c).Key(conv.ID).FillWidth().Height(rowH).Shrink(0).Gap(u*3).
		AlignItems(mgo.Center).Padding(0, u*3).Radius(mtheme.ControlRadius).
		Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
	mcore.Ring(b, k.Focus, mtheme.ControlRadius)
	if b.Pressed() {
		b.Background(k.Selection)
	} else if b.Hovered() || b.FocusVisible() {
		b.Background(k.Surface)
	}
	b.Children(func() {
		cw.convLeading(c, conv, 17)
		mgo.Text(c, conv.Title).FontSize(mcore.FontSize(c, mtheme.BodySize)).FontWeight(500).
			SingleLine().Grow(1).MinWidth(0).Ellipsis("…").Tooltip(conv.Title)
		if workspaceMeaningful(conv.Workspace) {
			mgo.Row(c).WidthPercent(24).MaxWidth(160).MinWidth(0).Gap(u * 1.5).
				AlignItems(mgo.Center).Tooltip(conv.Workspace).Children(func() {
				mgo.Icon(c, icons.Must("folder")).Size(14, 14).TextColor(k.TextMuted).Shrink(0)
				mgo.Text(c, workspaceTitle(conv.Workspace)).FontSize(caption).
					TextColor(k.TextMuted).SingleLine().Grow(1).MinWidth(0).Ellipsis("…")
			})
		}
		mgo.Text(c, kit.DateSeparatorWhen(convLast(conv), mcore.DateOf(c.Now()))).
			FontSize(caption).TextColor(k.TextMuted).Width(caption * 5).TextAlign(mgo.End).Shrink(0).SingleLine()
	})
	if b.Clicked() {
		cw.selectConversation(conv.ID)
	}
}
