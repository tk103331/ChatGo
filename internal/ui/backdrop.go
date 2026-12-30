package ui

import (
	"github.com/ELY-Open-Source/CrychicUI/fx"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// backdropPreset describes one selectable CrychicUI background effect for the
// Home and New Session views.
type backdropPreset struct {
	ID      string
	Label   string
	Opacity float32
	Draw    func(c *mgo.Context) mgo.Element
}

var sessionBackdrops = []backdropPreset{
	{
		ID: "aurora", Label: "极光波浪", Opacity: 0.92,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Aurora(c, func() {}) },
	},
	{
		ID: "dots", Label: "动态点阵", Opacity: 0.55,
		Draw: func(c *mgo.Context) mgo.Element { return fx.DotBackdrop(c, func() {}) },
	},
	{
		ID: "grid", Label: "极简网格", Opacity: 0.55,
		Draw: func(c *mgo.Context) mgo.Element { return fx.GridBackdrop(c, func() {}) },
	},
	{
		ID: "mesh", Label: "流体渐变", Opacity: 0.36,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Mesh(c, func() {}) },
	},
	{
		ID: "gradient", Label: "旋转流彩", Opacity: 0.55,
		Draw: func(c *mgo.Context) mgo.Element { return fx.GradientBackdrop(c, func() {}) },
	},
	{
		ID: "waves", Label: "律动波纹", Opacity: 0.55,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Waves(c, func() {}) },
	},
	{
		ID: "particles", Label: "星尘粒子", Opacity: 0.85,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Particles(c, func() {}) },
	},
	{
		ID: "starfield", Label: "深空星海", Opacity: 0.50,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Starfield(c, func() {}) },
	},
	{
		ID: "meteors", Label: "微光流星", Opacity: 0.55,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Meteors(c, func() {}) },
	},
	{
		ID: "lightrays", Label: "柔和光束", Opacity: 0.95,
		Draw: func(c *mgo.Context) mgo.Element { return fx.LightRays(c, func() {}) },
	},
	{
		ID: "orbit", Label: "轨道光环", Opacity: 0.65,
		Draw: func(c *mgo.Context) mgo.Element { return fx.OrbitRings(c, func() {}) },
	},
	{
		ID: "retro", Label: "透视网格", Opacity: 0.45,
		Draw: func(c *mgo.Context) mgo.Element { return fx.RetroGrid(c, func() {}) },
	},
	{
		ID: "bubbles", Label: "轻盈气泡", Opacity: 0.65,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Bubbles(c, func() {}) },
	},
	{
		ID: "ripple", Label: "中心涟漪", Opacity: 0.65,
		Draw: func(c *mgo.Context) mgo.Element { return fx.RippleBackdrop(c, func() {}) },
	},
	{
		ID: "blob", Label: "流体光球", Opacity: 0.80,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Blob(c, func() {}) },
	},
	{
		ID: "dotglobe", Label: "点阵地球", Opacity: 0.65,
		Draw: func(c *mgo.Context) mgo.Element { return fx.DotGlobe(c, func() {}) },
	},
	{
		ID: "plasma", Label: "等离子波", Opacity: 0.34,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Plasma(c, func() {}) },
	},
	{
		ID: "rainfall", Label: "细雨斜织", Opacity: 0.65,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Rainfall(c, func() {}) },
	},
	{
		ID: "snowfall", Label: "轻雪纷飞", Opacity: 0.70,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Snowfall(c, func() {}) },
	},
	{
		ID: "matrix", Label: "字符矩阵", Opacity: 0.35,
		Draw: func(c *mgo.Context) mgo.Element { return fx.MatrixRain(c, func() {}) },
	},
	{
		ID: "halftone", Label: "半调网点", Opacity: 0.50,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Halftone(c, func() {}) },
	},
	{
		ID: "grain", Label: "胶片颗粒", Opacity: 0.65,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Grain(c, func() {}) },
	},
	{
		ID: "scanlines", Label: "复古扫描线", Opacity: 0.75,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Scanlines(c, func() {}) },
	},
	{
		ID: "vignette", Label: "呼吸暗角", Opacity: 0.85,
		Draw: func(c *mgo.Context) mgo.Element { return fx.Vignette(c, func() {}) },
	},
	{
		ID: "none", Label: "纯净无特效", Opacity: 0,
	},
}

func findBackdropPreset(id string) backdropPreset {
	for _, p := range sessionBackdrops {
		if p.ID == id {
			return p
		}
	}
	return sessionBackdrops[0]
}

// drawSessionBackdrop paints the configured CrychicUI background effect as a
// full-bleed non-interactive layer behind the Home / New Session viewport.
func (cw *ChatWindow) drawSessionBackdrop(c *mgo.Context) {
	p := findBackdropPreset(cw.cfg.SessionBackdropID())
	if p.Draw == nil {
		return
	}
	el := p.Draw(c.Key("backdrop:" + p.ID))
	el.Absolute().Top(0).Left(0).Right(0).Bottom(0).MinHeight(0).Radius(0).PassThrough()
	if p.Opacity > 0 && p.Opacity < 1 {
		el.Opacity(p.Opacity)
	}
}

// appearanceBackdropPickerRow renders a lightweight summary of the active
// backdrop in Appearance settings and only mounts the 25-effect preview grid
// inside a popover when the user explicitly opens it to choose an effect.
func (cw *ChatWindow) appearanceBackdropPickerRow(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	cur := findBackdropPreset(cw.cfg.SessionBackdropID())
	open := mgo.Local(c.Root(), "appearance:backdrop:popover", func() bool { return false })

	mgo.Row(c).FillWidth().Gap(u * 3).AlignItems(mgo.Center).Children(func() {
		preview := mgo.Box(c).Width(112).Height(56).Shrink(0).Radius(mtheme.ControlRadius).
			Background(k.Background).Border(mtheme.BorderWidth, k.Border).Clip()
		preview.Children(func() {
			if cur.Draw != nil {
				el := cur.Draw(c.Key("active-preview:" + cur.ID))
				el.Absolute().Top(0).Left(0).Right(0).Bottom(0).MinHeight(0).Radius(0).PassThrough()
				if cur.Opacity > 0 && cur.Opacity < 1 {
					el.Opacity(min(1, cur.Opacity+0.15))
				}
			} else {
				mgo.Box(c).Fill().Center().Children(func() {
					mgo.Text(c, "纯色画布").FontSize(small - 1).TextColor(k.TextMuted)
				})
			}
		})
		mgo.Column(c).Grow(1).MinWidth(0).Gap(u / 2).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				icons.DrawKubai(c, "sparkles", 15, k.Accent, cur.ID != "none", false).Shrink(0)
				mgo.Text(c, cur.Label).FontWeight(600).SingleLine()
			})
			mgo.Text(c, "点击右侧按钮在浮窗中预览并切换全部背景特效").FontSize(small).TextColor(k.TextMuted)
		})
		btn := kit.Button(c, "更换特效", kit.ButtonOptions{
			Variant: kit.Secondary,
			Icon:    icons.Must("star"),
		})
		if btn.Clicked() {
			*open = !*open
			if *open {
				sound.Play(sound.Open)
			}
		}
		if *open {
			kit.Popover(c, btn, open, kit.PopoverOptions{
				Title:     "选择新建会话背景特效",
				Width:     460,
				MaxHeight: 420,
				Up:        true,
			}, func() {
				const bCols = 3
				mgo.Column(c).Gap(u * 2).FillWidth().Children(func() {
					for i := 0; i < len(sessionBackdrops); i += bCols {
						mgo.Row(c).Gap(u * 2).FillWidth().AlignItems(mgo.Start).Children(func() {
							for j := i; j < i+bCols && j < len(sessionBackdrops); j++ {
								cw.backdropCard(c, sessionBackdrops[j], func() { *open = false })
							}
							for j := len(sessionBackdrops); j < i+bCols; j++ {
								mgo.Box(c).Grow(1).MinWidth(0).Basis(0)
							}
						})
					}
				})
			})
		}
	})
}

// backdropCard renders one selectable background preset with a live animated
// CrychicUI preview inside the backdrop picker popover.
func (cw *ChatWindow) backdropCard(c *mgo.Context, p backdropPreset, onPicked func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	selected := findBackdropPreset(cw.cfg.SessionBackdropID()).ID == p.ID
	b := mgo.ButtonBase(c.Key("backdrop-opt:"+p.ID)).Grow(1).MinWidth(0).Basis(0).Padding(u*1.5).Gap(u).
		AlignItems(mgo.Stretch).Radius(mtheme.CardRadius).Background(k.Background).
		Label(p.Label).Selected(selected).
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
	b.Children(func() {
		mgo.Column(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
			preview := mgo.Box(c).FillWidth().Height(48).Radius(mtheme.ControlRadius).
				Background(k.Background).Border(mtheme.BorderWidth, k.Border).Clip()
			preview.Children(func() {
				if p.Draw != nil {
					el := p.Draw(c.Key("preview:" + p.ID))
					el.Absolute().Top(0).Left(0).Right(0).Bottom(0).MinHeight(0).Radius(0).PassThrough()
					if p.Opacity > 0 && p.Opacity < 1 {
						el.Opacity(min(1, p.Opacity+0.15))
					}
				} else {
					mgo.Box(c).Fill().Center().Children(func() {
						mgo.Text(c, "纯色画布").FontSize(small - 1).TextColor(k.TextMuted)
					})
				}
			})
			mgo.Row(c).Gap(u / 2).AlignItems(mgo.Center).Children(func() {
				if selected {
					icons.DrawKubai(c, "circle-check", 13, k.Accent, true, false).Shrink(0)
				}
				lbl := mgo.Text(c, p.Label).FontSize(small).SingleLine()
				if selected {
					lbl.FontWeight(600).TextColor(k.Accent)
				}
			})
		})
	})
	if b.Clicked() {
		if !selected {
			cw.cfg.SessionBackdrop = p.ID
			sound.Play(sound.Select)
			_ = config.SaveConfig(cw.cfg)
			cw.invalidate()
		}
		if onPicked != nil {
			onPicked()
		}
	}
}

// sessionBackdropSwitcher draws a subtle floating pill in the bottom-right of
// the Home / New Session canvas so the user can switch background effects on
// the spot without leaving the page.
func (cw *ChatWindow) sessionBackdropSwitcher(c *mgo.Context, scope string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	cur := findBackdropPreset(cw.cfg.SessionBackdropID())
	open := mgo.Local(c.Root(), "backdrop:popover:"+scope, func() bool { return false })

	trigger := mgo.ButtonBase(c).Absolute().Right(u * 3).Bottom(u * 3).
		Padding(u, u*2.5).Gap(u).AlignItems(mgo.Center).Radius(999).
		Background(k.Surface.Alpha(0.86)).Border(mtheme.BorderWidth, k.Border).
		Label("切换背景特效").Tooltip("切换新建会话背景特效").
		Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
	mcore.Ring(trigger, k.Focus, 999)
	if trigger.Hovered() || *open {
		trigger.Background(k.SurfaceHover).BorderColor(k.Border.Mix(k.Accent, 0.45))
	}
	trigger.Children(func() {
		icons.DrawKubai(c, "sparkles", 14, k.Accent, cur.ID != "none", trigger.Hovered()).Shrink(0)
		mgo.Text(c, cur.Label).FontSize(caption).TextColor(k.TextMuted).SingleLine()
	})
	if trigger.Clicked() {
		*open = !*open
		sound.Play(sound.Open)
	}
	if !*open {
		return
	}
	kit.Popover(c, trigger, open, kit.PopoverOptions{
		Title: "背景特效", Width: 210, MaxHeight: 360, Up: true,
	}, func() {
		mgo.Column(c).FillWidth().Gap(2).Children(func() {
			for _, p := range sessionBackdrops {
				p := p
				active := p.ID == cur.ID
				row := mgo.ButtonBase(c.Key("bp-pop:"+p.ID)).FillWidth().
					Padding(u*1.2, u*2).Gap(u * 1.5).AlignItems(mgo.Center).
					Radius(mtheme.ControlRadius).Label(p.Label).Selected(active).
					Cursor(mgo.CursorPointer)
				if active {
					row.Background(k.Selection)
				} else if row.Hovered() {
					row.Background(k.SurfaceHover)
				}
				row.Children(func() {
					ic := "sparkles"
					icCol := k.TextMuted
					if p.ID == "none" {
						ic = "eye-off"
					}
					if active {
						icCol = k.Accent
					}
					icons.DrawKubai(c, ic, 14, icCol, active, row.Hovered()).Shrink(0)
					lbl := mgo.Text(c, p.Label).FontSize(caption).Grow(1).SingleLine()
					if active {
						lbl.FontWeight(600).TextColor(k.Accent)
						icons.DrawKubai(c, "circle-check", 14, k.Accent, true, false).Shrink(0)
					}
				})
				if row.Clicked() {
					cw.cfg.SessionBackdrop = p.ID
					*open = false
					sound.Play(sound.Select)
					_ = config.SaveConfig(cw.cfg)
					cw.invalidate()
				}
			}
		})
	})
}
