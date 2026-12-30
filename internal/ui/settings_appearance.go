package ui

import (
	"testing"

	"chatgo/internal/config"
	"chatgo/internal/ui/assets"

	cdisp "github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/fx"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// appearanceTab changes the theme mode, layout density and color theme.
func (cw *ChatWindow) appearanceTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	cols := 3
	if managementColumns(c) == 1 {
		cols = 2
	}
	settingsScroll(c, func() {
		settingsGroup(c, "appearance:theme", "主题", "决定窗口的明暗模式与配色方案。",
			func() {
				mgo.Text(c, "主题模式").FontSize(small).TextColor(k.TextMuted)
				mode := int(cw.themeMode)
				kit.SegmentedControl(c, &mode, []kit.Segment{
					{Label: "跟随系统"}, {Label: "浅色"}, {Label: "深色"},
				}, kit.SegmentedControlOptions{Label: "主题模式", Equal: true})
				if mcore.Mode(mode) != cw.themeMode {
					cw.themeMode = mcore.Mode(mode)
					sound.Play(sound.Select)
					cw.saveAppearance()
				}
				mgo.Text(c, "颜色主题").FontWeight(600)
				mgo.Text(c, "每种颜色主题都提供浅色与深色两套配色，随「主题模式」自动切换。").
					FontSize(small).TextColor(k.TextMuted)
				mgo.Column(c).Gap(u * 2).FillWidth().Children(func() {
					for i := 0; i < len(mtheme.Themes); i += cols {
						mgo.Row(c).Gap(u * 2).FillWidth().AlignItems(mgo.Start).Children(func() {
							for j := i; j < i+cols && j < len(mtheme.Themes); j++ {
								cw.colorThemeCard(c, mtheme.Themes[j])
							}
							for j := len(mtheme.Themes); j < i+cols; j++ {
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
					sound.Play(sound.Select)
					cw.saveAppearance()
					cw.toast("界面密度已更新", mcore.SeveritySuccess)
				}
			})

		settingsGroup(c, "appearance:feedback", "图标与交互反馈", "在 Kubai 分层动效图标与经典 Lucide 线性图标之间实时切换，并管理界面交互音效。",
			func() {
				mgo.Text(c, "图标风格").FontWeight(600)
				mgo.Text(c, "点击下方卡片立即切换全界面图标体系，无需重启。").
					FontSize(small).TextColor(k.TextMuted)
				mgo.Row(c).FillWidth().Gap(u * 2).AlignItems(mgo.Stretch).Children(func() {
					cw.iconStyleCard(c, true, "Kubai 动效图标", "双层配色 · 悬停微动效")
					cw.iconStyleCard(c, false, "Lucide 线性图标", "极简线条 · 经典清爽")
				})
				uiSoundOn := cw.cfg.UISoundEnabled()
				if kit.SwitchRow(c, &uiSoundOn, "界面交互音效", kit.SwitchRowOptions{
					Hint: "开启后在操作控件和收到提示时播放轻微反馈音效，关闭后完全静音。",
				}).Changed() {
					v := uiSoundOn
					cw.cfg.UISound = &v
					if !testing.Testing() {
						sound.SetEnabled(uiSoundOn)
						if uiSoundOn {
							sound.Play(sound.Toggle)
						}
					}
					_ = config.SaveConfig(cw.cfg)
				}
			})

		settingsGroup(c, "appearance:backdrop", "新建会话背景特效", "为首页与「新会话」画布选择 CrychicUI 内置背景动效；可随时切换为纯净无特效。",
			func() {
				cw.appearanceBackdropPickerRow(c)
			})
	})
}

// iconStyleCard renders a live visual preview card for choosing between
// Kubai layered animated icons and classic linear Lucide icons.
func (cw *ChatWindow) iconStyleCard(c *mgo.Context, useKubai bool, title, subtitle string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	selected := cw.cfg.KubaiIconsEnabled() == useKubai
	key := "icon-style:lucide"
	if useKubai {
		key = "icon-style:kubai"
	}
	b := mgo.ButtonBase(c.Key(key)).Grow(1).MinWidth(0).Basis(0).
		Padding(u*2.5).Radius(mtheme.CardRadius).Background(k.Background).
		Label(title).Selected(selected).
		Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
	mcore.Ring(b, k.Focus, mtheme.CardRadius)
	if selected {
		b.Background(k.Selection).TextColor(k.Text).Border(2, k.Accent)
	} else {
		applyCardHoverGlow(b, k)
		if b.Hovered() {
			b.Background(k.SurfaceHover)
		}
	}
	hovered := b.Hovered()
	b.Children(func() {
		mgo.Column(c).FillWidth().Gap(u * 1.5).AlignItems(mgo.Center).Children(func() {
			samples := []string{"chat", "bot", "brain", "sparkles", "settings"}
			mgo.Row(c).FillWidth().Padding(u*2, u*2).Gap(u * 2.5).
				AlignItems(mgo.Center).Justify(mgo.Center).
				Radius(mtheme.ControlRadius).Background(k.Surface).
				Border(mtheme.BorderWidth, k.Border).Children(func() {
				for _, name := range samples {
					if useKubai {
						icons.DrawKubaiPreview(c, name, 20, k.Accent, selected || hovered, hovered).Shrink(0)
					} else {
						col := k.TextMuted
						if selected || hovered {
							col = k.Accent
						}
						icons.DrawLucidePreview(c, name, 18, col).Shrink(0)
					}
				}
			})
			mgo.Column(c).Gap(u / 2).AlignItems(mgo.Center).Children(func() {
				mgo.Row(c).Gap(u / 2).AlignItems(mgo.Center).Children(func() {
					if selected {
						icons.DrawKubai(c, "circle-check", 14, k.Accent, true, false).Shrink(0)
					}
					lbl := mgo.Text(c, title).FontWeight(600).SingleLine()
					if selected {
						lbl.TextColor(k.Accent)
					}
				})
				mgo.Text(c, subtitle).FontSize(small).TextColor(k.TextMuted).SingleLine()
			})
		})
	})
	if b.Clicked() && !selected {
		v := useKubai
		cw.cfg.KubaiIcons = &v
		icons.SetKubaiEnabled(useKubai)
		sound.Play(sound.Select)
		_ = config.SaveConfig(cw.cfg)
		cw.invalidate()
	}
}

// colorThemeCard is one selectable theme, previewed as a light and a dark
// card side by side, as the appearance settings show them.
func (cw *ChatWindow) colorThemeCard(c *mgo.Context, t mtheme.Theme) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	selected := cw.colorTheme.Name == t.Name || (cw.colorTheme.Name == "" && t.Name == mtheme.DefaultName)
	b := mgo.ButtonBase(c.Key("theme:"+t.Name)).Grow(1).MinWidth(0).Padding(u*2).Gap(u).
		AlignItems(mgo.Center).Justify(mgo.Center).Radius(mtheme.CardRadius).Background(k.Background).
		Label(t.Label).Selected(selected).
		Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
	mcore.Ring(b, k.Focus, mtheme.CardRadius)
	switch {
	case selected:
		b.Background(k.Selection).TextColor(k.Text).Border(2, k.Accent)
	default:
		applyCardHoverGlow(b, k)
		if b.Hovered() {
			b.Background(k.SurfaceHover)
		}
	}
	b.Children(func() {
		mgo.Column(c).Gap(u).AlignItems(mgo.Center).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				themeCardPreview(c, t, false)
				themeCardPreview(c, t, true)
			})
			mgo.Row(c).Gap(u / 2).AlignItems(mgo.Center).Children(func() {
				if selected {
					icons.DrawKubai(c, "circle-check", 13, k.Accent, true, false).Shrink(0)
				}
				label := mgo.Text(c, t.Label).FontSize(small).SingleLine()
				if selected {
					label.FontWeight(600).TextColor(k.Accent)
				}
			})
		})
	})
	if b.Clicked() && !selected {
		cw.colorTheme = t
		sound.Play(sound.Select)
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
	settingsScroll(c, func() {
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
				if kit.Button(c, "检查更新", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw")}).Clicked() {
					updater.CheckForUpdates()
				}
			})

		settingsGroup(c, "system:about", "关于", "", func() {
			mgo.Row(c).Gap(u * 3).AlignItems(mgo.Center).Children(func() {
				mgo.Icon(c, assets.BrandMark()).Size(48, 48).TextColor(k.Accent)
				mgo.Column(c).Gap(u).Children(func() {
					mgo.Row(c).Gap(u * 1.5).AlignItems(mgo.Center).Children(func() {
						fx.GradientText(c, "ChatGo")
						cdisp.Version(c, cw.appVersion())
					})
					mgo.Text(c, "MyGo 原生 UI · CrychicUI · Kubai Icons · MIT 许可").FontSize(small).TextColor(k.TextMuted)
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
