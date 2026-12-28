package ui

import (
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// Settings tab indexes, in the order settingsPage lists them.
const (
	settingsAppearanceTab = iota
	settingsQuickTab
	settingsModelsTab
	settingsContextTab
	settingsMemoryTab
	settingsPromptsTab
	settingsVoiceTab
	settingsToolsTab
	settingsComputerUseTab
	settingsAgentsTab
	settingsChannelsTab
	settingsPluginsTab
	settingsBrowserTab
	settingsRemoteTab
	settingsSystemTab
	settingsExperimentalTab
	settingsDataTab
)

// settingsTabMeta is one settings tab by stable name. Jumps from elsewhere
// use these names, never a numeric position.
type settingsTabMeta struct {
	id    string
	label string
}

var settingsTabMetas = []settingsTabMeta{
	{"appearance", "外观"},
	{"quick", "快捷入口"},
	{"models", "模型"},
	{"context", "上下文"},
	{"memory", "记忆"},
	{"prompts", "提示词"},
	{"voice", "语音"},
	{"tools", "工具与审批"},
	{"computeruse", "桌面自动化"},
	{"agents", "Agent 接入"},
	{"channels", "渠道"},
	{"plugins", "插件"},
	{"browser", "浏览器扩展"},
	{"remote", "远程访问"},
	{"system", "系统"},
	{"experimental", "实验"},
	{"data", "数据与备份"},
}

// settingsTabIndex returns the position of a named settings tab, or the
// first tab when the name is unknown.
func settingsTabIndex(id string) int {
	for i, tab := range settingsTabMetas {
		if tab.id == id {
			return i
		}
	}
	return 0
}

// openSettingsTab opens settings on the named page.
func (cw *ChatWindow) openSettingsTab(id string) {
	switch id {
	case "acp":
		cw.settings.agentsTab = 0
		id = "agents"
	case "a2a":
		cw.settings.agentsTab = 1
		id = "agents"
	case "agui":
		cw.settings.agentsTab = 2
		id = "agents"
	case "shortcuts":
		id = "quick"
	case "general":
		id = "context"
	case "web":
		cw.settings.remoteTab = 0
		id = "remote"
	case "mobile":
		cw.settings.remoteTab = 1
		id = "remote"
	}
	cw.settings.tab = settingsTabIndex(id)
	cw.settings.category = categoryForTab(cw.settings.tab)
	cw.goConfigure(sectionSettings)
}

type settingsState struct {
	tab            int
	category       int
	prov           providerForm
	group          groupForm
	mcp            mcpForm
	builtin        builtinForm
	shortcut       shortcutForm
	exclude        textForm
	channel        channelForm
	a2a            a2aForm
	agui           aguiForm
	proxy          proxyForm
	webToken       textForm
	relayURL       textForm
	provList       mgo.ListState
	builtinList    mgo.ListState
	channelList    mgo.ListState
	generalTest    string
	generalTesting bool
	promptEdit     promptEditState
	browserMsg     string
	dataStatus     string
	agentsTab      int
	remoteTab      int
}

type channelForm struct {
	editing   int
	name      string
	typ       string
	agent     string
	workspace string
	appID     string
	appSecret string
	baseURL   string
	enabled   bool
	scanning  bool
	qr        *mgo.Bitmap
	qrTip     string
	// qrNotice is a warning the user must read before scanning, shown above
	// the code.
	qrNotice string
	tools    []config.ChannelTool
	// options holds a platform's extra credential fields, which do not fit
	// the AppID/AppSecret pair — Slack's app token, for instance.
	options map[string]string
}

type shortcutForm struct {
	value string
	err   string
	// panelValue and panelErr belong to the quick task panel's accelerator,
	// which is registered separately from the compact window's.
	panelValue string
	panelErr   string
}

// textForm keeps a field's draft across frames, for a value the user edits
// with delimiters that would otherwise be normalized while typing.
type textForm struct {
	value string
	ready bool
}

type providerForm struct {
	editing  int
	name     string
	typ      string
	apiType  string
	apiKey   string
	baseURL  string
	models   []string
	newModel string
	enabled  bool
	preset   bool
	// testing marks a connectivity probe in flight, so the button spins and
	// a second click cannot start another.
	testing bool
	// probeResults is the last per-model probe: one entry per model that was
	// tried, so a disabled model is named instead of failing the whole check.
	probeResults  map[string]modelProbe
	budget        string
	contextWindow string
	oauthBusy     bool
	oauthStatus   string
}

// modelProbe is one model's connectivity result.
type modelProbe struct {
	ok  bool
	err string
}

type groupForm struct {
	editing  int
	name     string
	strategy string
	members  []config.GroupMember
	enabled  bool
}

type mcpForm struct {
	editing int
	name    string
	typ     string
	enabled bool
	command string
	args    string
	env     []kit.KeyValue
	url     string
	headers []kit.KeyValue
	timeout string
	hint    string
}

type builtinForm struct {
	editing int
	enabled bool
	config  map[string]string
}

// confirmState is a reusable confirmation dialog.

type confirmState struct {
	open   bool
	active bool
	title  string
	desc   string
	// label is the confirm button's text; empty means "删除".
	label  string
	action func()
}

var mcpTypes = []string{"stdio", "sse", "streamable_http"}

// settingsCategory is one top-level settings page and the leaf pages it
// groups under its internal segmented navigation.
type settingsCategory struct {
	label string
	tabs  []string // leaf tab ids, in display order
}

var settingsCategories = []settingsCategory{
	{"外观与快捷", []string{"appearance", "quick"}},
	{"模型与智能", []string{"models", "context", "memory", "prompts", "voice"}},
	{"工具与自动化", []string{"tools", "computeruse"}},
	{"连接与扩展", []string{"agents", "channels", "plugins", "browser", "remote"}},
	{"系统与数据", []string{"system", "experimental", "data"}},
}

// categoryForTab returns the top-level category containing a leaf tab.
func categoryForTab(tab int) int {
	for ci, cat := range settingsCategories {
		for _, id := range cat.tabs {
			if settingsTabIndex(id) == tab {
				return ci
			}
		}
	}
	return 0
}

// settingsPage shows the top-level settings categories in the sidebar and the
// chosen category's leaf pages as segmented sub-navigation.
func (cw *ChatWindow) settingsPage(c *mgo.Context) {
	u := mcore.Density(c).Unit()
	// A direct tab assignment (openSettingsTab, tests) selects its category.
	cat := categoryForTab(cw.settings.tab)
	cw.settings.category = cat
	tabs := make([]kit.Tab, 0, len(settingsCategories))
	for i, category := range settingsCategories {
		i := i
		tabs = append(tabs, kit.Tab{
			Label: category.label,
			Panel: func() { cw.settingsCategoryPanel(c, i) },
		})
	}
	mgo.Column(c).Fill().Padding(u * 4).Gap(u * 3).Children(func() {
		mgo.Text(c, "设置").
			FontSize(mcore.FontSize(c, mtheme.H2Size)).FontWeight(600).Shrink(0)
		res := kit.Tabs(c, &cw.settings.category, tabs, kit.TabsOptions{
			Vertical: true,
			Label:    "设置分类",
			NavWidth: 196,
		})
		res.Element.Grow(1).MinHeight(0)
	})
	cw.importDialog(c)
	cw.acpRegistryDialog(c)
	cw.modelRefreshDialog(c)
}

// settingsCategoryPanel renders one category: a segmented row for its leaf
// pages above the chosen leaf page.
func (cw *ChatWindow) settingsCategoryPanel(c *mgo.Context, catIndex int) {
	if catIndex < 0 || catIndex >= len(settingsCategories) {
		return
	}
	cat := settingsCategories[catIndex]
	if categoryForTab(cw.settings.tab) != catIndex || !containsStr(cat.tabs, leafTabID(cw.settings.tab)) {
		cw.settings.tab = settingsTabIndex(cat.tabs[0])
	}
	active := 0
	for i, id := range cat.tabs {
		if settingsTabIndex(id) == cw.settings.tab {
			active = i
			break
		}
	}
	segments := make([]kit.Segment, len(cat.tabs))
	for i, id := range cat.tabs {
		segments[i] = kit.Segment{Label: settingsTabLabel(id)}
	}
	u := mcore.Density(c).Unit()
	mgo.Column(c).Fill().Gap(u * 2).Children(func() {
		mgo.Row(c).FillWidth().Padding(0, u).Children(func() {
			width := min(float32(620), float32(len(cat.tabs))*140)
			if r := kit.SegmentedControl(c, &active, segments, kit.SegmentedControlOptions{
				Label: "设置子页", Equal: true,
			}); r.Valid() {
				r.Width(width)
			}
			if active >= 0 && active < len(cat.tabs) {
				cw.settings.tab = settingsTabIndex(cat.tabs[active])
			}
		})
		mgo.Column(c).Grow(1).MinHeight(0).Children(func() {
			cw.settingsTabPanel(c, cat.tabs[active])
		})
	})
}

// leafTabID returns the meta id for a leaf tab index.
func leafTabID(tab int) string {
	if tab >= 0 && tab < len(settingsTabMetas) {
		return settingsTabMetas[tab].id
	}
	return ""
}

// settingsTabLabel returns the visible label for a leaf tab id.
func settingsTabLabel(id string) string {
	if idx := settingsTabIndex(id); idx >= 0 && idx < len(settingsTabMetas) && settingsTabMetas[idx].id == id {
		return settingsTabMetas[idx].label
	}
	return id
}

// settingsTabPanel draws the page a named settings tab holds.
func (cw *ChatWindow) settingsTabPanel(c *mgo.Context, id string) {
	switch id {
	case "context":
		cw.contextTab(c)
	case "appearance":
		cw.appearanceTab(c)
	case "quick":
		cw.quickAccessTab(c)
	case "models":
		cw.providersTab(c)
	case "memory":
		cw.memoryTab(c)
	case "prompts":
		cw.promptsTab(c)
	case "tools":
		cw.builtinTab(c)
	case "voice":
		cw.voiceTab(c)
	case "computeruse":
		cw.computerUseTab(c)
	case "agents":
		cw.agentsSettingsTab(c)
	case "channels":
		cw.channelTab(c)
	case "plugins":
		cw.pluginsTab(c)
	case "browser":
		cw.browserSettingsTab(c)
	case "remote":
		cw.remoteAccessTab(c)
	case "system":
		cw.systemTab(c)
	case "experimental":
		cw.experimentalTab(c)
	case "data":
		cw.dataTab(c)
	}
}

// confirmDialog shows the pending confirmation and runs its action. It keeps
// building for one frame after closing so the dialog releases the focus.

func (cw *ChatWindow) confirmDialog(c *mgo.Context) {
	if !cw.confirm.open && !cw.confirm.active {
		return
	}
	res := kit.AlertDialog(c, &cw.confirm.open, kit.AlertDialogOptions{
		Title:        cw.confirm.title,
		Description:  cw.confirm.desc,
		ConfirmLabel: cw.confirm.label,
	})
	cw.confirm.active = cw.confirm.open
	if res.Confirmed && cw.confirm.action != nil {
		cw.confirm.action()
		cw.confirm.action = nil
	}
}

func (cw *ChatWindow) askConfirm(title, desc string, action func()) {
	cw.askConfirmAs(title, desc, "", action)
}

// askConfirmAs is askConfirm with a custom confirm-button label.
func (cw *ChatWindow) askConfirmAs(title, desc, label string, action func()) {
	cw.confirm = confirmState{open: true, active: true, title: title, desc: desc, label: label, action: action}
}

func removeStr(s []string, v string) []string {
	out := s[:0:0]
	for _, x := range s {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func (cw *ChatWindow) askDeleteConversation(id, title string) {
	cw.askConfirm("删除会话", "确定删除「"+title+"」？此操作不可撤销。", func() {
		cw.acpConvClose(id)
		_ = cw.convManager.DeleteConversation(id)
		cw.removeConversationIndex(id)
		delete(cw.drafts, id)
		delete(cw.draftQuotes, id)
		cw.closeConvTabs(id)
		if cw.cur != nil && cw.cur.ID == id {
			cw.cur = nil
			cw.mode = modeHome
		}
		cw.reloadConvs()
		cw.emit("conversation.deleted", map[string]any{"conversationId": id, "title": title})
		cw.toast("会话已删除", mcore.SeveritySuccess)
	})
}

// acpTab configures the ACP connections used by ACP agents.

func (cw *ChatWindow) fail(msg string) {
	cw.toastErrorDetail("操作失败", msg)
}
