package ui

import (
	"context"
	"strings"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/a2a"
	"chatgo/internal/config"
)

// a2aForm is the A2A settings page's working copy.
type a2aForm = remoteForm

func a2aSettingsKind() remoteAgentKind {
	return remoteAgentKind{
		key: "a2a", title: "A2A",
		intro:          "接入 Agent2Agent 远程 Agent。保存后可在新会话、群聊、自动任务和渠道中选择。",
		emptyHint:      "暂无连接，点击「新增」填写 Agent Card 地址",
		urlLabel:       "Agent Card 地址",
		urlPlaceholder: "https://agent.example.com 或完整的 agent-card.json",
		missingURL:     "请先填写 Agent Card 地址",
		emptyFields:    "名称与 Agent Card 地址不能为空",
		deleteTitle:    "删除 A2A 连接",
		avatarFallback: "A2A",
		form:           func(cw *ChatWindow) *remoteForm { return &cw.settings.a2a },
		count:          func(cw *ChatWindow) int { return len(cw.cfg.A2AAgents) },
		row: func(cw *ChatWindow, i int) remoteAgentRow {
			return a2aRowOf(cw.cfg.A2AAgents[i])
		},
		setDisabled: func(cw *ChatWindow, i int, disabled bool) {
			cw.cfg.A2AAgents[i].Disabled = disabled
		},
		appendDisabled: func(cw *ChatWindow) {
			cw.cfg.A2AAgents = append(cw.cfg.A2AAgents, config.A2AConnection{Name: "New Agent", Disabled: true})
		},
		replaceRow: func(cw *ChatWindow, i int, r remoteAgentRow) {
			cw.cfg.A2AAgents[i] = a2aConnectionFromRow(r)
		},
		appendRow: func(cw *ChatWindow, r remoteAgentRow) {
			cw.cfg.A2AAgents = append(cw.cfg.A2AAgents, a2aConnectionFromRow(r))
		},
		removeRow: func(cw *ChatWindow, i int) {
			cw.cfg.A2AAgents = append(cw.cfg.A2AAgents[:i], cw.cfg.A2AAgents[i+1:]...)
		},
		onTest: func(cw *ChatWindow) { cw.testA2AConn() },
	}
}

func a2aRowOf(a config.A2AConnection) remoteAgentRow {
	return remoteAgentRow{
		Name: a.Name, URL: a.URL, Description: a.Description, APIKey: a.APIKey,
		Headers: a.Headers, Icon: a.Icon, AvatarSeed: a.AvatarSeed,
		Disabled: a.Disabled, Source: a.Source,
	}
}

func a2aConnectionFromRow(r remoteAgentRow) config.A2AConnection {
	return config.A2AConnection{
		Name: r.Name, URL: r.URL, Description: r.Description, APIKey: r.APIKey,
		Headers: r.Headers, Icon: r.Icon, AvatarSeed: r.AvatarSeed,
		Disabled: r.Disabled, Source: r.Source,
	}
}

// a2aTab configures the remote agents spoken to over the Agent2Agent
// protocol, the same card layout the ACP tab uses.
func (cw *ChatWindow) a2aTab(c *mgo.Context) {
	cw.remoteAgentTab(c, a2aSettingsKind())
}

func (cw *ChatWindow) addNewA2A() { cw.remoteAddNew(a2aSettingsKind()) }

func (cw *ChatWindow) loadA2AForm(i int) { cw.remoteLoadForm(a2aSettingsKind(), i) }

func (cw *ChatWindow) clearA2AForm() { cw.remoteClearForm(a2aSettingsKind()) }

func (cw *ChatWindow) a2aConnFromForm(f *a2aForm) config.A2AConnection {
	return a2aConnectionFromRow(remoteRowFromForm(f))
}

func (cw *ChatWindow) saveA2A() { cw.remoteSave(a2aSettingsKind()) }

func (cw *ChatWindow) deleteA2A() { cw.remoteDelete(a2aSettingsKind()) }

// testA2AConn resolves the card and opens a transport, reporting what the
// agent advertises. It runs off the UI thread so a slow server cannot freeze
// settings.
func (cw *ChatWindow) testA2AConn() {
	f := &cw.settings.a2a
	if strings.TrimSpace(f.url) == "" {
		cw.fail("请先填写 Agent Card 地址")
		return
	}
	conn := cw.a2aConnFromForm(f)
	editing := f.editing
	f.testing = true
	f.testNote = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cli, err := a2a.New(ctx, conn)
		note := ""
		if err != nil {
			note = "连接失败：" + err.Error()
		} else {
			info := cli.Info()
			note = "已连接：" + info.Name
			if info.Description != "" {
				note += " · " + info.Description
			}
			if info.Streaming {
				note += " · 支持流式"
			}
		}
		cw.postMain(func() {
			if cw.settings.a2a.editing != editing {
				return
			}
			f.testing = false
			f.testNote = note
			cw.invalidate()
		})
	}()
}
