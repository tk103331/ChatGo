package ui

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/egoist/mygo"

	"chatgo/internal/computeruse"
	"chatgo/pkg/models"
)

func (cw *ChatWindow) computerUseService() *computeruse.Service {
	cw.cuMu.Lock()
	defer cw.cuMu.Unlock()
	if cw.computerUse == nil {
		svc := &computeruse.Service{
			OnMain: func(fn func()) {
				onMain(cw, func() struct{} {
					fn()
					return struct{}{}
				})
			},
			DisplayLabels: func() map[uint32]string {
				if !cw.hasUI() {
					return nil
				}
				return onMain(cw, func() map[uint32]string {
					ds := mygo.Screen.Displays()
					if len(ds) == 0 {
						return nil
					}
					labels := make(map[uint32]string, len(ds))
					for _, d := range ds {
						if d.ID > 0 && strings.TrimSpace(d.Label) != "" {
							labels[uint32(d.ID)] = strings.TrimSpace(d.Label)
						}
					}
					return labels
				})
			},
		}
		svc.Takeover = &computeruse.TakeoverTracker{
			OnEmergencyStop: func() {
				cw.emergencyStopComputerUse()
			},
		}
		cw.computerUse = svc
	}
	if cw.cfg != nil {
		cw.computerUse.MaxBatchSteps = cw.cfg.ComputerUse.EffectiveMaxBatchSteps()
		cw.computerUse.MaxPerMinute = cw.cfg.ComputerUse.EffectiveMaxPerMinute()
	}
	return cw.computerUse
}

type computerUseInput struct {
	Action  string                    `json:"action"`
	Actions []computeruse.BatchAction `json:"actions,omitempty"`
	Display string                    `json:"display,omitempty"`
	X       *float64                  `json:"x,omitempty"`
	Y       *float64                  `json:"y,omitempty"`
	X2      *float64                  `json:"x2,omitempty"`
	Y2      *float64                  `json:"y2,omitempty"`
	DX      int                       `json:"dx,omitempty"`
	DY      int                       `json:"dy,omitempty"`
	Delta   int                       `json:"delta,omitempty"`
	Text    string                    `json:"text,omitempty"`
	Key     string                    `json:"key,omitempty"`
	App     string                    `json:"app,omitempty"`
	Seconds *float64                  `json:"seconds,omitempty"`
	Observe *bool                     `json:"observe,omitempty"`
}

func (in *computerUseInput) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	var err error
	in.Action = computeruse.ParseFlexString(raw["action"])
	in.Display = computeruse.ParseFlexString(raw["display"])
	if in.Display == "" {
		in.Display = computeruse.ParseFlexString(raw["screen"])
	}
	if in.Display == "" {
		in.Display = computeruse.ParseFlexString(raw["monitor"])
	}
	if acts := raw["actions"]; len(acts) > 0 && string(acts) != "null" {
		if err := json.Unmarshal(acts, &in.Actions); err != nil {
			return fmt.Errorf("actions: %w", err)
		}
	}
	if in.X, err = computeruse.ParseFlexFloatPtr(raw["x"]); err != nil {
		return fmt.Errorf("x: %w", err)
	}
	if in.Y, err = computeruse.ParseFlexFloatPtr(raw["y"]); err != nil {
		return fmt.Errorf("y: %w", err)
	}
	if in.X2, err = computeruse.ParseFlexFloatPtr(raw["x2"]); err != nil {
		return fmt.Errorf("x2: %w", err)
	}
	if in.Y2, err = computeruse.ParseFlexFloatPtr(raw["y2"]); err != nil {
		return fmt.Errorf("y2: %w", err)
	}
	if in.DX, err = computeruse.ParseFlexInt(raw["dx"]); err != nil {
		return fmt.Errorf("dx: %w", err)
	}
	if in.DY, err = computeruse.ParseFlexInt(raw["dy"]); err != nil {
		return fmt.Errorf("dy: %w", err)
	}
	if in.Delta, err = computeruse.ParseFlexInt(raw["delta"]); err != nil {
		return fmt.Errorf("delta: %w", err)
	}
	in.Text = computeruse.ParseFlexString(raw["text"])
	in.Key = computeruse.ParseFlexString(raw["key"])
	if in.Key == "" {
		in.Key = computeruse.ParseFlexString(raw["keys"])
	}
	in.App = computeruse.ParseFlexString(raw["app"])
	secRaw := raw["seconds"]
	if len(secRaw) == 0 {
		secRaw = raw["duration"]
	}
	if len(secRaw) == 0 {
		secRaw = raw["delay"]
	}
	if in.Seconds, err = computeruse.ParseFlexFloatPtr(secRaw); err != nil {
		return fmt.Errorf("seconds: %w", err)
	}
	if in.Observe, err = computeruse.ParseFlexBoolPtr(raw["observe"]); err != nil {
		return fmt.Errorf("observe: %w", err)
	}
	return nil
}

func (cw *ChatWindow) computerUseModel(conv *models.Conversation) (provider, model string) {
	provider, model = cw.provider, cw.model
	if conv != nil {
		if p := turnProvider(conv); p != "" {
			provider = p
		}
		if m := turnModel(conv); m != "" {
			model = m
		}
	}
	return provider, model
}

// computerUseEnhancedTool returns the multimodal implementation: screenshot
// results include the downscaled image part and exact coordinate system hints
// so vision models can point accurately, and supports batch execution with
// screen stillness waiting and user-first takeover yielding.
func (cw *ChatWindow) computerUseEnhancedTool(env *builtinToolEnv, conv ...*models.Conversation) func(context.Context, string) (*schema.ToolResult, error) {
	var convPtr *models.Conversation
	if len(conv) > 0 {
		convPtr = conv[0]
	}
	return func(ctx context.Context, args string) (res *schema.ToolResult, retErr error) {
		defer func() {
			if r := recover(); r != nil {
				res = textToolResult(fmt.Sprintf("桌面自动化内部异常（已捕获并避免退出）：%v", r))
				retErr = nil
			}
		}()
		if env != nil && (env.unattended || env.channel != nil) {
			return nil, fmt.Errorf("无人值守任务不允许使用桌面自动化（computeruse）")
		}
		var in computerUseInput
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return textToolResult(fmt.Sprintf("参数解析失败：%v。请使用合法 JSON，数值字段（x/y/seconds/count/delta/pages）请传数字类型。", err)), nil
		}
		svc := cw.computerUseService()
		action := strings.ToLower(strings.TrimSpace(in.Action))
		if action == "" && len(in.Actions) > 0 {
			action = "batch"
		}

		// Start listening for user mouse/keyboard takeover on interactive runs.
		switch action {
		case "batch", "click", "rightclick", "doubleclick", "move", "drag", "scroll", "type", "key", "hold", "release", "activate":
			svc.StartTakeoverMonitor()
		}

		_, model := cw.computerUseModel(convPtr)
		grid := computeruse.GridOf(model)
		frame := svc.LastFrame()
		if strings.TrimSpace(in.Display) != "" && action != "screenshot" && action != "displays" && action != "status" {
			resolved, err := svc.FrameForDisplay(ctx, in.Display, frame)
			if err != nil {
				return textToolResult("参数错误：" + err.Error()), nil
			}
			frame = resolved
		}

		mapPoint := func(x, y *float64) (int, int, error) {
			if x == nil || y == nil {
				return 0, 0, fmt.Errorf("缺少坐标 x 或 y")
			}
			gx, gy, err := frame.MapModelPoint(*x, *y, grid)
			if err != nil {
				return 0, 0, err
			}
			return int(math.Round(gx)), int(math.Round(gy)), nil
		}

		hud := cw.computerUseHUD()
		if frame.Valid() {
			hud.setTargetRect(frame.Display)
		}
		observeRequested := in.Observe != nil && *in.Observe
		observeDisplay := strings.TrimSpace(in.Display)
		if observeDisplay == "" {
			observeDisplay = frame.TargetSelector()
		}

		done := func(text string, wantObserve bool, settle bool) (*schema.ToolResult, error) {
			parts := []schema.ToolOutputPart{{Type: schema.ToolPartTypeText, Text: text}}
			if wantObserve && action != "screenshot" && action != "status" && action != "displays" && action != "windows" && action != "active_window" {
				obs, err := cw.computerUseScreenshotParts(ctx, svc, convPtr, "操作后屏幕", observeDisplay, settle)
				if err == nil {
					parts = append(parts, obs...)
				}
			}
			hud.show("桌面自动化 · "+text, false, true)
			return &schema.ToolResult{Parts: parts}, nil
		}

		failHUD := func(err error) (*schema.ToolResult, error) {
			if errors.Is(err, computeruse.ErrUserTakeover) {
				hud.show("用户接管中，桌面自动化已让权", true, true)
			} else if err != nil {
				hud.show("桌面自动化中断："+err.Error(), true, true)
			}
			return nil, err
		}

		switch action {
		case "status":
			out, _ := json.MarshalIndent(svc.Info(), "", "  ")
			return textToolResult(string(out)), nil
		case "displays":
			ds := svc.Displays()
			payload := map[string]any{
				"count":    len(ds),
				"displays": ds,
				"summary":  computeruse.FormatDisplaysSummary(ds),
			}
			if u, ok := computeruse.UnionRect(ds); ok {
				payload["union_rect"] = u
			}
			if cd, ok := svc.CursorDisplay(); ok {
				payload["cursor_display"] = cd.Index
			}
			if lf := svc.LastFrame(); lf.Valid() {
				if lf.AllDisplays {
					payload["current_frame_display"] = "all"
				} else if lf.DisplayIndex > 0 {
					payload["current_frame_display"] = lf.DisplayIndex
				}
			}
			out, _ := json.MarshalIndent(payload, "", "  ")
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
			hud.hide()
			return textToolResult("Computer Use 已紧急停止；调用 resume 或到设置页恢复"), nil
		case "resume":
			if err := svc.Resume(); err != nil {
				return nil, err
			}
			return textToolResult("Computer Use 已恢复可用"), nil
		case "letgo":
			if err := svc.LetGo(); err != nil {
				return nil, err
			}
			return textToolResult("已释放所有按住的键盘按键与鼠标按键"), nil
		case "batch":
			hud.show(fmt.Sprintf("桌面自动化 · 正在批量执行 %d 步操作…", len(in.Actions)), false, false)
			res, err := svc.ExecuteBatch(ctx, in.Actions, frame, grid)
			summary, _ := json.Marshal(res)
			if err != nil {
				// Return partial progress + error to the model so it knows which step failed.
				msg := fmt.Sprintf("批量动作在第 %d/%d 步停止：%v\n执行记录：%s", res.Completed+1, res.Total, err, string(summary))
				if errors.Is(err, computeruse.ErrUserTakeover) {
					hud.show("用户接管中，批量操作已让权暂停", true, true)
				} else {
					hud.show(fmt.Sprintf("批量操作在第 %d 步失败", res.Completed+1), true, true)
				}
				return textToolResult(msg), nil
			}
			// Batch actions observe by default unless explicitly disabled via observe:false.
			wantObs := in.Observe == nil || *in.Observe
			return done(fmt.Sprintf("已完成 %d/%d 步批量操作：%s", res.Completed, res.Total, string(summary)), wantObs, true)
		case "activate":
			hud.show("桌面自动化 · 切换应用 "+in.App, false, false)
			if err := svc.Activate(ctx, in.App); err != nil {
				return failHUD(err)
			}
			return done("已激活应用 "+in.App, observeRequested, true)
		case "windows":
			list, err := svc.Windows(ctx)
			if err != nil {
				return nil, err
			}
			var b strings.Builder
			for _, w := range list {
				b.WriteString(w.App)
				if w.Title != "" {
					b.WriteString(" — " + w.Title)
				}
				if w.Display > 0 {
					fmt.Fprintf(&b, " [屏幕 #%d]", w.Display)
				}
				b.WriteString("\n")
			}
			if b.Len() == 0 {
				return textToolResult("(没有可见窗口)"), nil
			}
			return textToolResult(strings.TrimSpace(b.String())), nil
		case "active_window":
			info, err := svc.ActiveWindow(ctx)
			if err != nil {
				return nil, err
			}
			out, _ := json.Marshal(info)
			return textToolResult(string(out)), nil
		case "screenshot":
			parts, err := cw.computerUseScreenshotParts(ctx, svc, convPtr, "截图已捕获", in.Display, false)
			if err != nil {
				return textToolResult("截图失败：" + err.Error()), nil
			}
			return &schema.ToolResult{Parts: parts}, nil
		case "click":
			x, y, err := mapPoint(in.X, in.Y)
			if err != nil {
				return textToolResult("参数错误：" + err.Error()), nil
			}
			hud.show(fmt.Sprintf("桌面自动化 · 点击 (%d, %d)", x, y), false, false)
			if err := svc.Click(ctx, x, y); err != nil {
				return failHUD(err)
			}
			return done(fmt.Sprintf("已点击 (%d, %d)", x, y), observeRequested, true)
		case "rightclick":
			x, y, err := mapPoint(in.X, in.Y)
			if err != nil {
				return textToolResult("参数错误：" + err.Error()), nil
			}
			hud.show(fmt.Sprintf("桌面自动化 · 右键 (%d, %d)", x, y), false, false)
			if err := svc.RightClick(ctx, x, y); err != nil {
				return failHUD(err)
			}
			return done(fmt.Sprintf("已右键点击 (%d, %d)", x, y), observeRequested, true)
		case "doubleclick":
			x, y, err := mapPoint(in.X, in.Y)
			if err != nil {
				return textToolResult("参数错误：" + err.Error()), nil
			}
			hud.show(fmt.Sprintf("桌面自动化 · 双击 (%d, %d)", x, y), false, false)
			if err := svc.DoubleClick(ctx, x, y); err != nil {
				return failHUD(err)
			}
			return done(fmt.Sprintf("已双击 (%d, %d)", x, y), observeRequested, true)
		case "move":
			x, y, err := mapPoint(in.X, in.Y)
			if err != nil {
				return textToolResult("参数错误：" + err.Error()), nil
			}
			hud.show(fmt.Sprintf("桌面自动化 · 移动光标 (%d, %d)", x, y), false, false)
			if err := svc.Move(ctx, x, y); err != nil {
				return failHUD(err)
			}
			return done(fmt.Sprintf("已移动到 (%d, %d)", x, y), observeRequested, false)
		case "drag":
			x1, y1, err := mapPoint(in.X, in.Y)
			if err != nil {
				return textToolResult("参数错误：" + err.Error()), nil
			}
			x2, y2, err := mapPoint(in.X2, in.Y2)
			if err != nil {
				return textToolResult("参数错误：" + err.Error()), nil
			}
			hud.show(fmt.Sprintf("桌面自动化 · 拖拽 (%d,%d)->(%d,%d)", x1, y1, x2, y2), false, false)
			if err := svc.Drag(ctx, x1, y1, x2, y2); err != nil {
				return failHUD(err)
			}
			return done(fmt.Sprintf("已从 (%d, %d) 拖拽到 (%d, %d)", x1, y1, x2, y2), observeRequested, true)
		case "scroll":
			if in.X != nil && in.Y != nil {
				if x, y, err := mapPoint(in.X, in.Y); err == nil {
					_ = svc.Move(ctx, x, y)
				}
			}
			dy := in.Delta
			if in.DY != 0 {
				dy = in.DY
			}
			hud.show(fmt.Sprintf("桌面自动化 · 滚动 (%d, %d)", in.DX, dy), false, false)
			var err error
			if in.DX != 0 {
				err = svc.ScrollXY(ctx, in.DX, dy)
			} else {
				err = svc.Scroll(ctx, dy)
			}
			if err != nil {
				return failHUD(err)
			}
			return done(fmt.Sprintf("已滚动 dx=%d dy=%d", in.DX, dy), observeRequested, true)
		case "type":
			hud.show("桌面自动化 · 输入文本", false, false)
			if err := svc.Type(ctx, in.Text); err != nil {
				return failHUD(err)
			}
			return done("已输入文本", observeRequested, true)
		case "key":
			hud.show("桌面自动化 · 按键 "+in.Key, false, false)
			if err := svc.Key(ctx, in.Key); err != nil {
				return failHUD(err)
			}
			return done("已发送按键 "+in.Key, observeRequested, true)
		case "hold":
			hud.show("桌面自动化 · 按住 "+in.Key, false, false)
			if err := svc.Hold(ctx, in.Key); err != nil {
				return failHUD(err)
			}
			return done("已按住按键 "+in.Key, observeRequested, false)
		case "release":
			hud.show("桌面自动化 · 释放按键", false, false)
			if err := svc.Release(ctx, in.Key); err != nil {
				return failHUD(err)
			}
			if strings.TrimSpace(in.Key) == "" {
				return done("已释放所有按住的按键", observeRequested, false)
			}
			return done("已释放按键 "+in.Key, observeRequested, false)
		case "wait":
			sec := 0.5
			if in.Seconds != nil {
				sec = min(max(*in.Seconds, 0.05), 10)
			}
			t := time.NewTimer(time.Duration(sec * float64(time.Second)))
			select {
			case <-ctx.Done():
				t.Stop()
				return nil, ctx.Err()
			case <-t.C:
			}
			return done(fmt.Sprintf("已等待 %.2fs", sec), observeRequested, false)
		default:
			return textToolResult(fmt.Sprintf("未知 action %q（应为 status/displays/request_permissions/stop/resume/letgo/screenshot/batch/active_window/activate/windows/ax_snapshot/click/rightclick/doubleclick/move/drag/scroll/type/key/hold/release/wait）", in.Action)), nil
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

// computerUseScreenshotParts captures and prepares a screenshot as tool result
// parts. When settle is true it waits until screen updates stabilize (up to
// 1.2s) before capturing, hides the HUD during capture, and records the
// resulting coordinate Frame for accurate subsequent clicks.
func (cw *ChatWindow) computerUseScreenshotParts(ctx context.Context, svc *computeruse.Service, conv *models.Conversation, prefix string, displaySelector string, settle bool) ([]schema.ToolOutputPart, error) {
	dir := ""
	if conv != nil && conv.Workspace != "" {
		dir = filepath.Join(conv.Workspace, ".chatgo-screenshots")
	}
	hud := cw.computerUseHUD()
	hud.setScreenshotHidden(true)
	var shot computeruse.ScreenshotResult
	var err error
	if settle {
		shot, err = svc.ScreenshotSettledForDisplay(ctx, dir, displaySelector, 150*time.Millisecond, 1200*time.Millisecond)
	} else {
		shot, err = svc.ScreenshotForDisplay(ctx, dir, displaySelector)
	}
	hud.setScreenshotHidden(false)
	if err != nil {
		return nil, err
	}
	provider, model := cw.computerUseModel(conv)
	if !cw.modelCapability(provider, model).SupportsVision() {
		return []schema.ToolOutputPart{{Type: schema.ToolPartTypeText, Text: fmt.Sprintf("%s：%s（当前模型不支持图片输入，仅返回路径）", prefix, shot.Path)}}, nil
	}
	maxDim := 1280
	if shot.AllDisplays {
		maxDim = 1600
	}
	data, mime, w, h, err := computeruse.PrepareScreenshotWithSize(shot.Path, maxDim, 3<<20)
	if err != nil {
		return []schema.ToolOutputPart{{Type: schema.ToolPartTypeText, Text: fmt.Sprintf("%s：%s（%v，未回传为图片）", prefix, shot.Path, err)}}, nil
	}

	// Build coordinate mapping Frame using the captured display's logical bounds.
	var frame computeruse.Frame
	if w > 0 && h > 0 {
		rect := shot.Display
		if rect.W <= 0 || rect.H <= 0 {
			if d, ok := svc.MainDisplay(); ok && d.W > 0 && d.H > 0 {
				rect = d.Rect
				if shot.DisplayInfo == nil {
					cp := d
					shot.DisplayInfo = &cp
				}
			}
		}
		if rect.W > 0 && rect.H > 0 {
			frame = computeruse.Frame{
				Width:       w,
				Height:      h,
				Display:     rect,
				AllDisplays: shot.AllDisplays,
			}
			if shot.DisplayInfo != nil && !shot.AllDisplays {
				frame.DisplayIndex = shot.DisplayInfo.Index
				frame.DisplayID = shot.DisplayInfo.ID
				frame.DisplayName = shot.DisplayInfo.Name
			}
			svc.SetLastFrame(frame)
			hud.setTargetRect(frame.Display)
		}
	}

	grid := computeruse.GridOf(model)
	var note strings.Builder
	fmt.Fprintf(&note, "%s（%s）", prefix, shot.Path)
	if desc := frame.Describe(grid); desc != "" {
		note.WriteString("；" + desc)
	}
	if len(shot.Displays) > 1 {
		note.WriteString("；可用屏幕：" + computeruse.FormatDisplaysSummary(shot.Displays) + "（可用 display 参数切换目标屏幕或传 all 截全景）")
	}
	if held := svc.HeldKeys(); len(held) > 0 {
		note.WriteString("；当前按住按键：" + strings.Join(held, ", "))
	}

	b64 := base64.StdEncoding.EncodeToString(data)
	return []schema.ToolOutputPart{
		{Type: schema.ToolPartTypeText, Text: note.String()},
		{Type: schema.ToolPartTypeImage, Image: &schema.ToolOutputImage{
			MessagePartCommon: schema.MessagePartCommon{Base64Data: &b64, MIMEType: mime},
		}},
	}, nil
}
