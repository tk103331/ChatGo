package kit

import (
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/theme"
	"chatgo/internal/ui/uikit"
)

// SelectOption is one choice of a Select.
type SelectOption[T comparable] struct {
	Value    T
	Label    string
	Disabled bool
	// Leading draws a mark beside the label in the list and selected value.
	Leading func()
}

// SelectOptions configure a Select.
type SelectOptions struct {
	// Placeholder shows while no option holds the value; empty uses "请选择…".
	Placeholder string
	Disabled    bool
	// Empty shows in the popup when there are no options; empty uses "无选项".
	Empty string
	// Label names the select for assistive technology.
	Label string
	// MinWidth is the trigger's minimum width in DIPs; zero uses the default.
	MinWidth float32
}

// SelectResult is what a Select built and reported this frame.
type SelectResult struct {
	Element mgo.Element
	changed bool
}

// Changed reports that the user chose another option this frame.
func (r SelectResult) Changed() bool { return r.changed }

// selectChevron draws the arrow of a select, as MyGo draws its own.
func selectChevron(c *mgo.Context, k *mgo.Theme) {
	u := uikit.Unit(c)
	color := k.TextMuted
	mgo.Box(c).Size(u*2.5, u*2.5).Shrink(0).Draw(func(p *mgo.Painter, r mgo.Rect) {
		var path mgo.Path
		path.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).
			LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).
			LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
		p.StrokePath(&path, 1.5, color)
	})
}

// Select chooses one of opts into *value, looking as MyGo's own Select does.
// MyGo's Select takes strings only, so this carries the value's type.
func Select[T comparable](c *mgo.Context, value *T, opts []SelectOption[T], o SelectOptions) SelectResult {
	if value == nil {
		panic("kit: Select needs a value")
	}
	k := uikit.Tokens(c)
	u := uikit.Unit(c)

	label := o.Placeholder
	if label == "" {
		label = "请选择…"
	}
	chosen := false
	var leading func()
	for _, opt := range opts {
		if opt.Value == *value {
			label, leading, chosen = opt.Label, opt.Leading, true
			break
		}
	}

	minWidth := o.MinWidth
	if minWidth <= 0 {
		minWidth = u * 35
	}
	sel := mgo.SelectBase(c, value)
	trigger := sel.Trigger.Justify(mgo.SpaceBetween).MinWidth(minWidth).
		Padding(u*1.5, u*3.5).Gap(u * 1.5).Radius(k.Radius).
		Background(k.Surface).TextColor(k.Text).Disabled(o.Disabled)
	if o.Label != "" {
		trigger.Label(o.Label)
	}
	if trigger.Hovered() && !o.Disabled {
		trigger.Background(k.SurfaceHover)
	}
	optionLabel := func(label string, mark func()) mgo.Element {
		if mark == nil {
			return mgo.Text(c, label).SingleLine()
		}
		return mgo.Row(c).AlignItems(mgo.Center).Gap(u * 1.5).Children(func() {
			mark()
			mgo.Text(c, label).SingleLine()
		})
	}
	trigger.Children(func() {
		text := optionLabel(label, leading)
		if !chosen {
			text.TextColor(k.TextMuted)
		}
		selectChevron(c, k)
	})

	sel.Popup(func(panel mgo.Element) {
		panel.Margin(u, 0, 0, 0).Padding(u).Radius(k.Radius+2).
			Background(k.Background).Border(theme.BorderWidth, k.Border).
			Shadow(0, 6, 20, 0, mgo.RGBA(0, 0, 0, 0.18)).
			MaxHeight(u * 72)
		if len(opts) == 0 {
			empty := o.Empty
			if empty == "" {
				empty = "无选项"
			}
			mgo.Text(c, empty).Padding(u*1.5, u*2.5).
				FontSize(uikit.FontSize(c, theme.CaptionSize)).TextColor(k.TextMuted)
			return
		}
		mgo.Scroll(c).MaxHeight(u * 64).Children(func() {
			mgo.Column(c).Children(func() {
				for _, opt := range opts {
					item := sel.Item(opt.Value).Padding(u*1.5, u*2.5).Radius(k.Radius).
						Disabled(opt.Disabled).Background(mgo.Transparent).TextColor(k.Text)
					switch {
					case item.Highlighted():
						item.Background(k.Accent).TextColor(k.AccentText)
					case opt.Value == *value:
						item.Background(k.Selection).TextColor(k.Text)
					case item.Hovered():
						item.Background(k.SurfaceHover).TextColor(k.Text)
					}
					item.Children(func() { optionLabel(opt.Label, opt.Leading) })
				}
			})
		})
	})
	return SelectResult{Element: trigger, changed: trigger.Changed()}
}

// SearchSelectOption is one choice of a SearchSelect.
type SearchSelectOption[T comparable] struct {
	Value T
	Label string
	// Note is a second, muted line under the label; empty shows one line.
	Note string
	// SearchText supplies extra text matched by the filter without adding a
	// second visual line.
	SearchText string
	// Tooltip shows on hover over the option row when non-empty.
	Tooltip string
	// Leading draws a mark before the label, as an agent's avatar or a
	// provider's logo; nil shows none. It is drawn in the row and, for the
	// chosen option, in the trigger.
	Leading func()
}

// SearchSelectOptions configure a SearchSelect.
type SearchSelectOptions[T comparable] struct {
	// Placeholder shows in the trigger while no option holds the value;
	// empty uses "请选择…".
	Placeholder string
	// SearchPlaceholder is the filter field's; empty uses "搜索…".
	SearchPlaceholder string
	// Empty shows when the filter matches nothing; empty uses "无匹配项".
	Empty string
	// Label names the select for assistive technology.
	Label string
	// CreateLabel, when set, offers the typed text as a new choice with this
	// label, and CreateValue turns that text into the created value; Created
	// reports it. Without CreateValue the typed text itself is the value.
	CreateLabel string
	CreateValue func(string) T
	Disabled    bool
	// MinWidth is the trigger's minimum width in DIPs; zero grows freely.
	MinWidth float32
	// MinHeight is the trigger's minimum height in DIPs; zero uses the
	// standard control height.
	MinHeight float32
	// Up opens the list above the trigger, for a control at the bottom of a
	// window where a list opening down would cover the input.
	Up bool
	// Key distinguishes controls whose labels match or whose owner changes.
	Key string
	// NoSearch keeps the same picker appearance for short lists.
	NoSearch bool
	// Ghost draws the trigger as a borderless inline chip, for the immersive
	// picker row on the new-session page.
	Ghost bool
	// Icon is the trigger's leading mark when no option supplies its own.
	Icon *mgo.SVG
	// IconOnly uses Icon as a compact trigger when the value is shown nearby.
	IconOnly bool
	// EnterSelectsChoice lets Enter choose the highlighted result.
	EnterSelectsChoice bool
	// Foreground overrides the trigger's text color, for a ghost control that
	// should read as body text rather than a link.
	Foreground mgo.Color
	// Chevron marks the trigger with a trailing down arrow.
	Chevron bool
}

// SearchSelectResult is a built SearchSelect and its events.
type SearchSelectResult[T comparable] struct {
	Element mgo.Element
	// Closed reports that the picker closed this frame.
	Closed  bool
	changed bool
	created T
	hasNew  bool
}

// Changed reports a pick of another option.
func (r SearchSelectResult[T]) Changed() bool { return r.changed }

// Created reports the value the user asked to create, when the selector
// offers creating.
func (r SearchSelectResult[T]) Created() (T, bool) { return r.created, r.hasNew }

// SearchSelect is a searchable dropdown: a trigger that opens a filter field
// and the options under it, for picking from a list too long to scan. It is
// the same shape as the branch selector, usable for any value.
func SearchSelect[T comparable](c *mgo.Context, value *T, opts []SearchSelectOption[T], o SearchSelectOptions[T]) SearchSelectResult[T] {
	if value == nil {
		panic("kit: SearchSelect needs a value")
	}
	var r SearchSelectResult[T]
	label := o.Placeholder
	if label == "" {
		label = "请选择…"
	}
	var leading func()
	selectedIndex := 0
	for i, opt := range opts {
		if opt.Value == *value {
			label, leading, selectedIndex = opt.Label, opt.Leading, i
			break
		}
	}
	var triggerIcon *mgo.SVG
	if leading == nil && o.Icon != nil {
		triggerIcon = o.Icon
	}
	variant := Secondary
	if o.Ghost {
		variant = Ghost
	}
	var trigger mgo.Element
	if o.IconOnly {
		trigger = uikit.IconAction(c, o.Icon, o.Label).Disabled(o.Disabled).Tooltip(o.Label)
	} else {
		trigger = Button(c, label, ButtonOptions{
			Variant: variant, Disabled: o.Disabled, Icon: triggerIcon, Leading: leading,
			Foreground: o.Foreground, Chevron: o.Chevron,
		})
	}
	openKey, queryKey := searchSelectKeys(o.Key + ":" + o.Label)
	highlightKey := openKey + ".highlight"
	open := mgo.Local(trigger, openKey, func() bool { return false })
	query := mgo.Local(trigger, queryKey, func() string { return "" })
	highlight := mgo.Local(trigger, highlightKey, func() int { return 0 })
	if o.Label != "" {
		// The trigger shows the chosen value, so the control's own name has
		// to come from Label or assistive technology hears only the value.
		trigger.Description(o.Label)
	}
	if o.MinWidth > 0 {
		trigger.MinWidth(o.MinWidth)
	}
	if o.MinHeight > 0 {
		trigger.MinHeight(o.MinHeight)
	}
	r.Element = trigger
	if trigger.Clicked() {
		*open = !*open
		r.Closed = !*open
		*query = ""
		*highlight = selectedIndex
	}
	if o.Disabled {
		*open = false
	}
	if !*open {
		return r
	}
	u := uikit.Unit(c)
	k := uikit.Tokens(c)
	placeholder := o.SearchPlaceholder
	if placeholder == "" {
		placeholder = "搜索…"
	}
	empty := o.Empty
	if empty == "" {
		empty = "无匹配项"
	}
	var header func()
	var submitted, up, down bool
	if !o.NoSearch {
		header = func() {
			in := SearchInput(c, query, SearchInputOptions{Placeholder: placeholder, Label: placeholder})
			in.Element.FillWidth()
			uikit.AutoFocus(c, in.Input)
			if in.Changed() {
				*highlight = 0
				if strings.TrimSpace(*query) == "" {
					*highlight = selectedIndex
				}
			}
			up = in.Input.Shortcut(0, mgo.KeyUp)
			down = in.Input.Shortcut(0, mgo.KeyDown)
			submitted = o.EnterSelectsChoice && in.Submitted()
		}
	}
	Popover(c, trigger, open, PopoverOptions{
		Label: o.Label, Up: o.Up, Header: header, MaxHeight: u * 90,
	}, func() {
		q := strings.ToLower(strings.TrimSpace(*query))
		if o.NoSearch {
			q = ""
		}
		matches := make([]SearchSelectOption[T], 0, len(opts))
		for _, opt := range opts {
			if q != "" && !strings.Contains(strings.ToLower(opt.Label), q) &&
				!strings.Contains(strings.ToLower(opt.Note), q) &&
				!strings.Contains(strings.ToLower(opt.SearchText), q) {
				continue
			}
			matches = append(matches, opt)
		}
		if len(matches) > 0 {
			if *highlight < 0 || *highlight >= len(matches) {
				*highlight = 0
			}
			if down {
				*highlight = (*highlight + 1) % len(matches)
			} else if up {
				*highlight = (*highlight + len(matches) - 1) % len(matches)
			}
			if submitted {
				chosen := matches[*highlight].Value
				r.changed = chosen != *value
				*value, *open = chosen, false
			}
		}
		mgo.Column(c).FillWidth().Gap(1).Children(func() {
			for i, opt := range matches {
				selected := opt.Value == *value
				active := !o.NoSearch && i == *highlight
				row := mgo.ButtonBase(c).FillWidth().MinHeight(uikit.Density(c).ControlHeight()).
					Padding(u, u*2).Gap(u).AlignItems(mgo.Center).
					Justify(mgo.Start).Radius(theme.ControlRadius).
					Cursor(mgo.CursorPointer).Selected(selected).
					Background(mgo.Transparent).TextColor(k.Text)
				if opt.Tooltip != "" {
					row.Tooltip(opt.Tooltip)
				}
				switch {
				case active && selected:
					row.Background(k.Selection).Border(theme.BorderWidth, k.Accent.Alpha(0.55))
				case active:
					row.Background(k.Selection)
				case selected:
					row.Background(k.Accent.Alpha(0.08))
				case row.Hovered():
					row.Background(k.SurfaceHover)
				}
				if (up || down) && active {
					row.ScrollIntoView()
				}
				if row.Clicked() {
					r.changed = opt.Value != *value
					*value, *open = opt.Value, false
				}
				row.Children(func() {
					if opt.Leading != nil {
						opt.Leading()
					}
					// A Note makes the row two lines, the label above it,
					// so a long second line never crowds the first.
					mgo.Column(c).Grow(1).MinWidth(0).Gap(u / 2).Children(func() {
						mgo.Text(c, opt.Label).SingleLine().FillWidth().
							MinWidth(0).Ellipsis("…")
						if opt.Note != "" {
							mgo.Text(c, opt.Note).SingleLine().FillWidth().MinWidth(0).
								FontSize(uikit.FontSize(c, theme.CaptionSize)).
								TextColor(k.TextMuted).Ellipsis("…")
						}
					})
					if selected {
						mgo.Icon(c, icons.Must("check")).Size(14, 14).
							TextColor(k.Accent).Shrink(0)
					}
				})
			}
		})
		name := strings.TrimSpace(*query)
		switch {
		case len(matches) == 0 && len(opts) == 0:
			gitCaption(c, "没有可选项").Padding(u * 2)
		case len(matches) == 0 && o.CreateLabel != "" && name != "":
			if Button(c, o.CreateLabel+" "+name, ButtonOptions{
				Variant: Ghost, Icon: icons.Must("plus"),
			}).AlignSelf(mgo.Start).Clicked() {
				if make := o.CreateValue; make != nil {
					r.created, r.hasNew, *open = make(name), true, false
				} else if typed, ok := any(name).(T); ok {
					// The typed text is the value, which only fits a string
					// choice; a non-string selector supplies CreateValue.
					r.created, r.hasNew, *open = typed, true, false
				}
			}
		case len(matches) == 0:
			gitCaption(c, empty).Padding(u * 2)
		}
	})
	r.Closed = !*open
	return r
}

// searchSelectKeys names the local state a SearchSelect keeps, per Key and
// Label so two selectors on screen — or the same control in two
// conversations — stay independent.
func searchSelectKeys(label string) (open, query string) {
	open, query = "chatgo.searchselect.open", "chatgo.searchselect.query"
	if label != "" {
		open += "." + label
		query += "." + label
	}
	return open, query
}
