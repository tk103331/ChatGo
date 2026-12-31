package ui

import (
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/capture"
	"chatgo/internal/config"
	"chatgo/pkg/models"
)

func TestQuickPanelMessageSource(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)

	// System text selection with app name.
	qp.showSelection(capture.Selection{
		Text:     "selected text",
		App:      "Safari",
		BundleID: "com.apple.Safari",
		Source:   capture.SourceAX,
	})
	src := qp.messageSource()
	if src == nil || src.Kind != models.SourceSelection || src.Label != "Safari" || src.Detail != "com.apple.Safari" {
		t.Fatalf("AX selection source = %+v", src)
	}

	// macOS Services with app name captured.
	qp.showSelection(capture.Selection{
		Text:     "service text",
		App:      "Notes",
		BundleID: "com.apple.Notes",
		Source:   capture.SourceService,
	})
	src = qp.messageSource()
	if src == nil || src.Kind != models.SourceSelection || src.Label != "Notes" {
		t.Fatalf("service-with-app source = %+v", src)
	}

	// macOS Services fallback without app name.
	qp.showSelection(capture.Selection{Text: "service text", Source: capture.SourceService})
	src = qp.messageSource()
	if src == nil || src.Kind != models.SourceSelection || src.Label != "系统服务" {
		t.Fatalf("service fallback source = %+v", src)
	}

	// Clipboard fallback.
	qp.showSelection(capture.Selection{Text: "clip text", Source: capture.SourceClipboard})
	src = qp.messageSource()
	if src == nil || src.Kind != models.SourceSelection || src.Label != "剪贴板" {
		t.Fatalf("clipboard source = %+v", src)
	}

	// Primary selection without app name.
	qp.showSelection(capture.Selection{Text: "primary text", Source: capture.SourcePrimary})
	src = qp.messageSource()
	if src == nil || src.Kind != models.SourceSelection || src.Label != "选中文本" {
		t.Fatalf("primary source = %+v", src)
	}

	// Direct quick panel without selection.
	qp.reset()
	src = qp.messageSource()
	if src == nil || src.Kind != models.SourceQuick || src.Label != "快捷面板" {
		t.Fatalf("panel source = %+v", src)
	}

	// CLI and URL origins without selection.
	qp.origin = quickOriginCLI
	src = qp.messageSource()
	if src == nil || src.Kind != models.SourceQuick || src.Label != "命令行" {
		t.Fatalf("CLI source = %+v", src)
	}
	qp.origin = quickOriginURL
	src = qp.messageSource()
	if src == nil || src.Kind != models.SourceQuick || src.Label != "快捷链接" {
		t.Fatalf("URL source = %+v", src)
	}
}

func TestQuickConversationPersistsSource(t *testing.T) {
	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	src := &models.MessageSource{Kind: models.SourceSelection, Label: "Cursor", Detail: "com.todesktop.230313mzl4w4u92"}
	conv, _, _, err := cw.quickConversationWithSource("", "", "", "解释这段代码", src)
	if err != nil {
		t.Fatal(err)
	}
	if len(conv.Messages) == 0 || conv.Messages[0].SourceLabel() != "Cursor" {
		t.Fatalf("quick user message source = %+v", conv.Messages)
	}
	loaded, err := cw.convManager.LoadConversation(conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Messages[0].Source == nil || loaded.Messages[0].Source.Kind != models.SourceSelection || loaded.Messages[0].Source.Label != "Cursor" {
		t.Fatalf("persisted source = %+v", loaded.Messages[0].Source)
	}
}

func TestChannelMessageSource(t *testing.T) {
	src := channelMessageSource(&config.Channel{Name: "研发飞书群", Type: "feishu"})
	if src == nil || src.Kind != models.SourceChannel || src.Label != "研发飞书群" || src.Detail != "feishu" {
		t.Fatalf("named channel source = %+v", src)
	}

	unnamed := channelMessageSource(&config.Channel{Type: "telegram"})
	if unnamed == nil || unnamed.Kind != models.SourceChannel || unnamed.Label != "Telegram" || unnamed.Detail != "telegram" {
		t.Fatalf("unnamed channel source = %+v", unnamed)
	}

	nilCh := channelMessageSource(nil)
	if nilCh == nil || nilCh.Kind != models.SourceChannel || nilCh.Label != "渠道" {
		t.Fatalf("nil channel source = %+v", nilCh)
	}
}

func TestMessageHeaderRendersSourceBadgeOnlyWhenPresent(t *testing.T) {
	cw := testWindow()
	cw.mode = modeChat
	now := time.Now()
	cw.cur = &models.Conversation{
		ID: "c-src", Title: "来源测试",
		Messages: []models.Message{
			{ID: "u-ui", Role: "user", Content: "界面直接输入", Timestamp: now},
			{
				ID: "u-sel", Role: "user", Content: "划词提问", Timestamp: now,
				Source: &models.MessageSource{Kind: models.SourceSelection, Label: "Safari", Detail: "com.apple.Safari"},
			},
			{
				ID: "u-ch", Role: "user", Content: "渠道提问", Timestamp: now,
				Source: &models.MessageSource{Kind: models.SourceChannel, Label: "研发飞书群", Detail: "feishu"},
			},
			{
				ID: "u-mcp", Role: "user", Content: "协议调用", Timestamp: now,
				Source: &models.MessageSource{Kind: models.SourceMCP, Label: "MCP"},
			},
		},
	}
	cw.convs = []models.Conversation{*cw.cur}
	cw.focusConvTab(cw.cur)

	tr := mgo.NewTester(cw.view, 1000, 760)
	for range 4 {
		tr.Frame()
	}
	for _, want := range []string{"Safari", "研发飞书群", "MCP"} {
		if !tr.HasText(want) {
			t.Fatalf("rendered messages missing source badge %q; texts=%v", want, tr.Texts())
		}
	}
	for _, unwanted := range []string{"桌面", "界面"} {
		// "界面直接输入" contains "界面", so check exact label is absent.
		if _, ok := tr.Find(unwanted); ok {
			t.Fatalf("unexpected UI source badge %q rendered", unwanted)
		}
	}
}

func TestRoomMessageHeaderRendersSourceBadge(t *testing.T) {
	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.mode = modeChat
	cw.section = sectionRoom
	now := time.Now()
	r := config.Room{
		ID:   "r1",
		Name: "研发群",
		Members: []config.RoomMember{
			{Agent: "", Name: "Chat"},
		},
	}
	cw.cfg.Rooms = []config.Room{r}
	cw.room.active = r.ID
	conv := &models.Conversation{
		ID: "rc1", RoomID: r.ID, Title: "会话1",
		Messages: []models.Message{
			{
				ID: "u1", Role: "user", Content: "手机发来的消息", Timestamp: now,
				AuthorID: models.AuthorHuman, AuthorKind: models.AuthorKindHuman,
				Source: &models.MessageSource{Kind: models.SourceMobile, Label: "移动端"},
			},
		},
	}
	if err := cw.convManager.SaveConversation(conv); err != nil {
		t.Fatal(err)
	}
	cw.room.conv = conv

	tr := mgo.NewTester(cw.view, 1000, 760)
	for range 4 {
		tr.Frame()
	}
	if !tr.HasText("移动端") {
		t.Fatalf("room header missing mobile source badge; texts=%v", tr.Texts())
	}
}
