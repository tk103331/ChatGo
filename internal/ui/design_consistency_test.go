package ui

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"chatgo/internal/board"
	"chatgo/internal/channel"
	"chatgo/internal/config"
	"chatgo/internal/kb"
	"chatgo/internal/plugin"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/pkg/models"
	mgo "github.com/egoist/mygo/ui"
)

// TestThemePalettesContrastAndOnColor guards contrast across every built-in
// palette in both appearances, including semantic Danger fills when the theme's
// accent is light (such as mono dark).
func TestThemePalettesContrastAndOnColor(t *testing.T) {
	for _, th := range mtheme.Themes {
		for _, dark := range []bool{false, true} {
			w := mgo.LightTheme()
			if dark {
				w = mgo.DarkTheme()
			}
			th.Apply(w)
			if r := mtheme.Contrast(w.Text, w.Background); r < 4.5 {
				t.Errorf("%s (dark=%v): Text/Background contrast %.2f < 4.5", th.Name, dark, r)
			}
			if r := mtheme.Contrast(w.Text, w.Surface); r < 4.5 {
				t.Errorf("%s (dark=%v): Text/Surface contrast %.2f < 4.5", th.Name, dark, r)
			}
			if r := mtheme.Contrast(w.AccentText, w.Accent); r < 3.0 {
				t.Errorf("%s (dark=%v): AccentText/Accent contrast %.2f < 3.0", th.Name, dark, r)
			}
			dangerFG := mtheme.OnColor(w.Danger)
			if r := mtheme.Contrast(dangerFG, w.Danger); r < 3.0 {
				t.Errorf("%s (dark=%v): OnColor(Danger)/Danger contrast %.2f < 3.0", th.Name, dark, r)
			}
		}
	}
}

// TestAllSettingsTabsRenderWideAndNarrow renders all 17 settings pages at both
// desktop and minimum window sizes (including expanded cards) and checks that
// settings content aligns consistently across tabs.
func TestAllSettingsTabsRenderWideAndNarrow(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.channels = newChannelManager()
	cw.cfg.Providers = []config.Provider{{Name: "OpenAI", Type: config.ProviderTypeOpenAI, Enabled: true, Models: []string{"gpt-4"}}}
	cw.cfg.ProviderGroups = []config.ProviderGroup{{Name: "主力组", Enabled: true}}
	cw.cfg.BuiltinTools = []config.BuiltinTool{{Type: "web_search", Enabled: true}}
	cw.cfg.Channels = []config.Channel{{ID: "c1", Type: "telegram", Name: "Bot", AppID: "tok", Enabled: false}}
	cw.cfg.ACPAgents = []config.ACPConnection{{Name: "LocalCLI", Command: "echo"}}
	cw.cfg.A2AAgents = []config.A2AConnection{{Name: "RemoteA2A", URL: "http://127.0.0.1:9000"}}
	cw.cfg.AGUIAgents = []config.AGUIConnection{{Name: "RemoteAGUI", URL: "http://127.0.0.1:9001"}}
	cw.loadProviderForm(0)
	cw.loadGroupForm(0)
	cw.loadBuiltinForm(0)
	cw.loadChannelForm(0)
	cw.loadACPForm(0)
	cw.section = sectionSettings

	for _, meta := range settingsTabMetas {
		cw.settings.tab = settingsTabIndex(meta.id)
		for _, size := range [][2]int{{1200, 900}, {720, 520}} {
			img := mgo.Render(cw.view, size[0], size[1], 1)
			if img == nil || img.Bounds().Dx() != size[0] || img.Bounds().Dy() != size[1] {
				t.Fatalf("settings tab %s failed render at %dx%d", meta.id, size[0], size[1])
			}
		}
	}

	// Verify uniform left alignment of settings content across standard tabs.
	checks := []struct {
		tab     string
		label   string
		inGroup bool
	}{
		{"appearance", "主题", true},
		{"quick", "快捷对话（紧凑窗口）", true},
		{"models", "模型服务", false},
		{"context", "上下文压缩", true},
		{"tools", "工具审批", true},
		{"channels", "搜索渠道、平台、Agent 或工作区", false},
		{"voice", "朗读（TTS）", true},
		{"browser", "浏览器扩展中继", true},
		{"data", "数据位置", true},
		{"system", "启动与后台", true},
	}
	var baseX float32
	for i, tc := range checks {
		cw.settings.tab = settingsTabIndex(tc.tab)
		tr := mgo.NewTester(cw.view, 1200, 900)
		settleUI(tr)
		r, ok := tr.Find(tc.label)
		if !ok || r.W <= 0 {
			t.Fatalf("tab %s missing %q: %v", tc.tab, tc.label, tr.Texts())
		}
		// settingsGroup pads title inside the card by 3*u (12px at default density),
		// whereas flush headings/dividers sit directly at the column's left edge.
		x := r.X
		if tc.inGroup {
			x -= 12
		}
		if i == 0 {
			baseX = x
			continue
		}
		if math.Abs(float64(x-baseX)) > 2 {
			t.Errorf("tab %s (%q) left edge %.1f differs from baseline %.1f", tc.tab, tc.label, x, baseX)
		}
	}
}

// TestAllSectionsRenderAndRoomsNoOverlap verifies every top-level page renders
// in light and dark mode at desktop and minimum sizes, and that Room cards use
// the shared non-overlapping responsive card grid.
func TestAllSectionsRenderAndRoomsNoOverlap(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.cfg.Rooms = []config.Room{
		{ID: "r1", Name: "架构评审群", Members: []config.RoomMember{{Agent: "", Name: "Chat"}}},
		{ID: "r2", Name: "前端优化群", Members: []config.RoomMember{{Agent: "", Name: "Chat"}}},
		{ID: "r3", Name: "测试排查群", Members: []config.RoomMember{{Agent: "", Name: "Chat"}}},
	}
	cw.section = sectionRoom
	assertNoOverlap(t, "rooms", measureCardCells(cw.view, 1280, 820), 3)

	sections := []navSection{
		sectionChat, sectionRoom, sectionAuto, sectionBoard,
		sectionAgent, sectionSkill, sectionKnowledge, sectionMCP,
		sectionStats, sectionSettings,
	}
	for _, mode := range []mcore.Mode{mcore.Light, mcore.Dark} {
		cw.themeMode = mode
		for _, sec := range sections {
			cw.section = sec
			for _, size := range [][2]int{{1280, 820}, {720, 520}} {
				img := mgo.Render(cw.view, size[0], size[1], 1)
				if img == nil || img.Bounds().Dx() != size[0] {
					t.Fatalf("section %v (mode=%v) failed render at %dx%d", sec, mode, size[0], size[1])
				}
			}
		}
	}
}

// TestChannelsLayoutNoWrapAndAligned reproduces the 7-channel widescreen layout
// and ensures Slack (and every other channel row) never wraps onto a second
// line and the search bar aligns cleanly with the heading and cards below it.
func TestChannelsLayoutNoWrapAndAligned(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.channels = newChannelManager()
	cw.clearChannelForm()
	cw.cfg.Channels = []config.Channel{
		{ID: "feishu", Type: "feishu", Name: "飞书", AppID: "id", AppSecret: "sec", Enabled: true},
		{ID: "wechat", Type: "wechat", Name: "微信"},
		{ID: "telegram", Type: "telegram", Name: "Telegram"},
		{ID: "dingtalk", Type: "dingtalk", Name: "钉钉"},
		{ID: "slack", Type: "slack", Name: "Slack"},
		{ID: "discord", Type: "discord", Name: "Discord"},
		{ID: "wecom", Type: "wecom", Name: "企业微信"},
	}
	cw.channels.runtimes["feishu"] = &channelRuntime{id: "feishu", driver: &plainDriver{}}
	cw.setChannelNote("feishu", channel.StateConnected, "@田凯的智能助手")
	cw.openSettingsTab("channels")

	tr := mgo.NewTester(cw.view, 1600, 960)
	settleUI(tr)

	titleRect, ok := tr.Find("启用渠道后，可通过消息触发 Agent 对话，也可在自动任务中设置完成通知。")
	if !ok {
		t.Fatalf("missing channel subtitle: %v", tr.Texts())
	}
	searchRect, ok := tr.Find("搜索渠道、平台、Agent 或工作区")
	if !ok {
		t.Fatalf("missing channel search bar: %v", tr.Texts())
	}
	if searchRect.Y <= titleRect.Y {
		t.Fatalf("search bar (Y=%.1f) should sit below subtitle (Y=%.1f)", searchRect.Y, titleRect.Y)
	}
	if math.Abs(float64(searchRect.X-titleRect.X)) > 24 {
		t.Fatalf("search bar X=%.1f misaligned with subtitle X=%.1f", searchRect.X, titleRect.X)
	}
	// Verify every disabled channel card (including Slack) keeps identical single-line row height.
	slackY, ok := tr.Find("Slack")
	if !ok {
		t.Fatal("missing Slack row")
	}
	discordY, ok := tr.Find("Discord")
	if !ok {
		t.Fatal("missing Discord row")
	}
	dingY, ok := tr.Find("钉钉")
	if !ok {
		t.Fatal("missing DingTalk row")
	}
	gap1 := slackY.Y - dingY.Y
	gap2 := discordY.Y - slackY.Y
	if math.Abs(float64(gap1-gap2)) > 2 {
		t.Fatalf("Slack row height differs from neighbors: ding->slack=%.1f slack->discord=%.1f", gap1, gap2)
	}

	if dir := os.Getenv("CHATGO_DUMP_SCREENSHOT_DIR"); dir != "" {
		dump := func(name string, tab string, mode mcore.Mode) {
			cw.themeMode = mode
			cw.openSettingsTab(tab)
			img := mgo.Render(cw.view, 1600, 960, 1)
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
		}
		dump("channels_light.png", "channels", mcore.Light)
		dump("channels_dark.png", "channels", mcore.Dark)
		dump("appearance_light.png", "appearance", mcore.Light)
	}
}

// TestPluginsLayoutAndSourceText verifies the plugins page renders cleanly in
// the shared centered settings layout and hides redundant temp zip paths when
// an install URL is already recorded.
func TestPluginsLayoutAndSourceText(t *testing.T) {
	src := pluginSourceText(plugin.Info{
		Source: config.PluginSource{
			Kind: "zip",
			URL:  "https://github.com/tk103331/ChatGo/releases/download/plugins/plugin-acp-pig-1.0.0.zip",
			Path: "/var/folders/st/7_qhy42s/T/chatgo-plugin-3796501362.zip",
			Ref:  "1.0.0",
		},
	})
	if src != "ZIP · https://github.com/tk103331/ChatGo/releases/download/plugins/plugin-acp-pig-1.0.0.zip · 1.0.0" {
		t.Fatalf("pluginSourceText leaked temp path: %q", src)
	}

	home := isolateHome(t)
	dir := filepath.Join(home, ".chatgo", "plugins", "acp-pig")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"acp-pig","name":"PiG","version":"1.0.0","author":"ChatGo","description":"「PiG」ACP Agent 目录条目"}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	cw := testWindow()
	cw.cfg.Plugins = []config.PluginRef{{
		ID: "acp-pig", Enabled: true,
		Source: config.PluginSource{
			Kind: "zip",
			URL:  "https://github.com/tk103331/ChatGo/releases/download/plugins/plugin-acp-pig-1.0.0.zip",
			Path: "/var/folders/st/7_qhy42s/T/chatgo-plugin-3796501362.zip",
			Ref:  "1.0.0",
		},
	}}
	mgr := plugin.NewManager(cw.cfg)
	mgr.LoadAll()
	cw.plugins = mgr
	cw.openSettingsTab("plugins")
	cw.pluginUI.selected = "acp-pig"

	tr := mgo.NewTester(cw.view, 1600, 960)
	settleUI(tr)
	for _, want := range []string{"插件", "PiG", "禁用", "重新加载", "卸载"} {
		if !tr.HasText(want) {
			t.Fatalf("plugins page missing %q: %v", want, tr.Texts())
		}
	}

	if dumpDir := os.Getenv("CHATGO_DUMP_SCREENSHOT_DIR"); dumpDir != "" {
		for _, tc := range []struct {
			name string
			mode mcore.Mode
		}{
			{"plugins_light.png", mcore.Light},
			{"plugins_dark.png", mcore.Dark},
		} {
			cw.themeMode = tc.mode
			img := mgo.Render(cw.view, 1600, 960, 1)
			f, err := os.Create(filepath.Join(dumpDir, tc.name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

func TestTopPagesVisualRender(t *testing.T) {
	home := isolateHome(t)
	cw := testWindow()
	now := time.Now()
	cw.cfg.AutoTasks = []config.AutoTask{{
		ID: "t1", Name: "收集最新AI动态", Agent: "agent:test",
		Schedule: config.Schedule{Kind: "daily", Hour: 9, Minute: 0},
		Enabled:  true, LastNote: "成功", LastRun: now.Add(-14 * time.Hour),
	}}
	cw.cfg.Agents = []config.AgentDef{
		{Name: "test", Mode: "agent", Models: []string{"magpie::deepseek-v4.1-flash"}, BuiltinTools: make([]string, 7), MCPServers: []string{"fs"}, Skills: make([]string, 6)},
		{Name: "xxxxx", Mode: "agent", Models: []string{"magpie::deepseek-v4.1-flash"}, BuiltinTools: make([]string, 7), MCPServers: []string{"fs"}, Skills: make([]string, 6)},
	}
	cw.cfg.MCPServers = []config.MCPServer{
		{Name: "filesystem", Type: "stdio", Command: "npx", Enabled: true},
	}
	cw.board.loaded = true
	cw.board.cards = []board.Card{
		{ID: "b1", Title: "暗示法", Body: "方法", Workspace: "/Users/tk/goshell", Column: board.ColumnDone, ConvID: "c1"},
	}
	cw.skills.loaded = true
	skillDir := filepath.Join(home, ".agents", "skills", "alma-computer-use")
	_ = os.MkdirAll(skillDir, 0o755)
	_ = os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# Computer use through Alma\n\nControl macOS apps via accessibility tree.\n\n```bash\nalma cu list_apps\n```\n"), 0o600)
	cw.skills.list = []skill{
		{ID: "s1", Name: "alma-computer-use", Description: "Operate the user's Mac apps through Alma's computer-use helper", Source: filepath.Join(home, ".agents", "skills"), Path: filepath.Join(skillDir, "SKILL.md")},
		{ID: "s2", Name: "alma-send-file", Description: "Send a file to the user in the Alma chat", Source: filepath.Join(home, ".agents", "skills")},
		{ID: "s3", Name: "lead", Description: "Lead: direct several threads — coding agents", Source: filepath.Join(home, ".agents", "skills")},
	}
	cw.skills.sel = "s1"
	cw.cfg.SkillsEnabled = []string{"s1", "s2", "s3"}
	cw.knowledge.basesLoaded = true
	cw.knowledge.bases = []kb.KnowledgeBase{
		{ID: "k1", Name: "群聊 · test", Description: "群聊消息自动归档", Docs: 3, Chunks: 3},
		{ID: "k2", Name: "技术规范库", Description: "项目架构与接口文档", Docs: 12, Chunks: 48},
	}
	cw.convs = []models.Conversation{{
		ID: "c1",
		Turns: []models.Turn{
			{StartedAt: now.AddDate(0, 0, -1), Provider: "DeepSeek", Model: "deepseek-chat", Input: 164260, Output: 1546, Total: 165806},
			{StartedAt: now, Provider: "magpie", Model: "deepseek-v4.1", Input: 8000, Output: 235, Total: 8235},
		},
	}}

	pages := []struct {
		name string
		sec  navSection
	}{
		{"autotask.png", sectionAuto},
		{"board.png", sectionBoard},
		{"agents.png", sectionAgent},
		{"skills.png", sectionSkill},
		{"knowledge.png", sectionKnowledge},
		{"mcp.png", sectionMCP},
		{"stats.png", sectionStats},
	}
	dumpDir := os.Getenv("CHATGO_DUMP_SCREENSHOT_DIR")
	for _, p := range pages {
		cw.section = p.sec
		img := mgo.Render(cw.view, 1600, 960, 1)
		if img == nil || img.Bounds().Dx() != 1600 {
			t.Fatalf("%s failed render", p.name)
		}
		if dumpDir != "" {
			f, err := os.Create(filepath.Join(dumpDir, p.name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
