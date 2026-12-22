package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"chatgo/internal/agui"
	"chatgo/internal/config"
	"chatgo/pkg/models"
)

// findAGUIConn looks up the remote service a conversation's "agui:Name"
// names.
func (cw *ChatWindow) findAGUIConn(name string) (config.AGUIConnection, bool) {
	for _, a := range cw.cfg.AGUIAgents {
		if a.Name == name {
			return a, !a.Disabled
		}
	}
	return config.AGUIConnection{}, false
}

// runAGUIChat runs one turn against a remote AG-UI service. Text streams into
// the reply placeholder and the thread id is kept for the next turn.
func (cw *ChatWindow) runAGUIChat(ctx context.Context, conv *models.Conversation, connName, replyID, text string) {
	conn, ok := cw.findAGUIConn(connName)
	if !ok {
		cw.finishAGUITurn(conv, replyID, nil, fmt.Errorf("未找到可用的 AG-UI 连接：%s", connName))
		return
	}
	cli, err := agui.New(conn)
	if err != nil {
		cw.finishAGUITurn(conv, replyID, nil, err)
		return
	}
	res, err := cli.Chat(ctx, agui.ChatRequest{
		ThreadID:       conv.AGUIThreadID,
		Text:           text,
		ForwardedProps: cw.takeA2UIForward(conv.ID),
		OnA2UI: func(raw json.RawMessage) {
			cw.postMain(func() {
				m := cw.activeReply(replyID)
				if m == nil {
					return
				}
				m.A2UI = append(m.A2UI, raw)
				cw.syncLocalRun(conv)
				cw.invalidate()
			})
		},
	}, func(chunk string) {
		cw.postMain(func() {
			m := cw.activeReply(replyID)
			if m == nil {
				return
			}
			m.Content += chunk
			appendSegmentText(m, "text", chunk)
			cw.syncLocalRun(conv)
			cw.invalidate()
		})
	})
	cw.finishAGUITurn(conv, replyID, &res, err)
}

// finishAGUITurn persists the reply and the thread the next turn continues.
func (cw *ChatWindow) finishAGUITurn(conv *models.Conversation, replyID string, res *agui.Result, err error) {
	cw.postMain(func() {
		m := cw.activeReply(replyID)
		if m == nil {
			return
		}
		if res != nil {
			if res.ThreadID != "" {
				conv.AGUIThreadID = res.ThreadID
			}
			if strings.TrimSpace(m.Content) == "" && strings.TrimSpace(res.Text) != "" {
				m.Content = res.Text
				appendSegmentText(m, "text", res.Text)
			}
		}
		cw.finishReply(conv, m, err, false)
	})
}
