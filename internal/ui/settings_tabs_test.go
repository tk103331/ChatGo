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
	tr := mgo.NewTester(cw.view, 1200, 1200)
	for range 8 {
		tr.Frame()
	}
	for _, category := range []string{"外观与快捷", "模型与智能", "工具与自动化", "连接与扩展", "系统与数据"} {
		if !tr.HasText(category) {
			t.Fatalf("settings navigation lacks category %q; texts: %v", category, tr.Texts())
		}
	}
	var prev mgo.Rect
	for _, tab := range settingsTabMetas {
		heading, ok := tr.Find(tab.group)
		row, found := tr.AccessByRole(mgo.RoleTab, tab.label)
		r := row.Bounds
		if !ok || !found || r.H <= 0 || r.Y < heading.Y+heading.H || r.Y < prev.Y+prev.H || (prev.H > 0 && r.X != prev.X) {
			t.Fatalf("%s is not under %s in the sidebar: %+v heading=%+v previous=%+v", tab.label, tab.group, r, heading, prev)
		}
		prev = r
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
	if r, ok := tr.Find("工具审批"); !ok || r.X <= prev.X+prev.W {
		t.Fatalf("page content should be to the right of the tabs: %+v", r)
	}
	if err := tr.Click("数据与备份"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tr.Frame()
	}
	if cw.settings.tab != settingsDataTab || !tr.HasText("自动备份") || tr.HasText("危险工具") {
		t.Fatalf("cross-group change did not replace the panel: %v", tr.Texts())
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
	tr := mgo.NewTester(cw.view, 860, 520)
	for range 8 {
		tr.Frame()
	}
	if r, ok := tr.Find("数据与备份"); !ok || r.H <= 0 || r.Y+r.H > 520 {
		t.Fatalf("the selected settings sub-tab is clipped: ok=%v rect=%+v", ok, r)
	}
	if r, ok := tr.Find("系统与数据"); !ok || r.H <= 0 {
		t.Fatalf("the selected settings category is clipped: ok=%v rect=%+v", ok, r)
	}
	if err := tr.Click("数据与备份"); err != nil {
		t.Fatal(err)
	}
	tr.Key(0, mgo.KeyUp)
	tr.Frame()
	if cw.settings.tab != settingsExperimentalTab {
		t.Fatalf("up arrow did not select 实验, tab=%d", cw.settings.tab)
	}
	cw.openSettingsTab("appearance")
	for range 5 {
		tr.Frame()
	}
	if tab, ok := tr.AccessByRole(mgo.RoleTab, "外观"); !ok || tab.Bounds.H <= 0 || tab.Bounds.Y < 90 {
		t.Fatalf("jump to first page left the tab outside the sidebar: %+v", tab.Bounds)
	}
}

func TestSettingsNavigationFromSidebar(t *testing.T) {
	cw := testWindow()
	cw.cfg.WebEnabled = true
	tr := mgo.NewTester(cw.view, 720, 520)
	for range 4 {
		tr.Frame()
	}
	if cw.section == sectionSettings {
		t.Fatal("settings should not be open initially")
	}
	if r, ok := tr.Find("设置"); !ok || r.H <= 0 || r.Y+r.H > 520 {
		t.Fatalf("settings is outside the window: %+v", r)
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
