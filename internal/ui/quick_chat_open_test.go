package ui

import (
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/pkg/models"
)

func TestQuickShortcutOpenBehavior(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	now := time.Now()
	for _, item := range []struct {
		id string
		at time.Time
	}{
		{"older", now.Add(-time.Hour)},
		{"recent", now},
	} {
		conv := &models.Conversation{
			ID: item.id, Title: item.id,
			Messages: []models.Message{{ID: "m-" + item.id, Role: "assistant", Content: item.id, Timestamp: item.at}},
		}
		if err := cm.SaveConversation(conv); err != nil {
			t.Fatal(err)
		}
	}
	cw.reloadConvs()

	// The default action resumes the latest conversation when opened from the
	// welcome page with no active chat.
	cw.openQuick()
	if !cw.quickMode || cw.cur == nil || cw.cur.ID != "recent" {
		t.Fatalf("continue action did not open the latest conversation: quick=%v cur=%+v", cw.quickMode, cw.cur)
	}
	cw.draft = "继续写"
	cw.openQuick()
	if cw.cur.ID != "recent" || cw.draft != "继续写" {
		t.Fatalf("continue action replaced the active chat or draft: cur=%+v draft=%q", cw.cur, cw.draft)
	}

	// New action starts a fresh focused conversation on every shortcut, while
	// preserving the old conversation's draft.
	cw.cfg.QuickChatAction = config.QuickChatNew
	cw.openQuick()
	first := cw.cur.ID
	if first == "recent" || len(cw.cur.Messages) != 0 || cw.draft != "" {
		t.Fatalf("new action did not start a fresh chat: cur=%+v draft=%q", cw.cur, cw.draft)
	}
	if cw.drafts["recent"] != "继续写" {
		t.Fatalf("old draft was not saved: %+v", cw.drafts)
	}
	if cw.msgList.convID != first || !cw.msgList.focusComposer {
		t.Fatalf("new chat did not reset and focus the composer: %+v", cw.msgList)
	}
	cw.openQuick()
	if cw.cur.ID == first {
		t.Fatal("new action reused the previous shortcut conversation")
	}
}

func TestQuickBarStartsNewConversation(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := &models.Conversation{
		ID: "old", Title: "旧会话",
		Messages: []models.Message{
			{ID: "u", Role: "user", Content: "旧的问题", Timestamp: now},
			{ID: "a", Role: "assistant", Content: "旧的回复", Timestamp: now},
		},
	}
	if err := cm.SaveConversation(old); err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.reloadConvs()
	cw.selectConversation("old")
	cw.quickMode = true
	cw.draft = "旧会话草稿"
	cw.quoteMessage(0, cw.cur.Messages[0])

	tr := mgo.NewTester(cw.view, quickMinWidth, 560)
	for range 4 {
		tr.Frame()
	}
	if _, ok := tr.Find("新建会话"); !ok {
		t.Fatalf("compact window lacks the new-chat button: %v", tr.Texts())
	}
	if err := tr.Click("新建会话"); err != nil {
		t.Fatalf("click new chat: %v", err)
	}
	for range 3 {
		tr.Frame()
	}
	if cw.cur.ID == "old" || !cw.quickMode {
		t.Fatalf("new chat did not replace the conversation: quick=%v cur=%+v", cw.quickMode, cw.cur)
	}
	if cw.drafts["old"] != "旧会话草稿" || cw.draft != "" {
		t.Fatalf("draft did not stay with the old conversation: drafts=%+v draft=%q", cw.drafts, cw.draft)
	}
	if _, ok := cw.draftQuote(); ok {
		t.Fatal("quote from the old conversation leaked into the new chat")
	}
	if tr.HasText("旧的回复") || !tr.HasText("开始新的对话") {
		t.Fatalf("new conversation did not start empty: %v", tr.Texts())
	}
	tr.Type("新问题")
	if cw.draft != "新问题" {
		t.Fatalf("new conversation did not focus the composer: draft=%q", cw.draft)
	}
}

func TestShortcutSettingsQuickChatOpenMode(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.section = sectionSettings
	cw.settings.tab = settingsShortcutsTab
	tr := mgo.NewTester(cw.view, 900, 800)
	for range 5 {
		tr.Frame()
	}
	for _, want := range []string{"快捷对话（紧凑窗口）", "按快捷键打开时", "继续上次会话", "新建会话"} {
		if !tr.HasText(want) {
			t.Fatalf("shortcut settings lack %q: %v", want, tr.Texts())
		}
	}
	if err := tr.Click("新建会话"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tr.Frame()
	}
	if cw.cfg.QuickChatAction != config.QuickChatNew {
		t.Fatalf("open action = %q, want new", cw.cfg.QuickChatAction)
	}
	saved, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if saved.QuickChatAction != config.QuickChatNew {
		t.Fatalf("saved open action = %q, want new", saved.QuickChatAction)
	}
	if err := tr.Click("继续上次会话"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tr.Frame()
	}
	if cw.cfg.QuickChatAction != config.QuickChatContinue {
		t.Fatalf("open action = %q, want continue", cw.cfg.QuickChatAction)
	}
}
