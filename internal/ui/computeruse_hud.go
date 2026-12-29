package ui

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

const (
	cuHUDWidth      = 380
	cuHUDHeight     = 46
	cuHUDAutoHide   = 4 * time.Second
	cuHUDTopMargin  = 14
)

// computerUseHUD is a compact non-activating floating status capsule shown at
// the top-center of the primary display while desktop automation is active.
// It lets the user see what action is running and hit Emergency Stop without
// switching windows, and automatically hides during screenshots.
type computerUseHUD struct {
	cw *ChatWindow

	mu        sync.Mutex
	win       *mygo.Window
	status    string
	warning   bool
	visible   bool
	suppressed bool
	hideTimer *time.Timer
}

func newComputerUseHUD(cw *ChatWindow) *computerUseHUD {
	return &computerUseHUD{cw: cw}
}

func (h *computerUseHUD) createLocked() {
	if h.win != nil || h.cw == nil || !h.cw.hasUI() {
		return
	}
	h.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         "ChatGo 桌面自动化",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableResize: true,
		SkipTaskbar:   true,
		Width:         cuHUDWidth,
		Height:        cuHUDHeight,
		Content:       mgo.View(h.view),
	})
	h.win.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		h.hide()
	})
}

func (h *computerUseHUD) placeLocked() {
	if h.win == nil {
		return
	}
	h.win.SetContentSize(cuHUDWidth, cuHUDHeight)
	work := mygo.Screen.PrimaryDisplay().WorkArea
	x := work.X + (work.Width-cuHUDWidth)/2
	y := work.Y + cuHUDTopMargin
	h.win.SetPosition(x, y)
}

// show displays or updates the HUD capsule without stealing focus.
func (h *computerUseHUD) show(status string, warning bool, autoHide bool) {
	if h == nil || h.cw == nil || !h.cw.hasUI() {
		return
	}
	h.cw.postMain(func() {
		h.mu.Lock()
		h.status = status
		h.warning = warning
		if h.hideTimer != nil {
			h.hideTimer.Stop()
			h.hideTimer = nil
		}
		h.createLocked()
		h.visible = true
		if h.win != nil && !h.suppressed {
			h.placeLocked()
			h.win.SetOpacity(1)
			h.win.SetIgnoreMouseEvents(false)
			h.win.ShowInactive()
			h.win.Invalidate()
		}
		if autoHide {
			h.hideTimer = time.AfterFunc(cuHUDAutoHide, func() {
				h.hide()
			})
		}
		h.mu.Unlock()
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
		if h.win != nil {
			h.win.SetIgnoreMouseEvents(true)
			h.win.SetOpacity(0)
			h.win.Hide()
		}
		h.mu.Unlock()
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
		h.suppressed = hidden
		if h.win != nil {
			if hidden {
				h.win.SetIgnoreMouseEvents(true)
				h.win.SetOpacity(0)
				h.win.Hide()
			} else if h.visible {
				h.placeLocked()
				h.win.SetOpacity(1)
				h.win.SetIgnoreMouseEvents(false)
				h.win.ShowInactive()
				h.win.Invalidate()
			}
		}
		h.mu.Unlock()
	})
	select {
	case <-done:
	case <-time.After(150 * time.Millisecond):
	}
}

func (h *computerUseHUD) destroy() {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.hideTimer != nil {
		h.hideTimer.Stop()
		h.hideTimer = nil
	}
	w := h.win
	h.win = nil
	h.visible = false
	h.mu.Unlock()
	if w != nil {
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
	dotColor := k.Accent
	if warning {
		dotColor = k.Danger
	}

	mgo.Row(c).Fill().AlignItems(mgo.Center).Gap(u * 1.5).
		Padding(0, u*2).Radius(cuHUDHeight / 2).
		Background(k.Background).Border(mtheme.BorderWidth, k.Border).Children(func() {
		mgo.Box(c).Size(8, 8).Radius(4).Background(dotColor).Shrink(0)
		mgo.Text(c, status).FontSize(caption).TextColor(k.Text).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if kit.Button(c, "停止", kit.ButtonOptions{Variant: kit.Danger}).Clicked() {
			go h.cw.emergencyStopComputerUse()
			h.hide()
		}
	})
}

func (cw *ChatWindow) computerUseHUD() *computerUseHUD {
	if cw.cuHUD == nil {
		cw.cuHUD = newComputerUseHUD(cw)
	}
	return cw.cuHUD
}
