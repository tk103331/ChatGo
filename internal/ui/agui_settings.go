package ui

import (
	"context"
	"strings"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/agui"
	"chatgo/internal/config"
)

// aguiForm is the AG-UI settings page's working copy.
type aguiForm = remoteForm

func aguiSettingsKind() remoteAgentKind {
	return remoteAgentKind{
		key: "agui", title: "AG-UI",
		intro:          "接入 AG-UI 远程服务（Agent 运行端点）。保存后可在新会话和对话中选择。",
		emptyHint:      "暂无连接，点击「新增」填写运行端点 URL",
		urlLabel:       "运行端点 URL",
		urlPlaceholder: "https://agent.example.com/agui",
		missingURL:     "请先填写运行端点 URL",
		emptyFields:    "名称与运行端点 URL 不能为空",
		deleteTitle:    "删除 AG-UI 连接",
		avatarFallback: "AG-UI",
		form:           func(cw *ChatWindow) *remoteForm { return &cw.settings.agui },
		count:          func(cw *ChatWindow) int { return len(cw.cfg.AGUIAgents) },
		row: func(cw *ChatWindow, i int) remoteAgentRow {
			return aguiRowOf(cw.cfg.AGUIAgents[i])
		},
		setDisabled: func(cw *ChatWindow, i int, disabled bool) {
			cw.cfg.AGUIAgents[i].Disabled = disabled
		},
		appendDisabled: func(cw *ChatWindow) {
			cw.cfg.AGUIAgents = append(cw.cfg.AGUIAgents, config.AGUIConnection{Name: "New Agent", Disabled: true})
		},
		replaceRow: func(cw *ChatWindow, i int, r remoteAgentRow) {
			cw.cfg.AGUIAgents[i] = aguiConnectionFromRow(r)
		},
		appendRow: func(cw *ChatWindow, r remoteAgentRow) {
			cw.cfg.AGUIAgents = append(cw.cfg.AGUIAgents, aguiConnectionFromRow(r))
		},
		removeRow: func(cw *ChatWindow, i int) {
			cw.cfg.AGUIAgents = append(cw.cfg.AGUIAgents[:i], cw.cfg.AGUIAgents[i+1:]...)
		},
		onTest: func(cw *ChatWindow) { cw.testAGUIConn() },
	}
}

func aguiRowOf(a config.AGUIConnection) remoteAgentRow {
	return remoteAgentRow{
		Name: a.Name, URL: a.URL, Description: a.Description, APIKey: a.APIKey,
		Headers: a.Headers, Icon: a.Icon, AvatarSeed: a.AvatarSeed,
		Disabled: a.Disabled, Source: a.Source,
	}
}

func aguiConnectionFromRow(r remoteAgentRow) config.AGUIConnection {
	return config.AGUIConnection{
		Name: r.Name, URL: r.URL, Description: r.Description, APIKey: r.APIKey,
		Headers: r.Headers, Icon: r.Icon, AvatarSeed: r.AvatarSeed,
		Disabled: r.Disabled, Source: r.Source,
	}
}

// aguiTab configures the remote agents spoken to over the AG-UI protocol,
// using the same card layout as the A2A tab.
func (cw *ChatWindow) aguiTab(c *mgo.Context) {
	cw.remoteAgentTab(c, aguiSettingsKind())
}

func (cw *ChatWindow) addNewAGUI() { cw.remoteAddNew(aguiSettingsKind()) }

func (cw *ChatWindow) loadAGUIForm(i int) { cw.remoteLoadForm(aguiSettingsKind(), i) }

func (cw *ChatWindow) clearAGUIForm() { cw.remoteClearForm(aguiSettingsKind()) }

func (cw *ChatWindow) aguiConnFromForm(f *aguiForm) config.AGUIConnection {
	return aguiConnectionFromRow(remoteRowFromForm(f))
}

func (cw *ChatWindow) saveAGUI() { cw.remoteSave(aguiSettingsKind()) }

func (cw *ChatWindow) deleteAGUI() { cw.remoteDelete(aguiSettingsKind()) }

// testAGUIConn pings the run endpoint, reporting whether the service is
// reachable. It runs off the UI thread so a slow server cannot freeze
// settings.
func (cw *ChatWindow) testAGUIConn() {
	f := &cw.settings.agui
	if strings.TrimSpace(f.url) == "" {
		cw.fail("请先填写运行端点 URL")
		return
	}
	conn := cw.aguiConnFromForm(f)
	editing := f.editing
	f.testing = true
	f.testNote = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		note := ""
		if cli, err := agui.New(conn); err != nil {
			note = "连接失败：" + err.Error()
		} else if status, err := cli.Ping(ctx); err != nil {
			note = "连接失败：" + err.Error()
		} else {
			note = "服务可达（" + status + "），发送消息即可验证"
		}
		cw.postMain(func() {
			if cw.settings.agui.editing != editing {
				return
			}
			f.testing = false
			f.testNote = note
			cw.invalidate()
		})
	}()
}
