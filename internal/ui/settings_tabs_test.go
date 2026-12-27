package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"
)

func TestSettingsTabsAreNamed(t *testing.T) {
	for id, index := range map[string]int{
		"models": settingsModelsTab, "tools": settingsToolsTab,
		"acp": settingsACPTab, "a2a": settingsA2ATab, "agui": settingsAGUITab,
		"channels": settingsChannelsTab, "shortcuts": settingsShortcutsTab,
		"quick": settingsQuickTab, "appearance": settingsAppearanceTab,
		"experimental": settingsExperimentalTab, "system": settingsSystemTab,
		"web": settingsWebTab, "mobile": settingsMobileTab, "plugins": settingsPluginsTab,
	} {
		if got := settingsTabIndex(id); got != index {
			t.Errorf("settingsTabIndex(%q) = %d, want %d", id, got, index)
		}
	}
}

func TestSettingsUsesGroupedVerticalNavigation(t *testing.T) {
	cw := testWindow()
	cw.section = sectionSettings
	tr := mgo.NewTester(cw.view, 1200, 800)
	for range 8 {
		tr.Frame()
	}
	for _, group := range []string{"模型与代理", "渠道与交互", "外观与系统", "扩展与数据"} {
		if !tr.HasText(group) {
			t.Fatalf("settings navigation lacks group %q; texts: %v", group, tr.Texts())
		}
	}
	models, ok := tr.Find("模型")
	if !ok {
		t.Fatal("models tab not found")
	}
	tools, ok := tr.Find("工具")
	if !ok {
		t.Fatal("tools tab not found")
	}
	desktop, ok := tr.Find("桌面自动化")
	if !ok {
		t.Fatal("computeruse tab not found")
	}
	if models.X != tools.X || models.X != desktop.X || tools.Y <= models.Y || desktop.Y <= tools.Y {
		t.Fatalf("settings tabs are not stacked vertically: models=%+v tools=%+v desktop=%+v", models, tools, desktop)
	}
	if err := tr.Click("实验"); err != nil {
		t.Fatalf("click experimental tab: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	content, ok := tr.Find("Agent Checkpoint")
	if !ok {
		t.Fatalf("experimental panel did not open; texts: %v", tr.Texts())
	}
	nav, _ := tr.Find("实验")
	if content.X <= nav.X {
		t.Fatalf("content panel is not to the right of the navigation: nav=%+v content=%+v", nav, content)
	}
}
