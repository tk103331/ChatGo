package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/agui"
	"chatgo/pkg/models"
)

func TestChatStopAndRetryKeepsTheNewReply(t *testing.T) {
	isolateHome(t)
	cw := worktreeWindow(t, "")
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager, cw.quickMode = cm, true
	conv := cw.cur
	conv.Agent = "agui:example"
	conv.Messages = []models.Message{{ID: "u", Role: "user", Content: "问题"}, {ID: "a", Role: "assistant"}}
	conv.Turns = []models.Turn{{UserMsgID: "u", ReplyMsgID: "a", Provider: "agui", StartedAt: time.Now().Add(-time.Hour)}}
	if err := cm.SaveConversation(conv); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cw.retainLocalRun(conv.ID)
	cw.beginReply(conv, 1, cancel)
	conv.Messages[1].Content = "已经生成的内容"
	appendSegmentText(&conv.Messages[1], "text", conv.Messages[1].Content)
	cw.cur = &models.Conversation{ID: "other"}
	cw.attachConvTab(&centerTab{ConvID: conv.ID})
	if cw.cur != conv {
		t.Fatal("reopening a running conversation lost its live reply")
	}
	cw.draft = "下一条草稿"
	cw.quoteMessage(0, conv.Messages[0])
	tr := mgo.NewTester(cw.view, quickMinWidth, 550)
	for range 4 {
		tr.Frame()
	}
	if err := tr.Click("停止"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tr.Frame()
	}
	if ctx.Err() == nil || cw.streamingCur() || !tr.HasText("已停止") || !tr.HasText("已经生成的内容") {
		t.Fatal(tr.Texts())
	}
	saved, err := cm.LoadConversation(conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Messages[1].Stopped || saved.Turns[0].EndedAt.IsZero() || saved.Turns[0].Assistant != "已经生成的内容" {
		t.Fatal(saved)
	}
	// Queue an old result before retry, then deliver it after the slot has been reused.
	cw.finishAGUITurn(conv, "a", &agui.Result{ThreadID: "stale", Text: "迟到的内容"}, context.Canceled)
	if err := tr.Click("重试"); err != nil {
		t.Fatal(err)
	}
	cw.waitFor("AG-UI retry", func() bool { return !cw.streamingCur() })
	if len(conv.Messages) != 2 || conv.Messages[1].ID == "a" || conv.AGUIThreadID != "" || !strings.Contains(conv.Messages[1].Content, "AG-UI") {
		t.Fatalf("retry used a stale result or the wrong runtime: %+v", conv)
	}
	if turn := conv.Turns[0]; turn.ReplyMsgID != conv.Messages[1].ID || turn.StartedAt.Before(saved.Turns[0].EndedAt) || turn.EndedAt.IsZero() {
		t.Fatal(turn)
	}
	if q, ok := cw.draftQuote(); !ok || q.id != "u" || cw.draft != "下一条草稿" {
		t.Fatal("retry changed the pending draft")
	}
}

func TestChatPartialFailureAndLongReplyActions(t *testing.T) {
	cw := testWindow()
	cw.mode, cw.quickMode = modeChat, true
	text := "开头段落\n\n" + strings.Repeat("很长的中文正文\n\n", 30) + "**末尾段落**"
	conv := &models.Conversation{ID: "partial", Title: "中断", Messages: []models.Message{
		{ID: "u", Role: "user", Content: "提问"},
		{ID: "a", Role: "assistant", Content: text, Segments: []models.Segment{{Kind: "text", Text: text}}},
	}}
	cw.cur = conv
	recordReplyEnd(conv, &conv.Messages[1], fmt.Errorf("网络中断\n调试信息"), false)
	tr := mgo.NewTester(cw.view, quickMinWidth, 540)
	for range 5 {
		tr.Frame()
	}
	if !tr.HasText("生成失败：网络中断") || !tr.HasText("重试") || !tr.HasText("末尾段落") {
		t.Fatal(tr.Texts())
	}
	for _, name := range []string{"重试", "复制", "引用回复", "回到回复开头"} {
		r, ok := tr.Find(name)
		if !ok || r.X < 0 || r.X+r.W > quickMinWidth || r.Y < 0 || r.Y+r.H > 540 {
			t.Fatalf("%s out of bounds: %v", name, r)
		}
	}
	if err := tr.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if tr.Clipboard() != text || buildMessages(conv, 2)[1].Content != text {
		t.Fatal("error leaked into the answer")
	}
	if err := tr.Click("回到回复开头"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tr.Frame()
	}
	if r, ok := tr.Find("开头段落"); !ok || r.Y < 0 || r.Y > 200 {
		t.Fatalf("did not return to the start: %v", r)
	}
	conv.Messages = append(conv.Messages, models.Message{ID: "next", Role: "user", Content: "新的提问"})
	cw.msgList.ScrollToEnd()
	for range 4 {
		tr.Frame()
	}
	if tr.HasText("重试") || !tr.HasText("生成失败：网络中断") {
		t.Fatal("retry could discard a subsequent message")
	}
}

func TestChatFindNavigatesHistory(t *testing.T) {
	cw := processFlowFixture(t)
	conv := cw.cur
	conv.Messages[0].Segments[2].Text = "hidden needle"
	for i := 1; i <= 40; i++ {
		text := fmt.Sprintf("第 %d 条消息", i)
		if i == 2 || i == 39 {
			text += " Needle"
		}
		conv.Messages = append(conv.Messages, models.Message{ID: itoa(i), Role: "user", Content: text, Timestamp: time.Now()})
	}
	cw.focusConvTab(conv)
	tr := mgo.NewTester(cw.view, 780, 610)
	frames := func() {
		for range 4 {
			tr.Frame()
		}
	}
	frames()
	tr.Key(mgo.Cmd, mgo.KeyF)
	frames()
	tr.Type("needle")
	check := func(count, body string) {
		t.Helper()
		frames()
		r, ok := tr.Find(body)
		if !ok || r.Y < 0 || r.Y+r.H > 610 || !tr.HasText(count) {
			t.Fatalf("want %s at %s, got %+v, %v", body, count, r, tr.Texts())
		}
	}
	check("1 / 2", "第 2 条消息 Needle")
	tr.Key(0, mgo.KeyEnter)
	check("2 / 2", "第 39 条消息 Needle")
	tr.Key(0, mgo.KeyEnter)
	check("1 / 2", "第 2 条消息 Needle")
	tr.Key(mgo.Shift, mgo.KeyEnter)
	check("2 / 2", "第 39 条消息 Needle")
	conv.Messages[40].Content += " needle"
	check("2 / 3", "第 39 条消息 Needle")
	if err := tr.Click("上一条匹配"); err != nil {
		t.Fatal(err)
	}
	check("1 / 3", "第 2 条消息 Needle")
	match, _ := tr.Find("第 2 条消息 Needle")
	tr.Move(match.X+match.W/2, match.Y+match.H/2)
	frames()
	if err := tr.Click("引用回复"); err != nil {
		t.Fatal(err)
	}
	frames()
	if err := tr.Click("回到最新"); err != nil {
		t.Fatal(err)
	}
	frames()
	if err := tr.Click("定位引用消息"); err != nil {
		t.Fatal(err)
	}
	check("1 / 3", "第 2 条消息 Needle")
	tr.Key(mgo.Cmd, mgo.KeyF)
	frames()
	tr.Type("xyz")
	frames()
	if !tr.HasText("无结果") {
		t.Fatalf("no empty result: %v", tr.Texts())
	}
	tr.Key(0, mgo.KeyEscape)
	frames()
	tr.Type("继续")
	if tr.HasText("关闭查找") || cw.draft != "继续" || len(conv.Messages) != 41 {
		t.Fatalf("closing search did not restore input, draft=%q, %v", cw.draft, tr.Texts())
	}
}

func TestCompactChatDraftWrapsAndLeavesReadingSpace(t *testing.T) {
	cw := testWindow()
	cw.quickMode, cw.mode = true, modeChat
	cw.cur = &models.Conversation{ID: "compact", Title: "窄窗", Messages: []models.Message{{ID: "a", Role: "assistant", Content: "上条回复"}}}
	tr := mgo.NewTester(cw.view, quickMinWidth, 540)
	position := func(text string) float32 {
		t.Helper()
		cw.draft = text
		for range 4 {
			tr.Frame()
		}
		r, ok := tr.Find("上条回复")
		if !ok || r.Y < 44 {
			t.Fatalf("draft displaced the last reply: %v", r)
		}
		return r.Y
	}
	short := position("短消息")
	wrapped := position(strings.Repeat("一行自动换行的内容", 10))
	long := position(strings.Repeat("很长的草稿", 200))
	if short <= wrapped || wrapped <= long || short-long > 540/4 || position("") != short {
		t.Fatalf("unexpected draft growth: short=%v wrapped=%v long=%v", short, wrapped, long)
	}
}

func TestChatQuestionHistory(t *testing.T) {
	cw := testWindow()
	cw.quickMode, cw.mode = true, modeChat
	cw.cur = &models.Conversation{ID: "history", Title: "历史记录"}
	for i := 1; i <= 30; i++ {
		cw.cur.Messages = append(cw.cur.Messages,
			models.Message{ID: "u" + itoa(i), Role: "user", Content: fmt.Sprintf("问题 %d", i), Timestamp: time.Now()},
			models.Message{ID: "a" + itoa(i), Role: "assistant", Content: fmt.Sprintf("答复 %d", i)})
	}
	cw.draft = "未发送"
	tr := mgo.NewTester(cw.view, quickMinWidth, 540)
	frames := func() {
		for range 4 {
			tr.Frame()
		}
	}
	frames()
	tr.Key(mgo.Cmd, mgo.KeyF)
	frames()
	if !tr.HasText("30 条提问") || !tr.HasText("#30") {
		t.Fatal(tr.Texts())
	}
	tr.Key(0, mgo.KeyUp)
	frames()
	if !tr.HasText("#1") {
		t.Fatalf("wrap did not reveal the oldest question: %v", tr.Texts())
	}
	tr.Key(0, mgo.KeyEnter)
	frames()
	if tr.HasText("关闭查找") || cw.msgList.jumpID != "u1" || !tr.HasText("答复 1") {
		t.Fatalf("keyboard jump failed: %s %v", cw.msgList.jumpID, tr.Texts())
	}
	tr.Type("继续")
	if !strings.Contains(cw.draft, "未发送") || !strings.Contains(cw.draft, "继续") {
		t.Fatal(cw.draft)
	}
	tr.Key(mgo.Cmd, mgo.KeyF)
	frames()
	if err := tr.Click("#29"); err != nil {
		t.Fatal(err)
	}
	frames()
	if tr.HasText("关闭查找") || cw.msgList.jumpID != "u29" || !tr.HasText("答复 29") {
		t.Fatalf("mouse jump failed: %s %v", cw.msgList.jumpID, tr.Texts())
	}
}

func TestChatEditStaysInItsOwnTab(t *testing.T) {
	cw := testWindow()
	cw.mode = modeChat
	first := &models.Conversation{ID: "one", Title: "第一组", Messages: []models.Message{{ID: "u", Role: "user", Content: "第一组问题"}}}
	second := &models.Conversation{ID: "two", Title: "第二组", Messages: []models.Message{{ID: "u", Role: "user", Content: "第二组问题"}}}
	cw.cur = first
	cw.focusConvTab(first)
	tr := mgo.NewTester(cw.view, 1080, 740)
	for range 4 {
		tr.Frame()
	}
	at, ok := tr.Find("第一组问题")
	if !ok {
		t.Fatal(tr.Texts())
	}
	tr.Move(at.X+at.W/2, at.Y+at.H/2)
	tr.Frame()
	if err := tr.Click("编辑"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	tr.Key(mgo.Cmd, mgo.KeyA)
	tr.Type("修改中")
	cw.cur = second
	cw.focusConvTab(second)
	tr.Frame()
	if tr.HasText("编辑消息") || !tr.HasText("第二组问题") {
		t.Fatalf("editor followed the row index across tabs: %v", tr.Texts())
	}
	cw.cur = first
	cw.focusConvTab(first)
	tr.Frame()
	if !tr.HasText("编辑消息") || cw.center.activeTab().msgList.edit.draft != "修改中" {
		t.Fatalf("pending edit missing: %v", tr.Texts())
	}
	tr.Key(0, mgo.KeyEscape)
	tr.Frame()
	if tr.HasText("编辑消息") || !tr.HasText("第一组问题") {
		t.Fatalf("cancel failed: %v", tr.Texts())
	}
}

func TestChatQuoteInNarrowWindow(t *testing.T) {
	cw := checkpointWindow(t, "turn")
	cw.quickMode, cw.mode = true, modeChat
	now := time.Now()
	cw.cur = &models.Conversation{ID: "chat", Title: "对话测试",
		Messages: []models.Message{
			{ID: "u", Role: "user", Content: "帮我看看", Timestamp: now},
			{ID: "a", Role: "assistant", AuthorName: strings.Repeat("长名称", 12), Timestamp: now,
				Segments: []models.Segment{{Kind: "text", Text: "中间结果"}, {Kind: "text", Text: "最终答复"}}},
		}, Turns: []models.Turn{{ReplyMsgID: "a", Input: 123456, Output: 10000, Total: 133456}},
	}
	cw.draft = "草稿"
	tr := mgo.NewTester(cw.view, quickMinWidth, 640)
	for range 4 {
		tr.Frame()
	}
	body, ok := tr.Find("最终答复")
	if !ok {
		t.Fatal(tr.Texts())
	}
	tr.Move(body.X+body.W/2, body.Y+body.H/2)
	tr.Frame()
	for _, label := range []string{"复制", "引用回复", "重新生成", "回退到此点"} {
		r, ok := tr.Find(label)
		if !ok || r.X < 0 || r.X+r.W > quickMinWidth || r.W < 20 {
			t.Fatalf("%s out of bounds: %+v %v", label, r, tr.Texts())
		}
	}
	if err := tr.Click("引用回复"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	tr.Type("追问")
	if !tr.HasText("定位引用消息") || !strings.Contains(cw.draft, "追问") || !strings.Contains(cw.draft, "草稿") {
		t.Fatalf("draft=%q, texts=%v", cw.draft, tr.Texts())
	}
	before := cw.draft
	if err := tr.Click("移除引用"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if tr.HasText("移除引用") || before != cw.draft {
		t.Fatalf("removing quote affected draft: %q", cw.draft)
	}
	if err := tr.Click("查找对话"); err != nil {
		t.Fatal(err)
	}
	tr.Type("答复")
	tr.Frame()
	if !tr.HasText("1 / 1") || before != cw.draft {
		t.Fatalf("search affected draft: %q %v", cw.draft, tr.Texts())
	}
}

func TestChatProcessExpansionKeepsReadingPosition(t *testing.T) {
	cw := processFlowFixture(t)
	conv := cw.cur
	conv.Messages[0].Segments[2].Text = strings.Repeat("中间说明\n\n", 32)
	conv.Messages = append([]models.Message{{ID: "u", Role: "user", Content: strings.Repeat("此前的内容\n\n", 40)}}, conv.Messages...)
	cw.focusConvTab(conv)
	tr := mgo.NewTester(cw.view, 1000, 720)
	for range 4 {
		tr.Frame()
	}
	before, ok := tr.Find("执行过程")
	if !ok {
		t.Fatal(tr.Texts())
	}
	if err := tr.Click("执行过程"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tr.Frame()
	}
	after, ok := tr.Find("执行过程")
	if !ok || after.Y != before.Y || !tr.HasText("回到最新") {
		t.Fatalf("expanding the process moved its header from %v to %v", before, after)
	}
	if err := tr.Click("回到最新"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tr.Frame()
	}
	if !tr.HasText("最终答案") || tr.HasText("回到最新") {
		t.Fatalf("did not resume following the reply: %v", tr.Texts())
	}
}

func TestChatQuoteSentWithItsDraft(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	installQueue(t, cw)
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	conv := &models.Conversation{ID: "c1", Title: "chat", Messages: []models.Message{
		{ID: "a", Role: "assistant", Content: "过程答案", Segments: []models.Segment{{Kind: "text", Text: "过程"}, {Kind: "text", Text: "**答案**\n第二行"}}},
	}}
	cw.cur = conv
	cw.quoteMessage(0, conv.Messages[0])
	cw.cur = &models.Conversation{ID: "c2"}
	if _, ok := cw.draftQuote(); ok {
		t.Fatal("quote followed a different conversation")
	}
	cw.cur, cw.draft = conv, "解释一下"
	cw.beginStream(conv.ID, "busy", nil)
	cw.sendDraft()
	cw.endStream("busy")
	cw.sendDraft()
	want := "解释一下\n\n> **答案**\n> 第二行"
	if len(conv.Messages) != 3 || conv.Messages[1].Content != want || conv.Turns[0].User != want {
		t.Fatalf("unexpected quoted turn: %+v", conv.Messages)
	}
	if _, ok := cw.draftQuote(); ok || cw.draft != "" {
		t.Fatal("sent draft or quote remained")
	}
	drainMain(cw)
}

func TestSidebarSearchOpensMatchingMessageAndKeepsPosition(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	installQueue(t, cw)
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	long := strings.Repeat("繁体字😀", 50) + "定位目标" + strings.Repeat("其余内容", 30)
	conv := &models.Conversation{ID: "long", Title: "长对话"}
	for i := range 30 {
		text := fmt.Sprintf("消息 %d", i)
		if i == 2 {
			text = long
		}
		conv.Messages = append(conv.Messages, models.Message{ID: itoa(i), Role: "user", Content: text, Timestamp: time.Now()})
	}
	if err := cm.SaveConversation(conv); err != nil {
		t.Fatal(err)
	}
	cw.convs = []models.Conversation{*conv}
	cw.mode, cw.searchQuery = modeChat, "定位目标"
	hits := cw.searchHits()
	if len(hits) != 1 || !utf8.ValidString(hits[0].Snippet) || !strings.Contains(hits[0].Snippet, cw.searchQuery) {
		t.Fatalf("missing or invalid Chinese excerpt: %+v", hits)
	}
	tr := mgo.NewTester(cw.view, 1080, 740)
	for range 4 {
		tr.Frame()
	}
	if err := tr.Click(conv.Title); err != nil {
		t.Fatal(err)
	}
	checkPosition := func() {
		t.Helper()
		for range 5 {
			tr.Frame()
		}
		r, ok := tr.Find(long)
		if !ok || r.Y < 0 || r.Y > 300 || !tr.HasText("1 / 1") || !tr.HasText(hits[0].Snippet) {
			t.Fatalf("match not visible: %+v, %v", r, tr.Texts())
		}
	}
	checkPosition()
	cw.openConversation(&models.Conversation{ID: "other", Title: "其他会话"})
	cw.scrollChatToEnd()
	tr.Frame()
	if tr.HasText("关闭查找") {
		t.Fatal("search followed another conversation")
	}
	cw.openConversation(conv)
	checkPosition()
}
