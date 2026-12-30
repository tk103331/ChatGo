package ui

import (
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// composerOptions configure the in-box prompt composer.
type composerOptions struct {
	Placeholder    string
	HasAttachments bool
	// Start gives the first message a larger, raised input surface.
	Start bool
	// MaxHeight caps the editor height before it scrolls; zero grows freely.
	MaxHeight float32
	// Tools builds the controls on the left of the in-box footer.
	Tools func()
	// Actions builds the controls on the right of the in-box footer.
	Actions  func()
	Disabled bool
}

// composer edits a message with its model and send controls inside the box.
func composer(c *mgo.Context, value *string, opts composerOptions) kit.InputResult {
	if value == nil {
		panic("chatgo: composer needs a value")
	}
	d := mcore.Density(c)
	u := d.Unit()
	maxH := opts.MaxHeight
	if maxH == 0 {
		maxH = 200
	}
	r := kit.PromptComposer(c, value, kit.PromptComposerOptions{
		Placeholder:    opts.Placeholder,
		HasAttachments: opts.HasAttachments,
		MaxHeight:      maxH,
		Tools:          opts.Tools,
		Actions:        opts.Actions,
		Disabled:       opts.Disabled,
		Box:            true,
	})
	frame := r.Element
	radius := float32(mtheme.ControlRadius)
	frame.Padding(u*2, u*3).Cursor(mgo.CursorText)
	if frame.Clicked() {
		r.Input.Focus()
	}
	k := mcore.Tokens(c)
	bg, border := k.Surface, k.Border
	if opts.Start {
		radius = 16
		if !k.Dark {
			bg = k.Background
		}
		frame.Padding(u*3, u*4).Shadow(0, 3, 12, 0, mgo.RGBA(0, 0, 0, 0.07))
	}
	focused := r.Input.Focused()
	switch {
	case focused:
		border = k.Focus
	case frame.Hovered():
		border = k.Border.Mix(k.Accent, 0.45)
	}
	frame.Radius(radius).Background(bg).Border(mtheme.BorderWidth, border).Transition(mcore.ColorFade)
	if focused {
		frame.Shadow(0, 4, 18, 0, k.Accent.Alpha(0.14))
	}
	if (opts.Start || focused) && !c.Preferences().ReduceMotion {
		phase := frame.Loop("chatgo.composer.shine", 3600*time.Millisecond, mgo.Linear)
		mid := -0.2 + 1.4*phase
		const halfW float32 = 0.16
		clamp := func(v float32) float32 { return min(max(v, 0), 1) }
		base := border
		glint := k.Accent
		if focused {
			glint = k.Accent.Mix(k.Success, 0.35)
		}
		frame.BorderLinearGradient(mgo.LinearGradient{
			Angle: 120,
			Stops: []mgo.GradientStop{
				{Color: base, At: 0},
				{Color: base, At: clamp(mid - halfW)},
				{Color: glint, At: clamp(mid)},
				{Color: base, At: clamp(mid + halfW)},
				{Color: base, At: 1},
			},
		})
	}
	frame.DrawOver(func(p *mgo.Painter, rect mgo.Rect) {
		if r.Input.FocusVisible() {
			p.FocusRing(rect, [4]float32{radius, radius, radius, radius})
		}
	})
	return r
}
