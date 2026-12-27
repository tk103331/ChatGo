package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"chatgo/internal/computeruse"
	"chatgo/pkg/models"
)

func (cw *ChatWindow) computerUseService() *computeruse.Service {
	if cw.computerUse == nil {
		cw.computerUse = &computeruse.Service{}
	}
	return cw.computerUse
}

// computerUseTool is the builtin `computeruse` tool. Every call goes through
// the normal approval layer; screenshot files are saved under the
// conversation workspace (or a temp directory without one).
func (cw *ChatWindow) computerUseTool(conv ...*models.Conversation) func(context.Context, string) (string, error) {
	var convPtr *models.Conversation
	if len(conv) > 0 {
		convPtr = conv[0]
	}
	return func(ctx context.Context, args string) (string, error) {
		var in struct {
			Action string `json:"action"`
			X      int    `json:"x"`
			Y      int    `json:"y"`
			Text   string `json:"text"`
			Key    string `json:"key"`
		}
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return "", fmt.Errorf("参数解析失败: %w", err)
		}
		svc := cw.computerUseService()
		switch strings.ToLower(strings.TrimSpace(in.Action)) {
		case "status":
			out, _ := json.MarshalIndent(svc.Info(), "", "  ")
			return string(out), nil
		case "screenshot":
			dir := ""
			if convPtr != nil && convPtr.Workspace != "" {
				dir = filepath.Join(convPtr.Workspace, ".chatgo-screenshots")
			}
			path, err := svc.Screenshot(ctx, dir)
			if err != nil {
				return "", err
			}
			return "截图已保存：" + path, nil
		case "click":
			if err := svc.Click(ctx, in.X, in.Y); err != nil {
				return "", err
			}
			return fmt.Sprintf("已点击 (%d, %d)", in.X, in.Y), nil
		case "move":
			if err := svc.Move(ctx, in.X, in.Y); err != nil {
				return "", err
			}
			return fmt.Sprintf("已移动到 (%d, %d)", in.X, in.Y), nil
		case "type":
			if err := svc.Type(ctx, in.Text); err != nil {
				return "", err
			}
			return "已输入文本", nil
		case "key":
			if err := svc.Key(ctx, in.Key); err != nil {
				return "", err
			}
			return "已发送按键 " + in.Key, nil
		default:
			return "", fmt.Errorf("未知 action %q（应为 status/screenshot/click/move/type/key）", in.Action)
		}
	}
}
