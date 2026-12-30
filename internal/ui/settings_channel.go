package ui

import (
	"maps"
	"slices"
	"strings"

	"chatgo/internal/channel"
	"chatgo/internal/config"

	cdisp "github.com/ELY-Open-Source/CrychicUI/display"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/assets"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

func channelIcon(c *mgo.Context, typ string, size float32) {
	if logo := assets.ChannelLogo(typ); logo != nil {
		mgo.Image(c, logo).Size(size, size).Radius(size * 0.22).Shrink(0)
		return
	}
	icons.DrawKubai(c, "channels", size, mcore.Tokens(c).Accent, true, false).Shrink(0)
}

func (cw *ChatWindow) channelTab(c *mgo.Context) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	filter := &cw.settings.channelFilter
	settingsColumn(c, func() {
		var rows []int
		settingsHeader(c, "渠道", "启用渠道后，可通过消息触发 Agent 对话，也可在自动任务中设置完成通知。", func() {
			words := strings.Fields(strings.ToLower(filter.query))
			mgo.Text(c, taskCount(len(cw.filteredChannels(words)), len(cw.cfg.Channels))).
				FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
		})
		words := filter.settingsBar(c, "搜索渠道、平台、Agent 或工作区", "全部", "已启用", "已禁用", "异常")
		rows = cw.filteredChannels(words)
		mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			mgo.Column(c).FillWidth().Shrink(0).Gap(u*2).Padding(0, 0, u*6, 0).Children(func() {
				if len(rows) == 0 {
					emptyFilterHint(c, "没有匹配的渠道")
				}
				for _, i := range rows {
					cw.channelCard(c, i)
				}
			})
		})
	})
}

func (cw *ChatWindow) filteredChannels(words []string) []int {
	var rows []int
	for i, ch := range cw.cfg.Channels {
		switch cw.settings.channelFilter.status {
		case 1:
			if !ch.Enabled {
				continue
			}
		case 2:
			if ch.Enabled {
				continue
			}
		case 3:
			state, note := cw.channelStatus(ch.ID)
			if !ch.Enabled || channel.Summarize(state, note).State != channel.StateError {
				continue
			}
		}
		if matchesAllWords(words, ch.Name, ch.Type, channelTypeName(ch.Type), ch.Agent, ch.Workspace) {
			rows = append(rows, i)
		}
	}
	return rows
}

func (cw *ChatWindow) toggleChannel(i int, en bool) {
	ch := &cw.cfg.Channels[i]
	if en {
		if msg := channelConfigError(*ch); msg != "" {
			cw.fail(msg)
			return
		}
	}
	old := ch.Enabled
	ch.Enabled = en
	if err := config.SaveConfig(cw.cfg); err != nil {
		ch.Enabled = old
		cw.toastErrorDetail("保存渠道状态失败", err.Error())
		return
	}
	if cw.settings.channel.editing == i {
		cw.settings.channel.enabled = en
	}
	cw.reloadChannel(ch.ID)
}

func (cw *ChatWindow) channelCard(c *mgo.Context, i int) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	ch := cw.cfg.Channels[i]
	expanded := cw.settings.channel.editing == i
	platform := channelTypeName(ch.Type)
	name := firstNonEmptyStr(ch.Name, platform)

	expandableCard(c, "channel:"+ch.ID, expanded, func() {
		mgo.Row(c).FillWidth().Justify(mgo.SpaceBetween).AlignItems(mgo.Center).Gap(u * 2).Children(func() {
			mgo.Row(c).Grow(1).MinWidth(0).Gap(u * 2).AlignItems(mgo.Center).Children(func() {
				channelIcon(c, ch.Type, 28)
				mgo.Text(c, name).FontWeight(600).Shrink(0).SingleLine()
				if !strings.EqualFold(name, platform) {
					mgo.Text(c, platform).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
						TextColor(k.TextMuted).Shrink(0).SingleLine()
				}
				state, note := cw.channelStatus(ch.ID)
				st, label := channelStatusView(state, note)
				if !ch.Enabled {
					uiTag(c, "已禁用")
				} else if st == kit.StatusSuccess {
					cdisp.StatusBadge(c, label, true)
				} else {
					kit.StatusIndicator(c, st, kit.StatusIndicatorOptions{Label: label}).Grow(1).MinWidth(0)
				}
				_, hasDraft := cw.settings.channelDrafts[ch.ID]
				if hasDraft || (expanded && cw.settings.channel.changed(ch)) {
					uiToneTag(c, "未保存", k.Warning)
				}
				if ch.Enabled && st == kit.StatusError && kit.Button(c, "重连", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("refresh-cw")}).Tooltip("使用已保存的配置重新连接").Clicked() {
					cw.reloadChannel(ch.ID)
				}
			})
			mgo.Row(c).Gap(u * 1.5).AlignItems(mgo.Center).Shrink(0).Children(func() {
				en := ch.Enabled
				if mgo.Switch(c, &en).Label("启用 " + name).Changed() {
					cw.toggleChannel(i, en)
				}
				if expandToggle(c, expanded).Clicked() {
					if expanded {
						cw.clearChannelForm()
					} else {
						cw.loadChannelForm(i)
					}
				}
			})
		})
		if cw.settings.channel.editing == i {
			mgo.Box(c).FillWidth().Height(1).Background(k.Border)
			cw.channelFormFields(c)
		}
	})
}

// channelStatusView maps a driver state to the card's indicator and label.
// The words come from channel.Summarize, so every platform describes the same
// condition identically.
func channelStatusView(state channel.State, detail string) (kit.Status, string) {
	summary := channel.Summarize(state, detail)
	switch summary.State {
	case channel.StateConnected:
		return kit.StatusSuccess, summary.String()
	case channel.StateConnecting, channel.StateReconnecting:
		return kit.StatusBusy, summary.String()
	case channel.StateError:
		return kit.StatusError, summary.String()
	default:
		return kit.StatusOffline, summary.String()
	}
}

func (cw *ChatWindow) channelFormFields(c *mgo.Context) {
	f := &cw.settings.channel
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
		kit.TextInput(c, &f.name, kit.TextInputOptions{Label: "名称", Placeholder: "渠道名称", ReadOnly: true})
		cw.channelCredentialFields(c)
		agentOpts := []kit.SelectOption[string]{{Value: "", Label: chatAgentName}}
		for _, a := range cw.cfg.Agents {
			agentOpts = append(agentOpts, kit.SelectOption[string]{Value: "agent:" + a.Name, Label: a.Name})
		}
		for _, a := range cw.cfg.ACPAgents {
			if a.Disabled {
				continue
			}
			agentOpts = append(agentOpts, kit.SelectOption[string]{Value: "acp:" + a.Name, Label: "ACP · " + a.Name})
		}
		for _, a := range cw.cfg.A2AAgents {
			if a.Disabled {
				continue
			}
			agentOpts = append(agentOpts, kit.SelectOption[string]{Value: "a2a:" + a.Name, Label: "A2A · " + a.Name})
		}
		kit.Select(c, &f.agent, agentOpts, kit.SelectOptions{Label: "触发 Agent"})
		mgo.Row(c).Gap(u).AlignItems(mgo.End).Children(func() {
			in := kit.TextInput(c, &f.workspace, kit.TextInputOptions{Label: "默认工作区", Placeholder: "留空使用 Agent 工作目录 / 当前目录"})
			in.Element.Grow(1)
			if kit.Button(c, "选择", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("folder")}).Clicked() {
				id := f.id
				cw.pickDirectory("选择默认工作区", func(path string) {
					if f.id == id {
						f.workspace = path
					}
				})
			}
		})
		if len(f.tools) > 0 {
			mgo.Box(c).FillWidth().Height(1).Background(k.Border)
			mgo.Text(c, "渠道工具").FontWeight(600)
			mgo.Text(c, "以下工具仅在来源于本渠道的消息中加载，使用本渠道的凭证执行。").
				FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
			for ti := range f.tools {
				ct := &f.tools[ti]
				mgo.Column(c).FillWidth().Gap(u).Padding(u*2).Background(k.Background).
					Border(mtheme.BorderWidth, k.Border).Radius(mtheme.ControlRadius).Children(func() {
					mgo.Row(c).FillWidth().Justify(mgo.SpaceBetween).AlignItems(mgo.Center).Children(func() {
						mgo.Column(c).Gap(u / 2).Grow(1).MinWidth(0).Children(func() {
							mgo.Text(c, config.GetChannelToolDisplayName(ct.Type)).FontWeight(600)
							mgo.Text(c, config.GetChannelToolDescription(ct.Type)).
								FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
						})
						mgo.Switch(c, &ct.Enable)
					})
					for _, field := range config.GetChannelToolConfigFields(ct.Type) {
						v := ct.Config[field]
						placeholder := field
						if strings.HasSuffix(ct.Type, "_send_message") && f.typ != "dingtalk" {
							cw.channelDefaultTarget(c, f, &v)
							placeholder = taskTargetHint(f.typ)
						}
						kit.TextInput(c, &v, kit.TextInputOptions{Label: field, Placeholder: placeholder})
						if ct.Config == nil {
							ct.Config = map[string]string{}
						}
						if _, ok := ct.Config[field]; ok || v != "" {
							ct.Config[field] = v
						}
					}
				})
			}
		}
		mgo.Row(c).Grow(0).Gap(u).AlignItems(mgo.Center).Children(func() {
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save"), Disabled: f.scanning}).Clicked() {
				cw.saveChannel()
			}
			if f.editing >= 0 && f.editing < len(cw.cfg.Channels) && kit.Button(c, "撤销更改", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				idx := f.editing
				cw.clearChannelForm()
				delete(cw.settings.channelDrafts, cw.cfg.Channels[idx].ID)
				cw.loadChannelForm(idx)
			}
		})
	})
}

func (cw *ChatWindow) channelDefaultTarget(c *mgo.Context, f *channelForm, value *string) {
	mgo.Row(c).FillWidth().AlignItems(mgo.Center).Wrap().Gap(mcore.Unit(c)).Children(func() {
		fieldLabel(c, "默认接收目标（可选，新任务选择该渠道时自动填入）")
		if f.editing < 0 || f.editing >= len(cw.cfg.Channels) {
			return
		}
		ch := &cw.cfg.Channels[f.editing]
		if ch.Type != f.typ || ch.AppID != f.appID || ch.BaseURL != strings.TrimSpace(f.baseURL) {
			return
		}
		opts := cw.channelTargetOptions(ch.ID, "", "")
		if len(opts) > 0 {
			kit.SearchSelect(c, value, opts, kit.SearchSelectOptions[string]{
				Key: ch.ID, Label: "默认接收目标", Placeholder: "从最近会话选择", SearchPlaceholder: "搜索会话名称或 ID",
				Ghost: true, Chevron: true, EnterSelectsChoice: true,
			})
		}
	})
}

func (cw *ChatWindow) clearChannelForm() {
	f := cw.settings.channel
	if f.cancelScan != nil {
		f.cancelScan()
	}
	if f.id != "" && f.editing >= 0 && f.editing < len(cw.cfg.Channels) && cw.cfg.Channels[f.editing].ID == f.id && f.changed(cw.cfg.Channels[f.editing]) {
		if cw.settings.channelDrafts == nil {
			cw.settings.channelDrafts = map[string]channelForm{}
		}
		f.scanning, f.qr, f.qrTip, f.qrNotice, f.cancelScan = false, nil, "", "", nil
		cw.settings.channelDrafts[f.id] = f
	}
	cw.settings.channel = channelForm{editing: -1, typ: "feishu", enabled: true}
}

func nonEmptyStringMapEqual(a, b map[string]string) bool {
	for k, v := range a {
		if v != "" && b[k] != v {
			return false
		}
	}
	for k, v := range b {
		if v != "" && a[k] != v {
			return false
		}
	}
	return true
}

func (f channelForm) changed(ch config.Channel) bool {
	config.EnsureChannelTools(&ch)
	return f.name != ch.Name || f.agent != ch.Agent || f.workspace != ch.Workspace ||
		f.appID != ch.AppID || f.appSecret != ch.AppSecret || f.baseURL != ch.BaseURL ||
		!nonEmptyStringMapEqual(f.options, ch.Options) ||
		!slices.EqualFunc(f.tools, ch.Tools, func(a, b config.ChannelTool) bool {
			return a.Type == b.Type && a.Enable == b.Enable && nonEmptyStringMapEqual(a.Config, b.Config)
		})
}

func (cw *ChatWindow) loadChannelForm(i int) {
	cw.clearChannelForm()
	ch := cw.cfg.Channels[i]
	if draft, ok := cw.settings.channelDrafts[ch.ID]; ok {
		delete(cw.settings.channelDrafts, ch.ID)
		draft.editing, draft.enabled = i, ch.Enabled
		cw.settings.channel = draft
		return
	}
	config.EnsureChannelTools(&ch)
	tools := make([]config.ChannelTool, len(ch.Tools))
	for j, t := range ch.Tools {
		tools[j] = config.ChannelTool{Type: t.Type, Enable: t.Enable, Config: map[string]string{}}
		for k, v := range t.Config {
			tools[j].Config[k] = v
		}
	}
	opts := map[string]string{}
	for k, v := range ch.Options {
		opts[k] = v
	}
	cw.settings.channel = channelForm{
		id: ch.ID, editing: i, name: ch.Name, typ: ch.Type, agent: ch.Agent, workspace: ch.Workspace,
		appID: ch.AppID, appSecret: ch.AppSecret, baseURL: ch.BaseURL, enabled: ch.Enabled,
		tools: tools, options: opts,
	}
}

func (cw *ChatWindow) saveChannel() {
	f := &cw.settings.channel
	if strings.TrimSpace(f.name) == "" {
		cw.fail("渠道名称不能为空")
		return
	}
	typ := f.typ
	if typ == "" {
		typ = "feishu"
	}
	ch := config.Channel{Type: typ, Name: f.name, Agent: f.agent, Workspace: strings.TrimSpace(f.workspace), AppID: f.appID, AppSecret: f.appSecret, BaseURL: strings.TrimSpace(f.baseURL), Enabled: f.enabled, Options: maps.Clone(f.options)}
	if ch.Enabled {
		if msg := channelConfigError(ch); msg != "" {
			cw.fail(msg)
			return
		}
	}
	before, idx := cw.cfg.Channels, f.editing
	if f.id != "" && (idx < 0 || idx >= len(before) || before[idx].ID != f.id) {
		cw.fail("渠道已变更，请重新打开")
		return
	}
	cw.cfg.Channels = slices.Clone(before)
	forget := false
	if f.editing >= 0 && f.editing < len(cw.cfg.Channels) {
		old := cw.cfg.Channels[f.editing]
		ch.ID = old.ID
		if ch.Type != old.Type || ch.AppID != old.AppID || ch.BaseURL != old.BaseURL {
			forget = true
		}
		ch.ConvID = old.ConvID
		ch.ConvIDs = old.ConvIDs
		ch.ActiveConv = old.ActiveConv
		ch.Tools = slices.Clone(f.tools)
		for j := range ch.Tools {
			ch.Tools[j].Config = maps.Clone(f.tools[j].Config)
		}
		cw.cfg.Channels[f.editing] = ch
	} else {
		ch.ID = cw.newID()
		config.EnsureChannelTools(&ch)
		cw.cfg.Channels = append(cw.cfg.Channels, ch)
		f.editing = len(cw.cfg.Channels) - 1
	}
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.cfg.Channels, f.editing = before, idx
		cw.toastErrorDetail("保存渠道失败", err.Error())
		return
	}
	f.id = ch.ID
	f.workspace, f.baseURL = ch.Workspace, ch.BaseURL
	if forget {
		cw.channels.targets.forget(ch.ID)
	}
	cw.toast("已保存渠道 "+ch.Name, mcore.SeveritySuccess)
	// Only this channel reconnects; the others keep their connections.
	cw.reloadChannel(ch.ID)
}

func (cw *ChatWindow) deleteChannel() {
	f := &cw.settings.channel
	if f.editing < 0 || f.editing >= len(cw.cfg.Channels) {
		return
	}
	idx := f.editing
	id := cw.cfg.Channels[idx].ID
	name := cw.cfg.Channels[idx].Name
	cw.askConfirm("删除渠道", "确定删除「"+name+"」？", func() {
		before := cw.cfg.Channels
		if idx >= len(before) || before[idx].ID != id {
			return
		}
		cw.cfg.Channels = slices.Delete(slices.Clone(before), idx, idx+1)
		if err := config.SaveConfig(cw.cfg); err != nil {
			cw.cfg.Channels = before
			cw.toastErrorDetail("删除渠道失败", err.Error())
			return
		}
		cw.clearChannelForm()
		delete(cw.settings.channelDrafts, id)
		// Only the deleted channel goes down; the rest stay connected.
		cw.stopChannel(id)
		cw.channels.targets.forget(id)
	})
}

// mcpStatus maps a server's state to an indicator status and a note.

func (cw *ChatWindow) acpTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	settingsScroll(c, func() {
		settingsHeader(c, "ACP", "", func() {
			if kit.Button(c, "从 Registry 添加", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("layout-grid")}).Clicked() {
				cw.acpReg.open = true
				cw.maybeRefreshACPRegistry()
			}
			if kit.Button(c, "从插件添加", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("layout-grid")}).Clicked() {
				// The catalog lives in the plugins page's market tab;
				// hand the user over there instead of a dialog here.
				cw.goPluginMarket("catalog-acp")
			}
			if kit.Button(c, "新增", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() {
				cw.addNewACP()
			}
		})
		if len(cw.cfg.ACPAgents) == 0 {
			mgo.Text(c, "暂无连接，从插件添加或手动新增").TextColor(k.TextMuted).
				FontSize(mcore.FontSize(c, mtheme.CaptionSize))
		}
		for i := range cw.cfg.ACPAgents {
			cw.acpCard(c, i)
		}
	})
}

// channelCredentialFields draws the credential inputs a platform needs. The
// first two fields map to AppID and AppSecret; any further ones live in the
// channel's Options map, so a platform with more than a token pair needs no
// new form code.
func (cw *ChatWindow) channelCredentialFields(c *mgo.Context) {
	f := &cw.settings.channel
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	fields := channelFields(f.typ)
	for i, field := range fields {
		var val *string
		switch i {
		case 0:
			val = &f.appID
		case 1:
			val = &f.appSecret
		default:
			if f.options == nil {
				f.options = map[string]string{}
			}
			v := f.options[field.Key]
			val = &v
		}
		if field.Secret {
			kit.PasswordInput(c, val, kit.PasswordInputOptions{Label: field.Label, Placeholder: field.Placeholder})
		} else {
			kit.TextInput(c, val, kit.TextInputOptions{Label: field.Label, Placeholder: field.Placeholder})
		}
		if i >= 2 {
			if _, ok := f.options[field.Key]; ok || *val != "" {
				f.options[field.Key] = *val
			}
		}
	}
	// The two platforms with a sign-in flow keep their buttons; every other
	// platform just takes the pasted credentials.
	switch f.typ {
	case "wechat":
		mgo.Row(c).Gap(u).AlignItems(mgo.Center).Wrap().Children(func() {
			if kit.Button(c, "扫码登录微信", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("globe"), Disabled: f.scanning}).Clicked() {
				cw.startWechatLogin()
			}
			if f.scanning {
				mgo.Text(c, "等待微信扫码…").TextColor(k.TextMuted).FontSize(mcore.FontSize(c, mtheme.CaptionSize))
				if kit.Button(c, "取消扫码", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
					cw.cancelChannelScan()
				}
			}
		})
	case "feishu":
		mgo.Row(c).Gap(u).AlignItems(mgo.Center).Wrap().Children(func() {
			if kit.Button(c, "扫码创建应用", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("globe"), Disabled: f.scanning}).Clicked() {
				cw.startFeishuRegister()
			}
			if f.scanning {
				mgo.Text(c, "等待飞书扫码授权…").TextColor(k.TextMuted).FontSize(mcore.FontSize(c, mtheme.CaptionSize))
				if kit.Button(c, "取消扫码", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
					cw.cancelChannelScan()
				}
			}
		})
	}
	if _, ok := pluginChannelSpec(f.typ); ok {
		token := f.options["webhook_token"]
		id := ""
		if f.editing >= 0 && f.editing < len(cw.cfg.Channels) {
			id = cw.cfg.Channels[f.editing].ID
		}
		url := pluginChannelWebhookURL(id, token)
		if url == "" {
			url = "启用渠道后生成（需保存并启用）"
		}
		mgo.Text(c, "Webhook 地址："+url).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
	}
	cw.channelQuickButtons(c, f.typ)
	cw.channelQuickCode(c)
	cw.channelQuickNotice(c)
	for _, field := range fields {
		if field.Hint != "" {
			mgo.Text(c, field.Hint).TextColor(k.TextMuted).FontSize(mcore.FontSize(c, mtheme.CaptionSize))
		}
	}
	cw.channelSetupGuide(c, f.typ)
}

// channelSetupGuide draws where a platform's console lives and which
// permissions the connection needs, so the form is usable without leaving the
// app to read the platform's documentation.
func (cw *ChatWindow) channelSetupGuide(c *mgo.Context, typ string) {
	setup := channelSetupFor(typ)
	if len(setup.Console) == 0 && len(setup.Permissions) == 0 {
		return
	}
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Column(c).FillWidth().Gap(u).Padding(u*2).Background(k.Background).
		Border(mtheme.BorderWidth, k.Border).Radius(mtheme.ControlRadius).Children(func() {
		if len(setup.Console) > 0 {
			mgo.Text(c, "后台管理页面").FontWeight(600).FontSize(caption)
			for _, entry := range setup.Console {
				cw.channelConsoleRow(c, entry)
			}
		}
		if len(setup.Permissions) > 0 {
			if len(setup.Console) > 0 {
				mgo.Box(c).FillWidth().Height(1).Background(k.Border)
			}
			mgo.Text(c, "需要开通的权限与配置").FontWeight(600).FontSize(caption)
			for _, entry := range setup.Permissions {
				cw.channelConsoleRow(c, entry)
			}
		}
	})
}

// channelConsoleRow is one guide entry: a label, an optional button that opens
// the console page, and the detail under it.
func (cw *ChatWindow) channelConsoleRow(c *mgo.Context, entry channelConsole) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Column(c).FillWidth().Gap(u / 2).Children(func() {
		mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
			mgo.Icon(c, icons.Must("circle-check")).Size(12, 12).TextColor(k.TextMuted).Shrink(0)
			mgo.Text(c, entry.Label).FontSize(caption).FontWeight(500).
				Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			if entry.URL != "" {
				if kit.Button(c, "打开", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("external-link")}).Clicked() {
					c.OpenURL(entry.URL)
				}
			}
		})
		if entry.Detail != "" {
			mgo.Text(c, entry.Detail).FontSize(caption).TextColor(k.TextMuted)
		}
	})
}
