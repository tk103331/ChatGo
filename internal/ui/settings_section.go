package ui

import (
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// settingsMaxWidth is the shared readable column width for every settings page,
// centered in the detail pane so headers, search bars and cards share exact
// left and right edges without leaving an awkward empty void on wide displays.
const settingsMaxWidth float32 = 840

// settingsColumn centers a settings tab's content (header, optional fixed
// toolbar, and scroll body) within the shared readable width.
func settingsColumn(c *mgo.Context, body func()) {
	u := mcore.Density(c).Unit()
	mgo.Column(c).Fill().MinWidth(0).MaxWidth(settingsMaxWidth).
		AlignSelf(mgo.Center).Gap(u * 3).Children(body)
}

// settingsScroll wraps a settings tab's body in a standard scrolling column
// with consistent width, spacing and bottom breathing room.
func settingsScroll(c *mgo.Context, body func()) {
	u := mcore.Density(c).Unit()
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).FillWidth().Shrink(0).MaxWidth(settingsMaxWidth).
			AlignSelf(mgo.Center).Gap(u*3).Padding(0, 0, u*6, 0).Children(body)
	})
}

// settingsHeader renders a settings page's headline with a Kubai icon badge,
// optional caption, trailing actions, and a subtle gradient accent line.
func settingsHeader(c *mgo.Context, title, subtitle string, actions func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	iconName := settingsHeaderIcon(title)
	mgo.Column(c).FillWidth().Gap(u).Shrink(0).Children(func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Wrap().Gap(u * 2).Children(func() {
			mgo.Column(c).Grow(1).MinWidth(0).Gap(u / 2).Children(func() {
				mgo.Row(c).AlignItems(mgo.Center).Gap(u * 1.5).Children(func() {
					if iconName != "" {
						icons.DrawKubaiBadge(c, iconName, 26, 15, k.Accent, true, false)
					}
					mgo.Text(c, title).FontSize(mcore.FontSize(c, mtheme.H2Size)).FontWeight(650)
				})
				if subtitle != "" {
					mgo.Text(c, subtitle).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
				}
			})
			if actions != nil {
				mgo.Row(c).Gap(u).MinWidth(0).Wrap().AlignItems(mgo.Center).Shrink(0).Children(actions)
			}
		})
		headerAccentRule(c, k)
	})
}

func settingsHeaderIcon(title string) string {
	switch title {
	case "模型":
		return "models"
	case "工具":
		return "tools"
	case "长期记忆":
		return "memory"
	case "提示词与提示词应用":
		return "prompts"
	case "桌面自动化（Computer Use）":
		return "computeruse"
	case "渠道":
		return "channels"
	case "插件":
		return "plugins"
	case "ACP", "A2A", "AG-UI":
		return "agents"
	default:
		return "settings"
	}
}

// settingsGroup renders one titled card of related settings, so a leaf page
// reads as a few meaningful groups instead of a flat list of controls.
func settingsGroup(c *mgo.Context, key, title, description string, body func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	group := mgo.Column(c).Key(key).FillWidth().MinWidth(0).Gap(u*2).Padding(u*3).
		Background(k.Surface).Radius(mtheme.CardRadius)
	border := k.Border
	if group.Hovered() {
		border = k.Border.Mix(k.Accent, 0.38)
	}
	group.Border(mtheme.BorderWidth, group.AnimateColor("group.edge", border, mgo.Smooth)).
		Children(func() {
			mgo.Column(c).FillWidth().Gap(u / 2).Children(func() {
				mgo.Text(c, title).FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
				if description != "" {
					mgo.Text(c, description).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
						TextColor(k.TextMuted)
				}
			})
			if body != nil {
				body()
			}
		})
}

// expandableCard is the shared container for expandable configuration rows
// (providers, groups, tools, channels, ACP/A2A/AG-UI): a calm surface card
// with a crisp animated accent border when expanded so inner form inputs stay readable.
func expandableCard(c *mgo.Context, key string, expanded bool, body func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	card := mgo.Column(c).FillWidth().MinWidth(0).Gap(u*2).Padding(u*3).
		Background(k.Surface).Radius(mtheme.CardRadius)
	if key != "" {
		card.Key(key)
	}
	border := k.Border
	if expanded {
		border = k.Accent
	} else if card.Hovered() {
		border = k.Border.Mix(k.Accent, 0.42)
	}
	card.Border(mtheme.BorderWidth, card.AnimateColor("expand.edge", border, mgo.Smooth))
	if expanded {
		accent := k.Accent
		card.Draw(func(p *mgo.Painter, r mgo.Rect) {
			if r.H > mtheme.CardRadius*2 {
				p.Fill(mgo.Rect{X: r.X, Y: r.Y + mtheme.CardRadius, W: 3, H: r.H - 2*mtheme.CardRadius}, accent, 1.5)
			}
		})
	}
	card.Children(body)
}

// expandToggle draws a consistent chevron-right / chevron-down expand button.
func expandToggle(c *mgo.Context, expanded bool) mgo.Element {
	if expanded {
		return mcore.IconAction(c, icons.Must("chevron-down"), "收起")
	}
	return mcore.IconAction(c, icons.Must("chevron-right"), "展开")
}

// settingsFormLabel is a compact divider label inside a form or list page.
func settingsFormLabel(c *mgo.Context, text string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
		mgo.Text(c, text).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
			FontWeight(600).TextColor(k.TextMuted).Shrink(0)
		mgo.Box(c).Grow(1).Height(1).Background(k.Border)
	})
}
