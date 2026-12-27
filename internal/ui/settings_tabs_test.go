package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"
)

func TestSettingsTabsAreNamed(t *testing.T) {
	for id, index := range map[string]int{
		"general": settingsGeneralTab, "appearance": settingsAppearanceTab,
		"quick": settingsQuickTab, "models": settingsModelsTab,
		"memory": settingsMemoryTab, "prompts": settingsPromptsTab,
		"tools": settingsToolsTab, "voice": settingsVoiceTab,
		"computeruse": settingsComputerUseTab, "agents": settingsAgentsTab,
		"channels": settingsChannelsTab, "plugins": settingsPluginsTab,
		"browser": settingsBrowserTab, "remote": settingsRemoteTab,
		"system": settingsSystemTab, "experimental": settingsExperimentalTab,
		"data": settingsDataTab,
	} {
		if got := settingsTabIndex(id); got != index {
			t.Errorf("settingsTabIndex(%q) = %d, want %d", id, got, index)
		}
	}
}

func TestSettingsUsesGroupedVerticalNavigation(t *testing.T) {
	cw := testWindow()
	cw.section = sectionSettings
	tr := mgo.NewTester(cw.view, 1200, 900)
	for range 8 {
		tr.Frame()
	}
	for _, group := range []string{"基础", "模型与智能", "工具与能力", "连接与扩展", "系统与数据"} {
		if !tr.HasText(group) {
			t.Fatalf("settings navigation lacks group %q; texts: %v", group, tr.Texts())
		}
	}
	models, ok := tr.Find("模型")
	if !ok {
		t.Fatal("models tab not found")
	}
	tools, ok := tr.Find("工具与审批")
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

func TestSettingsCompletedPagesRender(t *testing.T) {
	cases := []struct {
		name string
		tab  int
		want []string
	}{
		{"general", settingsGeneralTab, []string{"工具模型", "上下文压缩", "启用自动压缩", "测试工具模型"}},
		{"quick", settingsQuickTab, []string{"快捷对话（紧凑窗口）", "快捷任务浮窗", "快捷任务快捷键"}},
		{"tools", settingsToolsTab, []string{"工具审批", "危险工具", "全部询问"}},
		{"agents", settingsAgentsTab, []string{"ACP", "A2A", "AG-UI"}},
		{"remote", settingsRemoteTab, []string{"Web 服务", "手机连接"}},
		{"appearance", settingsAppearanceTab, []string{"界面密度", "紧凑", "默认", "舒适"}},
		{"memory", settingsMemoryTab, []string{"记忆设置", "启用长期记忆", "Embedding Provider", "相似度阈值"}},
		{"prompts", settingsPromptsTab, []string{"提示词", "提示词应用", "新增提示词", "新增应用"}},
		{"voice", settingsVoiceTab, []string{"朗读（TTS）", "转写（STT）", "Whisper 命令"}},
		{"browser", settingsBrowserTab, []string{"浏览器扩展中继", "启用浏览器中继", "访问 Token"}},
		{"data", settingsDataTab, []string{"数据位置", "自动备份", "立即备份", "导出与导入"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			cw := testWindow()
			cw.section = sectionSettings
			cw.settings.tab = tc.tab
			tr := mgo.NewTester(cw.view, 1200, 900)
			for range 8 {
				tr.Frame()
			}
			for _, want := range tc.want {
				if !tr.HasText(want) {
					t.Fatalf("settings page %s lacks %q; texts: %v", tc.name, want, tr.Texts())
				}
			}
		})
	}
}

func TestSettingsSelectedTabStaysVisible(t *testing.T) {
	cw := testWindow()
	cw.section = sectionSettings
	cw.settings.tab = settingsDataTab
	tr := mgo.NewTester(cw.view, 1200, 850)
	for range 8 {
		tr.Frame()
	}
	r, ok := tr.Find("数据与备份")
	if !ok || r.H <= 0 {
		t.Fatalf("the selected settings tab is clipped: ok=%v rect=%+v", ok, r)
	}
}
