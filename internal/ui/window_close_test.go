package ui

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestMainWindowCloseBehavior(t *testing.T) {
	old := quitApp
	t.Cleanup(func() { quitApp = old })
	quits := 0
	quitApp = func() { quits++ }

	cw := testWindow()
	e := &mygo.CloseEvent{}
	cw.handleMainWindowClose(nil, e)
	if !e.DefaultPrevented() || quits != 1 {
		t.Fatalf("closing without background mode should quit: prevented=%v quits=%d",
			e.DefaultPrevented(), quits)
	}

	cw.cfg.RunInBackground = true
	quits = 0
	e = &mygo.CloseEvent{}
	cw.handleMainWindowClose(nil, e)
	if !e.DefaultPrevented() || quits != 0 {
		t.Fatalf("background mode should hide instead of quitting: prevented=%v quits=%d",
			e.DefaultPrevented(), quits)
	}

	// A quit started by the app itself must be allowed to close the window.
	cw.quitting = true
	quits = 0
	e = &mygo.CloseEvent{}
	cw.handleMainWindowClose(nil, e)
	if e.DefaultPrevented() || quits != 0 || cw.quitting {
		t.Fatalf("app quit was blocked: prevented=%v quits=%d quitting=%v",
			e.DefaultPrevented(), quits, cw.quitting)
	}
}
