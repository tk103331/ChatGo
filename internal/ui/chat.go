package ui

import (
	"strings"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/ui/assets"
	"chatgo/pkg/models"

	"github.com/ELY-Open-Source/CrychicUI/fx"
	ctypo "github.com/ELY-Open-Source/CrychicUI/typography"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// chatView lays out the sidebar, the tabbed center area and the file panel.
func (cw *ChatWindow) chatView(c *mgo.Context) {
	if cw.leftW == 0 {
		cw.leftW = 280
	}
	if cw.treeW == 0 {
		cw.treeW = 300
	}
	winW, _ := c.Size()
	tree := float32(0)
	if cw.rightPanel {
		tree = cw.treeW
	}
	left := cw.leftW
	if cw.leftHidden {
		left = 0
	}
	if winW != cw.lastWinW || tree != cw.lastRightW || cw.mainW == 0 {
		cw.lastWinW, cw.lastRightW = winW, tree
		cw.mainW = max(240, winW-60-left-tree-4)
	}
	if cw.leftHidden {
		cw.chatContent(c)
		return
	}
	mgo.Split(c, &cw.leftW, func() { cw.sidebar(c) }, func() { cw.chatContent(c) }).Fill()
}

// chatContent lays out the center area.
func (cw *ChatWindow) chatContent(c *mgo.Context) {
	cw.chatMainArea(c)
}

// chatMainArea lays out the tabbed center area and the file panel.
func (cw *ChatWindow) chatMainArea(c *mgo.Context) {
	if cw.rightPanel {
		if cw.mainW == 0 {
			cw.mainW = 480
		}
		mgo.Split(c, &cw.mainW, func() { cw.centerArea(c) }, func() { cw.sourcePanel(c) }).Fill()
		return
	}
	cw.centerArea(c)
}

// chatWidth caps the conversation's reading measure — messages, the panels
// and the composer — the way the home page caps its composer, so a wide pane
// keeps a readable line length.
const chatWidth float32 = 860

// messageArea is the message list and the composer, without the sidebar.
func (cw *ChatWindow) messageArea(c *mgo.Context, list *chatListState) {
	msgs := cw.messages()
	if cw.cur != nil && list.convID != cw.cur.ID {
		// The compact window and app chats reuse their list across sessions.
		if list.convID != "" {
			*list = chatListState{}
		}
		list.convID = cw.cur.ID
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	row := func(i int) { cw.messageRow(c, list, i, msgs[i]) }
	mgo.Column(c).Key(list).Fill().AlignItems(mgo.Center).Background(k.Background).Children(func() {
		active := list == &cw.msgList
		if !active {
			tab := cw.center.activeTab()
			active = tab != nil && &tab.msgList == list
		}
		mgo.Column(c).Shrink(0).FillWidth().MaxWidth(chatWidth).MinWidth(0).AlignItems(mgo.Stretch).Children(func() {
			list.findBar(c, msgs, active, func(query string) {
				cw.searchHistory(query)
				cw.jump.restoreID = list.convID
			})
		})
		nav := list.nav.update(msgs)
		mgo.Box(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			mgo.Column(c).Fill().AlignItems(mgo.Center).Children(func() {
				res := kit.MessageList(c, &list.MessageListState, len(msgs), kit.MessageListOptions{
					ID:    func(i int) string { return msgs[i].SendKey() },
					Date:  func(i int) time.Time { return msgs[i].Timestamp },
					Label: func(i int) string { return msgs[i].Role },
					Empty: func() { cw.emptyConversation(c) },
				}, row)
				res.Element.Fill().MaxWidth(chatWidth).MinWidth(0)
			})
			if len(nav) >= 2 {
				cw.chatNavRail(c, list, nav)
			}
		})
		mgo.Column(c).Shrink(0).FillWidth().MaxWidth(chatWidth).MinWidth(0).AlignItems(mgo.Stretch).Children(func() {
			cw.acpPermissionPanel(c)
			cw.askQuestionPanel(c)
			cw.planPanel(c)
			mgo.Column(c).Key("chat-composer").Shrink(0).FillWidth().Padding(u*2, u*4, u*3).
				Children(func() { cw.composer(c, list) })
		})
	})
}

// emptyConversation tells the user how to start when a conversation has no
// messages yet, instead of leaving the reading area blank.
func (cw *ChatWindow) emptyConversation(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	title := "开始新的对话"
	hint := "直接描述任务，按 Enter 发送，Shift+Enter 换行。"
	if cw.cur != nil {
		if name := authorNameOf(cw.cur.Agent); name != "" && name != chatAgentName {
			title = "和 " + name + " 开始对话"
		}
		if cw.cur.Workspace != "" {
			hint = "在 " + workspaceTitle(cw.cur.Workspace) + " 中描述任务，或添加要引用的文件。"
		}
	}
	mgo.Column(c).MaxWidth(420).AlignItems(mgo.Center).Gap(u * 2).Padding(u * 4).Children(func() {
		mgo.Box(c).Size(64, 64).Shrink(0).Radius(20).
			Background(k.Accent.Alpha(0.10)).Border(1, k.Accent.Alpha(0.24)).
			Center().Children(func() {
			mgo.Icon(c, assets.BrandMark()).Size(36, 36).TextColor(k.Accent)
		})
		fx.GradientText(c, title)
		mgo.Text(c, hint).FontSize(caption).TextColor(k.TextMuted).
			TextAlign(mgo.Center).MaxLines(3)
		if cw.cur == nil || cw.cur.Workspace == "" {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				ctypo.Kbd(c, "Enter", false)
				mgo.Text(c, "发送").FontSize(caption).TextColor(k.TextMuted)
				ctypo.Kbd(c, "Shift+Enter", false)
				mgo.Text(c, "换行").FontSize(caption).TextColor(k.TextMuted)
			})
		}
	})
}

// Keep other conversations at their reading positions when sending a turn.
func (cw *ChatWindow) scrollChatToEnd() {
	cw.forChatLists((*kit.MessageListState).ScrollToEnd)
}

func (cw *ChatWindow) holdChatPlace() {
	cw.forChatLists((*kit.MessageListState).HoldPlace)
}

func (cw *ChatWindow) forChatLists(fn func(*kit.MessageListState)) {
	if cw.cur == nil {
		return
	}
	if cw.msgList.convID == cw.cur.ID {
		fn(&cw.msgList.MessageListState)
	}
	for _, tab := range cw.centerTabsOfKind(centerChat) {
		if tab.ConvID == cw.cur.ID {
			fn(&tab.msgList.MessageListState)
		}
	}
}

func (cw *ChatWindow) isACP() bool {
	return cw.cur != nil && strings.HasPrefix(cw.cur.Agent, "acp:")
}

func (cw *ChatWindow) isA2A() bool {
	return cw.cur != nil && strings.HasPrefix(cw.cur.Agent, "a2a:")
}

func (cw *ChatWindow) isAGUI() bool {
	return cw.cur != nil && strings.HasPrefix(cw.cur.Agent, "agui:")
}

// isExternalAgent reports an agent that brings its own runtime, model and
// tools: a remote A2A or AG-UI agent.
func (cw *ChatWindow) isExternalAgent() bool { return cw.isA2A() || cw.isAGUI() }

func (cw *ChatWindow) messages() []models.Message {
	if cw.cur == nil {
		return nil
	}
	return cw.cur.Messages
}

// composer builds the message input with its model, mode and tool controls.
func (cw *ChatWindow) composer(c *mgo.Context, list *chatListState) {
	initializing := cw.isACP() && cw.cur != nil && cw.acpInitializing(cw.cur.ID)
	if q, ok := cw.draftQuote(); ok {
		cw.chatQuoteBar(c, list, q)
	}
	_, height := c.Size()
	in := composer(c.Key("prompt"), &cw.draft, composerOptions{
		Placeholder: "输入消息，Enter 发送，Shift+Enter 换行",
		MaxHeight:   min(220, max(72, height/4)),
		Disabled:    initializing,
		Tools: func() {
			if cw.isACP() {
				cw.contextButton(c, &cw.draft, cw.fileRoot())
				cw.acpControls(c)
				return
			}
			if cw.isExternalAgent() {
				return
			}
			cw.contextButton(c, &cw.draft, cw.fileRoot())
			cw.modelSelector(c)
			cw.toolApprovalMenu(c)
			cw.toolsMenu(c)
			cw.contextUsageBadge(c)
		},
		Actions: func() {
			if initializing {
				mgo.Row(c).Gap(mcore.Density(c).Unit()).AlignItems(mgo.Center).Children(func() {
					mcore.Spinner(c, mcore.SpinnerOptions{Size: 12})
					mgo.Text(c, "正在初始化 ACP 进程…").
						FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).TextMuted)
				})
			}
			streaming := cw.streamingCur()
			r := kit.SendButton(c, kit.SendButtonOptions{
				Streaming: streaming,
				Disabled:  initializing || strings.TrimSpace(cw.draft) == "",
			})
			if r.Sent() {
				cw.submitChatDraft()
			}
			if r.Stopped() {
				cw.stopStreaming()
			}
		},
	})
	// A one-line draft should leave room for the conversation. The editor
	// grows with wrapped lines up to the cap above, then scrolls internally.
	in.Input.Lines(1, 12).MinHeight(mcore.Density(c).ControlHeight()).Padding(mcore.Unit(c), 0)
	if list.focusComposer && !initializing {
		in.Input.Focus()
		list.focusComposer = false
	}
	cw.composerDrop(c, in.Element, &cw.draft, cw.fileRoot())
	if !initializing {
		cw.chatMenus(c, in)
	}
	if in.Submitted() && !initializing && !cw.streamingCur() {
		cw.submitChatDraft()
	}
	cw.modelSetupNotice(c)
}

func (cw *ChatWindow) submitChatDraft() {
	if !cw.isACP() && !cw.isExternalAgent() && cw.modelSetupError() != "" && strings.TrimSpace(cw.draft) != "/compact" {
		cw.configureCurrentModel()
		cw.toast("请先修复模型配置，原对话的草稿已保留", mcore.SeverityWarning)
		return
	}
	cw.sendDraft()
}

// modelSetupNotice explains a model configuration problem under the composer
// and offers the one action that fixes it.
func (cw *ChatWindow) modelSetupNotice(c *mgo.Context) {
	if cw.isACP() || cw.isExternalAgent() {
		return
	}
	msg := cw.modelSetupError()
	if msg == "" {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Row(c).FillWidth().MinWidth(0).Gap(u).AlignItems(mgo.Center).
		Padding(u, u*2).Radius(mtheme.ControlRadius).Background(k.Surface).Children(func() {
		icons.DrawKubai(c, "triangle-alert", 17, k.Danger, true, false).Shrink(0)
		mgo.Text(c, msg).TextColor(k.Danger).FontSize(caption).
			Grow(1).MinWidth(0).MaxLines(2)
		if kit.Button(c, "去设置", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("settings")}).Clicked() {
			cw.configureCurrentModel()
		}
	})
}

// modelSelector chooses among the models the active agent may use.
func (cw *ChatWindow) modelSelector(c *mgo.Context) {
	refs := cw.agentModelRefs()
	if len(refs) == 0 {
		cw.configureModelButton(c)
		return
	}
	cw.modelPickerButton(c, refs)
}

func (cw *ChatWindow) configureModelButton(c *mgo.Context) {
	if kit.Button(c, "配置模型", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("settings")}).Clicked() {
		cw.openSettingsTab("models")
	}
}

// providerLeading draws the brand mark of the provider a model reference
// belongs to, so the model list reads like the provider settings page.
func (cw *ChatWindow) providerLeading(c *mgo.Context, ref string) func() {
	svg := assets.ProviderLogo(cw.providerForRef(ref).Type)
	if svg == nil {
		return nil
	}
	return func() {
		mgo.Icon(c, svg).Size(16, 16).Shrink(0).TextColor(mcore.Tokens(c).Text)
	}
}

// providerForRef returns the provider a model reference belongs to.
func (cw *ChatWindow) providerForRef(ref string) config.Provider {
	name, _ := splitModelRef(ref)
	if name == "" {
		name = cw.provider
	}
	if p, ok := cw.findProvider(name); ok {
		return p
	}
	return config.Provider{}
}
