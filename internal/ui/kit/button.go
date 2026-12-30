package kit

import (
	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/theme"
	"chatgo/internal/ui/uikit"
)

// ButtonVariant is a button's emphasis. The zero value is Primary.
type ButtonVariant int

const (
	Primary ButtonVariant = iota
	Secondary
	Outline
	Ghost
	Danger
)

// ButtonOptions configure a Button.
type ButtonOptions struct {
	Variant ButtonVariant
	// Icon goes before the label.
	Icon *mgo.SVG
	// Leading draws a custom mark before the label, for a logo or avatar an
	// Icon cannot carry; it replaces Icon when both are set.
	Leading  func()
	Loading  bool
	Disabled bool
	// Label names an icon-only button for assistive technology; required
	// without a label.
	Label string
	// Foreground overrides the variant's text color, for a ghost control that
	// should read as body text rather than a link. The zero color keeps the
	// variant's own.
	Foreground mgo.Color
	// Chevron adds a trailing down arrow, marking the button as a dropdown
	// trigger.
	Chevron bool
}

// buttonIconSize is the leading icon slot, which the spinner takes while
// loading.
const buttonIconSize float32 = 16

// Button is MyGo's button, with a leading icon and the emphasis ChatGo asks
// for. Loading keeps its size and blocks clicks.
func Button(c *mgo.Context, label string, opts ButtonOptions) mgo.Element {
	if label == "" && opts.Label == "" {
		panic("kit: Button without a label needs Label to name it")
	}
	k := uikit.Tokens(c)
	// The label is built here, so the icon and the spinner share its row.
	var b mgo.Element
	if opts.Variant == Primary {
		b = mgo.PrimaryButton(c, "")
	} else {
		b = mgo.Button(c, "")
	}
	b.Disabled(opts.Disabled || opts.Loading)
	if opts.Label != "" {
		b.Label(opts.Label)
	}
	fg := variantLook(b, k, opts.Variant, opts.Disabled)
	if opts.Foreground.A != 0 {
		fg = opts.Foreground
		b.TextColor(fg)
	}
	b.Children(func() {
		switch {
		case opts.Loading:
			uikit.Spinner(c, uikit.SpinnerOptions{Size: buttonIconSize, Color: fg})
		case opts.Leading != nil:
			opts.Leading()
		case opts.Icon != nil:
			icColor := fg
			if opts.Foreground.A != 0 {
				icColor = opts.Foreground
			}
			// Solid accent/danger fills use crisp monochrome glyphs so white-on-color
			// icons never wash out into filled blobs; surface/ghost/outline buttons
			// get full layered Kubai icons.
			if opts.Variant == Primary || opts.Variant == Danger {
				mgo.Icon(c, opts.Icon).Size(buttonIconSize, buttonIconSize).TextColor(icColor).Shrink(0)
			} else {
				hovered := b.Hovered() && !opts.Disabled && !opts.Loading
				icons.DrawSVG(c, opts.Icon, buttonIconSize, icColor, false, hovered).Shrink(0)
			}
		}
		if label != "" {
			t := mgo.Text(c, label).SingleLine()
			if opts.Foreground.A != 0 {
				t.TextColor(opts.Foreground)
			}
		}
		if opts.Chevron {
			mgo.Icon(c, icons.Must("chevron-down")).Size(12, 12).Shrink(0).
				TextColor(k.TextMuted)
		}
	})
	if b.Clicked() && !b.IsDisabled() {
		sound.Play(sound.Tap)
	}
	return b
}

// variantLook recolors a native button for the variants MyGo has no look
// for, and returns the text color so the spinner matches.
//
// Primary and Secondary keep MyGo's own look, whose hover and pressed states
// the button tracks itself; the others set every state here.
func variantLook(b mgo.Element, k *mgo.Theme, v ButtonVariant, disabled bool) mgo.Color {
	hover := b.Hovered() && !disabled
	switch v {
	case Primary:
		return k.AccentText
	case Secondary:
		return k.Text
	case Outline:
		fg := k.Accent
		b.Background(mgo.Transparent).Border(theme.BorderWidth, k.Accent).TextColor(fg).
			Transition(uikit.ColorFade)
		if b.Pressed() {
			b.Background(k.Selection)
		} else if hover {
			b.Background(k.SurfaceHover)
		}
		return fg
	case Ghost:
		fg := k.Accent
		b.Background(mgo.Transparent).BorderWidth(0, 0, 0, 0).TextColor(fg).
			Transition(uikit.ColorFade)
		if b.Pressed() {
			b.Background(k.Selection)
		} else if hover {
			b.Background(k.SurfaceHover)
		}
		return fg
	case Danger:
		fg, bg := theme.OnColor(k.Danger), k.Danger
		target := mgo.RGB(0, 0, 0)
		if k.Dark {
			target = mgo.RGB(255, 255, 255)
		}
		switch {
		case b.Pressed():
			bg = k.Danger.Mix(mgo.RGB(0, 0, 0), 0.22)
		case hover:
			bg = k.Danger.Mix(target, 0.12)
		}
		b.Background(bg).BorderWidth(0, 0, 0, 0).TextColor(fg).Transition(uikit.ColorFade)
		return fg
	}
	return k.Text
}

// IconButtonOptions configure an IconButton.
type IconButtonOptions struct {
	Variant  ButtonVariant
	Disabled bool
	// Size is the square side in DIPs; zero uses the density's control height.
	Size float32
}

// IconButton is a square button showing only icon, named label.
func IconButton(c *mgo.Context, icon *mgo.SVG, label string, opts IconButtonOptions) mgo.Element {
	if label == "" {
		panic("kit: IconButton needs a label to name it")
	}
	size := opts.Size
	if size == 0 {
		size = uikit.Density(c).ControlHeight()
	}
	b := Button(c, "", ButtonOptions{
		Variant: opts.Variant, Icon: icon, Disabled: opts.Disabled, Label: label,
	})
	if b.Clicked() && !b.IsDisabled() {
		sound.Play(sound.Tap)
	}
	return b.Size(size, size).Padding(0)
}
