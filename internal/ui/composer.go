package ui

import (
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
	switch {
	case r.Input.Focused():
		border = k.Focus
	case frame.Hovered():
		border = k.Border.Mix(k.Text, 0.35)
	}
	frame.Radius(radius).Background(bg).Border(mtheme.BorderWidth, border).Transition(mcore.ColorFade)
	frame.DrawOver(func(p *mgo.Painter, rect mgo.Rect) {
		if r.Input.FocusVisible() {
			p.FocusRing(rect, [4]float32{radius, radius, radius, radius})
		}
	})
	return r
}
