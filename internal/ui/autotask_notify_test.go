package ui

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/channel"
	"chatgo/internal/config"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/internal/webui"
)

type taskNotice struct{ target, text string }

type taskNoticeDriver struct {
	plainDriver
	sent chan taskNotice
	err  error
}

func (d *taskNoticeDriver) Send(_ context.Context, target, text string) error {
	d.sent <- taskNotice{target, text}
	return d.err
}

func taskNoticeWindow(t *testing.T) (*ChatWindow, *taskNoticeDriver) {
	t.Helper()
	cw := webTestWindow(t)
	cw.cfg.Channels = []config.Channel{
		{ID: "bot", Type: "telegram", Name: "工作群", Enabled: true, Tools: []config.ChannelTool{
			{Type: "telegram_send_message", Config: map[string]string{"default_chat_id": "-100"}},
		}},
		{ID: "off", Type: "feishu", Name: "已禁用"},
		{ID: "reply", Type: "dingtalk", Name: "仅回复", Enabled: true},
	}
	cw.cfg.AutoTasks = []config.AutoTask{{ID: "t1", Name: "日报", Prompt: "秘密提示词", Enabled: true, NotifyChannel: "bot", NotifyTarget: "-101"}}
	cw.autoRunning = map[string]bool{}
	cw.channels = newChannelManager()
	d := &taskNoticeDriver{sent: make(chan taskNotice, 4)}
	cw.channels.runtimes["bot"] = &channelRuntime{id: "bot", driver: d}
	return cw, d
}

func (d *taskNoticeDriver) expect(t *testing.T, status string) {
	t.Helper()
	select {
	case msg := <-d.sent:
		if msg.target != "-101" || !strings.Contains(msg.text, "「日报」"+status) || strings.Contains(msg.text, "秘密") {
			t.Fatalf("unexpected task notification: %+v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no notification")
	}
}

func TestAutoTaskNotificationEditor(t *testing.T) {
	cw, _ := taskNoticeWindow(t)
	cw.cfg.AutoTasks = nil
	cw.clearAutoForm()
	cw.autoForm.name = "日报"
	cw.section, cw.autoTaskEditorOpen = sectionAuto, true
	tr := mgo.NewTester(cw.view, 1100, 1050)
	frames := func() {
		for range 3 {
			tr.Frame()
		}
	}
	frames()
	if !tr.HasText("不发送渠道通知") || tr.HasText("接收目标") {
		t.Fatalf("default form: %v", tr.Texts())
	}
	if err := tr.Click("不发送渠道通知"); err != nil {
		t.Fatal(err)
	}
	frames()
	if tr.HasText("已禁用") || tr.HasText("仅回复") {
		t.Fatalf("unsupported choices: %v", tr.Texts())
	}
	if err := tr.Click("工作群"); err != nil {
		t.Fatalf("select: %v, %v", err, tr.Texts())
	}
	frames()
	if !tr.HasText("接收目标") || cw.autoForm.notifyTarget != "-100" {
		t.Fatalf("missing default: %+v", cw.autoForm)
	}
	for _, bad := range []string{"", "  ", "not-a-chat", "0"} {
		cw.autoForm.notifyTarget = bad
		if cw.saveAutoTask() {
			t.Fatalf("accepted target %q", bad)
		}
	}
	cw.autoForm.notifyTarget = " -101 "
	if !cw.saveAutoTask() {
		t.Fatal(cw.errDetail)
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cw.cfg = cfg
	cw.loadAutoForm(0)
	if cw.autoForm.notifyChannel != "bot" || cw.autoForm.notifyTarget != "-101" {
		t.Fatalf("lost settings: %+v", cw.autoForm)
	}
	cw.autoForm.notifyChannel = ""
	if !cw.saveAutoTask() || cw.cfg.AutoTasks[0].NotifyTarget != "" {
		t.Fatal("disabling left a recipient behind")
	}
	cw.cfg.AutoTasks = []config.AutoTask{{ID: "replacement", Name: "保留此任务"}}
	if cw.saveAutoTask() || cw.cfg.AutoTasks[0].Name != "保留此任务" {
		t.Fatal("stale editor replaced another task")
	}
}

func TestChannelTargetHistory(t *testing.T) {
	cw, _ := taskNoticeWindow(t)
	cache := cw.channels.targets
	for _, invalid := range []channel.Inbound{
		{Text: "hi", ChatID: " "}, {Text: " ", ChatID: "1"}, {Text: "hi", ChatID: "1", FromBot: true},
	} {
		if cache.remember("bot", invalid) {
			t.Fatalf("remembered invalid message: %+v", invalid)
		}
	}
	cache.remember("other", channel.Inbound{ChatID: "-101", ChatName: "另一台机器人", Text: "hi"})
	cache.remember("bot", channel.Inbound{ChatID: "-101", ChatType: "group", ChatName: "研发\n群", Text: "秘密消息", FromUser: "秘密发送者", ReplyToken: "秘密令牌"})
	cache.remember("bot", channel.Inbound{ChatID: "2", ChatType: "private", Text: "hi"})
	cache.remember("bot", channel.Inbound{ChatID: " -101 ", Text: "hi"})
	data, err := os.ReadFile(cache.path)
	if err != nil || strings.Contains(string(data), "秘密") {
		t.Fatalf("unexpected cache: %s, %v", data, err)
	}
	reloaded := loadChannelTargets()
	if got := reloaded.byChannel["bot"]; len(got) != 2 || got[0].Name != "研发 群" || got[0].Kind != "group" || got[1].ID != "2" {
		t.Fatalf("wrong recipients after restart: %+v", got)
	}
	if got := reloaded.byChannel["other"]; len(got) != 1 || got[0].Name != "另一台机器人" {
		t.Fatalf("mixed bots: %+v", got)
	}
	for i := range maxChannelTargets {
		cache.remember("bot", channel.Inbound{ChatID: strconv.Itoa(i + 100), Text: "hi"})
	}
	if got := cache.byChannel["bot"]; len(got) != maxChannelTargets || got[len(got)-1].ID != "100" {
		t.Fatalf("unexpected history: %+v", got)
	}
	cw.loadAutoForm(0)
	opts := cw.channelTargetOptions("bot", taskDefaultTarget(&cw.cfg.Channels[0]), cw.autoForm.notifyTarget)
	if len(opts) != maxChannelTargets+2 || opts[len(opts)-1].Value != "-101" {
		t.Fatalf("saved recipient lost: %+v", opts)
	}
	cache.forget("bot")
	if got := loadChannelTargets().byChannel; len(got) != 1 || len(got["other"]) != 1 {
		t.Fatalf("cleared wrong history: %+v", got)
	}
}

func TestChannelDefaultRecipientPicker(t *testing.T) {
	cw, _ := taskNoticeWindow(t)
	cw.channels.targets.remember("bot", channel.Inbound{ChatID: "-222", ChatType: "group", ChatName: "研发群", Text: "hi"})
	cw.loadChannelForm(0)
	tr := mgo.NewTester(func(c *mgo.Context) {
		mcore.Use(c, mcore.Settings{})
		cw.channelFormFields(c)
	}, 800, 1200)
	for range 3 {
		tr.Frame()
	}
	for _, label := range []string{"从最近会话选择", "群聊 · 研发群"} {
		if err := tr.Click(label); err != nil {
			t.Fatalf("%v, %v", err, tr.Texts())
		}
		for range 3 {
			tr.Frame()
		}
	}
	if got := cw.settings.channel.tools[0].Config["default_chat_id"]; got != "-222" {
		t.Fatal(got)
	}
	if taskDefaultTarget(&cw.cfg.Channels[0]) != "-100" {
		t.Fatal("unsaved edit changed channel")
	}
	cw.settings.channel.enabled = false
	cw.saveChannel()
	if taskDefaultTarget(&cw.cfg.Channels[0]) != "-222" || cw.cfg.AutoTasks[0].NotifyTarget != "-101" {
		t.Fatal("default change redirected existing task")
	}
	if len(cw.channels.targets.byChannel["bot"]) != 1 {
		t.Fatal("saving settings cleared history")
	}
	cw.settings.channel.appID = "other-bot"
	cw.saveChannel()
	if len(cw.channels.targets.byChannel["bot"]) != 0 {
		t.Fatal("new bot inherited old history")
	}
}

func TestAutoTaskRecentRecipientPicker(t *testing.T) {
	cw, d := taskNoticeWindow(t)
	callbacks := make(chan func(), 2)
	cw.dispatch = func(fn func()) { callbacks <- fn }
	cw.cfg.Channels[0].Tools = nil
	cw.clearAutoForm()
	f := &cw.autoForm
	f.name, f.notifyChannel = "秘密任务", "bot"
	cw.section, cw.autoTaskEditorOpen = sectionAuto, true
	tr := mgo.NewTester(cw.view, 1100, 1250)
	frames := func() {
		for range 3 {
			tr.Frame()
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tr.Click(label); err != nil {
			t.Fatalf("%s: %v, %v", label, err, tr.Texts())
		}
		frames()
	}
	frames()
	if !tr.HasText("暂无最近会话") || !strings.Contains(strings.Join(tr.Texts(), ""), "给机器人发一条消息") {
		t.Fatalf("no first-use guidance: %v", tr.Texts())
	}
	click("手动填写 ID")
	click("接收目标 ID")
	tr.Type("-555")
	frames()
	click("从最近会话选择")
	if f.notifyTarget != "-555" || !tr.HasText("自定义 · -555") {
		t.Fatalf("lost manual input: %v", tr.Texts())
	}
	// Exercise the real inbound path with a local command, without running an agent.
	cw.onChannelInbound("bot", channel.Inbound{ChatID: "-222", ChatType: "group", ChatName: "研发群", Text: "/current"})
	select {
	case reply := <-d.sent:
		if reply.target != "-222" {
			t.Fatal(reply)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no command reply")
	}
	cw.channels.targets.remember("bot", channel.Inbound{ChatID: "33", ChatType: "private", ChatName: "小林", Text: "hi"})
	frames()
	click("自定义 · -555")
	if !tr.HasText("私聊 · 小林") || !tr.HasText("群聊 · 研发群") {
		t.Fatalf("picker: %v", tr.Texts())
	}
	tr.Type("研发")
	frames()
	if tr.HasText("私聊 · 小林") {
		t.Fatalf("search did not filter: %v", tr.Texts())
	}
	click("群聊 · 研发群")
	if f.notifyTarget != "-222" || len(d.sent) != 0 {
		t.Fatal("selection should only set the recipient")
	}
	click("发送测试通知")
	if f.notifyTestID == "" {
		t.Fatal("test button did not start delivery")
	}
	cw.testTaskNotification(f) // a second click during delivery should do nothing
	select {
	case fn := <-callbacks:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("missing test result")
	}
	if len(d.sent) != 1 || !strings.Contains(cw.toastText, "测试通知已发送") || f.notifyTestID != "" {
		t.Fatalf("unexpected delivery: %q", cw.toastText)
	}
	if msg := <-d.sent; msg.target != "-222" || msg.text != "ChatGo · 自动任务测试通知" {
		t.Fatal(msg)
	}
	if len(cw.cfg.AutoTasks) != 1 || !cw.cfg.AutoTasks[0].LastRun.IsZero() {
		t.Fatal("test modified tasks")
	}
	if !cw.saveAutoTask() {
		t.Fatal(cw.errDetail)
	}
	cw.channels.targets.remember("bot", channel.Inbound{ChatID: "44", Text: "hi"})
	cw.loadAutoForm(1)
	if cw.autoForm.notifyTarget != "-222" {
		t.Fatal("new inbound redirected saved task")
	}
}

func TestAutoTaskTestNotificationFailure(t *testing.T) {
	cw, d := taskNoticeWindow(t)
	callbacks := make(chan func(), 1)
	cw.dispatch = func(fn func()) { callbacks <- fn }
	cw.loadAutoForm(0)
	d.err = errors.New("秘密凭证")
	cw.testTaskNotification(&cw.autoForm)
	select {
	case fn := <-callbacks:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("missing failure message")
	}
	if !strings.Contains(cw.toastText, "测试通知未发送") || strings.Contains(cw.toastText, "秘密") || cw.autoForm.notifyTestID != "" {
		t.Fatalf("unexpected failure: %q", cw.toastText)
	}
	cw.autoForm.notifyTarget = "invalid"
	cw.testTaskNotification(&cw.autoForm)
	if len(d.sent) != 1 || !strings.Contains(cw.toastText, "非零整数") {
		t.Fatal(cw.toastText)
	}
	cw.stopChannel("bot")
	cw.loadAutoForm(0)
	cw.testTaskNotification(&cw.autoForm)
	if !strings.Contains(cw.toastText, "未连接") {
		t.Fatal(cw.toastText)
	}
}

func TestAutoTaskNotificationFollowsTaskID(t *testing.T) {
	cw, d := taskNoticeWindow(t)
	task := cw.cfg.AutoTasks[0]
	conv := workspaceConv(t, cw.convManager, task.Name, "")
	cw.cur = conv // Viewing this session suppresses only the desktop toast.
	cw.cfg.AutoTasks = append([]config.AutoTask{{ID: "other"}}, task)
	cw.finishAutoTask(task, conv, "秘密回复", "秘密推理", nil)
	d.expect(t, "成功")
	if cw.cfg.AutoTasks[0].LastNote != "" || cw.cfg.AutoTasks[1].LastNote != "成功" {
		t.Fatal("updated the wrong task")
	}
	cw.finishAutoTask(task, conv, "", "", context.Canceled)
	d.expect(t, "已停止")
	rt := cw.WebRuntime().(webui.TaskRunner)
	rt.StartTask(task.ID)
	rt.MarkTask(task.ID, false, "失败: 秘密错误信息")
	d.expect(t, "失败")
	if cw.autoRunning[task.ID] {
		t.Fatal("did not release task")
	}
}

func TestAutoTaskFirstScheduledNotification(t *testing.T) {
	cw, d := taskNoticeWindow(t)
	cw.dispatch = func(fn func()) { fn() }
	cw.cfg.AutoTasks[0].Agent = "a2a:missing"
	cw.cfg.AutoTasks[0].Schedule = config.Schedule{Kind: "daily", Hour: 9}
	cw.cfg.AutoTasks = append(cw.cfg.AutoTasks, config.AutoTask{ID: "manual", Enabled: true, Schedule: config.Schedule{Kind: "manual", Hour: 9}})
	now := time.Date(2026, 1, 1, 9, 0, 5, 0, time.Local)
	cw.autoTaskTick(now.Add(-30*time.Second), now)
	d.expect(t, "失败")
	if !cw.cfg.AutoTasks[1].LastRun.IsZero() || !strings.Contains(cw.cfg.AutoTasks[0].LastNote, "A2A") {
		t.Fatalf("unexpected tasks: %+v", cw.cfg.AutoTasks)
	}
}

func TestAutoTaskNotificationFailureLeavesRunSuccessful(t *testing.T) {
	cw, d := taskNoticeWindow(t)
	callbacks := make(chan func(), 1)
	cw.dispatch = func(fn func()) { callbacks <- fn }
	d.err = errors.New("秘密凭证")
	cw.recordTaskResult("t1", true, "成功")
	d.expect(t, "成功")
	select {
	case fn := <-callbacks:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("missing warning")
	}
	if cw.cfg.AutoTasks[0].LastNote != "成功" || !strings.Contains(cw.toastText, "渠道通知未发送") || strings.Contains(cw.toastText, "秘密") {
		t.Fatalf("unexpected warning: %q", cw.toastText)
	}
	cw.cfg.Channels[0].Enabled = false
	cw.recordTaskResult("t1", true, "成功")
	if !strings.Contains(cw.toastText, "不可用") {
		t.Fatal(cw.toastText)
	}
}
