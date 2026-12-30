package kit

import (
	"math"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/theme"
	"chatgo/internal/ui/uikit"
)

// ChoiceResult is a choice control's element and whether its value changed
// this frame.
type ChoiceResult struct {
	Element mgo.Element
	changed bool
}

// Changed reports whether the user changed the value in this frame.
func (r ChoiceResult) Changed() bool { return r.changed }

// ease transitions an element's text color, which MyGo does not tween on its
// own, by animating each channel.
func ease(e mgo.Element, d time.Duration, fg mgo.Color) mgo.Element {
	if d > 0 {
		e.Transition(mgo.ElementTransition{Colors: true, Duration: d})
	}
	ch := func(key string, v uint8) uint8 {
		return uint8(math.Round(float64(e.Animate(key, float32(v), d))))
	}
	return e.TextColor(mgo.Color{
		R: ch("chatgo.fg.r", fg.R), G: ch("chatgo.fg.g", fg.G),
		B: ch("chatgo.fg.b", fg.B), A: ch("chatgo.fg.a", fg.A),
	})
}

// Segment is one choice of a SegmentedControl.
type Segment struct {
	// Label is required: it is shown, or with HideLabel names the icon.
	Label     string
	Icon      *mgo.SVG
	HideLabel bool
}

// SegmentedControlOptions configure a SegmentedControl.
type SegmentedControlOptions struct {
	// Equal gives every segment the width of the widest.
	Equal bool
	// Label names the group for assistive technology.
	Label    string
	Disabled bool
}

// SegmentedControl chooses one of segments into *selected, looking as MyGo's
// own Segmented does; segments may carry an icon.
func SegmentedControl(c *mgo.Context, selected *int, segments []Segment, opts SegmentedControlOptions) mgo.Element {
	if len(segments) == 0 {
		panic("kit: SegmentedControl needs at least one segment")
	}
	if *selected < 0 || *selected >= len(segments) {
		panic("kit: SegmentedControl selected index out of range")
	}
	k := uikit.Tokens(c)
	u := uikit.Unit(c)
	// segmentButtons is MyGo's own look for a segment; the base carries it.
	parts := mgo.SegmentedBase(c, selected, len(segments))
	track := parts.Track.AlignItems(mgo.Stretch).Padding(u*0.5).Gap(u*0.5).
		Radius(k.Radius).Background(k.Surface).Border(theme.BorderWidth, k.Border).
		Disabled(opts.Disabled)
	if opts.Equal {
		track.Grid().Columns(len(segments))
	}
	if opts.Label != "" {
		track.Label(opts.Label)
	}
	track.Children(func() {
		for i, s := range segments {
			if s.Label == "" {
				panic("kit: Segment needs a Label")
			}
			if s.HideLabel && s.Icon == nil {
				panic("kit: Segment with HideLabel needs an Icon")
			}
			on := i == *selected
			seg := parts.Segment(i).Padding(u, u*3).Gap(u * 1.5).
				Radius(max(k.Radius-u*0.5, 0)).Label(s.Label)
			if !opts.Disabled {
				seg.Cursor(mgo.CursorPointer)
			}
			fg := k.TextMuted
			hovered := seg.Hovered() && !opts.Disabled
			seg.Background(mgo.Transparent).TextColor(fg)
			if on {
				fg = k.Text
				seg.Background(k.SurfacePressed).TextColor(fg).FontWeight(600).
					Shadow(0, 1, 2, 0, mgo.RGBA(0, 0, 0, 0.12))
			} else if hovered {
				fg = k.Text
				seg.TextColor(fg)
			}
			if s.HideLabel {
				seg.Tooltip(s.Label)
			}
			seg.Children(func() {
				if s.Icon != nil {
					icons.DrawSVG(c, s.Icon, 16, fg, on, hovered).Shrink(0)
				}
				if !s.HideLabel {
					mgo.Text(c, s.Label).SingleLine()
				}
			})
		}
	})
	return track
}

// Tab is one tab of Tabs.
type Tab struct {
	// Label is required; it names the tab and its panel.
	Label    string
	Icon     *mgo.SVG
	// KubaiIcon names a layered hover-animated Kubai icon; takes precedence
	// over Icon when mapped.
	KubaiIcon string
	Disabled  bool
	// Panel builds the tab's content while it is chosen; nil shows none.
	Panel func()
	// Group is an optional heading shown above this tab in a vertical tab
	// list when it differs from the previous tab's group.
	Group string
}

// TabsOptions configure Tabs.
type TabsOptions struct {
	// Vertical stacks the tabs at the start with the panel beside them.
	Vertical bool
	// Label names the tab list for assistive technology.
	Label string
	// NavWidth is the width of the vertical tab strip in DIPs. Zero sizes
	// it to its content.
	NavWidth float32
	// NavHeader renders optional content pinned above the scrollable vertical
	// tab list (such as a page title and quick search button).
	NavHeader func()
	// PanelPadding overrides the panel padding when > 0.
	PanelPadding float32
}

// Tabs shows tabs choosing *selected and the chosen tab's panel. Disabled
// tabs are skipped by the arrows.
func Tabs(c *mgo.Context, selected *int, tabs []Tab, opts TabsOptions) ChoiceResult {
	if len(tabs) == 0 {
		panic("kit: Tabs needs at least one tab")
	}
	if *selected < 0 || *selected >= len(tabs) {
		panic("kit: Tabs selected index out of range")
	}
	if tabs[*selected].Disabled {
		panic("kit: Tabs selected tab is disabled")
	}
	k := uikit.Tokens(c)
	u := uikit.Unit(c)
	pad := theme.FocusGap + theme.FocusWidth
	// TabsBase only sees enabled tabs, so the arrows skip disabled ones.
	var enabled []int
	at := 0
	for i, t := range tabs {
		if !t.Disabled {
			if i == *selected {
				at = len(enabled)
			}
			enabled = append(enabled, i)
		}
	}
	root := mgo.Column(c).AlignItems(mgo.Stretch)
	if root.IsDisabled() {
		for _, key := range []mgo.Key{mgo.KeyRight, mgo.KeyDown, mgo.KeyLeft, mgo.KeyUp, mgo.KeyHome, mgo.KeyEnd} {
			root.Shortcut(0, key)
		}
	}
	if opts.Vertical {
		root.Row().AlignItems(mgo.Stretch)
	}
	res := ChoiceResult{Element: root}
	root.Children(func() {
		border := k.Border
		buildTabs := func() {
			base := mgo.TabsBase(c, &at, len(enabled))
			list := base.List.Gap(u)
			if opts.Vertical {
				list.Column().Gap(u / 2).AlignItems(mgo.Stretch)
			}
			if opts.Label != "" {
				list.Label(opts.Label)
			}
			built := make([]mgo.Element, len(tabs))
			list.Children(func() {
				n := 0
				lastGroup := ""
				for i, t := range tabs {
					if opts.Vertical && t.Group != "" && t.Group != lastGroup {
						if lastGroup != "" {
							mgo.Box(c).FillWidth().Height(1).Background(k.Border.Alpha(0.55)).
								Margin(u*2, u*2, u, u*2)
						}
						mgo.Row(c).AlignItems(mgo.Center).
							Padding(u*1.5, u*3, u, u*3).Children(func() {
							mgo.Text(c, t.Group).
								FontSize(uikit.FontSize(c, theme.CaptionSize)).
								FontWeight(600).
								LetterSpacing(0.2).
								TextColor(k.TextMuted).
								SingleLine()
						})
						lastGroup = t.Group
					}
					var tab mgo.Element
					if t.Disabled {
						tab = mgo.Row(c).Shrink(0).Role(mgo.RoleTab).Disabled(true)
					} else {
						tab = base.Tab(n)
						n++
					}
					tabStyle(c, tab, t, i == enabled[at], opts.Vertical)
					built[i] = tab
				}
			})
			// Keep an externally selected tab (openSettingsTab, tests) in view
			// without fighting the user scrolling the strip afterwards.
			last := mgo.Local(list, "tabs.selected", func() int { return -1 })
			if *last != *selected {
				*last = *selected
				built[*selected].ScrollIntoView()
			}
			if !list.IsDisabled() && list.Changed() {
				*selected = enabled[at]
				res = ChoiceResult{Element: res.Element, changed: true}
				sound.Play(sound.Select)
				built[*selected].ScrollIntoView()
			}
		}
		if opts.Vertical {
			nav := mgo.Column(c).Shrink(0).MinHeight(0).Background(k.Surface)
			if opts.NavWidth > 0 {
				nav.Width(opts.NavWidth)
			}
			nav.Draw(func(p *mgo.Painter, r mgo.Rect) {
				p.Fill(mgo.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, border, 0)
			})
			nav.Children(func() {
				if opts.NavHeader != nil {
					mgo.Column(c).FillWidth().Shrink(0).Padding(u*4, u*3, u*2, u*3).Gap(u * 2).Children(opts.NavHeader)
				}
				mgo.Scroll(c).Grow(1).MinHeight(0).Padding(u, u*2, u*4, u*2).Children(buildTabs)
			})
		} else {
			strip := mgo.ScrollHorizontal(c).Shrink(0).MinWidth(0).Padding(pad, pad, 0, pad)
			strip.Draw(func(p *mgo.Painter, r mgo.Rect) {
				p.Fill(mgo.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, border, 0)
			})
			strip.Children(buildTabs)
		}
		panelPad := opts.PanelPadding
		if panelPad <= 0 {
			panelPad = u * 4
		}
		panel := mgo.Column(c).MinWidth(0).MinHeight(0).Padding(panelPad).
			Role(mgo.RoleGroup).Label(tabs[*selected].Label)
		// Horizontal tabs grow too: a panel holding a Scroll collapses to
		// zero height without it.
		panel.Grow(1)
		if p := tabs[*selected].Panel; p != nil {
			panel.Children(p)
		}
	})
	return res
}

// tabStyle gives a tab MyGo's own look: muted text, and an accent underline
// while it is chosen.
func tabStyle(c *mgo.Context, tab mgo.Element, t Tab, on, vertical bool) {
	if t.Label == "" {
		panic("kit: Tab needs a Label")
	}
	k := uikit.Tokens(c)
	u := uikit.Unit(c)
	tab.Gap(u * 1.5).AlignItems(mgo.Center).FocusRing(false).Transition(uikit.ColorFade)
	if vertical {
		tab.FillWidth().Padding(u*1.75, u*3).Radius(theme.ControlRadius)
	} else {
		tab.Padding(u*2, u*3)
	}
	if t.Disabled {
		tab.Cursor(mgo.CursorNotAllowed)
	} else {
		tab.Cursor(mgo.CursorPointer)
	}
	hovered := tab.Hovered() && !t.Disabled
	tab.TextColor(k.TextMuted)
	if on {
		tab.TextColor(k.Text).FontWeight(600)
		if vertical {
			tab.Background(k.Selection)
		}
	} else if hovered {
		tab.TextColor(k.Text)
		if vertical {
			tab.Background(k.SurfaceHover)
		}
	}
	accent, focus := k.Accent, k.Focus
	ringVisible := tab.FocusVisible()
	tab.DrawOver(func(p *mgo.Painter, r mgo.Rect) {
		if on {
			if vertical {
				barW, inset := float32(3), u*1.5
				if r.H > inset*2 {
					p.Fill(mgo.Rect{X: r.X + 3, Y: r.Y + inset, W: barW, H: r.H - 2*inset}, accent, barW/2)
				}
			} else {
				in, h := u*1.5, u*0.5
				p.Fill(mgo.Rect{X: r.X + in, Y: r.Y + r.H - h, W: r.W - 2*in, H: h}, accent, h/2)
			}
		}
		if vertical && ringVisible {
			uikit.FocusRing(p, r, theme.ControlRadius, focus)
		}
	})
	tab.Children(func() {
		if t.KubaiIcon != "" && icons.Kubai(t.KubaiIcon) != nil {
			icCol := k.Accent
			if !icons.KubaiEnabled() {
				icCol = k.TextMuted
				if on || hovered {
					icCol = k.Text
				}
			}
			icons.DrawKubai(c, t.KubaiIcon, 17, icCol, on, hovered)
		} else if t.Icon != nil {
			icCol := k.TextMuted
			if on || hovered {
				icCol = k.Text
			}
			icons.DrawSVG(c, t.Icon, 16, icCol, on, hovered)
		}
		mgo.Text(c, t.Label).SingleLine()
	})
}
