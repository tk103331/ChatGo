package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/channel"
	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

func taskChannelAvailable(ch *config.Channel) bool {
	if ch == nil || !ch.Enabled || ch.ID == "" {
		return false
	}
	switch ch.Type {
	case "feishu", "telegram", "slack", "discord", "wechat", "wecom":
		return true
	}
	// DingTalk only supports replies using an inbound session webhook.
	spec, ok := pluginChannelSpec(ch.Type)
	return ok && spec.Spec.Send != ""
}

// Copy the suggested recipient into the editor so the user can check it.
// Changing the channel default later must not redirect existing tasks.
func taskDefaultTarget(ch *config.Channel) string {
	if ch == nil {
		return ""
	}
	for _, tool := range ch.Tools {
		if !strings.HasSuffix(tool.Type, "_send_message") {
			continue
		}
		key := "default_chat_id"
		if ch.Type == "wechat" {
			key = "default_to_user"
		}
		return strings.TrimSpace(tool.Config[key])
	}
	return ""
}

func taskTargetHint(typ string) string {
	switch typ {
	case "telegram":
		return "Telegram 数字会话 ID，群组可用负数"
	case "feishu":
		return "飞书会话 ID（oc_ 开头）"
	case "slack", "discord":
		return "频道 ID"
	case "wechat":
		return "微信 iLink 用户 ID，需先向机器人发送消息"
	case "wecom":
		return "企业微信用户 ID 或群聊 ID"
	}
	return "接收通知的会话 ID"
}

func (cw *ChatWindow) channelTargetOptions(channelID, defaultID, current string) []kit.SearchSelectOption[string] {
	var recent []channelTarget
	if cw.channels != nil {
		recent = cw.channels.targets.recent(channelID)
	}
	options := make([]kit.SearchSelectOption[string], 0, len(recent)+2)
	seen := make(map[string]bool)
	for _, item := range recent {
		kind := "会话"
		switch item.Kind {
		case "private":
			kind = "私聊"
		case "group":
			kind = "群聊"
		case "channel":
			kind = "频道"
		}
		stamp := item.Seen.Local().Format("01-02 15:04")
		name, note := item.Name, stamp+" · "+item.ID
		if name == "" {
			name, note = stamp, item.ID
		}
		if item.ID == defaultID {
			note = "默认 · " + note
		}
		options = append(options, kit.SearchSelectOption[string]{Value: item.ID, Label: kind + " · " + name, Note: note})
		seen[item.ID] = true
	}
	// A saved recipient stays selectable even after it ages out of the list.
	for _, id := range []string{defaultID, current} {
		if id == "" || seen[id] {
			continue
		}
		label := "自定义"
		if id == defaultID {
			label = "渠道默认"
		}
		options = append(options, kit.SearchSelectOption[string]{Value: id, Label: label + " · " + truncate(id, 24), Note: id})
		seen[id] = true
	}
	return options
}

func (cw *ChatWindow) taskTargetField(c *mgo.Context, f *autoForm, ch *config.Channel) {
	u := mcore.Density(c).Unit()
	mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Wrap().Children(func() {
		toggle := "手动填写 ID"
		if f.manualTarget {
			toggle = "从最近会话选择"
			kit.TextInput(c, &f.notifyTarget, kit.TextInputOptions{Label: "接收目标 ID", Placeholder: taskTargetHint(ch.Type)}).Element.Width(300)
		} else {
			opts := cw.channelTargetOptions(ch.ID, taskDefaultTarget(ch), f.notifyTarget)
			placeholder := "选择最近会话"
			if len(opts) == 0 {
				placeholder = "暂无最近会话"
			}
			kit.SearchSelect(c, &f.notifyTarget, opts, kit.SearchSelectOptions[string]{
				Key: ch.ID, Label: "接收目标", Placeholder: placeholder, SearchPlaceholder: "搜索会话名称或 ID",
				Chevron: true, Up: true, EnterSelectsChoice: true, Disabled: len(opts) == 0,
			}).Element.Width(300).Tooltip(f.notifyTarget)
		}
		if kit.Button(c, toggle, kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
			f.manualTarget = !f.manualTarget
			f.notifyTarget = strings.TrimSpace(f.notifyTarget)
		}
		if kit.Button(c, "发送测试通知", kit.ButtonOptions{
			Variant: kit.Secondary, Icon: icons.Must("arrow-up"), Loading: f.notifyTestID != "", Disabled: cw.taskNotificationError(ch.ID, f.notifyTarget) != "",
		}).Clicked() {
			cw.testTaskNotification(f)
		}
	})
}

func (cw *ChatWindow) taskNotificationForm(c *mgo.Context, f *autoForm) {
	opts := []kit.SelectOption[string]{{Label: "不发送渠道通知"}}
	for i := range cw.cfg.Channels {
		ch := &cw.cfg.Channels[i]
		if taskChannelAvailable(ch) {
			opts = append(opts, kit.SelectOption[string]{
				Value: ch.ID, Label: firstNonEmptyStr(ch.Name, channelTypeName(ch.Type)),
				Leading: func() { channelIcon(c, ch.Type, 18) },
			})
		}
	}
	if len(opts) == 1 && f.notifyChannel == "" {
		mgo.Text(c, "请先在「设置 → 渠道」启用支持主动发送消息的渠道。当前钉钉连接仅支持回复。").
			FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).TextMuted)
		if kit.Button(c, "配置渠道", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("settings")}).Clicked() {
			cw.openSettingsTab("channels")
		}
		return
	}
	formField(c, "通知渠道", func() {
		if kit.Select(c, &f.notifyChannel, opts, kit.SelectOptions{
			Label: "通知渠道", Placeholder: "原渠道不可用，请重新选择",
		}).Changed() {
			f.notifyTarget = taskDefaultTarget(cw.channelByID(f.notifyChannel))
			f.manualTarget = false
		}
	})
	if f.notifyChannel == "" {
		return
	}
	ch := cw.channelByID(f.notifyChannel)
	if taskChannelAvailable(ch) {
		formField(c, "接收目标", func() { cw.taskTargetField(c, f, ch) })
	}
	hint := "手动和定时运行结束后，发送任务名称、完成时间和运行状态，不包含提示词或回复内容。"
	color := mcore.Tokens(c).TextMuted
	if taskChannelAvailable(ch) && strings.TrimSpace(f.notifyTarget) == "" && !f.manualTarget {
		hint = "给机器人发一条消息，或在群里 @机器人 发消息，再从最近会话中选择。"
	} else if msg := cw.taskNotificationError(f.notifyChannel, f.notifyTarget); msg != "" {
		hint, color = msg, mcore.Tokens(c).Warning
	}
	mgo.Text(c, hint).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(color)
}

func (cw *ChatWindow) taskNotificationError(id, target string) string {
	ch := cw.channelByID(id)
	if !taskChannelAvailable(ch) {
		return "通知渠道不可用，请在设置中启用渠道、重新选择或关闭通知"
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return "请选择最近会话或手动填写接收目标 ID"
	}
	if ch.Type == "telegram" {
		if n, err := strconv.ParseInt(target, 10, 64); err != nil || n == 0 {
			return "Telegram 会话 ID 必须是非零整数"
		}
	}
	return ""
}

// recordTaskResult runs on the UI thread. The task may have moved, been
// deleted or had notifications turned off since the run started.
func (cw *ChatWindow) recordTaskResult(id string, ok bool, note string) {
	delete(cw.autoRunning, id)
	delete(cw.autoSessions, id)
	for i := range cw.cfg.AutoTasks {
		t := &cw.cfg.AutoTasks[i]
		if t.ID != id {
			continue
		}
		t.LastRun, t.LastNote = time.Now(), note
		_ = config.SaveConfig(cw.cfg)
		if t.NotifyChannel != "" {
			cw.notifyTaskChannel(*t, ok)
		}
		cw.invalidate()
		return
	}
}

func (cw *ChatWindow) notifyTaskChannel(t config.AutoTask, ok bool) {
	status := "失败"
	if ok {
		status = "成功"
	} else if t.LastNote == "已停止" {
		status = "已停止"
	}
	// Raw provider errors can include credentials. Only send the status.
	name := strings.NewReplacer("@", "＠", "<", "＜", ">", "＞").Replace(notifyPreview(t.Name))
	text := fmt.Sprintf("ChatGo · 自动任务「%s」%s\n完成时间：%s", name, status, t.LastRun.Format("2006-01-02 15:04:05"))
	cw.sendTaskNotification(t.NotifyChannel, t.NotifyTarget, text, func(reason string) {
		if reason != "" {
			cw.toast("「"+t.Name+"」"+status+"，渠道通知未发送："+reason, mcore.SeverityWarning)
		}
	})
}

func (cw *ChatWindow) testTaskNotification(f *autoForm) {
	if f.notifyTestID != "" {
		return
	}
	id := cw.newID()
	f.notifyTestID = id
	ch, target := f.notifyChannel, f.notifyTarget
	cw.sendTaskNotification(ch, target, "ChatGo · 自动任务测试通知", func(reason string) {
		if f.notifyTestID != id {
			return
		}
		f.notifyTestID = ""
		cw.invalidate()
		if f.notifyChannel != ch || f.notifyTarget != target {
			return
		}
		if reason != "" {
			cw.toast("测试通知未发送："+reason, mcore.SeverityWarning)
		} else {
			cw.toast("测试通知已发送，请在目标会话中确认", mcore.SeveritySuccess)
		}
	})
}

// done runs on the UI thread with a safe, user-facing failure reason or "".
func (cw *ChatWindow) sendTaskNotification(channelID, target, text string, done func(string)) {
	if msg := cw.taskNotificationError(channelID, target); msg != "" {
		done(msg)
		return
	}
	var driver channel.Driver
	if cw.channels != nil {
		driver = cw.channelDriver(channelID)
	}
	if driver == nil {
		done("渠道未连接")
		return
	}
	if reporter, reports := driver.(channel.StatusReporter); reports {
		if state, _ := reporter.Status(); state != channel.StateConnected {
			done("请检查渠道连接")
			return
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		reason := ""
		if err := driver.Send(ctx, strings.TrimSpace(target), text); err != nil {
			reason = "请检查接收目标和机器人发送权限"
		}
		cw.postMain(func() { done(reason) })
	}()
}
