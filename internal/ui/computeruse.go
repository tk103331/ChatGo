package ui

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cloudwego/eino/schema"

	"chatgo/internal/computeruse"
	"chatgo/pkg/models"
)

func (cw *ChatWindow) computerUseService() *computeruse.Service {
	if cw.computerUse == nil {
		cw.computerUse = &computeruse.Service{}
	}
	return cw.computerUse
}

type computerUseInput struct {
	Action string `json:"action"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	X2     int    `json:"x2"`
	Y2     int    `json:"y2"`
	Delta  int    `json:"delta"`
	Text   string `json:"text"`
	Key    string `json:"key"`
	App    string `json:"app"`
}

// computerUseEnhancedTool returns the multimodal implementation: screenshot
// results include the PNG as an image part so a vision model can actually see
// the screen.
func (cw *ChatWindow) computerUseEnhancedTool(env *builtinToolEnv, conv ...*models.Conversation) func(context.Context, string) (*schema.ToolResult, error) {
	var convPtr *models.Conversation
	if len(conv) > 0 {
		convPtr = conv[0]
	}
	return func(ctx context.Context, args string) (*schema.ToolResult, error) {
		if env != nil && (env.unattended || env.channel != nil) {
			return nil, fmt.Errorf("无人值守任务不允许使用桌面自动化（computeruse）")
		}
		var in computerUseInput
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return nil, fmt.Errorf("参数解析失败: %w", err)
		}
		svc := cw.computerUseService()
		switch strings.ToLower(strings.TrimSpace(in.Action)) {
		case "status":
			out, _ := json.MarshalIndent(svc.Info(), "", "  ")
			return textToolResult(string(out)), nil
		case "request_permissions":
			out, _ := json.MarshalIndent(svc.RequestPermissions(), "", "  ")
			return textToolResult(string(out)), nil
		case "ax_snapshot":
			text, err := svc.AXSnapshot(ctx)
			if err != nil {
				return nil, err
			}
			return textToolResult(text), nil
		case "stop":
			if err := svc.Stop(); err != nil {
				return nil, err
			}
			return textToolResult("Computer Use 已紧急停止；调用 resume 或到设置页恢复"), nil
		case "resume":
			if err := svc.Resume(); err != nil {
				return nil, err
			}
			return textToolResult("Computer Use 已恢复可用"), nil
		case "activate":
			if err := svc.Activate(ctx, in.App); err != nil {
				return nil, err
			}
			return textToolResult("已激活应用 " + in.App), nil
		case "active_window":
			info, err := svc.ActiveWindow(ctx)
			if err != nil {
				return nil, err
			}
			out, _ := json.Marshal(info)
			return textToolResult(string(out)), nil
		case "screenshot":
			dir := ""
			if convPtr != nil && convPtr.Workspace != "" {
				dir = filepath.Join(convPtr.Workspace, ".chatgo-screenshots")
			}
			path, err := svc.Screenshot(ctx, dir)
			if err != nil {
				return nil, err
			}
			data, mime, err := computeruse.PrepareScreenshot(path, 1600, 3<<20)
			if err != nil {
				return textToolResult(fmt.Sprintf("截图已保存：%s（%v，未回传为图片）", path, err)), nil
			}
			b64 := base64.StdEncoding.EncodeToString(data)
			return &schema.ToolResult{Parts: []schema.ToolOutputPart{
				{Type: schema.ToolPartTypeText, Text: "截图已捕获（" + path + "），以下为当前屏幕："},
				{Type: schema.ToolPartTypeImage, Image: &schema.ToolOutputImage{
					MessagePartCommon: schema.MessagePartCommon{Base64Data: &b64, MIMEType: mime},
				}},
			}}, nil
		case "click":
			if err := svc.Click(ctx, in.X, in.Y); err != nil {
				return nil, err
			}
			return textToolResult(fmt.Sprintf("已点击 (%d, %d)", in.X, in.Y)), nil
		case "rightclick":
			if err := svc.RightClick(ctx, in.X, in.Y); err != nil {
				return nil, err
			}
			return textToolResult(fmt.Sprintf("已右键点击 (%d, %d)", in.X, in.Y)), nil
		case "doubleclick":
			if err := svc.DoubleClick(ctx, in.X, in.Y); err != nil {
				return nil, err
			}
			return textToolResult(fmt.Sprintf("已双击 (%d, %d)", in.X, in.Y)), nil
		case "move":
			if err := svc.Move(ctx, in.X, in.Y); err != nil {
				return nil, err
			}
			return textToolResult(fmt.Sprintf("已移动到 (%d, %d)", in.X, in.Y)), nil
		case "drag":
			if err := svc.Drag(ctx, in.X, in.Y, in.X2, in.Y2); err != nil {
				return nil, err
			}
			return textToolResult(fmt.Sprintf("已从 (%d, %d) 拖拽到 (%d, %d)", in.X, in.Y, in.X2, in.Y2)), nil
		case "scroll":
			if err := svc.Scroll(ctx, in.Delta); err != nil {
				return nil, err
			}
			return textToolResult(fmt.Sprintf("已滚动 %d", in.Delta)), nil
		case "type":
			if err := svc.Type(ctx, in.Text); err != nil {
				return nil, err
			}
			return textToolResult("已输入文本"), nil
		case "key":
			if err := svc.Key(ctx, in.Key); err != nil {
				return nil, err
			}
			return textToolResult("已发送按键 " + in.Key), nil
		default:
			return nil, fmt.Errorf("未知 action %q（应为 status/request_permissions/stop/resume/screenshot/active_window/activate/ax_snapshot/click/rightclick/doubleclick/move/drag/scroll/type/key）", in.Action)
		}
	}
}

// computerUseTool is the text-only wrapper used by non-enhanced paths.
func (cw *ChatWindow) computerUseTool(env *builtinToolEnv, conv ...*models.Conversation) func(context.Context, string) (string, error) {
	enh := cw.computerUseEnhancedTool(env, conv...)
	return func(ctx context.Context, args string) (string, error) {
		res, err := enh(ctx, args)
		if err != nil {
			return "", err
		}
		text, _ := summarizeToolResultParts(res)
		return text, nil
	}
}
