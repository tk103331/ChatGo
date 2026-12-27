package ui

import (
	"chatgo/internal/config"
	"chatgo/internal/ui/assets"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

func (cw *ChatWindow) shortcutTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).Gap(u * 2).MaxWidth(720).Children(func() {
			mgo.Text(c, "快捷键").FontWeight(600)
			if cw.settings.shortcut.err != "" {
				mgo.Text(c, cw.settings.shortcut.err).TextColor(k.Danger).FontSize(small)
			}
			mgo.Text(c, "快捷对话（紧凑窗口）").FontSize(small).TextColor(k.TextMuted)
			f := &cw.settings.shortcut
			kit.TextInput(c, &f.value, kit.TextInputOptions{
				Label: "快捷对话快捷键", Placeholder: defaultQuickShortcut,
			})
			mgo.Text(c, "示例：CmdOrCtrl+Shift+Space、Alt+Space、CmdOrCtrl+Shift+K").
				FontSize(small).TextColor(k.TextMuted)
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary}).Clicked() {
					cw.cfg.QuickChatShortcut = strings.TrimSpace(f.value)
					cw.saveQuickShortcut()
					cw.toast("快捷键已更新", mcore.SeveritySuccess)
				}
				if kit.Button(c, "恢复默认", kit.ButtonOptions{Variant: kit.Outline}).Clicked() {
					f.value = defaultQuickShortcut
					cw.cfg.QuickChatShortcut = defaultQuickShortcut
					cw.saveQuickShortcut()
					cw.toast("已恢复默认快捷键", mcore.SeveritySuccess)
				}
			})
			action := 0
			if cw.quickChatStartsNew() {
				action = 1
			}
			mgo.Text(c, "按快捷键打开时").FontSize(small).TextColor(k.TextMuted)
			kit.SegmentedControl(c, &action, []kit.Segment{
				{Label: "继续上次会话"}, {Label: "新建会话"},
			}, kit.SegmentedControlOptions{Label: "快捷对话打开时的默认行为", Equal: true})
			if (action == 1) != cw.quickChatStartsNew() {
				cw.cfg.QuickChatAction = config.QuickChatContinue
				if action == 1 {
					cw.cfg.QuickChatAction = config.QuickChatNew
				}
				_ = config.SaveConfig(cw.cfg)
				cw.toast("快捷对话默认行为已更新", mcore.SeveritySuccess)
			}
			mgo.Text(c, "「继续上次会话」会回到当前或最近的会话；「新建会话」每次按快捷键都会开始一个新对话。").
				FontSize(small).TextColor(k.TextMuted)

			mgo.Text(c, "快捷任务浮窗").FontSize(small).TextColor(k.TextMuted)
			if f.panelErr != "" {
				mgo.Text(c, f.panelErr).TextColor(k.Danger).FontSize(small)
			}
			kit.TextInput(c, &f.panelValue, kit.TextInputOptions{
				Label: "快捷任务快捷键", Placeholder: defaultQuickPanelShortcut,
			})
			mgo.Text(c, "打开快捷任务浮窗；与上面的紧凑窗口快捷键相互独立").
				FontSize(small).TextColor(k.TextMuted)
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary}).Clicked() {
					cw.savePanelShortcut()
					cw.toast("快捷任务快捷键已更新", mcore.SeveritySuccess)
				}
				if kit.Button(c, "恢复默认", kit.ButtonOptions{Variant: kit.Outline}).Clicked() {
					f.panelValue = defaultQuickPanelShortcut
					cw.cfg.QuickPanel.Shortcut = defaultQuickPanelShortcut
					cw.savePanelShortcut()
					cw.toast("已恢复默认快捷键", mcore.SeveritySuccess)
				}
			})
		})
	})
}

// appearanceTab changes the theme mode and color theme.

func (cw *ChatWindow) appearanceTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).Gap(u * 2).MaxWidth(560).Children(func() {
			mgo.Text(c, "外观").FontWeight(600)
			mgo.Text(c, "主题模式").FontSize(small).TextColor(k.TextMuted)
			mode := int(cw.themeMode)
			kit.SegmentedControl(c, &mode, []kit.Segment{
				{Label: "跟随系统"}, {Label: "浅色"}, {Label: "深色"},
			}, kit.SegmentedControlOptions{Label: "主题模式", Equal: true})
			if mcore.Mode(mode) != cw.themeMode {
				cw.themeMode = mcore.Mode(mode)
				cw.saveAppearance()
			}
			mgo.Text(c, "界面密度").FontWeight(600)
			mgo.Text(c, "调整整体间距和控件高度；紧凑适合小屏幕，舒适留白更多。").
				FontSize(small).TextColor(k.TextMuted)
			densities := []mtheme.Density{mtheme.Compact, mtheme.DefaultDensity, mtheme.Comfortable}
			densityIdx := 1
			for i, d := range densities {
				if d == cw.density {
					densityIdx = i
				}
			}
			kit.SegmentedControl(c, &densityIdx, []kit.Segment{
				{Label: "紧凑"}, {Label: "默认"}, {Label: "舒适"},
			}, kit.SegmentedControlOptions{Label: "界面密度", Equal: true})
			if densities[densityIdx] != cw.density {
				cw.density = densities[densityIdx]
				cw.saveAppearance()
				cw.toast("界面密度已更新", mcore.SeveritySuccess)
			}
			mgo.Text(c, "颜色主题").FontWeight(600)
			mgo.Text(c, "每种颜色主题都提供浅色与深色两套配色，随「主题模式」自动切换。").
				FontSize(small).TextColor(k.TextMuted)
			mgo.Column(c).Gap(u * 2).FillWidth().Children(func() {
				for i := 0; i < len(mtheme.Themes); i += 3 {
					mgo.Row(c).Gap(u * 2).FillWidth().AlignItems(mgo.Start).Children(func() {
						for j := i; j < i+3 && j < len(mtheme.Themes); j++ {
							cw.colorThemeCard(c, mtheme.Themes[j])
						}
						for j := len(mtheme.Themes); j < i+3; j++ {
							mgo.Box(c).Grow(1)
						}
					})
				}
			})
		})
	})
}

// colorThemeCard is one selectable theme, previewed as a light and a dark
// card side by side, as the appearance settings show them.
func (cw *ChatWindow) colorThemeCard(c *mgo.Context, t mtheme.Theme) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	selected := cw.colorTheme.Name == t.Name
	b := mgo.ButtonBase(c.Key("theme:"+t.Name)).Grow(1).MinWidth(0).Padding(u*2).Gap(u).
		AlignItems(mgo.Center).Justify(mgo.Center).Radius(k.Radius).Background(k.Surface).
		Border(mtheme.BorderWidth, k.Border).Label(t.Label).Selected(selected)
	switch {
	case selected:
		b.Background(k.Surface).TextColor(k.Text).BorderColor(k.Accent).BorderWidth(2)
	case b.Hovered():
		b.Background(k.SurfaceHover)
	}
	b.Children(func() {
		mgo.Column(c).Gap(u).AlignItems(mgo.Center).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				themeCardPreview(c, t, false)
				themeCardPreview(c, t, true)
			})
			label := mgo.Text(c, t.Label).FontSize(small).SingleLine()
			if selected {
				label.FontWeight(600).TextColor(k.Accent)
			}
		})
	})
	if b.Clicked() && !selected {
		cw.colorTheme = t
		cw.saveAppearance()
	}
}

// themeCardPreview is one half of a theme card: a page background with the
// theme's accent as a pill across it.
func themeCardPreview(c *mgo.Context, t mtheme.Theme, dark bool) {
	u := mcore.Density(c).Unit()
	lightBG, darkBG := t.Cards()
	bg, accent := lightBG, lightBG
	if dark {
		bg = darkBG
	}
	if t.Name == mtheme.DefaultName {
		accent = mgo.LightTheme().Accent
		if dark {
			accent = mgo.DarkTheme().Accent
		}
	} else {
		accent = mgo.Hex(t.Accent.Light)
		if dark {
			accent = mgo.Hex(t.Accent.Dark)
		}
	}
	mgo.Box(c).Width(u*13).Height(u*9).Shrink(0).Radius(mtheme.ControlRadius).
		Background(bg).Border(mtheme.BorderWidth, accent).Center().Children(func() {
		mgo.Box(c).Width(u * 7).Height(u * 2.2).Radius(u).Background(accent)
	})
}

func (cw *ChatWindow) systemTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).Gap(u * 2).MaxWidth(560).Children(func() {
			mgo.Text(c, "系统").FontWeight(600)
			if kit.SwitchRow(c, &cw.cfg.ShowTrayIcon, "显示托盘图标", kit.SwitchRowOptions{
				Hint: "在系统托盘 / 菜单栏显示 ChatGo 图标。点击图标打开程序，右键菜单可快速新建会话并进入最近会话。",
			}).Changed() {
				cw.saveSystemSettings()
			}
			if kit.SwitchRow(c, &cw.cfg.RunInBackground, "允许后台运行（关闭窗口时最小化到托盘）", kit.SwitchRowOptions{
				Hint: "关闭窗口时不退出程序，而是隐藏到托盘继续后台运行（自动启用托盘图标）。",
			}).Changed() {
				cw.saveSystemSettings()
			}
			cw.proxyCard(c)
			mgo.Text(c, "更新").FontWeight(600)
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				if kit.Button(c, "检查更新", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
					updater.CheckForUpdates()
				}
				mgo.Text(c, "通过 MyGo Updater 从官方发布自动更新，仅在打包安装后的应用中可用。").
					FontSize(small).TextColor(k.TextMuted)
			})
			mgo.Text(c, "关于").FontWeight(600)
			mgo.Row(c).Gap(u * 2).AlignItems(mgo.Center).Children(func() {
				mgo.Icon(c, assets.BrandMark()).Size(48, 48).TextColor(k.Accent)
				mgo.Column(c).Gap(u / 2).Children(func() {
					mgo.Text(c, "ChatGo").FontWeight(600)
					mgo.Text(c, "版本 "+cw.appVersion()).FontSize(small).TextColor(k.TextMuted)
					mgo.Text(c, "MyGo 原生 UI · MIT 许可").FontSize(small).TextColor(k.TextMuted)
				})
			})
		})
	})
}

// appVersion returns the packaged version, or a dev marker when unbundled.
func (cw *ChatWindow) appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return "(开发版)"
}

func (cw *ChatWindow) saveSystemSettings() {
	if cw.cfg.RunInBackground {
		cw.cfg.ShowTrayIcon = true
	}
	_ = config.SaveConfig(cw.cfg)
	cw.syncTray()
	cw.toast("系统设置已保存", mcore.SeveritySuccess)
}
