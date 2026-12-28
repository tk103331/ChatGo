// The desktop's agent picker pieces: a rail categorising every assistant by
// Agent — Chat, each custom agent, each ACP connection, each with its own
// mark — and a searchable list beside it.
package ui

import (
	"fmt"
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// agentPickItem is one row of the agent picker.
type agentPickItem struct {
	ref      string // "", "agent:Name", "acp:Name", "a2a:Name" or "agui:Name"
	label    string
	detail   string
	disabled bool
}

// agentPickItems lists every assistant in the picker's order: the built-in
// Chat, the custom agents, the enabled ACP connections, then remote A2A
// agents.
func (cw *ChatWindow) agentPickItems() []agentPickItem {
	out := []agentPickItem{{
		ref: "", label: chatAgentName, detail: "内置助手，可用全部模型与工具",
	}}
	for _, a := range cw.cfg.Agents {
		detail := a.Description
		if detail == "" {
			detail = agentPickModelsSummary(len(a.Models))
		}
		out = append(out, agentPickItem{ref: "agent:" + a.Name, label: a.Name, detail: detail})
	}
	for _, conn := range cw.cfg.ACPAgents {
		if conn.Disabled {
			continue
		}
		cmd := strings.TrimSpace(conn.Command + " " + strings.Join(conn.Args, " "))
		detail := cmd
		disabled := cw.acpModelError(conn.Name) != ""
		if disabled {
			detail = "加载失败"
		}
		out = append(out, agentPickItem{
			ref: "acp:" + conn.Name, label: conn.Name, detail: detail, disabled: disabled,
		})
	}
	for _, conn := range cw.cfg.A2AAgents {
		if conn.Disabled {
			continue
		}
		detail := conn.Description
		if detail == "" {
			detail = conn.URL
		}
		out = append(out, agentPickItem{
			ref: "a2a:" + conn.Name, label: conn.Name, detail: detail,
		})
	}
	for _, conn := range cw.cfg.AGUIAgents {
		if conn.Disabled {
			continue
		}
		detail := conn.Description
		if detail == "" {
			detail = conn.URL
		}
		out = append(out, agentPickItem{
			ref: "agui:" + conn.Name, label: conn.Name, detail: detail,
		})
	}
	return out
}

// agentPickModelsSummary words a whitelist size for a row's detail.
func agentPickModelsSummary(n int) string {
	if n == 0 {
		return "全部模型"
	}
	if n == 1 {
		return "1 个模型"
	}
	return fmt.Sprintf("%d 个模型", n)
}

// agentPickLabel names the agent a picker shows as chosen.
func agentPickLabel(ref string) string {
	if ref == "" {
		return chatAgentName
	}
	ref = strings.TrimPrefix(ref, "agent:")
	ref = strings.TrimPrefix(ref, "acp:")
	ref = strings.TrimPrefix(ref, "a2a:")
	return strings.TrimPrefix(ref, "agui:")
}

// agentPickMark draws an assistant's mark: the chat icon, the agent's own
// avatar, or the ACP connection's brand.
func (cw *ChatWindow) agentPickMark(c *mgo.Context, ref string, size float32) {
	switch {
	case ref == "":
		mgo.Icon(c, icons.Must(chatAgentIcon)).Size(size, size).Shrink(0).
			TextColor(mcore.Tokens(c).Accent)
	case strings.HasPrefix(ref, "acp:"):
		cw.acpLeading(c, strings.TrimPrefix(ref, "acp:"), size)
	case strings.HasPrefix(ref, "a2a:"), strings.HasPrefix(ref, "agui:"):
		mgo.Icon(c, icons.Must("globe")).Size(size, size).Shrink(0).
			TextColor(mcore.Tokens(c).Accent)
	default:
		cw.agentMarkByName(c, strings.TrimPrefix(ref, "agent:"), size)
	}
}

// agentPickerChip opens the searchable agent list from the new-session row.
func (cw *ChatWindow) agentPickerChip(c *mgo.Context, current *string, onPick func(string)) {
	b := kit.Button(c, agentPickLabel(*current), kit.ButtonOptions{
		Variant: kit.Ghost, Foreground: mcore.Tokens(c).Text, Chevron: true,
		Leading: func() { cw.agentPickMark(c, *current, 16) },
	})
	b.MinHeight(createPickerHeight).MaxWidth(createPickerWidth).
		Justify(mgo.Start).Description("Agent").Tooltip("选择 Agent")
	cw.agentPickerPopover(c, b, current, onPick)
}

// agentPickerPopover wires a trigger to the searchable agent list.
func (cw *ChatWindow) agentPickerPopover(c *mgo.Context, b mgo.Element, current *string, onPick func(string)) {
	open := mgo.Local(b, "agentpicker.open", func() bool { return false })
	query := mgo.Local(b, "agentpicker.query", func() string { return "" })
	if b.Clicked() {
		*open = !*open
		*query = ""
	}
	if !*open {
		return
	}
	var search pickerSearch
	kit.Popover(c, b, open, kit.PopoverOptions{
		Label: "选择 Agent", Width: 460, Up: true,
		MaxHeight: mcore.Density(c).Unit() * 120,
		// The search field is pinned above the list, so it stays put while
		// the agents scroll.
		Header: func() { search = searchPicker(c, query, "搜索 Agent") },
	}, func() {
		cw.agentPickerList(c, current, onPick, *query, search, func() { *open = false })
	})
}

// agentPickerList is the picker's agent list, narrowed by the search.
func (cw *ChatWindow) agentPickerList(c *mgo.Context, current *string, onPick func(string), query string, search pickerSearch, close func()) {
	items := cw.agentPickItems()
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	q := strings.ToLower(strings.TrimSpace(query))
	initial := -1
	var rows []agentPickItem
	for _, it := range items {
		if q != "" && !strings.Contains(strings.ToLower(it.label), q) &&
			!strings.Contains(strings.ToLower(it.detail), q) {
			continue
		}
		if q == "" && it.ref == *current {
			initial = len(rows)
		}
		rows = append(rows, it)
	}
	selected := search.navigate(len(rows), initial, func(i int) bool { return rows[i].disabled })
	if len(rows) == 0 {
		mgo.Text(c, "没有匹配的 Agent").FontSize(caption).TextColor(k.TextMuted).
			Padding(u * 3)
		return
	}
	mgo.Column(c).FillWidth().Gap(u * 0.5).Children(func() {
		for i, it := range rows {
			on := it.ref == *current
			row := mgo.ButtonBase(c).FillWidth().MinHeight(mcore.Density(c).ControlHeight()).
				Padding(u, u*2).Gap(u).AlignItems(mgo.Center).Justify(mgo.Start).
				Radius(mtheme.ControlRadius).Label(it.label)
			if it.disabled {
				row.Opacity(0.5)
			} else if i == selected {
				row.Background(k.Selection)
				if search.moved {
					row.ScrollIntoView()
				}
			} else if row.Hovered() {
				row.Background(k.SurfaceHover)
			}
			row.Children(func() {
				cw.agentPickMark(c, it.ref, u*4.5)
				mgo.Text(c, it.label).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				if on {
					mgo.Icon(c, icons.Must("check")).Size(u*4, u*4).Shrink(0).
						TextColor(k.Accent)
				}
			})
			if !it.disabled && (row.Clicked() || i == selected && search.input.Submitted()) {
				onPick(it.ref)
				close()
			}
		}
	})
}

// agentPickerBody is the picker's search field and list, factored out for
// tests.
func (cw *ChatWindow) agentPickerBody(c *mgo.Context, current *string, onPick func(string), query *string, close func()) {
	search := searchPicker(c, query, "搜索 Agent")
	cw.agentPickerList(c, current, onPick, *query, search, close)
}
