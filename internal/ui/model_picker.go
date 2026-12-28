// The desktop's model picker: the composer's model control draws a button and
// opens a searchable popover listing every model the agent may run. The chat
// composer shares it.
package ui

import (
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/assets"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// modelPickGroup is one provider's models, kept together for the shared brand
// mark its rows show. An empty name groups provider-less references; a group
// reference is its own pseudo-provider.
type modelPickGroup struct {
	name   string
	typ    string // the provider's protocol, for its brand mark
	models []string
}

// logo returns the provider's brand mark, or a generic icon.
func (g modelPickGroup) logo() *mgo.SVG {
	if g.typ != "" {
		if svg := assets.ProviderLogo(g.typ); svg != nil {
			return svg
		}
	}
	return icons.Must("layout-grid")
}

// modelPickGroups groups model refs by provider, in first-appearance order.
// providerType names a provider's protocol, nil when unknown.
func modelPickGroups(refs []string, providerType func(string) string) []modelPickGroup {
	index := map[string]int{}
	out := make([]modelPickGroup, 0, 8)
	for _, ref := range refs {
		name, _ := splitModelRef(ref)
		i, ok := index[name]
		if !ok {
			i = len(out)
			index[name] = i
			typ := ""
			if providerType != nil {
				typ = providerType(name)
			}
			out = append(out, modelPickGroup{name: name, typ: typ})
		}
		out[i].models = append(out[i].models, ref)
	}
	return out
}

// modelPickGroups is modelPickGroups over the configured providers.
func (cw *ChatWindow) modelPickGroups(refs []string) []modelPickGroup {
	return modelPickGroups(refs, func(name string) string {
		if name == "" {
			return ""
		}
		if p, ok := cw.findProvider(name); ok {
			return p.Type
		}
		return ""
	})
}

// modelPickRowLabel names a row: a group's display name, else the model's own
// name without its provider prefix.
func (cw *ChatWindow) modelPickRowLabel(ref string) string {
	if isGroupModelRef(ref) {
		return cw.refLabel(ref)
	}
	_, model := splitModelRef(ref)
	if model != "" {
		return model
	}
	return ref
}

// The pinned search field keeps keyboard focus while the list scrolls. Only
// selectable rows participate in navigation, even when a failed agent is shown.
type pickerSearch struct {
	input kit.InputResult
	index *int
	moved bool
}

func searchPicker(c *mgo.Context, query *string, label string) pickerSearch {
	in := kit.TextInput(c, query, kit.TextInputOptions{Placeholder: label + "…", Label: label})
	in.Element.FillWidth().Shrink(0)
	mcore.AutoFocus(c, in.Input)
	index := mgo.Local(in.Input, "picker.index", func() int { return -1 })
	if in.Changed() {
		*index = -1
	}
	return pickerSearch{input: in, index: index}
}

func (s *pickerSearch) navigate(n, current int, disabled func(int) bool) int {
	if n == 0 {
		*s.index = -1
		return -1
	}
	i, step := *s.index, 0
	if i < 0 || i >= n {
		i, s.moved = max(0, current), true
	}
	switch {
	case s.input.Input.Shortcut(0, mgo.KeyDown):
		step = 1
	case s.input.Input.Shortcut(0, mgo.KeyUp):
		step = -1
	}
	if step != 0 {
		i, s.moved = (i+step+n)%n, true
	} else {
		step = 1
	}
	for range n {
		if disabled == nil || !disabled(i) {
			*s.index = i
			return i
		}
		i = (i + step + n) % n
	}
	*s.index = -1
	return -1
}

func (cw *ChatWindow) modelPickerButton(c *mgo.Context, refs []string) {
	cw.modelPicker(c, refs, cw.currentModelRef(), cw.pickModelRef)
}

func (cw *ChatWindow) modelPicker(c *mgo.Context, refs []string, cur string, pick func(string)) {
	// A ref outside the list (the chat selection's provider with no model,
	// say) reads as the list's first entry, the way the old select showed it.
	// The button names the model alone; its provider is in the picker's rows.
	label := cw.modelPickRowLabel(cur)
	if !containsStr(refs, cur) && len(refs) > 0 {
		label = cw.modelPickRowLabel(refs[0])
	}
	// The control is a plain button, like the ACP options beside it in the
	// composer's row; hovering spells out which model is active.
	b := kit.Button(c, label, kit.ButtonOptions{Variant: kit.Secondary})
	b.MaxWidth(280).MinWidth(0).Tooltip("当前模型：" + label)
	open := mgo.Local(b, "modelpicker.open", func() bool { return false })
	query := mgo.Local(b, "modelpicker.query", func() string { return "" })
	if b.Clicked() {
		*open = !*open
		*query = ""
	}
	if !*open {
		return
	}
	var search pickerSearch
	kit.Popover(c, b, open, kit.PopoverOptions{
		Label: "选择模型", Width: 480, Up: true,
		MaxHeight: mcore.Density(c).Unit() * 120,
		// The search field is pinned above the list, so it stays put while
		// the models scroll.
		Header: func() { search = searchPicker(c, query, "搜索模型") },
	}, func() {
		cw.modelPickerList(c, refs, cur, *query, search, func(ref string) {
			pick(ref)
			*open = false
		})
	})
}

// modelPickerList is the picker's model list, narrowed by the search.
func (cw *ChatWindow) modelPickerList(c *mgo.Context, refs []string, current, query string, search pickerSearch, pick func(string)) {
	groups := cw.modelPickGroups(refs)
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	q := strings.ToLower(strings.TrimSpace(query))
	initial := -1
	var rows []string
	for _, ref := range refs {
		if q != "" && !strings.Contains(strings.ToLower(cw.modelPickRowLabel(ref)), q) &&
			!strings.Contains(strings.ToLower(groupOf(ref)), q) {
			continue
		}
		if q == "" && ref == current {
			initial = len(rows)
		}
		rows = append(rows, ref)
	}
	selected := search.navigate(len(rows), initial, nil)
	if len(rows) == 0 {
		mgo.Text(c, "没有匹配的模型").FontSize(caption).TextColor(k.TextMuted).
			Padding(u * 3)
		return
	}
	mgo.Column(c).FillWidth().Gap(u * 0.5).Children(func() {
		for i, ref := range rows {
			on := ref == current
			row := mgo.ButtonBase(c).FillWidth().MinHeight(mcore.Density(c).ControlHeight()).
				Padding(u, u*2).Gap(u).AlignItems(mgo.Center).Justify(mgo.Start).
				Radius(mtheme.ControlRadius).Label(cw.modelPickRowLabel(ref))
			if i == selected {
				row.Background(k.Selection)
				if search.moved {
					row.ScrollIntoView()
				}
			} else if row.Hovered() {
				row.Background(k.SurfaceHover)
			}
			row.Children(func() {
				mgo.Icon(c, pickRowLogo(groups, ref)).Size(18, 18).Shrink(0).
					TextColor(k.TextMuted)
				mgo.Text(c, cw.modelPickRowLabel(ref)).Grow(1).MinWidth(0).
					SingleLine().Ellipsis("…")
				if !isGroupModelRef(ref) {
					if name := groupOf(ref); name != "" {
						mgo.Text(c, name).Shrink(0).MaxWidth(140).
							FontSize(caption).TextColor(k.TextMuted).
							SingleLine().Ellipsis("…")
					}
				}
				if on {
					mgo.Icon(c, icons.Must("check")).Size(16, 16).Shrink(0).
						TextColor(k.Accent)
				}
			})
			if row.Clicked() || i == selected && search.input.Submitted() {
				pick(ref)
			}
		}
	})
}

// modelPickerBody is the picker's search field and list, factored out so
// tests can drive the query directly.
func (cw *ChatWindow) modelPickerBody(c *mgo.Context, refs []string, query *string, close func()) {
	search := searchPicker(c, query, "搜索模型")
	cw.modelPickerList(c, refs, cw.currentModelRef(), *query, search, func(ref string) {
		cw.pickModelRef(ref)
		close()
	})
}

// pickModelRef applies a row's choice, the same path the old select took.
func (cw *ChatWindow) pickModelRef(ref string) {
	cw.setModelRef(ref)
	if cw.currentAgent == "" {
		cw.saveChatSelection()
	}
	cw.switchProvider(cw.provider)
	cw.invalidate()
}

// pickRowLogo finds a model's provider group for its brand mark.
func pickRowLogo(groups []modelPickGroup, ref string) *mgo.SVG {
	for _, g := range groups {
		if g.name == groupOf(ref) {
			return g.logo()
		}
	}
	return icons.Must("layout-grid")
}

// groupOf is the provider part of a model reference.
func groupOf(ref string) string {
	name, _ := splitModelRef(ref)
	return name
}
