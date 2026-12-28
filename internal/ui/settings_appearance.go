package ui

import (
	"chatgo/internal/config"
	"chatgo/internal/ui/assets"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// appearanceTab changes the theme mode, layout density and color theme.
func (cw *ChatWindow) appearanceTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).Gap(u * 3).MaxWidth(640).Children(func() {
			settingsGroup(c, "appearance:theme", "主题", "决定窗口的明暗模式与配色方案。",
				func() {
					mgo.Text(c, "主题模式").FontSize(small).TextColor(k.TextMuted)
					mode := int(cw.themeMode)
					kit.SegmentedControl(c, &mode, []kit.Segment{
						{Label: "跟随系统"}, {Label: "浅色"}, {Label: "深色"},
					}, kit.SegmentedControlOptions{Label: "主题模式", Equal: true})
					if mcore.Mode(mode) != cw.themeMode {
						cw.themeMode = mcore.Mode(mode)
						cw.saveAppearance()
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

			settingsGroup(c, "appearance:layout", "布局", "调整整体间距和控件高度；紧凑适合小屏幕，舒适留白更多。",
				func() {
					mgo.Text(c, "界面密度").FontSize(small).TextColor(k.TextMuted)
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
		mgo.Column(c).Gap(u * 3).MaxWidth(640).Children(func() {
			settingsGroup(c, "system:startup", "启动与后台", "控制托盘图标以及关闭窗口后的行为。", func() {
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
			})

			settingsGroup(c, "system:network", "网络代理", "模型请求、插件下载、渠道和远程 MCP 的出站网络。", func() {
				cw.proxyCard(c)
			})

			settingsGroup(c, "system:update", "更新", "通过 MyGo Updater 从官方发布自动更新，仅在打包安装后的应用中可用。",
				func() {
					if kit.Button(c, "检查更新", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
						updater.CheckForUpdates()
					}
				})

			settingsGroup(c, "system:about", "关于", "", func() {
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
