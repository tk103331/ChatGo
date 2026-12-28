package ui

import (
	"chatgo/internal/ui/assets"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

const navItemSize float32 = 44

type navSection int

const (
	sectionChat navSection = iota
	sectionApps
	sectionRoom
	sectionAgent
	sectionSkill
	sectionAuto
	sectionBoard
	sectionKnowledge
	sectionMCP
	sectionStats
	sectionSettings
)

// The rail and quick open share the same pages and display order.
var navPages = []struct {
	section               navSection
	label, icon, keywords string
}{
	{sectionChat, "对话", "message-square", "chat 会话 聊天 返回"},
	{sectionRoom, "群聊", "users", "room 群组 多人"},
	{sectionAuto, "自动任务", "clock", "task cron 定时任务 计划"},
	{sectionBoard, "看板", "columns-2", "board kanban 待办 卡片"},
	{sectionAgent, "Agent", "bot", "智能体 自定义 助手"},
	{sectionSkill, "Skill", "brain", "技能 skills"},
	{sectionKnowledge, "知识库", "file-text", "knowledge kb 文档"},
	{sectionMCP, "MCP", "layout-grid", "服务器 市场 工具 server"},
	{sectionStats, "统计", "chart-column", "stats usage token 用量 费用 成本"},
	{sectionSettings, "设置", "settings", "settings 偏好 配置"},
}

// navRail is the persistent leftmost icon menu bar.
func (cw *ChatWindow) navRail(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Column(c).Width(60).Shrink(0).FillHeight().Background(k.Surface).
		BorderWidth(0, mtheme.BorderWidth, 0, 0).BorderColor(k.Border).
		Padding(u).Gap(u).AlignItems(mgo.Center).Children(func() {
		// Keep settings reachable at the minimum window height, even with
		// the extra web control enabled.
		mgo.Scroll(c).FillWidth().Grow(1).MinHeight(0).Gap(u).AlignItems(mgo.Center).Children(func() {
			for _, page := range navPages {
				switch page.section {
				case sectionSettings:
					continue
				case sectionMCP:
					cw.navItemSVG(c, page.label, assets.MCPLogo(), page.section)
				default:
					cw.navItem(c, page.label, page.icon, page.section)
				}
			}
		})
		if cw.cfg.WebEnabled {
			cw.webNavItem(c)
		}
		label := "外观：" + themeModeLabel(cw.themeMode)
		mode := mcore.IconAction(c, icons.Must(themeModeIcon(cw.themeMode)), label)
		mcore.TooltipEnd(c, mode, label)
		if mode.Clicked() {
			cw.cycleTheme()
		}
		cw.navItem(c, "设置", "settings", sectionSettings)
	})
}

func (cw *ChatWindow) navItem(c *mgo.Context, label, icon string, section navSection) {
	cw.navRailButton(c, label, icons.Must(icon), section)
}

// navItemSVG is navItem for a brand mark drawn from an SVG, tinted to match.
func (cw *ChatWindow) navItemSVG(c *mgo.Context, label string, svg *mgo.SVG, section navSection) {
	if svg == nil {
		cw.navItem(c, label, "layout-grid", section)
		return
	}
	cw.navRailButton(c, label, svg, section)
}

func (cw *ChatWindow) navRailButton(c *mgo.Context, label string, svg *mgo.SVG, section navSection) {
	k := mcore.Tokens(c)
	active := cw.section == section
	b := mgo.ButtonBase(c).Size(navItemSize, navItemSize).Shrink(0).
		Radius(mtheme.ControlRadius).Label(label).Selected(active).
		FocusRing(false).Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
	fg := k.TextMuted
	if active {
		b.Background(k.Selection)
		fg = k.Text
	} else if b.Hovered() {
		b.Background(k.SurfaceHover)
		fg = k.Text
	}
	accent, focus := k.Accent, k.Focus
	ringVisible := b.FocusVisible()
	b.DrawOver(func(p *mgo.Painter, r mgo.Rect) {
		if active {
			barW, barH := float32(3), float32(18)
			p.Fill(mgo.Rect{X: r.X + 2, Y: r.Y + (r.H-barH)/2, W: barW, H: barH}, accent, barW/2)
		}
		if ringVisible {
			mcore.FocusRing(p, r, mtheme.ControlRadius, focus)
		}
	})
	b.TextColor(fg)
	b.Children(func() { mgo.Icon(c, svg).Size(20, 20).TextColor(fg) })
	mcore.TooltipEnd(c, b, label)
	if b.Clicked() {
		cw.goSection(section)
	}
}

// goSection switches the navigation section, restoring the user's normal
// conversation when leaving the Apps section.
func (cw *ChatWindow) goSection(section navSection) {
	if cw.section == sectionApps && section != sectionApps {
		cw.appActive = ""
		if cw.preAppConvID != "" {
			cw.selectConversation(cw.preAppConvID)
			cw.preAppConvID = ""
		}
	}
	cw.section = section
}

// goConfigure leaves the quick interface and opens a navigation section.
func (cw *ChatWindow) goConfigure(section navSection) {
	if cw.quickMode {
		cw.toggleQuickMode()
	}
	cw.goSection(section)
	cw.invalidate()
}

// sectionView renders the page for the current section.
func (cw *ChatWindow) sectionView(c *mgo.Context) {
	switch cw.section {
	case sectionApps:
		if cw.appActive == "" {
			cw.appsPage(c)
		} else {
			cw.appWorkspace(c)
		}
	case sectionRoom:
		cw.roomsPage(c)
	case sectionAgent:
		cw.agentsPage(c)
	case sectionSkill:
		cw.skillsPage(c)
	case sectionAuto:
		cw.autoTasksPage(c)
	case sectionBoard:
		cw.boardPage(c)
	case sectionKnowledge:
		cw.knowledgePage(c)
	case sectionMCP:
		cw.mcpPage(c)
	case sectionStats:
		cw.statsPage(c)
	case sectionSettings:
		cw.settingsPage(c)
	default:
		if cw.mode == modeHome {
			cw.homeView(c)
		} else {
			cw.chatView(c)
		}
	}
}

func themeModeLabel(m mcore.Mode) string {
	switch m {
	case mcore.Light:
		return "浅色"
	case mcore.Dark:
		return "深色"
	default:
		return "跟随系统"
	}
}

func themeModeIcon(m mcore.Mode) string {
	switch m {
	case mcore.Light:
		return "sun"
	case mcore.Dark:
		return "moon"
	default:
		return "palette"
	}
}
