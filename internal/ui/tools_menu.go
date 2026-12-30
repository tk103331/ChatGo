package ui

import (
	"fmt"
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

type toolPane struct {
	name    string
	items   []selectItem
	query   *string
	search  string
	enabled func(string) bool
	set     func(string, bool)
}

func (cw *ChatWindow) toolItemList(prefix string) []selectItem {
	var out []selectItem
	for _, mt := range cw.toolMetas() {
		if strings.HasPrefix(mt.ID, prefix) {
			out = append(out, selectItem{ID: mt.ID, Title: mt.Label, Desc: mt.Desc})
		}
	}
	return out
}

func (cw *ChatWindow) skillItemList() []selectItem {
	var out []selectItem
	for _, id := range cw.visibleSkillIDs() {
		s := cw.skillByID(id)
		if s == nil {
			continue
		}
		out = append(out, selectItem{ID: id, Title: s.Name, Desc: s.Description})
	}
	return out
}

func (cw *ChatWindow) toolsMenu(c *mgo.Context) {
	panes := []toolPane{
		{
			name: "工具", items: cw.toolItemList("builtin:"), query: &cw.toolQuery,
			search: "搜索工具", enabled: cw.toolEnabled,
			set: func(id string, on bool) { cw.toolOn[id] = on },
		},
		{
			name: "MCP", items: cw.toolItemList("mcp:"), query: &cw.mcpQuery,
			search: "搜索 MCP 服务器", enabled: cw.toolEnabled,
			set: func(id string, on bool) { cw.toolOn[id] = on },
		},
		{
			name: "Skills", items: cw.skillItemList(), query: &cw.skills.menuQuery,
			search: "搜索 Skill", enabled: cw.skillRuntime,
			set: func(id string, on bool) { cw.setSkillRuntime(id, on) },
		},
	}
	counts := make([]int, len(panes))
	for i, p := range panes {
		for _, it := range p.items {
			if p.enabled(it.ID) {
				counts[i]++
			}
		}
	}
	b := kit.IconButton(c, icons.Must("sliders-horizontal"), "工具与技能", kit.IconButtonOptions{Variant: kit.Secondary}).
		Tooltip("工具与技能")
	open := mgo.Local(b, "composer-tools", func() bool { return false })
	if b.Clicked() {
		*open = !*open
	}
	tab := mgo.Local(b, "composer-tools-tab", func() int {
		for i, p := range panes {
			if len(p.items) > 0 {
				return i
			}
		}
		return 0
	})
	segments := make([]kit.Segment, len(panes))
	for i, p := range panes {
		segments[i] = kit.Segment{Label: toolTabLabel(p.name, counts[i])}
	}
	var body func() bool
	changed := false
	kit.Popover(c, b, open, kit.PopoverOptions{
		Label: "工具与技能", Width: 360, Height: 380,
		Header: func() {
			kit.SegmentedControl(c, tab, segments, kit.SegmentedControlOptions{Equal: true, Label: "工具类别"})
			p := panes[*tab]
			if len(p.items) == 0 {
				t := *tab
				body = func() bool {
					cw.emptyToolPane(c, t, open)
					return false
				}
				return
			}
			pinned, paneBody := selectListSplit(c, p.query, p.search, p.items, p.enabled, p.set)
			pinned()
			body = paneBody
		},
	}, func() {
		if body != nil {
			changed = body()
		}
	})
	if changed {
		if cw.currentAgent == "" {
			cw.saveChatSelection()
		}
		cw.clientDirty.Store(true)
		c.Invalidate()
	}
}

type approvalModeOption struct {
	mode  string
	short string
	title string
	desc  string
	icon  string
}

var approvalModeOptions = []approvalModeOption{
	{mode: "off", short: "自动执行", title: "关闭（自动执行）", desc: "所有工具直接执行，不再弹窗确认", icon: "lock-open"},
	{mode: "dangerous", short: "危险询问", title: "危险工具询问", desc: "命令行、文件写入、插件与 MCP 需确认", icon: "shield"},
	{mode: "all", short: "全部询问", title: "全部询问", desc: "每次工具调用前均需手动确认", icon: "lock"},
}

func approvalModeMeta(mode string) approvalModeOption {
	for _, opt := range approvalModeOptions {
		if opt.mode == mode {
			return opt
		}
	}
	return approvalModeOptions[1]
}

// toolApprovalMenu renders a compact composer button + popover to switch the
// tool approval policy (自动执行 / 危险询问 / 全部询问) without leaving chat.
func (cw *ChatWindow) toolApprovalMenu(c *mgo.Context) {
	if cw.cfg == nil {
		return
	}
	k := mcore.Tokens(c)
	d := mcore.Density(c)
	u := d.Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	cur := approvalModeMeta(cw.cfg.ToolApprovalMode())

	iconColor := k.Accent
	if cur.mode == "off" {
		iconColor = k.TextMuted
	}
	b := mgo.ButtonBase(c).Height(d.ControlHeight()).Shrink(0).
		Padding(0, u*2).Gap(u).AlignItems(mgo.Center).
		Radius(mtheme.ControlRadius).Background(k.Background).
		Border(mtheme.BorderWidth, k.Border).
		Label("工具审批：" + cur.short).
		Tooltip("工具审批：" + cur.title + "（" + cur.desc + "）").
		Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
	mcore.Ring(b, k.Focus, mtheme.ControlRadius)
	open := mgo.Local(b, "composer-approval", func() bool { return false })
	if b.Hovered() || *open {
		b.Background(k.SurfaceHover).BorderColor(k.Border.Mix(k.Accent, 0.45))
	}
	b.Children(func() {
		icons.DrawKubai(c, cur.icon, 14, iconColor, cur.mode != "off", b.Hovered()).Shrink(0)
		mgo.Text(c, cur.short).FontSize(caption).TextColor(k.Text).SingleLine()
		mgo.Icon(c, icons.Must("chevron-down")).Size(11, 11).TextColor(k.TextMuted).Shrink(0)
	})
	if b.Clicked() {
		*open = !*open
		if *open {
			sound.Play(sound.Open)
		}
	}
	kit.Popover(c, b, open, kit.PopoverOptions{
		Title: "工具审批", Width: 276, Up: true,
	}, func() {
		mgo.Column(c).FillWidth().Gap(u).Children(func() {
			for _, opt := range approvalModeOptions {
				opt := opt
				active := opt.mode == cur.mode
				row := mgo.ButtonBase(c.Key("approval-opt:"+opt.mode)).FillWidth().
					Padding(u*1.5, u*2).Gap(u * 1.5).AlignItems(mgo.Center).
					Radius(mtheme.ControlRadius).Label(opt.title).Selected(active).
					Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
				mcore.Ring(row, k.Focus, mtheme.ControlRadius)
				if active {
					row.Background(k.Selection)
				} else if row.Hovered() {
					row.Background(k.SurfaceHover)
				}
				row.Children(func() {
					icCol := k.TextMuted
					if active {
						icCol = k.Accent
					}
					icons.DrawKubai(c, opt.icon, 16, icCol, active, row.Hovered()).Shrink(0)
					mgo.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						t := mgo.Text(c, opt.title).FontSize(caption).FontWeight(500).SingleLine()
						if active {
							t.FontWeight(600).TextColor(k.Accent)
						}
						mgo.Text(c, opt.desc).FontSize(caption - 1).TextColor(k.TextMuted).MaxLines(2)
					})
					if active {
						icons.DrawKubai(c, "circle-check", 15, k.Accent, true, false).Shrink(0)
					}
				})
				if row.Clicked() {
					if !active {
						cw.cfg.ToolApproval = opt.mode
						_ = config.SaveConfig(cw.cfg)
						sound.Play(sound.Select)
						cw.toast("工具审批已切换为「"+opt.short+"」", mcore.SeveritySuccess)
						cw.invalidate()
					}
					*open = false
				}
			}
			mgo.Box(c).FillWidth().Height(1).Background(k.Border.Alpha(0.75))
			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
				note := "可按工具或参数配置审批规则"
				if n := len(cw.cfg.ApprovedTools); n > 0 {
					note = fmt.Sprintf("已始终允许 %d 个工具", n)
				}
				mgo.Text(c, note).FontSize(caption - 1).TextColor(k.TextMuted).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				if kit.Button(c, "更多设置", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("settings")}).Clicked() {
					*open = false
					cw.openSettingsTab("tools")
				}
			})
		})
	})
}

func toolTabLabel(name string, on int) string {
	if on == 0 {
		return name
	}
	return fmt.Sprintf("%s (%d)", name, on)
}

func (cw *ChatWindow) emptyToolPane(c *mgo.Context, tab int, open *bool) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	names := []string{"工具", "MCP", "Skills"}
	iconNames := []string{"tools", "mcp", "brain"}
	name := names[tab]
	mgo.Column(c).FillWidth().Padding(u*8, u*3).Gap(u * 2).AlignItems(mgo.Center).Children(func() {
		icons.DrawKubaiBadge(c, iconNames[tab], 44, 24, k.Accent, true, false)
		mgo.Text(c, "没有可用的"+name+"，请先在设置中启用。").
			FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
		if kit.Button(c, "去配置"+name, kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("settings")}).Clicked() {
			*open = false
			switch tab {
			case 0:
				cw.openSettingsTab("tools")
			case 1:
				cw.goConfigure(sectionMCP)
			case 2:
				cw.goConfigure(sectionSkill)
			}
		}
	})
}
