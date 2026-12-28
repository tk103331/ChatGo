package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"
)

func TestSettingsTabsAreNamed(t *testing.T) {
	for id, index := range map[string]int{
		"appearance": settingsAppearanceTab, "quick": settingsQuickTab,
		"models": settingsModelsTab, "context": settingsContextTab,
		"memory": settingsMemoryTab, "prompts": settingsPromptsTab,
		"voice": settingsVoiceTab, "tools": settingsToolsTab,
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
	for _, category := range []string{"外观与快捷", "模型与智能", "工具与自动化", "连接与扩展", "系统与数据"} {
		if !tr.HasText(category) {
			t.Fatalf("settings navigation lacks category %q; texts: %v", category, tr.Texts())
		}
	}
	// The sidebar holds categories only; leaf pages live in the sub-tabs.
	if _, ok := tr.Find("工具与审批"); ok {
		if r, _ := tr.Find("工具与审批"); r.H > 0 {
			t.Fatal("leaf pages should not be listed directly in the category sidebar")
		}
	}
	if err := tr.Click("模型与智能"); err != nil {
		t.Fatalf("click category: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	if !tr.HasText("上下文") || !tr.HasText("提示词") || !tr.HasText("语音") {
		t.Fatalf("model category sub-tabs missing; texts: %v", tr.Texts())
	}
	if err := tr.Click("工具与自动化"); err != nil {
		t.Fatalf("click tools category: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	if !tr.HasText("工具与审批") || !tr.HasText("桌面自动化") {
		t.Fatalf("tools category sub-tabs missing; texts: %v", tr.Texts())
	}
	if err := tr.Click("工具与审批"); err != nil {
		t.Fatalf("click sub-tab: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	if !tr.HasText("危险工具") || !tr.HasText("工具审批") {
		t.Fatalf("tools page did not open: %v", tr.Texts())
	}
	if err := tr.Click("连接与扩展"); err != nil {
		t.Fatalf("click connect category: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	if !tr.HasText("远程访问") || !tr.HasText("浏览器扩展") {
		t.Fatalf("connect category sub-tabs missing; texts: %v", tr.Texts())
	}
	if err := tr.Click("系统与数据"); err != nil {
		t.Fatalf("click system category: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	if !tr.HasText("实验") || !tr.HasText("数据与备份") {
		t.Fatalf("system category sub-tabs missing; texts: %v", tr.Texts())
	}
}

func TestSettingsCompletedPagesRender(t *testing.T) {
	cases := []struct {
		name string
		tab  int
		want []string
	}{
		{"models", settingsModelsTab, []string{"工具模型", "测试工具模型", "模型服务"}},
		{"context", settingsContextTab, []string{"上下文压缩", "启用自动压缩", "自动压缩触发阈值"}},
		{"quick", settingsQuickTab, []string{"快捷对话（紧凑窗口）", "快捷任务浮窗", "快捷任务快捷键"}},
		{"tools", settingsToolsTab, []string{"工具审批", "危险工具", "全部询问", "自动选择相关 Skill"}},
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
	if r, ok := tr.Find("数据与备份"); !ok || r.H <= 0 {
		t.Fatalf("the selected settings sub-tab is clipped: ok=%v rect=%+v", ok, r)
	}
	if r, ok := tr.Find("系统与数据"); !ok || r.H <= 0 {
		t.Fatalf("the selected settings category is clipped: ok=%v rect=%+v", ok, r)
	}
}

func TestSettingsNavigationFromSidebar(t *testing.T) {
	cw := testWindow()
	tr := mgo.NewTester(cw.view, 1200, 900)
	for range 4 {
		tr.Frame()
	}
	if cw.section == sectionSettings {
		t.Fatal("settings should not be open initially")
	}
	if err := tr.Click("设置"); err != nil {
		t.Fatalf("click settings nav: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	if cw.section != sectionSettings {
		t.Fatalf("section = %v, want settings", cw.section)
	}
	if !tr.HasText("外观与快捷") || !tr.HasText("模型与智能") {
		t.Fatalf("settings categories not rendered: %v", tr.Texts())
	}
}

func TestSettingsOpenTabJumps(t *testing.T) {
	cw := testWindow()
	for _, meta := range settingsTabMetas {
		cw.openSettingsTab(meta.id)
		if cw.section != sectionSettings {
			t.Fatalf("openSettingsTab(%q) section = %v", meta.id, cw.section)
		}
		if cw.settings.tab != settingsTabIndex(meta.id) {
			t.Fatalf("openSettingsTab(%q) tab = %d, want %d", meta.id, cw.settings.tab, settingsTabIndex(meta.id))
		}
		if cw.settings.category != categoryForTab(settingsTabIndex(meta.id)) {
			t.Fatalf("openSettingsTab(%q) category = %d", meta.id, cw.settings.category)
		}
	}
	// Legacy jump names keep working after tabs were merged.
	aliases := map[string]struct {
		id     string
		agents int
		remote int
	}{
		"acp": {id: "agents", agents: 0}, "a2a": {id: "agents", agents: 1},
		"agui": {id: "agents", agents: 2}, "shortcuts": {id: "quick"},
		"web": {id: "remote", remote: 0}, "mobile": {id: "remote", remote: 1},
		"general": {id: "context"},
	}
	for alias, want := range aliases {
		cw.openSettingsTab(alias)
		if cw.settings.tab != settingsTabIndex(want.id) {
			t.Fatalf("alias %q tab = %d, want %s(%d)", alias, cw.settings.tab, want.id, settingsTabIndex(want.id))
		}
		if strings.HasPrefix(alias, "acp") || alias == "a2a" || alias == "agui" {
			if cw.settings.agentsTab != want.agents {
				t.Fatalf("alias %q agentsTab = %d, want %d", alias, cw.settings.agentsTab, want.agents)
			}
		}
		if alias == "web" || alias == "mobile" {
			if cw.settings.remoteTab != want.remote {
				t.Fatalf("alias %q remoteTab = %d, want %d", alias, cw.settings.remoteTab, want.remote)
			}
		}
	}
}
