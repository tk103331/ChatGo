package ui

import (
	"path/filepath"
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"
	"github.com/yldm-tech/mygo-kubai-icons/kubai"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// agentIconDisplayLabel returns a concise human-readable label for a configured
// Agent / connection icon value (either a Kubai icon reference or a file path).
func agentIconDisplayLabel(icon string) string {
	if _, ok := icons.ParseKubaiRef(icon); ok {
		return "Kubai · " + icons.AgentKubaiLabel(icon)
	}
	return filepath.Base(icon)
}

// kubaiIconPickerButton renders an IconAction button that opens the searchable
// categorized Kubai icon popover anchored to the button and invokes onPick with
// "kubai:<name>".
func (cw *ChatWindow) kubaiIconPickerButton(c *mgo.Context, scope, currentIcon string, onPick func(string)) {
	k := mcore.Tokens(c)
	open := mgo.Local(c.Root(), "kubai-picker:open:"+scope, func() bool { return false })
	query := mgo.Local(c.Root(), "kubai-picker:query:"+scope, func() string { return "" })
	cat := mgo.Local(c.Root(), "kubai-picker:cat:"+scope, func() string { return "all" })

	_, activeKubai := icons.ParseKubaiRef(currentIcon)
	btn := mcore.IconAction(c, icons.Must("star"), "选择 Kubai 图标").Tooltip("选择 Kubai 图标")
	if activeKubai || *open {
		btn.Background(k.Selection)
	}
	if btn.Clicked() {
		*open = !*open
		if *open {
			*query = ""
			sound.Play(sound.Open)
		}
	}
	cw.kubaiIconPickerPopover(c, btn, open, query, cat, currentIcon, onPick)
}

// kubaiIconPickerPopover renders the searchable 4-column Kubai icon popover.
func (cw *ChatWindow) kubaiIconPickerPopover(
	c *mgo.Context,
	anchor mgo.Element,
	open *bool,
	query *string,
	cat *string,
	currentIcon string,
	onPick func(string),
) {
	if !*open {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	curName, _ := icons.ParseKubaiRef(currentIcon)

	kit.Popover(c, anchor, open, kit.PopoverOptions{
		Title:  "选择 Kubai 图标",
		Width:  420,
		Height: 400,
		Header: func() {
			mgo.Column(c).FillWidth().Gap(u * 1.5).Children(func() {
				in := kit.SearchInput(c, query, kit.SearchInputOptions{
					Placeholder: "搜索图标（如：代码、火箭、猫咪、写作）",
					Label:       "搜索 Kubai 图标",
				})
				in.Element.FillWidth()
				mgo.Row(c).FillWidth().Wrap().Gap(u).AlignItems(mgo.Center).Children(func() {
					for _, tab := range icons.AgentKubaiCategories {
						tab := tab
						active := *cat == tab.ID && strings.TrimSpace(*query) == ""
						pill := mgo.ButtonBase(c.Key("kubai-cat:"+tab.ID)).
							Padding(u*0.6, u*1.8).Radius(999).
							Label(tab.Label).Selected(active).
							Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
						mcore.Ring(pill, k.Focus, 999)
						if active {
							pill.Background(k.Selection).Border(mtheme.BorderWidth, k.Accent)
						} else if pill.Hovered() {
							pill.Background(k.SurfaceHover).Border(mtheme.BorderWidth, k.Border.Mix(k.Accent, 0.35))
						} else {
							pill.Background(k.Surface).Border(mtheme.BorderWidth, k.Border)
						}
						pill.Children(func() {
							t := mgo.Text(c, tab.Label).FontSize(caption).SingleLine()
							if active {
								t.FontWeight(600).TextColor(k.Accent)
							} else {
								t.TextColor(k.TextMuted)
							}
						})
						if pill.Clicked() {
							*cat = tab.ID
							*query = ""
							sound.Play(sound.Select)
						}
					}
				})
			})
		},
	}, func() {
		items := filterAgentKubaiPresets(*cat, *query)
		if len(items) == 0 {
			mgo.Box(c).FillWidth().Padding(u * 5).Center().Children(func() {
				mgo.Column(c).Gap(u * 1.5).AlignItems(mgo.Center).Children(func() {
					icons.DrawKubai(c, "search", 26, k.TextMuted, false, false)
					mgo.Text(c, "未找到匹配的 Kubai 图标").FontSize(mcore.FontSize(c, mtheme.BodySize)).TextColor(k.TextMuted)
				})
			})
			return
		}

		const cols = 4
		mgo.Column(c).FillWidth().Gap(u * 1.5).Children(func() {
			for i := 0; i < len(items); i += cols {
				end := min(i+cols, len(items))
				mgo.Row(c).FillWidth().Gap(u * 1.5).Children(func() {
					for _, p := range items[i:end] {
						p := p
						selected := p.ID == curName
						cell := mgo.ButtonBase(c.Key("kubai-item:"+p.ID)).
							Grow(1).MinWidth(0).Basis(0).
							Padding(u*1.8, u).Radius(mtheme.CardRadius).
							Label(p.Label).Tooltip(p.Label + " (" + p.ID + ")").
							Selected(selected).Cursor(mgo.CursorPointer).
							Transition(mcore.ColorFade)
						mcore.Ring(cell, k.Focus, mtheme.CardRadius)
						switch {
						case selected:
							cell.Background(k.Selection).Border(mtheme.BorderWidth, k.Accent)
						case cell.Hovered():
							cell.Background(k.SurfaceHover).Border(mtheme.BorderWidth, k.Border.Mix(k.Accent, 0.45))
						default:
							cell.Background(k.Surface).Border(mtheme.BorderWidth, k.Border)
						}
						cell.Children(func() {
							mgo.Column(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
								if ic := icons.Kubai(p.ID); ic != nil {
									variant := kubai.Soft
									if selected || cell.Hovered() {
										variant = kubai.Color
									}
									ic.View(c, kubai.Options{
										Size:     26,
										Color:    k.Accent,
										Variant:  variant,
										Hovered:  cell.Hovered(),
										NoShadow: !selected && !cell.Hovered(),
									})
								}
								lbl := mgo.Text(c, p.Label).FontSize(caption).SingleLine().Ellipsis("…")
								if selected {
									lbl.FontWeight(600).TextColor(k.Accent)
								} else {
									lbl.TextColor(k.Text)
								}
							})
						})
						if cell.Clicked() {
							onPick(icons.KubaiRef(p.ID))
							sound.Play(sound.Select)
							*open = false
							cw.invalidate()
						}
					}
					for pad := end - i; pad < cols; pad++ {
						mgo.Box(c).Grow(1).MinWidth(0).Basis(0)
					}
				})
			}
		})
	})
}

func filterAgentKubaiPresets(category, query string) []icons.AgentKubaiPreset {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]icons.AgentKubaiPreset, 0, len(icons.AgentKubaiPresets))
	for _, p := range icons.AgentKubaiPresets {
		if q != "" {
			if strings.Contains(strings.ToLower(p.ID), q) ||
				strings.Contains(strings.ToLower(p.Label), q) ||
				strings.Contains(strings.ToLower(p.Keywords), q) {
				out = append(out, p)
			}
			continue
		}
		if category == "" || category == "all" || p.Category == category {
			out = append(out, p)
		}
	}
	return out
}
