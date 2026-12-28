package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/pkg/models"
)

func settleUI(tr *mgo.Tester) {
	for range 5 {
		tr.Frame()
	}
}

func TestQuickOpenPagesAndHistoryReturn(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	for i := 0; i < quickOpenPageSize+2; i++ {
		cw.convs = append(cw.convs, models.Conversation{ID: fmt.Sprintf("conv%d", i), Title: fmt.Sprintf("笔记 %d", i), Messages: []models.Message{{ID: "u", Role: "user", Content: "笔记正文"}}})
	}
	last := &cw.convs[len(cw.convs)-1]
	if err := cm.SaveConversation(last); err != nil {
		t.Fatal(err)
	}
	tr := mgo.NewTester(cw.view, 940, 620)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyK)
	settleUI(tr)
	tr.Type("笔记")
	settleUI(tr)
	tr.Key(0, mgo.KeyPageDown)
	settleUI(tr)
	if cw.jump.selected != quickOpenPageSize || !tr.HasText(last.Title) {
		t.Fatalf("page down: %d %v", cw.jump.selected, tr.Texts())
	}
	if err := tr.Click("搜索历史消息"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if err := tr.Click("下一页"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	tr.Key(0, mgo.KeyDown)
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	if cw.cur == nil || cw.cur.ID != last.ID {
		t.Fatalf("wrong selection: %v", tr.Texts())
	}
	if err := tr.Click("返回搜索结果"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if !cw.jump.history || cw.jump.query != "笔记" || cw.jump.selected != len(cw.convs)-1 || !tr.HasText(last.Title) {
		t.Fatalf("lost query or result: %v", tr.Texts())
	}
	if err := tr.Click("返回快速打开"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	tr.Type(" 51")
	settleUI(tr)
	if cw.jump.history || len(cw.jump.matches) != 1 || cw.jump.matches[0].title != last.Title {
		t.Fatalf("lost focus or query: %v", tr.Texts())
	}
}

func TestQuickOpenHistoryFindsArchivedMessage(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	a := workspaceConv(t, cm, "排查记录", "")
	a.Archived = true
	a.Messages = []models.Message{
		{ID: "1", Role: "user", Content: "检查服务"},
		{ID: "2", Role: "assistant", Content: "发现 API_43/超时，请重试"},
		{ID: "3", Role: "user", Content: "api_43/超时 已修复"},
	}
	if err := cm.SaveConversation(a); err != nil {
		t.Fatal(err)
	}
	cw.convs = []models.Conversation{*a, {ID: "other", Title: "其他", Messages: []models.Message{{Role: "system", Content: "API_43/超时"}}}}
	tr := mgo.NewTester(cw.view, 900, 600)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyK)
	settleUI(tr)
	tr.Type("api_43")
	settleUI(tr)
	if len(cw.jump.matches) != 0 {
		t.Fatal("quick open searched bodies before history was requested")
	}
	if err := tr.Click("搜索历史消息"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	tr.Type("/超时")
	settleUI(tr)
	if cw.jump.query != "api_43/超时" || len(cw.jump.matches) != 1 || !strings.Contains(cw.jump.matches[0].excerpt, "API_43/超时") {
		t.Fatalf("missing snippet or focus after switching: %q, %v", cw.jump.query, tr.Texts())
	}
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	tab := cw.center.activeTab()
	if tab == nil || tab.ConvID != a.ID || !tab.msgList.find.open || tab.msgList.find.selected() != 1 {
		t.Fatalf("failed to jump to the message: %v", tr.Texts())
	}
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	if tab.msgList.find.selected() != 2 {
		t.Fatalf("Enter didn't advance to the second match: selected=%d current=%d query=%q jumpOpen=%v findFocused=%v texts=%v",
			tab.msgList.find.selected(), tab.msgList.find.current, tab.msgList.find.query, cw.jump.open, tr.Focused("查找消息"), tr.Texts())
	}
	tr.Key(mgo.Cmd|mgo.Shift, mgo.KeyF)
	settleUI(tr)
	tr.Type("排查")
	settleUI(tr)
	if !cw.jump.history || len(cw.jump.matches) != 1 || cw.jump.matches[0].excerpt != "" {
		t.Fatalf("title search failed: %v", tr.Texts())
	}
	tr.Key(mgo.Cmd, mgo.KeyA)
	tr.Type("记录")
	settleUI(tr)
	if len(cw.jump.matches) != 1 || cw.jump.matches[0].title != "排查记录" || !tr.Focused("输入消息原文或会话标题，打开后可逐条查看匹配内容") {
		t.Fatalf("history query refinement lost the selected conversation or focus: %q %v", cw.jump.query, tr.Texts())
	}
	tr.Type("不存在")
	settleUI(tr)
	if len(cw.jump.matches) != 0 {
		t.Fatal("stale result after query changed")
	}
}

func TestQuickOpenProviderAndActivation(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.clearProviderForm()
	cw.cfg.Providers = config.ProviderPresets()
	cw.create.draft = "写到一半"
	tr := mgo.NewTester(cw.view, 1000, 680)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyK)
	settleUI(tr)
	tr.Type("deepseek-chat")
	settleUI(tr)
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	f := &cw.settings.prov
	if cw.section != sectionSettings || f.name != "DeepSeek" {
		t.Fatalf("wrong provider: %s %v", f.name, tr.Texts())
	}
	cw.activateChatProvider()
	if cw.section != sectionSettings || f.enabled || cw.create.draft != "写到一半" {
		t.Fatal("missing key should block activation without losing text")
	}
	settleUI(tr)
	tr.Type("fake-key")
	settleUI(tr)
	if f.apiKey != "fake-key" {
		t.Fatalf("API Key wasn't focused: %v", tr.Texts())
	}
	if err := tr.Click("启用并返回 Chat"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if cw.cur != nil || cw.section != sectionChat || cw.cfg.Chat.Provider != "DeepSeek" || !cw.cfg.Providers[f.editing].Enabled || cw.create.draft != "写到一半" {
		t.Fatalf("failed to resume draft: %v", tr.Texts())
	}
	tr.Key(mgo.Cmd, mgo.KeyA)
	tr.Key(mgo.Cmd, mgo.KeyC)
	if tr.Clipboard() != "写到一半" {
		t.Fatal("composer lost keyboard focus")
	}
}

func TestProviderEditKeepsOtherCardIndependent(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.cfg.Providers = append(cw.cfg.Providers, config.Provider{Name: "local", Type: config.ProviderTypeOllama, Model: "m"})
	cw.loadProviderForm(0)
	cw.toggleProvider(1, true)
	cw.toggleProvider(1, false)
	f := &cw.settings.prov
	f.newModel = " gpt-4，extra, extra\nthird "
	cw.saveProvider()
	if !cw.cfg.Providers[0].Enabled || cw.cfg.Providers[1].Enabled || strings.Join(cw.cfg.Providers[0].Models, ",") != "gpt-4,gpt-4o,extra,third" {
		t.Fatal("toggle leaked across cards or batch names were lost")
	}
}

func TestProviderActivationSaveFailureKeepsDraftAndSelection(t *testing.T) {
	home := isolateHome(t)
	if err := os.WriteFile(filepath.Join(home, ".chatgo"), []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	cw := testWindow()
	cw.cfg.Providers[0].Enabled = false
	cw.cfg.Chat.Provider = "original"
	cw.create.draft = "unsent"
	cw.openProviderSettings(0)
	cw.settings.prov.apiKey = "test"
	cw.activateChatProvider()
	if cw.cfg.Providers[0].Enabled || cw.cfg.Chat.Provider != "original" || cw.section != sectionSettings || cw.create.draft != "unsent" || cw.settings.prov.apiKey != "test" {
		t.Fatal("failed save changed the active selection or dropped the pending edits")
	}
}

func TestProviderRepairReturnsToOriginalChat(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	chat := workspaceConv(t, cm, "排查连接", "")
	cw.selectConversation(chat.ID)
	cw.draft = "还没发出的消息"
	cw.create.draft = "新会话"
	cw.submitChatDraft()
	tr := mgo.NewTester(cw.view, 980, 720)
	settleUI(tr)
	tr.Type("fake-key")
	settleUI(tr)
	if err := tr.Click("保存并返回对话"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if cw.section != sectionChat || cw.center.activeTab().ConvID != chat.ID || cw.modelSetupError() != "" || cw.create.draft != "新会话" || cw.draft != "还没发出的消息" || len(cw.cur.Messages) != 0 {
		t.Fatalf("repair did not return to the pending draft: %v", tr.Texts())
	}
}

func TestQuickOpenSettingsFromKeyboard(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	tr := mgo.NewTester(cw.view, 860, 520)
	frames := func() {
		for range 5 {
			tr.Frame()
		}
	}
	frames()
	tr.Key(mgo.Cmd, mgo.KeyK)
	frames()
	tr.Type("手机")
	frames()
	if !tr.HasText("手机连接") {
		t.Fatalf("no matching mobile setting: %v", tr.Texts())
	}
	tr.Key(0, mgo.KeyEnter)
	frames()
	if cw.jump.open || cw.section != sectionSettings || cw.settings.tab != settingsRemoteTab || cw.settings.remoteTab != 1 {
		t.Fatal("mobile shortcut did not select the nested page")
	}
	tr.Key(mgo.Cmd, mgo.KeyF)
	frames()
	tr.Type("no-such-setting")
	frames()
	tr.Key(0, mgo.KeyEnter)
	if !cw.jump.open || !tr.HasText("没有匹配结果，试试更短的关键词") {
		t.Fatalf("empty result should keep the dialog open: %v", tr.Texts())
	}
	tr.Key(0, mgo.KeyEscape)
	frames()
	if cw.jump.open || cw.settings.tab != settingsRemoteTab {
		t.Fatal("escape changed the settings page")
	}
	if err := tr.Click("搜索设置"); err != nil {
		t.Fatal(err)
	}
	frames()
	tr.Type("备份")
	frames()
	if err := tr.Click("数据与备份"); err != nil {
		t.Fatal(err)
	}
	frames()
	if cw.settings.tab != settingsDataTab || cw.jump.open || !tr.HasText("自动备份") {
		t.Fatalf("failed to select search result: %v", tr.Texts())
	}
}

func TestQuickOpenConversationsAndDrafts(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	a := workspaceConv(t, cm, "模型测试", "")
	b := workspaceConv(t, cm, "模型测试记录", "")
	cw.convs = []models.Conversation{*b, *a}
	cw.selectConversation(a.ID)
	cw.draft = "保留原会话内容"
	tr := mgo.NewTester(cw.view, 1024, 720)
	frames := func() {
		for range 5 {
			tr.Frame()
		}
	}
	frames()
	tr.Key(mgo.Cmd, mgo.KeyN)
	frames()
	tr.Type("新的草稿")
	frames()
	if cw.draft != "保留原会话内容" || cw.create.draft != "新的草稿" {
		t.Fatalf("drafts crossed: chat=%q new=%q", cw.draft, cw.create.draft)
	}
	tr.Key(mgo.Cmd, mgo.KeyK)
	frames()
	tr.Type("模型测试")
	frames()
	if len(cw.jump.matches) != 2 || cw.jump.matches[0].title != a.Title {
		t.Fatalf("wrong rank for exact match: %v", tr.Texts())
	}
	tr.Key(0, mgo.KeyDown)
	frames()
	tr.Key(0, mgo.KeyEnter)
	frames()
	if cw.jump.open || cw.cur.ID != b.ID || cw.draft != "" || cw.drafts[a.ID] != "保留原会话内容" {
		t.Fatalf("switch failed: cur=%s drafts=%v", cw.cur.ID, cw.drafts)
	}
	tr.Key(mgo.Cmd, mgo.KeyN)
	frames()
	tr.Key(mgo.Cmd, mgo.KeyA)
	tr.Key(mgo.Cmd, mgo.KeyC)
	if cw.create.draft != "新的草稿" || tr.Clipboard() != "新的草稿" {
		t.Fatalf("new draft missing: draft=%q copied=%q", cw.create.draft, tr.Clipboard())
	}
}

func TestQuickOpenMetadata(t *testing.T) {
	cw := testWindow()
	cw.convs = []models.Conversation{{Title: "API 讨论", Workspace: "/projects/ChatGo", Archived: true}}
	cw.showQuickOpen(false)
	for _, item := range cw.jump.matches {
		if item.title == "API 讨论" {
			t.Fatal("archived conversation in default results")
		}
	}
	for q, title := range map[string]string{"chatgo 讨论": "API 讨论", "API key": "模型", "代理": "系统", "agui": "AG-UI", "审批": "工具与审批"} {
		cw.jump.query = q
		cw.jump.filter()
		if len(cw.jump.matches) == 0 || cw.jump.matches[0].title != title {
			t.Errorf("query %q should find %q", q, title)
		}
	}
}

func TestFirstModelSetupKeepsNewDraft(t *testing.T) {
	cw := testWindow()
	cw.cfg.Providers[0].Enabled = false
	tr := mgo.NewTester(cw.view, 1024, 720)
	tr.Frame()
	tr.Key(mgo.Cmd, mgo.KeyK)
	for range 4 {
		tr.Frame()
	}
	tr.Key(0, mgo.KeyEnter)
	for range 4 {
		tr.Frame()
	}
	tr.Type("保留第一条消息")
	tr.Key(0, mgo.KeyEnter)
	for range 4 {
		tr.Frame()
	}
	if cw.section != sectionSettings || cw.settings.tab != settingsModelsTab || cw.cur != nil || cw.create.draft != "保留第一条消息" {
		t.Fatalf("expected model settings with the first draft preserved, draft=%q, texts=%v", cw.create.draft, tr.Texts())
	}
	for _, agent := range []string{"acp:cli", "a2a:remote", "agui:remote"} {
		cw.create.agent = agent
		if cw.needsFirstModel() {
			t.Errorf("%q should use its own runtime", agent)
		}
	}
}
