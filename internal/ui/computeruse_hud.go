package ui

import (
	"sync"
	"time"

	cfdbk "github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/computeruse"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

const (
	cuHUDWidth     = 440
	cuHUDHeight    = 44
	cuHUDAutoHide  = 4 * time.Second
	cuHUDTopMargin = 14
)

// computerUseHUD is a compact non-activating floating status capsule shown at
// the top-center of the primary display while desktop automation is active.
// It lets the user see what action is running and hit Emergency Stop without
// switching windows, and automatically hides during screenshots.
//
// Threading: mu guards only the lightweight state fields below and is NEVER
// held across mygo.Window calls (which may synchronously invoke view on the
// main thread). win is created, mutated and destroyed exclusively on the main
// thread.
type computerUseHUD struct {
	cw *ChatWindow

	mu         sync.Mutex
	status     string
	warning    bool
	visible    bool
	suppressed bool
	destroyed  bool
	hideTimer  *time.Timer
	targetRect *computeruse.Rect

	// Main-thread-only native window handle.
	win *mygo.Window
}

// setTargetRect records the logical display bounds the automation is currently
// targeting so the HUD floats on that monitor instead of always the primary one.
func (h *computerUseHUD) setTargetRect(r computeruse.Rect) {
	if h == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	cp := r
	h.mu.Lock()
	h.targetRect = &cp
	h.mu.Unlock()
}

func newComputerUseHUD(cw *ChatWindow) *computerUseHUD {
	return &computerUseHUD{cw: cw}
}

func (h *computerUseHUD) ensureWindowOnMain() *mygo.Window {
	if h.win != nil || h.cw == nil || !h.cw.hasUI() {
		return h.win
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:         "ChatGo 桌面自动化",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		CornerRadius:  cuHUDHeight / 2,
		DisableResize: true,
		SkipTaskbar:   true,
		Width:         cuHUDWidth,
		Height:        cuHUDHeight,
		Content:       mgo.View(h.view),
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		h.hide()
	})
	h.win = w
	return w
}

func (h *computerUseHUD) placeOnMain(w *mygo.Window) {
	if w == nil {
		return
	}
	w.SetContentSize(cuHUDWidth, cuHUDHeight)
	h.mu.Lock()
	target := h.targetRect
	h.mu.Unlock()

	work := mygo.Screen.PrimaryDisplay().WorkArea
	if target != nil {
		cx := int(target.X + target.W/2)
		cy := int(target.Y + target.H/2)
		if d := mygo.Screen.DisplayNearestPoint(mygo.Point{X: cx, Y: cy}); d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
			work = d.WorkArea
		}
	}
	x := work.X + (work.Width-cuHUDWidth)/2
	y := work.Y + cuHUDTopMargin
	w.SetPosition(x, y)
}

// show displays or updates the HUD capsule without stealing focus.
func (h *computerUseHUD) show(status string, warning bool, autoHide bool) {
	if h == nil || h.cw == nil || !h.cw.hasUI() {
		return
	}
	h.cw.postMain(func() {
		h.mu.Lock()
		if h.destroyed {
			h.mu.Unlock()
			return
		}
		h.status = status
		h.warning = warning
		if h.hideTimer != nil {
			h.hideTimer.Stop()
			h.hideTimer = nil
		}
		h.visible = true
		suppressed := h.suppressed
		if autoHide {
			h.hideTimer = time.AfterFunc(cuHUDAutoHide, func() {
				h.hide()
			})
		}
		h.mu.Unlock()

		w := h.ensureWindowOnMain()
		if w != nil && !suppressed {
			h.placeOnMain(w)
			w.SetOpacity(1)
			w.SetIgnoreMouseEvents(false)
			w.ShowInactive()
			w.Invalidate()
		}
	})
}

// hide hides the HUD capsule.
func (h *computerUseHUD) hide() {
	if h == nil || h.cw == nil || !h.cw.hasUI() {
		return
	}
	h.cw.postMain(func() {
		h.mu.Lock()
		if h.hideTimer != nil {
			h.hideTimer.Stop()
			h.hideTimer = nil
		}
		h.visible = false
		destroyed := h.destroyed
		h.mu.Unlock()

		if !destroyed && h.win != nil {
			h.win.SetIgnoreMouseEvents(true)
			h.win.SetOpacity(0)
			h.win.Hide()
		}
	})
}

// setScreenshotHidden temporarily hides the HUD while taking a screenshot so
// the model sees the unobstructed screen behind it.
func (h *computerUseHUD) setScreenshotHidden(hidden bool) {
	if h == nil || h.cw == nil || !h.cw.hasUI() {
		return
	}
	done := make(chan struct{})
	h.cw.postMain(func() {
		defer close(done)
		h.mu.Lock()
		if h.destroyed {
			h.mu.Unlock()
			return
		}
		h.suppressed = hidden
		visible := h.visible
		h.mu.Unlock()

		if h.win != nil {
			if hidden {
				h.win.SetIgnoreMouseEvents(true)
				h.win.SetOpacity(0)
				h.win.Hide()
			} else if visible {
				h.placeOnMain(h.win)
				h.win.SetOpacity(1)
				h.win.SetIgnoreMouseEvents(false)
				h.win.ShowInactive()
				h.win.Invalidate()
			}
		}
	})
	select {
	case <-done:
	case <-time.After(150 * time.Millisecond):
	}
}

// destroy tears down the HUD window. Must be called on the main thread (e.g.
// from OnBeforeQuit).
func (h *computerUseHUD) destroy() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.destroyed = true
	h.visible = false
	if h.hideTimer != nil {
		h.hideTimer.Stop()
		h.hideTimer = nil
	}
	h.mu.Unlock()

	if h.win != nil {
		w := h.win
		h.win = nil
		w.Destroy()
	}
}

func (h *computerUseHUD) view(c *mgo.Context) {
	mcore.Use(c, mcore.Settings{
		Mode:    h.cw.themeMode,
		Density: h.cw.density,
		Locale:  h.cw.locale,
		Theme:   h.cw.colorTheme,
	})
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)

	h.mu.Lock()
	status := h.status
	warning := h.warning
	h.mu.Unlock()

	if status == "" {
		status = "桌面自动化运行中"
	}
	accent := k.Accent
	liveLabel := "LIVE"
	borderCol := k.Border
	if warning {
		accent = k.Danger
		liveLabel = "WARN"
		borderCol = k.Danger.Alpha(0.45)
	}

	mgo.Row(c).Fill().AlignItems(mgo.Center).Gap(u * 2).
		Padding(0, u*1.8, 0, u*2.2).Radius(cuHUDHeight / 2).
		Background(k.Background).Border(mtheme.BorderWidth, borderCol).
		DragWindow().Children(func() {
		icons.DrawKubaiBadge(c, "computeruse", 26, 15, accent, true, false)
		cfdbk.LiveDot(c, cfdbk.LiveDotOptions{Text: liveLabel}).AlignSelf(mgo.Center).Shrink(0)
		mgo.Text(c, status).FontSize(caption).FontWeight(500).TextColor(k.Text).
			SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		stopBtn := kit.Button(c, "停止", kit.ButtonOptions{
			Variant: kit.Danger,
			Icon:    icons.Must("square"),
		})
		stopBtn.Height(30).Radius(999).Padding(0, u*2.5).Shrink(0)
		if stopBtn.Clicked() {
			go h.cw.emergencyStopComputerUse()
			h.hide()
		}
	})
}

func (cw *ChatWindow) computerUseHUD() *computerUseHUD {
	cw.cuMu.Lock()
	defer cw.cuMu.Unlock()
	if cw.cuHUD == nil {
		cw.cuHUD = newComputerUseHUD(cw)
	}
	return cw.cuHUD
}
