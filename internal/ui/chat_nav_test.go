package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/pkg/models"
)

func navTestConversation(turns int) *models.Conversation {
	now := time.Now()
	conv := &models.Conversation{ID: "nav", Title: "导航测试"}
	for i := 1; i <= turns; i++ {
		conv.Messages = append(conv.Messages,
			models.Message{ID: fmt.Sprintf("u%d", i), Role: "user", Content: fmt.Sprintf("问题 %d", i), Timestamp: now},
			models.Message{ID: fmt.Sprintf("a%d", i), Role: "assistant",
				Content: fmt.Sprintf("这是第 %d 轮回答的独特摘要。", i) + strings.Repeat("补充细节。", 18), Timestamp: now},
		)
	}
	return conv
}

func revealChatNav(t *testing.T, tr *mgo.Tester) mgo.Rect {
	t.Helper()
	zone, ok := tr.Find("消息导航")
	if !ok {
		t.Fatalf("missing collapsed navigation handle: %v", tr.Texts())
	}
	tr.Move(zone.X+zone.W/2, zone.Y+zone.H/2)
	for range 3 {
		tr.Frame()
	}
	return zone
}

func TestChatNavCollapsedByDefaultAndRevealsOnHover(t *testing.T) {
	cw := testWindow()
	cw.mode, cw.quickMode = modeChat, true
	cw.cur = navTestConversation(5)
	cw.convs = []models.Conversation{*cw.cur}
	tr := mgo.NewTester(cw.view, 720, 560)
	for range 4 {
		tr.Frame()
	}
	if _, ok := tr.Find("跳转到提问：问题 1"); ok {
		t.Fatalf("navigation ticks should be collapsed by default")
	}
	revealChatNav(t, tr)
	if _, ok := tr.Find("跳转到提问：问题 1"); !ok {
		t.Fatalf("navigation ticks did not appear on hover")
	}
	tr.Move(400, 120)
	for range 3 {
		tr.Frame()
	}
	if _, ok := tr.Find("跳转到提问：问题 1"); ok {
		t.Fatalf("navigation ticks did not collapse after mouse leave")
	}
}

func TestChatNavUniformTicks(t *testing.T) {
	cw := testWindow()
	cw.mode, cw.quickMode = modeChat, true
	cw.cur = navTestConversation(10)
	cw.cur.Messages[1].Content = "好"
	cw.cur.Messages[3].Content = strings.Repeat("长回复", 100)
	cw.cur.Messages[19].Content = ""
	cw.convs = []models.Conversation{*cw.cur}
	tr := mgo.NewTester(cw.view, 720, 560)
	for range 4 {
		tr.Frame()
	}
	revealChatNav(t, tr)
	// Measure the painted lines, since the surrounding hit targets always
	// span the gutter regardless of the actual tick width.
	var ticks []mgo.Rect
	for i := 1; i <= 10; i++ {
		r, ok := tr.Find(fmt.Sprintf("跳转到提问：问题 %d", i))
		if !ok {
			t.Fatalf("missing tick %d", i)
		}
		ticks = append(ticks, r)
	}
	for _, hover := range []bool{false, true} {
		if hover {
			tr.Move(ticks[0].X+10, ticks[0].Y+5)
			tr.Frame()
		}
		img := tr.Image()
		for i, r := range ticks {
			y := int(r.Y + r.H/2)
			bg := img.RGBAAt(int(r.X), y)
			width := 0
			for x := int(r.X); x < int(r.X+r.W); x++ {
				if img.RGBAAt(x, y) != bg {
					width++
				}
			}
			if width != int(chatNavTickWidth) {
				t.Fatalf("tick %d (hover=%v) painted %d pixels, want %v", i+1, hover, width, chatNavTickWidth)
			}
		}
	}
}

func TestChatNavPreviewsAndJumps(t *testing.T) {
	cw := testWindow()
	cw.mode, cw.quickMode = modeChat, true
	cw.cur = navTestConversation(12)
	cw.convs = []models.Conversation{*cw.cur}

	tr := mgo.NewTester(cw.view, 720, 560)
	frames := func() {
		for range 4 {
			tr.Frame()
		}
	}
	frames()
	summary := "这是第 1 轮回答的独特摘要。"
	if tr.HasText(summary) {
		t.Fatalf("first reply was unexpectedly visible before jumping: %v", tr.Texts())
	}
	revealChatNav(t, tr)
	at, ok := tr.Find("跳转到提问：问题 1")
	if !ok {
		t.Fatalf("navigation tick for the first turn missing: %v", tr.Texts())
	}
	tr.Move(at.X+at.W/2, at.Y+at.H/2)
	tr.Advance(700 * time.Millisecond)
	frames()
	if !tr.HasText("问题 1") || !tr.HasText(summary) {
		t.Fatalf("hover preview missing title or reply summary: %v", tr.Texts())
	}
	if err := tr.Click("跳转到提问：问题 1"); err != nil {
		t.Fatal(err)
	}
	frames()
	if cw.msgList.jumpID != "u1" {
		t.Fatalf("tick did not select its turn: %q", cw.msgList.jumpID)
	}
	row, ok := tr.Find("问题 1")
	if !ok || row.Y < 0 || row.Y+row.H > 560 {
		t.Fatalf("target message is not in view: %+v %v", row, tr.Texts())
	}
}

func TestChatNavPreviewFitsCompactWindow(t *testing.T) {
	cw := testWindow()
	cw.mode, cw.quickMode = modeChat, true
	cw.cur = navTestConversation(4)
	cw.convs = []models.Conversation{*cw.cur}

	tr := mgo.NewTester(cw.view, quickMinWidth, 560)
	for range 4 {
		tr.Frame()
	}
	revealChatNav(t, tr)
	at, ok := tr.Find("跳转到提问：问题 1")
	if !ok {
		t.Fatalf("compact window lacks navigation ticks: %v", tr.Texts())
	}
	tr.Move(at.X+at.W/2, at.Y+at.H/2)
	tr.Advance(700 * time.Millisecond)
	for range 4 {
		tr.Frame()
	}
	if !tr.HasText("这是第 1 轮回答的独特摘要。") {
		t.Fatalf("preview summary missing in the compact window: %v", tr.Texts())
	}
	title, ok := tr.Find("问题 1")
	if !ok || title.X < 0 || title.X+title.W > quickMinWidth || title.Y < 0 || title.Y+title.H > 560 {
		t.Fatalf("preview is out of the compact window: %+v %v", title, tr.Texts())
	}
}

func TestChatNavKeepsListHeightOnJump(t *testing.T) {
	cw := testWindow()
	cw.mode, cw.quickMode = modeChat, true
	now := time.Now()
	conv := &models.Conversation{ID: "nav-tall", Title: "导航高度"}
	for i := 1; i <= 3; i++ {
		conv.Messages = append(conv.Messages,
			models.Message{ID: fmt.Sprintf("u%d", i), Role: "user", Content: fmt.Sprintf("问题 %d", i), Timestamp: now},
			models.Message{ID: fmt.Sprintf("a%d", i), Role: "assistant",
				Content: fmt.Sprintf("第 %d 轮开头。", i) + strings.Repeat("补充说明一段话。", 24), Timestamp: now},
		)
	}
	cw.cur, cw.convs = conv, []models.Conversation{*conv}
	tr := mgo.NewTester(cw.view, 600, 800)
	for range 4 {
		tr.Frame()
	}
	revealChatNav(t, tr)
	if err := tr.Click("跳转到提问：问题 1"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tr.Frame()
	}
	jump, ok := tr.Find("回到最新")
	if !ok {
		t.Fatalf("jump-to-latest button missing after jumping to the first turn: %v", tr.Texts())
	}
	// The list must fill the space above the composer; the floating button
	// belongs near the bottom of that area, not just below the message text.
	if jump.Y < 540 || jump.Y+jump.H > 720 {
		t.Fatalf("message list did not fill the reading area: button=%+v", jump)
	}
}

func TestChatNavPreviewCleansMarkdown(t *testing.T) {
	title := chatNavTitle("**未在设置中开启** `允许后台运行` 时\n补充说明")
	if title != "未在设置中开启 允许后台运行 时" {
		t.Fatalf("title = %q", title)
	}
	body := chatNavExcerpt("已修复：\n\n- **未开启「允许后台运行」**时，点击 `关闭` 按钮。\n- 更多见 [文档](https://example.com)。")
	if body != "已修复： 未开启「允许后台运行」时，点击 关闭 按钮。 更多见 文档。" {
		t.Fatalf("excerpt = %q", body)
	}
	if strings.ContainsAny(body, "*`") || strings.Contains(body, "](") {
		t.Fatalf("Markdown syntax leaked into preview: %q", body)
	}
}

func TestChatNavRowsCompressAndSample(t *testing.T) {
	rows, rowH := chatNavRows(5, 100)
	if len(rows) != 5 || rows[0] != 0 || rows[4] != 4 || rowH != chatNavRowH {
		t.Fatalf("short list should keep all rows at full spacing: %v %v", rows, rowH)
	}
	rows, rowH = chatNavRows(10, 60)
	if len(rows) != 10 || rowH >= chatNavMinRowH && rowH >= chatNavRowH || rowH < chatNavMinRowH {
		t.Fatalf("medium list should compress spacing: %v %v", rows, rowH)
	}
	rows, rowH = chatNavRows(100, 60)
	if len(rows) < 2 || rows[0] != 0 || rows[len(rows)-1] != 99 || rowH < chatNavMinRowH {
		t.Fatalf("long list should sample ends and fit: %v %v", rows, rowH)
	}
}

func TestChatNavFloatsWithoutSqueezingMessages(t *testing.T) {
	cw1 := testWindow()
	cw1.mode, cw1.quickMode = modeChat, true
	cw1.cur = navTestConversation(1)
	cw1.convs = []models.Conversation{*cw1.cur}
	tr1 := mgo.NewTester(cw1.view, 720, 560)
	for range 4 {
		tr1.Frame()
	}
	msg1, ok := tr1.Find("问题 1")
	if !ok {
		t.Fatalf("missing message in 1-turn conversation")
	}

	cw5 := testWindow()
	cw5.mode, cw5.quickMode = modeChat, true
	cw5.cur = navTestConversation(5)
	cw5.convs = []models.Conversation{*cw5.cur}
	tr5 := mgo.NewTester(cw5.view, 720, 560)
	for range 4 {
		tr5.Frame()
	}
	revealChatNav(t, tr5)
	if _, ok := tr5.Find("跳转到提问：问题 1"); !ok {
		t.Fatalf("floating nav tick missing in 5-turn conversation")
	}
	msg5, ok := tr5.Find("问题 5")
	if !ok {
		t.Fatalf("missing message in 5-turn conversation")
	}
	// User bubble right edge must stay aligned when the floating nav appears.
	if right1, right5 := msg1.X+msg1.W, msg5.X+msg5.W; right1-right5 > 2 || right5-right1 > 2 {
		t.Fatalf("floating nav shifted message stream: 1-turn right=%.1f 5-turn right=%.1f", right1, right5)
	}

	// On a wide pane (> chatWidth), the floating nav stays in the outer left
	// margin completely clear of the centered message column.
	trWide := mgo.NewTester(cw5.view, 1100, 560)
	for range 4 {
		trWide.Frame()
	}
	revealChatNav(t, trWide)
	tick, ok := trWide.Find("跳转到提问：问题 1")
	if !ok {
		t.Fatalf("floating nav tick missing in wide window")
	}
	if tick.X > 32 {
		t.Fatalf("expected floating nav near outer left edge on wide pane, got x=%.1f", tick.X)
	}
}
