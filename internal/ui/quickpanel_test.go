package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chatgo/internal/capture"
	"chatgo/internal/config"
	mtheme "chatgo/internal/ui/theme"
	"chatgo/pkg/models"

	mgo "github.com/egoist/mygo/ui"
)

func TestQuickTaskSummary(t *testing.T) {
	if got := quickTaskSummary("  a\n b  "); got != "a b" {
		t.Errorf("summary = %q", got)
	}
	long := strings.Repeat("字", 60)
	got := quickTaskSummary(long)
	if r := []rune(got); len(r) != 49 || !strings.HasSuffix(got, "…") {
		t.Errorf("summary len = %d, %q", len(r), got)
	}
}

// A quote can be sent alone or after an instruction. The editor always
// contains just the user's instruction, even when it repeats the quote.
func TestQuickPanelQuoteAndInstruction(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)
	qp.showSelection(capture.Selection{Text: "func main() {\n\tprintln(1)\n}"})
	want := "> func main() {\n> \tprintln(1)\n> }"
	if got := qp.prompt(); got != want || qp.draft != "" {
		t.Fatalf("prompt=%q, draft=%q", got, qp.draft)
	}
	qp.draft = "解释一下\n" + want
	qp.clearSelection()
	if got := qp.prompt(); got != "解释一下\n"+want {
		t.Fatalf("removing the quote changed the instruction: %q", got)
	}
}

// A selection captured by the Services menu opens the composer with the text
// quoted, without reading the selection again.
func TestQuickPanelOpensServiceSelection(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)
	qp.showSelection(capture.Selection{Text: "hello", Source: capture.SourceService})
	if !qp.hasSelection || qp.prompt() != "> hello" || qp.contextLabel() != "来自服务" {
		t.Fatalf("service selection: %q, prompt=%q", qp.contextLabel(), qp.prompt())
	}
}

func TestQuickPanelEditsQuoteSeparately(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)
	qp.showSelection(capture.Selection{Text: strings.Repeat("字", quickQuoteLimit+50)})
	qp.mode = quickPanelCompose
	tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	if !tr.HasText("截取前 6000 字") || qp.prompt() != "> "+strings.Repeat("字", quickQuoteLimit)+"…" {
		t.Fatal("the preview and prompt must show the same truncation")
	}
	tr.Type("解释")
	if err := tr.Click("编辑引用"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	tr.Key(mgo.Cmd, mgo.KeyA)
	tr.Type("hello")
	if err := tr.Click("完成"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	tr.Type("这段内容")
	if got := qp.prompt(); got != "解释这段内容\n\n> hello" {
		t.Fatalf("prompt = %q", got)
	}
}

func TestQuickPanelReset(t *testing.T) {
	cw := testWindow()
	on := true
	onCopy := on
	cw.cfg.QuickPanel = config.QuickPanelConfig{
		Enabled: &on, Background: &on, ClipboardFallback: &onCopy,
		DefaultAgent: "agent:Review",
	}
	cw.workspace = "/tmp/demo"
	qp := newQuickPanel(cw)
	qp.selection = capture.Selection{Text: "x"}
	qp.hasSelection = true
	qp.draft = "y"

	qp.reset()

	if qp.hasSelection || qp.draft != "" || len(qp.selection.Text) != 0 {
		t.Errorf("reset kept captured state: %+v", qp)
	}
	if qp.agent != "agent:Review" {
		t.Errorf("reset default agent = %q", qp.agent)
	}
	if qp.workspace != "/tmp/demo" {
		t.Errorf("reset workspace = %q", qp.workspace)
	}
	if !qp.focusInput {
		t.Errorf("reset did not ask for input focus")
	}
}

func TestQuickPanelClearProjectAndSubmit(t *testing.T) {
	cw := worktreeWindow(t, t.TempDir())
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.cfg.Providers = nil
	qp := newQuickPanel(cw.ChatWindow)
	qp.reset()
	qp.mode = quickPanelCompose
	qp.workspace = filepath.Join(cw.workspace, "gone")
	qp.draft = "hello"
	qp.submit()
	tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	if !tr.HasText("工作目录不存在") || qp.draft != "hello" {
		t.Fatalf("invalid directory: %v, draft=%q", tr.Texts(), qp.draft)
	}
	if err := tr.Click("gone"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if err := tr.Click("清除项目"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if !tr.HasText("无项目") || qp.problem != "" || qp.workspace != "" {
		t.Fatalf("clear: %v, workspace=%q", tr.Texts(), qp.workspace)
	}
	qp.submit()
	if qp.task == nil || qp.task.Conv == nil || qp.task.Workspace != "" || qp.task.Conv.Workspace != "" {
		t.Fatalf("projectless task: %+v", qp.task)
	}
	cw.waitFor("quick task", func() bool { return !qp.task.running(cw.ChatWindow) })
	if cw.workspace == "" || cw.cur.ID != "c" {
		t.Fatal("background task changed the active conversation")
	}
}

func TestQuickPanelProjectPickerAndQuote(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)
	qp.showSelection(capture.Selection{Text: "a\nb"})
	if qp.workspace != "" {
		t.Fatalf("inherited a default directory: %s", qp.workspace)
	}
	qp.mode = quickPanelCompose
	qp.draft += "\n\n翻译"
	cw.cfg.Workspaces = []string{"/tmp/alpha", "/tmp/beta", "/tmp/gamma"}
	tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	for _, name := range []string{"无项目", "alpha", "移除引用"} {
		if err := tr.Click(name); err != nil {
			t.Fatalf("click %q: %v, %v", name, err, tr.Texts())
		}
		tr.Frame()
	}
	if qp.workspace != "/tmp/alpha" || qp.prompt() != "翻译" || qp.hasSelection {
		t.Fatalf("workspace %q, prompt %q", qp.workspace, qp.prompt())
	}
	qp.reset()
	qp.applyCapture(capture.Selection{}, capture.ErrNoSelection, t.TempDir(), nil, "unrelated clipboard text")
	if qp.workspace == "" || qp.hasSelection {
		t.Fatal("capturing a directory also included clipboard text")
	}
}

func TestQuickPanelLongSelectionFits(t *testing.T) {
	for _, density := range []mtheme.Density{mtheme.Compact, mtheme.DefaultDensity, mtheme.Comfortable} {
		cw := testWindow()
		cw.density = density
		qp := newQuickPanel(cw)
		qp.showSelection(capture.Selection{Text: strings.Repeat("long line\n", 200)})
		qp.mode = quickPanelCompose
		qp.draft = strings.Repeat("多行输入\n", 50)
		qp.workspace = "/tmp/" + strings.Repeat("project", 10)
		tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
		tr.Frame()
		tr.Frame()
		for _, name := range []string{"发送", workspaceTitle(qp.workspace), "移除引用"} {
			b, ok := tr.Find(name)
			if !ok || b.Y < 0 || b.Y+b.H > quickPanelHeight || b.X+b.W > quickPanelWidth {
				t.Errorf("%s %s out of bounds: %+v", density, name, b)
			}
		}
	}
}

func TestQuickPanelRunningFitsDensities(t *testing.T) {
	for _, density := range []mtheme.Density{mtheme.Compact, mtheme.DefaultDensity, mtheme.Comfortable} {
		cw := testWindow()
		cw.density = density
		qp := newQuickPanel(cw)
		conv := &models.Conversation{
			ID: "failed", Title: "失败",
			Messages: []models.Message{{ID: "u", Role: "user"}, {ID: "r", Role: "assistant", Content: "⚠️ 连接中断，请稍后重试"}},
		}
		qp.task = &quickTask{
			Prompt: strings.Repeat("排查连接问题 ", 20), Agent: "agent:Review",
			Conv: conv, ReplyIdx: 1, ReplyID: "r", failed: true,
		}
		qp.mode = quickPanelRunning
		tr := mgo.NewTester(qp.view, quickPanelWidth, quickRunningHeight)
		tr.Frame()
		tr.Frame()
		for _, name := range []string{"复制回复", "重新编辑", "新建任务", "在主窗口打开", "重试"} {
			b, ok := tr.Find(name)
			if !ok || b.Y < 0 || b.Y+b.H > quickRunningHeight || b.X < 0 || b.X+b.W > quickPanelWidth {
				t.Errorf("%s: %s %+v (found=%v, texts=%v)", density, name, b, ok, tr.Texts())
			}
		}
	}
}

func TestQuickPanelKeyboardAndAgentSearch(t *testing.T) {
	cw := testWindow()
	for _, name := range []string{"Research", "Code Review", "Agent 3", "Agent 4", "Agent 5", "分析助手"} {
		cw.cfg.Agents = append(cw.cfg.Agents, config.AgentDef{Name: name})
	}
	cw.cfg.QuickPanel.DefaultAgent = "agent:分析助手"
	cw.cfg.Workspaces = []string{"/alpha", "/beta", "/gamma"}
	qp := newQuickPanel(cw)
	qp.showSelection(capture.Selection{Text: "原文"})
	qp.showCompose()
	tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	checkChip := func(name string) {
		t.Helper()
		b, ok := tr.Find(name)
		search, _ := tr.Find("选择 Agent")
		if !ok || b.X < 0 || b.X+b.W > search.X {
			t.Fatalf("selected chip %s out of view: %+v, search %+v", name, b, search)
		}
	}
	checkChip("分析助手")
	click := func(name string) {
		t.Helper()
		if err := tr.Click(name); err != nil {
			t.Fatal(err)
		}
		tr.Frame()
	}
	tr.Type("first")
	tr.Key(mgo.Shift, mgo.KeyEnter)
	click("选择 Agent")
	tr.Type("Agent 5")
	tr.Key(0, mgo.KeyEnter)
	tr.Frame()
	if qp.agent != "agent:Agent 5" || qp.task != nil {
		t.Fatalf("agent=%q task=%+v texts=%v", qp.agent, qp.task, tr.Texts())
	}
	checkChip("Agent 5")
	tr.Type("second")
	for _, picker := range []string{"无项目", "OpenAI · gpt-4", "编辑引用", "选择 Agent"} {
		click(picker)
		tr.Key(0, mgo.KeyEscape)
		tr.Frame()
		if qp.mode != quickPanelCompose || qp.quoteOpen {
			t.Fatalf("Escape on %q closed the wrong layer", picker)
		}
		tr.Type("!")
	}
	if qp.draft != "first\nsecond!!!!" || qp.selection.Text != "原文" {
		t.Fatalf("draft=%q, quote=%q", qp.draft, qp.selection.Text)
	}
	tr.Key(0, mgo.KeyEscape)
	if qp.mode != quickPanelHidden {
		t.Fatal("Escape did not hide the panel")
	}
}

func TestQuickPanelSearchArrowNavigation(t *testing.T) {
	cw := testWindow()
	cw.cfg.Agents = []config.AgentDef{
		{Name: "Agent One"}, {Name: "Agent Two"}, {Name: "Agent Three"},
	}
	qp := newQuickPanel(cw)
	qp.showSelection(capture.Selection{Text: "原文"})
	qp.showCompose()
	tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	if err := tr.Click("选择 Agent"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	tr.Type("Agent")
	tr.Frame()
	tr.Key(0, mgo.KeyDown)
	tr.Frame()
	tr.Key(0, mgo.KeyDown)
	tr.Frame()
	tr.Key(0, mgo.KeyUp)
	tr.Frame()
	tr.Key(0, mgo.KeyEnter)
	tr.Frame()
	if qp.agent != "agent:Agent Two" || qp.task != nil {
		t.Fatalf("agent=%q task=%+v texts=%v", qp.agent, qp.task, tr.Texts())
	}
}

func TestQuickPanelQuoteOnlyAndReedit(t *testing.T) {
	cw := worktreeWindow(t, t.TempDir())
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.cfg.Providers = nil
	qp := newQuickPanel(cw.ChatWindow)
	qp.showSelection(capture.Selection{Text: "a\nb"})
	qp.showCompose()
	qp.setWorkspace("")
	tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	tr.Key(0, mgo.KeyEnter)
	if qp.task == nil || qp.task.Prompt != "> a\n> b" || qp.mode != quickPanelRunning {
		t.Fatalf("quote-only submit: %+v", qp.task)
	}
	task := qp.task
	cw.waitFor("quick task", func() bool { return !task.running(cw.ChatWindow) })
	tr.Frame()
	if !tr.HasText("已失败") {
		t.Fatalf("missing failure state: %v", tr.Texts())
	}
	if err := tr.Click("重新编辑"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	tr.Type("explain")
	if qp.task != nil || qp.workspace != "" || qp.prompt() != "explain\n\n> a\n> b" || task.Prompt != "> a\n> b" {
		t.Fatalf("edited prompt=%q, original=%q workspace=%q", qp.prompt(), task.Prompt, qp.workspace)
	}
}

func TestQuickPanelQuoteRowAndRetry(t *testing.T) {
	cw := worktreeWindow(t, t.TempDir())
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.cfg.Providers = nil
	qp := newQuickPanel(cw.ChatWindow)
	qp.showSelection(capture.Selection{
		Text: "原文", App: "Very Long Application Name For Testing",
	})
	qp.mode = quickPanelCompose
	qp.setWorkspace("")
	tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	if !tr.HasText("2 字") || !tr.HasText("原文") {
		t.Fatalf("quote count or preview missing: %v", tr.Texts())
	}
	// The quote count stays visible even when the app name is squeezed.
	if b, ok := tr.Find("2 字"); !ok || b.X+b.W > quickPanelWidth {
		t.Fatalf("quote count clipped: %+v", b)
	}

	// A conversation that could not be created shows the error and can retry.
	conv, idx, replyID, err := cw.quickConversation(qp.agent, qp.model, "", qp.prompt())
	if err != nil {
		t.Fatal(err)
	}
	task := &quickTask{
		Prompt: qp.prompt(), Agent: qp.agent, Model: qp.model,
		Conv: conv, ReplyIdx: idx, ReplyID: replyID,
	}
	cw.quickTaskFail(task, os.ErrInvalid)
	qp.task = task
	qp.showRunning()
	tr = mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	if !tr.HasText("已失败") || !tr.HasText("重试") || !tr.HasText("在主窗口打开") {
		t.Fatalf("failed actions missing: %v", tr.Texts())
	}
	if err := tr.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if qp.task == task || qp.task == nil || qp.mode != quickPanelRunning {
		t.Fatalf("retry did not start a new task: %+v mode=%v", qp.task, qp.mode)
	}
	if qp.task.Prompt != "> 原文" {
		t.Fatalf("retry changed prompt: %q", qp.task.Prompt)
	}
	retried := qp.task
	cw.waitFor("retry task", func() bool { return !retried.running(cw.ChatWindow) })
}

func TestQuickPanelStreamScrollStopAndCopy(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)
	conv := &models.Conversation{ID: "quick", Messages: []models.Message{{ID: "r1", Content: strings.Repeat("一段很长的回复\n\n", 24)}}}
	task := &quickTask{Conv: conv, ReplyID: "r1", Prompt: "test"}
	cw.beginStream(conv.ID, task.ReplyID, nil)
	qp.task = task
	qp.showRunning()
	tr := mgo.NewTester(qp.view, quickPanelWidth, quickRunningHeight)
	tr.Frame()
	tr.Scroll(200, 140, 0, -220)
	conv.Messages[0].Content += "**新的内容**"
	tr.Frame()
	if err := tr.Click("滚动到底部"); err != nil {
		t.Fatalf("stream interrupted reading: %v (%v)", err, tr.Texts())
	}
	tr.Frame()
	if tr.HasText("滚动到底部") {
		t.Fatal("did not return to bottom")
	}
	if err := tr.Click("停止"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if !tr.HasText("已停止") || tr.HasText("已完成") || cw.streamingMsg(task.ReplyID) || !tr.HasText("重试") {
		t.Fatalf("incorrect stop status: %v", tr.Texts())
	}
	partial := task.reply().Content
	task.reply().Content = "⚠️ context canceled"
	tr.Frame()
	if err := tr.Click("复制回复"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if tr.Clipboard() != partial || !tr.HasText("已复制") {
		t.Fatal("copy lost Markdown or feedback")
	}
	tr.Advance(2 * time.Second)
	if !tr.HasText("复制回复") {
		t.Fatal("copy indicator did not reset")
	}
}

func TestQuickTaskPartialFailure(t *testing.T) {
	cw := testWindow()
	conv := &models.Conversation{
		ID:       "partial",
		Messages: []models.Message{{ID: "r", Role: "assistant", Content: "已生成部分内容"}},
	}
	task := &quickTask{Prompt: "继续生成", Conv: conv, ReplyIdx: 0, ReplyID: "r", failed: true}
	body, hasReply := quickTaskProgress(task, false)
	if body != "已生成部分内容" || !hasReply {
		t.Fatalf("partial reply: %q hasReply=%v", body, hasReply)
	}
	if got := quickTaskStatus(cw, task); got != "已失败" {
		t.Fatalf("status = %q, want 已失败", got)
	}
	if !quickTaskRetryable(cw, task) {
		t.Fatal("a partial failure should be retryable")
	}

	beforeStart := &quickTask{Prompt: "执行", note: "⚠️ 创建工作目录失败", failed: true}
	if got := quickTaskStatus(cw, beforeStart); got != "已失败" {
		t.Fatalf("pre-start failure status = %q", got)
	}
	if quickTaskStatus(cw, &quickTask{Prompt: "完成", Conv: conv, ReplyIdx: 0, ReplyID: "r"}) != "已完成 · Chat" {
		t.Fatal("success status changed")
	}
}

func TestQuickTaskStopWhilePreparing(t *testing.T) {
	cw := testWindow()
	task := &quickTask{preparing: true, note: "正在创建 worktree…"}
	task.stop(cw)
	if !task.canceled || task.preparing || task.note != "已取消" {
		t.Errorf("stop while preparing: canceled=%v preparing=%v note=%q",
			task.canceled, task.preparing, task.note)
	}
}

func TestQuickConversation(t *testing.T) {
	cw := testWindow()
	cw.cfg.Agents = []config.AgentDef{{Name: "Review", Models: []string{"OpenAI::gpt-4o"}}}
	cm, err := models.NewConversationManager()
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm

	dir := t.TempDir()
	conv, idx, replyID, err := cw.quickConversation("agent:Review", "", dir, "解释这段代码")
	if err != nil {
		t.Fatal(err)
	}
	if conv.Workspace != dir || conv.Agent != "agent:Review" {
		t.Errorf("conversation: workspace=%q agent=%q", conv.Workspace, conv.Agent)
	}
	if conv.Provider != "OpenAI" || conv.Model != "gpt-4o" {
		t.Errorf("target: provider=%q model=%q", conv.Provider, conv.Model)
	}
	if len(conv.Messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(conv.Messages))
	}
	if conv.Messages[0].Role != "user" || conv.Messages[0].Content != "解释这段代码" {
		t.Errorf("user message = %+v", conv.Messages[0])
	}
	if idx != 1 || conv.Messages[idx].ID != replyID || conv.Messages[idx].Role != "assistant" {
		t.Errorf("reply at %d: %+v", idx, conv.Messages[idx])
	}
	if len(conv.Turns) != 1 || conv.Turns[0].ReplyMsgID != replyID || conv.Turns[0].Model != "gpt-4o" {
		t.Errorf("turns = %+v", conv.Turns)
	}

	// A model chosen in the panel overrides the agent's first model.
	conv2, _, _, err := cw.quickConversation("agent:Review", "OpenAI::gpt-4", dir, "再解释一次")
	if err != nil {
		t.Fatal(err)
	}
	if conv2.Provider != "OpenAI" || conv2.Model != "gpt-4" {
		t.Errorf("override target = %s::%s", conv2.Provider, conv2.Model)
	}
	if len(conv2.Turns) != 1 || conv2.Turns[0].Model != "gpt-4" {
		t.Errorf("override turn = %+v", conv2.Turns)
	}
}

// The panel starts with the default agent and that agent's first model; a
// model picked in the panel overrides it.
func TestQuickPanelUsesDefaultAgentModel(t *testing.T) {
	cw := testWindow()
	cw.cfg.Agents = []config.AgentDef{
		{Name: "Review", Models: []string{"OpenAI::gpt-4o"}},
		{Name: "Code", Models: []string{"OpenAI::gpt-4"}},
	}
	cw.cfg.QuickPanel.DefaultAgent = "agent:Review"
	qp := newQuickPanel(cw)
	qp.reset()
	if qp.agent != "agent:Review" || qp.model != "OpenAI::gpt-4o" {
		t.Errorf("defaults: agent=%q model=%q", qp.agent, qp.model)
	}
	// Choosing another chip follows that agent's first model.
	qp.setAgent("agent:Code")
	if qp.agent != "agent:Code" || qp.model != "OpenAI::gpt-4" {
		t.Errorf("after setAgent: agent=%q model=%q", qp.agent, qp.model)
	}
	// ACP agents choose their own model, so the panel has none to pick.
	if refs := cw.modelRefsForAgent("acp:Claude"); len(refs) != 0 {
		t.Errorf("acp refs = %v", refs)
	}
}

// Favorites limit the panel's chips to the chosen agents; the default agent
// keeps its chip and leads the row, and no favorites shows every agent.
func TestQuickPanelFavoritesLimitAgents(t *testing.T) {
	cw := testWindow()
	cw.cfg.Agents = []config.AgentDef{{Name: "Review"}, {Name: "Code"}}
	cw.cfg.QuickPanel.DefaultAgent = ""
	cw.cfg.QuickPanel.Favorites = []string{"agent:Code"}
	qp := newQuickPanel(cw)
	refs := func() []string {
		var out []string
		for _, a := range qp.agents() {
			out = append(out, a.Ref)
		}
		return out
	}
	if got := refs(); len(got) != 2 || got[0] != "" || got[1] != "agent:Code" {
		t.Fatalf("favorites chips = %v", got)
	}

	// A default agent outside the favorites still gets a chip, first.
	cw.cfg.QuickPanel.DefaultAgent = "agent:Review"
	qp.reset()
	if got := refs(); len(got) != 2 || got[0] != "agent:Review" || got[1] != "agent:Code" {
		t.Fatalf("default chips = %v", got)
	}
	if qp.agent != "agent:Review" {
		t.Fatalf("default agent = %q", qp.agent)
	}

	cw.cfg.QuickPanel.Favorites = nil
	if got := refs(); len(got) != 3 || got[0] != "agent:Review" {
		t.Fatalf("all chips = %v", got)
	}
}

func TestToggleRef(t *testing.T) {
	got := toggleRef(nil, "agent:Code")
	if len(got) != 1 || got[0] != "agent:Code" {
		t.Fatalf("add = %v", got)
	}
	if got := toggleRef(got, "agent:Code"); len(got) != 0 {
		t.Fatalf("remove = %v", got)
	}
}

// The model picker switches the model of the next task, and the pick is kept
// when the panel resets for another task.
func TestQuickPanelPicksModel(t *testing.T) {
	cw := testWindow()
	cw.provider, cw.model = "OpenAI", "gpt-4"
	cw.cfg.Agents = []config.AgentDef{
		{Name: "Review", Models: []string{"OpenAI::gpt-4", "OpenAI::gpt-4o"}},
	}
	cw.cfg.QuickPanel.DefaultAgent = "agent:Review"
	qp := newQuickPanel(cw)
	qp.reset()
	qp.mode = quickPanelCompose
	if qp.model != "OpenAI::gpt-4" {
		t.Fatalf("default model = %q", qp.model)
	}

	tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	if !tr.HasText("OpenAI · gpt-4") {
		t.Fatalf("the model trigger is missing; texts: %v", tr.Texts())
	}
	if err := tr.Click("OpenAI · gpt-4"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if err := tr.Click("OpenAI · gpt-4o"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if qp.model != "OpenAI::gpt-4o" {
		t.Fatalf("model after picking = %q", qp.model)
	}

	qp.reset()
	if qp.model != "OpenAI::gpt-4o" {
		t.Fatalf("reset dropped the picked model: %q", qp.model)
	}
}

func TestExistingDir(t *testing.T) {
	dir := t.TempDir()
	if got := existingDir(".", dir); got != filepath.Clean(dir) {
		t.Errorf("existingDir(.) = %q, want %q", got, dir)
	}
	if got := existingDir("missing-child", dir); got != "" {
		t.Errorf("existingDir(missing) = %q", got)
	}
}

func TestQuickPanelViewsRender(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)

	qp.mode = quickPanelBar
	qp.hasSelection = true
	qp.selection = capture.Selection{
		Text: "hello world", App: "Safari",
		Rect: capture.Rect{X: 100, Y: 100, Width: 90, Height: 18},
	}
	if img := mgo.Render(qp.view, quickBarWidth, quickBarHeight, 1); img == nil {
		t.Fatal("bar view did not render")
	}

	qp.mode = quickPanelCompose
	qp.workspace = t.TempDir()
	if img := mgo.Render(qp.view, quickPanelWidth, quickPanelHeight, 1); img == nil {
		t.Fatal("compose view did not render")
	}

	qp.mode = quickPanelRunning
	qp.task = &quickTask{
		Prompt:    "解释这段代码",
		Agent:     "agent:Review",
		Workspace: qp.workspace,
		Conv: &models.Conversation{
			ID:    "c1",
			Title: "解释这段代码",
			Messages: []models.Message{
				{ID: "u1", Role: "user", Content: "解释这段代码"},
				{ID: "r1", Role: "assistant", Content: "好的，这段代码…"},
			},
		},
		ReplyIdx: 1,
		ReplyID:  "r1",
	}
	if img := mgo.Render(qp.view, quickPanelWidth, quickRunningHeight, 1); img == nil {
		t.Fatal("running view did not render")
	}
}

// The compose panel shows the agent chips, the project picker and the model
// picker, but still no preset or worktree controls.
func TestQuickPanelShowsAgentAndProject(t *testing.T) {
	cw := testWindow()
	cw.cfg.Agents = []config.AgentDef{{Name: "Review"}}
	cw.cfg.QuickPanel.DefaultAgent = "agent:Review"
	qp := newQuickPanel(cw)
	qp.reset()
	qp.workspace = ""
	qp.mode = quickPanelCompose
	tr := mgo.NewTester(qp.view, quickPanelWidth, quickPanelHeight)
	tr.Frame()
	for _, want := range []string{"Review", "无项目", "OpenAI · gpt-4", "进入主程序"} {
		if !tr.HasText(want) {
			t.Errorf("the compose panel lacks %q; texts: %v", want, tr.Texts())
		}
	}
	if err := tr.Click("无项目"); err != nil {
		t.Fatalf("open project dropdown: %v", err)
	}
	tr.Frame()
	if !tr.HasText("新增项目") {
		t.Errorf("project dropdown lacks 新增项目; texts: %v", tr.Texts())
	}
	for _, unwanted := range []string{"解释", "翻译", "总结", "新建 worktree"} {
		if tr.HasText(unwanted) {
			t.Errorf("the compose panel still offers %q; texts: %v", unwanted, tr.Texts())
		}
	}
}

// While a reply has no text yet, the running panel shows the model's
// reasoning or the tool it is running rather than a frozen "thinking" line.
func TestQuickPanelRunningShowsProgress(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)
	task := &quickTask{
		Prompt:   "解释这段代码",
		Agent:    "agent:Review",
		ReplyID:  "r1",
		Conv:     &models.Conversation{ID: "c1", Title: "解释"},
		ReplyIdx: 0,
	}
	task.Conv.Messages = []models.Message{{
		ID: "r1", Role: "assistant", Reasoning: "先看看这段代码做了什么",
	}}
	qp.task = task
	qp.mode = quickPanelRunning
	cw.beginStream("c1", "r1", nil)

	tr := mgo.NewTester(qp.view, quickPanelWidth, quickRunningHeight)
	tr.Frame()
	if !tr.HasText("先看看这段代码") || !tr.HasText("正在思考") {
		t.Fatalf("reasoning not shown; texts: %v", tr.Texts())
	}

	task.Conv.Messages[0].Reasoning = ""
	task.Conv.Messages[0].Segments = []models.Segment{{
		Kind:     "tool",
		ToolCall: &models.ToolCall{ID: "t1", Name: "read_file"},
	}}
	tr.Frame()
	for _, want := range []string{"read_file", "正在调用工具"} {
		if !tr.HasText(want) {
			t.Fatalf("tool progress %q not shown; texts: %v", want, tr.Texts())
		}
	}
}

// The selection strip opens the composer with one ask button instead of agent
// chips.
func TestQuickBarOpensComposer(t *testing.T) {
	cw := testWindow()
	for _, name := range []string{"A", "B", "C", "D", "E"} {
		cw.cfg.Agents = append(cw.cfg.Agents, config.AgentDef{Name: name})
	}
	qp := newQuickPanel(cw)
	qp.mode = quickPanelBar
	qp.hasSelection = true
	qp.selection = capture.Selection{Text: "hello"}
	tr := mgo.NewTester(qp.view, quickBarWidth, quickBarHeight)
	tr.Frame()
	if !tr.HasText("提问") {
		t.Fatalf("the bar lacks its ask button; texts: %v", tr.Texts())
	}
	if _, ok := tr.Find("关闭"); ok {
		t.Fatalf("the selection bar should not show a close button")
	}
	for _, name := range []string{"A", "B", "C", "D", "E"} {
		if tr.HasText(name) {
			t.Errorf("the bar still shows agent %q; texts: %v", name, tr.Texts())
		}
	}
	if err := tr.Click("引用预览"); err != nil {
		t.Fatalf("clicking selection preview failed: %v", err)
	}
	tr.Frame()
	if qp.mode != quickPanelCompose {
		t.Fatalf("clicking selection preview did not open composer: mode=%v", qp.mode)
	}
}

// Activating the app for the panel must not reopen the main window behind it.
func TestQuickPanelShowingGuardsActivation(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)
	cw.quick = qp
	if cw.quickPanelShowing() {
		t.Fatal("a hidden panel counts as showing")
	}
	qp.mode = quickPanelCompose
	if !cw.quickPanelShowing() {
		t.Fatal("the panel is up but not reported as showing")
	}
	qp.mode = quickPanelHidden
	if cw.quickPanelShowing() {
		t.Fatal("a hidden panel still counts as showing")
	}
}

// Closing the panel gives the main window back after the panel cleared it.
func TestQuickPanelRestoresMainWindow(t *testing.T) {
	cw := testWindow()
	qp := newQuickPanel(cw)
	cw.quick = qp
	qp.mode = quickPanelCompose
	cw.hideMainForQuickPanel()
	if !cw.mainDimmed {
		t.Fatal("showing the panel did not clear the main window")
	}
	qp.hide()
	if cw.mainDimmed {
		t.Fatal("hiding the panel left the main window cleared")
	}
}

func TestQuickPanelShortcut(t *testing.T) {
	cw := testWindow()
	if got := cw.quickPanelShortcut(); got != defaultQuickPanelShortcut {
		t.Errorf("default panel shortcut = %q, want %q", got, defaultQuickPanelShortcut)
	}
	if defaultQuickPanelShortcut == defaultQuickShortcut {
		t.Error("the panel and the compact window must not share a default shortcut")
	}
	cw.cfg.QuickPanel.Shortcut = "Alt+Space"
	if got := cw.quickPanelShortcut(); got != "Alt+Space" {
		t.Errorf("configured panel shortcut = %q", got)
	}
}

func TestQuickRunningCounter(t *testing.T) {
	cw := testWindow()
	cw.markQuickRunning("r1")
	cw.markQuickRunning("r1")
	if cw.quickRunning != 1 {
		t.Fatalf("running = %d, want 1", cw.quickRunning)
	}
	cw.unmarkQuickReply("r1")
	cw.unmarkQuickReply("r1")
	if cw.quickRunning != 0 {
		t.Fatalf("running = %d, want 0", cw.quickRunning)
	}
}

func TestQuickStartTaskRefusesAtCap(t *testing.T) {
	cw := testWindow()
	cw.quickRunning = quickMaxRunning
	if task, err := cw.quickStartTask("解释一下", "", "/tmp", "", false); task != nil || err == nil {
		t.Fatalf("started a task at the cap: %+v", task)
	}
}

func TestAgentSkillPrompt(t *testing.T) {
	home := os.Getenv("HOME")
	dir := filepath.Join(home, ".chatgo", "skills", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# Demo\n\nDo the demo thing."), 0o644); err != nil {
		t.Fatal(err)
	}

	cw := testWindow()
	cw.loadSkills()
	if !containsStr(cw.cfg.SkillsEnabled, dir+string(os.PathSeparator)+"SKILL.md") {
		t.Fatalf("loadSkills did not enable the skill: %v", cw.cfg.SkillsEnabled)
	}

	// The built-in chat gets every enabled skill.
	if got := cw.agentSkillPrompt(""); !strings.Contains(got, "Do the demo thing") {
		t.Errorf("chat skills = %q", got)
	}
	// A custom agent without it gets nothing.
	cw.cfg.Agents = []config.AgentDef{{Name: "NoSkills"}}
	if got := cw.agentSkillPrompt("agent:NoSkills"); got != "" {
		t.Errorf("agent without skills = %q", got)
	}
	// A custom agent that lists it gets it.
	cw.cfg.Agents = []config.AgentDef{{Name: "WithSkills", Skills: []string{"demo"}}}
	if got := cw.agentSkillPrompt("agent:WithSkills"); !strings.Contains(got, "Do the demo thing") {
		t.Errorf("agent with skills = %q", got)
	}
	// ACP manages its own skills.
	if got := cw.agentSkillPrompt("acp:Claude"); got != "" {
		t.Errorf("acp skills = %q", got)
	}
}

func TestSplitBundleList(t *testing.T) {
	got := splitBundleList(" com.apple.Terminal, com.tencent.xinWeChat;com.apple.finder ")
	want := []string{"com.apple.Terminal", "com.tencent.xinWeChat", "com.apple.finder"}
	if !equalStrings(got, want) {
		t.Errorf("split = %v, want %v", got, want)
	}
	if len(splitBundleList("  ")) != 0 {
		t.Errorf("blank split not empty")
	}
}
