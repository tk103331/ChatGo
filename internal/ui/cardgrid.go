package ui

import (
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

func managementColumns(c *mgo.Context) int {
	if w, _ := c.Size(); w < 900 {
		return 1
	}
	return 2
}

// cardRows lays n cards out in rows of cols equal columns, as the MCP page
// does. A grid is avoided on purpose: inside a grid cell a width of 100%
// resolves against the whole grid rather than the cell, which makes cards
// overlap. Flex columns of Grow(1).Basis(0) size against their row instead.
func cardRows(c *mgo.Context, cols, n int, card func(i int)) {
	if cols < 1 {
		cols = 1
	}
	u := mcore.Density(c).Unit()
	mgo.Column(c).FillWidth().Gap(u * 3).Children(func() {
		for start := 0; start < n; start += cols {
			start := start
			mgo.Row(c).FillWidth().Gap(u * 3).AlignItems(mgo.Stretch).Children(func() {
				for col := 0; col < cols; col++ {
					i := start + col
					cell := mgo.Column(c).Grow(1).Basis(0).MinWidth(0)
					if probe := cardCellProbe; probe != nil && i < n {
						cell.DrawOver(func(_ *mgo.Painter, r mgo.Rect) { probe(r) })
					}
					cell.Children(func() {
						if i < n {
							card(i)
						}
					})
				}
			})
		}
	})
}

// cardCellProbe reports the rect of every laid-out card cell. Tests set it to
// assert that the columns never overlap; it stays nil in the running app.
var cardCellProbe func(mgo.Rect)

// measureCardCells renders view and returns the distinct card cell rects.
// A frame may be laid out more than once, so repeated rects are collapsed.
func measureCardCells(view func(*mgo.Context), w, h int) []mgo.Rect {
	seen := map[mgo.Rect]bool{}
	var out []mgo.Rect
	cardCellProbe = func(r mgo.Rect) {
		if seen[r] {
			return
		}
		seen[r] = true
		out = append(out, r)
	}
	defer func() { cardCellProbe = nil }()
	mgo.Render(view, w, h, 1)
	return out
}

// cardShell is the shared look of the card lists on the Agent, knowledge base,
// auto task and MCP pages: a surface panel whose rows all span its width, so
// long names ellipsize instead of widening the card. Hover animates a subtle
// accent border and pointer-following soft glow.
func cardShell(c *mgo.Context, key string, body func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	card := mgo.Column(c).Key(key).FillWidth().MinWidth(0).Gap(u*2.5).Padding(u*4).
		Background(k.Surface).Radius(mtheme.CardRadius)
	applyCardHoverGlow(card, k)
	card.Children(body)
}

// applyCardHoverGlow adds CrychicUI MagicCard-style pointer-tracking glow and
// smooth animated accent border to a card container without altering its layout.
func applyCardHoverGlow(card mgo.Element, k *mgo.Theme) {
	hovered := card.Hovered()
	target := k.Border
	if hovered {
		target = k.Border.Mix(k.Accent, 0.55)
	}
	card.Border(mtheme.BorderWidth, card.AnimateColor("card.edge", target, mgo.Smooth))
	px, py, over := card.PointerPosition()
	var alphaTarget float32
	if over {
		alphaTarget = 1
	}
	a := card.AnimateTo("card.glow", alphaTarget, mgo.Smooth)
	if a <= 0.01 {
		return
	}
	accent := k.Accent
	card.Draw(func(p *mgo.Painter, r mgo.Rect) {
		p.Clip(r, min(mtheme.CardRadius, r.W/2, r.H/2), func() {
			const rings = 8
			const radius float32 = 120
			for i := range rings {
				var disc mgo.Path
				p.FillPath(disc.Circle(r.X+px, r.Y+py, radius*(1-float32(i)/rings)), accent.Alpha(0.11*a/rings))
			}
		})
	})
}

// cardTitleRow is a card's first row: a leading icon slot, the name, and
// trailing controls.
func cardTitleRow(c *mgo.Context, body func()) {
	u := mcore.Density(c).Unit()
	mgo.Row(c).FillWidth().MinWidth(0).AlignItems(mgo.Center).Gap(u).Children(body)
}

// cardTitle renders a card's name, ellipsized to the card's width.
func cardTitle(c *mgo.Context, name string) mgo.Element {
	return mgo.Text(c, name).
		FontSize(mcore.FontSize(c, mtheme.H3Size)).FontWeight(600).
		Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
}

// cardMetaRow holds the tags and small facts under a card's title.
func cardMetaRow(c *mgo.Context, body func()) {
	u := mcore.Density(c).Unit()
	mgo.Row(c).FillWidth().MinWidth(0).Gap(u).Wrap().AlignItems(mgo.Center).Children(body)
}

// cardActionRow holds a card's buttons with a subtle hairline divider above
// them so actions stay visually distinct from card metadata.
func cardActionRow(c *mgo.Context, body func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Column(c).FillWidth().MinWidth(0).Gap(u * 2).Children(func() {
		mgo.Box(c).FillWidth().Height(1).Background(k.Border.Alpha(0.6))
		mgo.Row(c).FillWidth().MinWidth(0).Gap(u).Wrap().AlignItems(mgo.Center).Children(body)
	})
}

// cardDeleteButton renders a calm red ghost delete control pushed to the
// trailing edge of a card action row, avoiding bright solid-red noise on lists.
func cardDeleteButton(c *mgo.Context, disabled bool) mgo.Element {
	mgo.Spacer(c)
	return kit.Button(c, "删除", kit.ButtonOptions{
		Variant: kit.Ghost, Icon: icons.Must("trash"), Foreground: mcore.Tokens(c).Danger, Disabled: disabled,
	})
}

const (
	pageMaxWidth     float32 = 1080
	pageWideMaxWidth float32 = 1360
)

// pageShell is the shared top-level page container: centered readable width,
// uniform padding, gap, and a consistent title/subtitle/actions header row.
func pageShell(c *mgo.Context, title, subtitle string, actions func(), body func()) {
	pageShellSized(c, pageMaxWidth, title, subtitle, actions, body)
}

// pageShellWide is pageShell with a wider cap for multi-column workspaces such
// as the 4-lane Kanban board.
func pageShellWide(c *mgo.Context, title, subtitle string, actions func(), body func()) {
	pageShellSized(c, pageWideMaxWidth, title, subtitle, actions, body)
}

func pageShellSized(c *mgo.Context, maxW float32, title, subtitle string, actions func(), body func()) {
	u := mcore.Density(c).Unit()
	mgo.Column(c).Fill().Padding(u*5, u*6).Children(func() {
		mgo.Column(c).Fill().MinWidth(0).MaxWidth(maxW).AlignSelf(mgo.Center).Gap(u * 3).Children(func() {
			pageHeader(c, title, subtitle, actions)
			if body != nil {
				body()
			}
		})
	})
}

// pageHeader renders a top-level section heading with a Kubai icon badge,
// optional muted subtitle, trailing actions, and a subtle gradient accent line.
func pageHeader(c *mgo.Context, title, subtitle string, actions func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	iconName := pageHeaderIcon(title)
	mgo.Column(c).FillWidth().Gap(u).Shrink(0).Children(func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Wrap().Gap(u * 2).Children(func() {
			mgo.Column(c).Grow(1).MinWidth(0).Gap(u / 2).Children(func() {
				mgo.Row(c).AlignItems(mgo.Center).Gap(u * 1.5).Children(func() {
					if iconName != "" {
						icons.DrawKubaiBadge(c, iconName, 26, 15, k.Accent, true, false)
					}
					mgo.Text(c, title).
						FontSize(mcore.FontSize(c, mtheme.H2Size)).FontWeight(650)
				})
				if subtitle != "" {
					mgo.Text(c, subtitle).
						FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
				}
			})
			if actions != nil {
				mgo.Row(c).Gap(u).Wrap().AlignItems(mgo.Center).Shrink(0).Children(actions)
			}
		})
		headerAccentRule(c, k)
	})
}

// headerAccentRule paints a subtle hairline fading from Accent -> Success -> Border.
func headerAccentRule(c *mgo.Context, k *mgo.Theme) {
	accent, success, border := k.Accent, k.Success, k.Border
	mgo.Box(c).FillWidth().Height(1.5).Shrink(0).Draw(func(p *mgo.Painter, r mgo.Rect) {
		p.Fill(r, border.Alpha(0.45), 0)
		var bar mgo.Path
		barW := min(r.W*0.45, 220)
		bar.MoveTo(r.X, r.Y).LineTo(r.X+barW, r.Y).LineTo(r.X+barW, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
		p.FillPathGradient(&bar, mgo.LinearGradient{
			From: accent.Alpha(0.75), To: success.Alpha(0.0), Angle: 90,
		})
	})
}

func pageHeaderIcon(title string) string {
	switch title {
	case "Agent 管理":
		return "bot"
	case "群聊":
		return "users"
	case "自动任务":
		return "clock"
	case "看板":
		return "kanban"
	case "Skill":
		return "brain"
	case "知识库":
		return "book-open"
	case "MCP":
		return "layout-grid"
	case "统计":
		return "chart-column"
	case "Apps":
		return "sparkles"
	}
	return ""
}

// uiTag draws a compact neutral pill for metadata such as modes, tools and counts.
func uiTag(c *mgo.Context, text string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Text(c, text).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted).
		Padding(u/2, u*1.5).Radius(mtheme.ControlRadius).
		Background(k.Background).Border(mtheme.BorderWidth, k.Border).SingleLine()
}

// uiToneTag draws a semantic tinted pill (for warning/unsaved, error, accent, or
// success states) so status badges share one consistent look everywhere.
func uiToneTag(c *mgo.Context, text string, tone mgo.Color) {
	u := mcore.Density(c).Unit()
	mgo.Text(c, text).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).FontWeight(500).TextColor(tone).
		Padding(u/2, u*1.5).Radius(mtheme.ControlRadius).
		Background(tone.Alpha(0.12)).Border(mtheme.BorderWidth, tone.Alpha(0.32)).SingleLine()
}

// inlineBanner draws a semantic notice bar with matching Kubai icon, tinted fill
// and crisp border for inline errors, warnings and status hints.
func inlineBanner(c *mgo.Context, sev mcore.Severity, text string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	tone, _ := mcore.SeverityLook(k, sev)
	mgo.Row(c).FillWidth().MinWidth(0).Gap(u*1.5).AlignItems(mgo.Center).
		Padding(u*1.5, u*2).Radius(mtheme.ControlRadius).
		Background(tone.Alpha(0.10)).Border(mtheme.BorderWidth, tone.Alpha(0.30)).Children(func() {
		icons.DrawKubai(c, severityIconKey(sev), 17, tone, true, false).Shrink(0)
		mgo.Text(c, text).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
			TextColor(tone).Grow(1).MinWidth(0)
	})
}

func severityIconKey(sev mcore.Severity) string {
	switch sev {
	case mcore.SeveritySuccess:
		return "circle-check"
	case mcore.SeverityWarning:
		return "triangle-alert"
	case mcore.SeverityError:
		return "circle-x"
	default:
		return "info"
	}
}

// emptyFilterHint draws a consistent muted notice when search/filter hides all items.
func emptyFilterHint(c *mgo.Context, text string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Text(c, text).FontSize(mcore.FontSize(c, mtheme.BodySize)).
		TextColor(k.TextMuted).Padding(u*3, 0)
}

// emptyStateOptions configure an emptyState panel.
type emptyStateOptions struct {
	Icon string
	// Title is the headline, Hint the line explaining what to do next.
	Title string
	Hint  string
	// Actions builds the buttons under the hint.
	Actions func()
}

// emptyState is the shared placeholder of the card list pages: a Kubai icon
// badge, a headline, a hint and the actions that fill the list.
func emptyState(c *mgo.Context, opts emptyStateOptions) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Column(c).Grow(1).MinHeight(0).FillWidth().
		AlignItems(mgo.Center).Justify(mgo.Center).Gap(u*2.5).Padding(u*8, u*4).
		Children(func() {
			icons.DrawKubaiBadge(c, opts.Icon, 72, 38, k.Accent, true, false)
			mgo.Text(c, opts.Title).
				FontSize(mcore.FontSize(c, mtheme.H3Size)).FontWeight(600).TextColor(k.Text)
			if opts.Hint != "" {
				mgo.Text(c, opts.Hint).TextColor(k.TextMuted).
					FontSize(mcore.FontSize(c, mtheme.CaptionSize))
			}
			if opts.Actions != nil {
				mgo.Row(c).Gap(u * 2).Wrap().AlignItems(mgo.Center).Children(opts.Actions)
			}
		})
}
