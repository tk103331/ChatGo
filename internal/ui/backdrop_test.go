package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
)

func TestSessionBackdropPresetsRender(t *testing.T) {
	if len(sessionBackdrops) < 10 {
		t.Fatalf("expected at least 10 backdrop presets, got %d", len(sessionBackdrops))
	}
	for _, p := range sessionBackdrops {
		t.Run(p.ID, func(t *testing.T) {
			cw := testWindow()
			cw.mode = modeChat
			cw.cfg.SessionBackdrop = p.ID
			cw.openCreateTab()
			tr := mgo.NewTester(cw.view, 1000, 700)
			tr.Frame()
			tr.Frame()
			if !tr.HasText("在 ChatGo 里做点什么？") {
				t.Fatalf("create tab missing heading for backdrop %q; texts=%v", p.ID, tr.Texts())
			}
			if !tr.HasText(p.Label) {
				t.Fatalf("create tab missing backdrop switcher label %q; texts=%v", p.Label, tr.Texts())
			}
		})
	}
}

func TestAppearanceBackdropPickerSelection(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.openSettingsTab("appearance")
	tr := mgo.NewTester(cw.view, 1200, 1200)
	settleUI(tr)
	if !tr.HasText("新建会话背景特效") {
		t.Fatalf("appearance tab missing backdrop group; texts=%v", tr.Texts())
	}
	// Backdrop gallery should stay unmounted until the user opens the picker.
	if tr.HasText("深空星海") {
		t.Fatalf("backdrop gallery should not mount before clicking 更换特效")
	}
	if err := tr.Click("更换特效"); err != nil {
		t.Fatalf("click 更换特效: %v", err)
	}
	settleUI(tr)
	if err := tr.Click("深空星海"); err != nil {
		t.Fatalf("click starfield preset: %v", err)
	}
	settleUI(tr)
	if cw.cfg.SessionBackdropID() != "starfield" {
		t.Fatalf("SessionBackdropID() = %q, want \"starfield\"", cw.cfg.SessionBackdropID())
	}
	// Selecting closes the popover while keeping the active label visible.
	if tr.HasText("极光波浪") {
		t.Fatalf("backdrop popover should close after selection")
	}
}

func TestAppearanceIconStyleSwitch(t *testing.T) {
	isolateHome(t)
	prev := icons.KubaiEnabled()
	t.Cleanup(func() { icons.SetKubaiEnabled(prev) })
	icons.SetKubaiEnabled(true)

	cw := testWindow()
	cw.openSettingsTab("appearance")
	tr := mgo.NewTester(cw.view, 1200, 1400)
	settleUI(tr)

	if !tr.HasText("Kubai 动效图标") || !tr.HasText("Lucide 线性图标") {
		t.Fatalf("appearance tab missing icon style cards; texts=%v", tr.Texts())
	}
	if err := tr.Click("Lucide 线性图标"); err != nil {
		t.Fatalf("click Lucide card: %v", err)
	}
	settleUI(tr)
	if cw.cfg.KubaiIconsEnabled() || icons.KubaiEnabled() {
		t.Fatalf("expected Lucide mode active (cfg=%v, runtime=%v)", cw.cfg.KubaiIconsEnabled(), icons.KubaiEnabled())
	}

	if err := tr.Click("Kubai 动效图标"); err != nil {
		t.Fatalf("click Kubai card: %v", err)
	}
	settleUI(tr)
	if !cw.cfg.KubaiIconsEnabled() || !icons.KubaiEnabled() {
		t.Fatalf("expected Kubai mode active (cfg=%v, runtime=%v)", cw.cfg.KubaiIconsEnabled(), icons.KubaiEnabled())
	}
}
