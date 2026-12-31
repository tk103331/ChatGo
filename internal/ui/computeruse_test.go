package ui

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/computeruse"
	"chatgo/internal/config"
	"chatgo/pkg/models"
)

func TestComputerUseScreenshotReturnsImagePart(t *testing.T) {
	cw := testWindow()
	cw.computerUse = &computeruse.Service{Run: func(ctx context.Context, name string, args ...string) (string, error) {
		// screencapture -x -t png <path>
		if len(args) > 0 {
			_ = os.WriteFile(args[len(args)-1], []byte("fakepng"), 0o644)
		}
		return "", nil
	}}
	conv := &models.Conversation{ID: "c1", Workspace: t.TempDir()}
	fn := cw.computerUseEnhancedTool(&builtinToolEnv{}, conv)
	res, err := fn(context.Background(), `{"action":"screenshot"}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Parts) != 2 || res.Parts[1].Type != "image" || res.Parts[1].Image == nil || res.Parts[1].Image.Base64Data == nil {
		t.Fatalf("parts = %+v", res.Parts)
	}
	// Unattended runs are rejected.
	blocked := cw.computerUseEnhancedTool(&builtinToolEnv{unattended: true}, conv)
	if _, err := blocked(context.Background(), `{"action":"click","x":1,"y":2}`); err == nil {
		t.Fatal("unattended computeruse should be rejected")
	}
}

func TestComputerUseBatchMapsGridAndObserves(t *testing.T) {
	cw := testWindow()
	cw.model = "gemini-2.5-pro" // 0..1000 normalized grid
	var calls []string
	cw.computerUse = &computeruse.Service{Run: func(ctx context.Context, name string, args ...string) (string, error) {
		if name == "screencapture" && len(args) > 0 {
			_ = os.WriteFile(args[len(args)-1], []byte("fakepng"), 0o644)
			return "", nil
		}
		calls = append(calls, name+" "+args[len(args)-1])
		return "", nil
	}}
	cw.computerUse.SetLastFrame(computeruse.Frame{
		Width:   1280,
		Height:  720,
		Display: computeruse.Rect{X: 0, Y: 0, W: 1920, H: 1080},
	})
	conv := &models.Conversation{ID: "c2", Workspace: t.TempDir()}
	fn := cw.computerUseEnhancedTool(&builtinToolEnv{}, conv)
	res, err := fn(context.Background(), `{"action":"batch","actions":[{"do":"click","x":500,"y":500},{"do":"type","text":"ok"}]}`)
	if err != nil {
		t.Fatalf("batch failed: %v", err)
	}
	// Batch observes by default -> text summary + observation text + image part.
	if len(res.Parts) < 2 {
		t.Fatalf("expected observation parts after batch, got %+v", res.Parts)
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 commands, got %v", calls)
	}
}

func TestComputerUseHUDVerticalAlignment(t *testing.T) {
	cw := testWindow()
	hud := newComputerUseHUD(cw)
	hud.status = "桌面自动化 · 已激活应用 WeChat"
	tr := mgo.NewTester(hud.view, cuHUDWidth, cuHUDHeight)
	tr.Frame()

	live, ok := tr.Find("LIVE")
	if !ok {
		t.Fatalf("HUD missing LIVE badge; texts=%v", tr.Texts())
	}
	status, ok := tr.Find("桌面自动化 · 已激活应用 WeChat")
	if !ok {
		t.Fatalf("HUD missing status text; texts=%v", tr.Texts())
	}
	stop, ok := tr.Find("停止")
	if !ok {
		t.Fatalf("HUD missing 停止 button; texts=%v", tr.Texts())
	}
	liveCy := live.Y + live.H/2
	statusCy := status.Y + status.H/2
	stopCy := stop.Y + stop.H/2
	if math.Abs(float64(liveCy-statusCy)) > 2 || math.Abs(float64(stopCy-statusCy)) > 2 {
		t.Fatalf("HUD elements misaligned vertically: LIVE cy=%.1f status cy=%.1f stop cy=%.1f", liveCy, statusCy, stopCy)
	}
}

func TestComputerUseStringifiedParamsAndNonFatalParseErrors(t *testing.T) {
	cw := testWindow()
	cw.model = "gemini-2.5-pro"
	var calls []string
	cw.computerUse = &computeruse.Service{Run: func(ctx context.Context, name string, args ...string) (string, error) {
		if name == "screencapture" && len(args) > 0 {
			_ = os.WriteFile(args[len(args)-1], []byte("fakepng"), 0o644)
			return "", nil
		}
		calls = append(calls, name)
		return "", nil
	}}
	cw.computerUse.SetLastFrame(computeruse.Frame{
		Width:   1280,
		Height:  720,
		Display: computeruse.Rect{X: 0, Y: 0, W: 1920, H: 1080},
	})
	conv := &models.Conversation{ID: "c-flex", Workspace: t.TempDir()}
	fn := cw.computerUseEnhancedTool(&builtinToolEnv{}, conv)

	// Reproduces the exact model failure: stringified "seconds", "x", "y", "observe".
	res, err := fn(context.Background(), `{"action":"batch","actions":[{"do":"click","x":"500","y":"500"},{"do":"wait","seconds":"0.05"}],"observe":"false"}`)
	if err != nil {
		t.Fatalf("stringified batch params should succeed: %v", err)
	}
	if len(res.Parts) == 0 || len(calls) != 1 {
		t.Fatalf("unexpected result: parts=%+v calls=%v", res.Parts, calls)
	}

	// Truly malformed JSON returns a recoverable tool text error instead of
	// aborting the Eino ReAct stream.
	badRes, err := fn(context.Background(), `{"action":"batch","actions":[{"do":"wait","seconds":"not-a-number"}]}`)
	if err != nil {
		t.Fatalf("parse error should be returned as tool text, not stream-fatal error: %v", err)
	}
	if len(badRes.Parts) == 0 || badRes.Parts[0].Text == "" {
		t.Fatalf("expected helpful error text, got %+v", badRes)
	}

	// Unknown action also returns recoverable tool text.
	unkRes, err := fn(context.Background(), `{"action":"teleport"}`)
	if err != nil {
		t.Fatalf("unknown action should not abort stream: %v", err)
	}
	if len(unkRes.Parts) == 0 || unkRes.Parts[0].Text == "" {
		t.Fatalf("expected unknown action hint, got %+v", unkRes)
	}
}

func TestComputerUseHUDConcurrentLifecycleNoDeadlock(t *testing.T) {
	cw := testWindow()
	hud := cw.computerUseHUD()
	hud.show("step 1", false, true)
	hud.setScreenshotHidden(true)
	hud.setScreenshotHidden(false)
	hud.hide()
	hud.destroy()
	// Calls after destroy must be safe no-ops.
	hud.show("after destroy", true, false)
	hud.hide()
}

func TestComputerUseMultiDisplayWorkflowAndStepLimits(t *testing.T) {
	cw := testWindow()
	cw.model = "gemini-2.5-pro"
	cw.cfg.ComputerUse.MaxBatchSteps = 48
	cw.cfg.ComputerUse.MaxPerMinute = 180
	cw.cfg.BuiltinTools = []config.BuiltinTool{
		{Name: "computeruse", Type: "computeruse", Enabled: true},
	}

	if d := cw.toolApprovalDecision("computeruse", `{"action":"displays"}`); d != "allow" {
		t.Fatalf("displays approval decision = %q, want allow", d)
	}

	displays := []computeruse.Display{
		{ID: 1, Main: true, Name: "Main", Rect: computeruse.Rect{X: 0, Y: 0, W: 1600, H: 900}},
		{ID: 2, Main: false, Name: "External", Rect: computeruse.Rect{X: 1600, Y: 0, W: 2000, H: 1000}},
	}
	var shotArgs [][]string
	cw.computerUse = &computeruse.Service{
		DisplaysFn: func() []computeruse.Display { return displays },
		Run: func(ctx context.Context, name string, args ...string) (string, error) {
			if name == "screencapture" || name == "powershell" || name == "gnome-screenshot" || name == "scrot" || name == "import" {
				shotArgs = append(shotArgs, append([]string{name}, args...))
				outPath := args[len(args)-1]
				f, err := os.Create(outPath)
				if err != nil {
					return "", err
				}
				img := image.NewRGBA(image.Rect(0, 0, 320, 180))
				img.SetRGBA(10, 10, color.RGBA{10, 20, 30, 255})
				_ = png.Encode(f, img)
				_ = f.Close()
			}
			return "", nil
		},
	}

	// Verify service picks up configured limits.
	svc := cw.computerUseService()
	if svc.MaxBatchSteps != 48 || svc.MaxPerMinute != 180 {
		t.Fatalf("limits not synced from config: batch=%d perMin=%d", svc.MaxBatchSteps, svc.MaxPerMinute)
	}

	conv := &models.Conversation{ID: "c-multi", Workspace: t.TempDir()}
	fn := cw.computerUseEnhancedTool(&builtinToolEnv{}, conv)

	// 1. displays action lists both monitors.
	dRes, err := fn(context.Background(), `{"action":"displays"}`)
	if err != nil || len(dRes.Parts) == 0 || !strings.Contains(dRes.Parts[0].Text, "External") {
		t.Fatalf("displays result = %+v, err=%v", dRes, err)
	}

	// 2. screenshot display 2 records Display 2 frame and lists available displays.
	sRes, err := fn(context.Background(), `{"action":"screenshot","display":2}`)
	if err != nil || len(sRes.Parts) != 2 {
		t.Fatalf("screenshot(2) = %+v, err=%v", sRes, err)
	}
	if !strings.Contains(sRes.Parts[0].Text, "屏幕 #2") || !strings.Contains(sRes.Parts[0].Text, "可用屏幕") {
		t.Fatalf("screenshot(2) caption missing multi-display info: %s", sRes.Parts[0].Text)
	}
	if lf := svc.LastFrame(); lf.DisplayIndex != 2 || lf.Display.X != 1600 {
		t.Fatalf("LastFrame after display 2 screenshot = %+v", lf)
	}

	// 3. batch without explicit display clicks on Display 2 and observes Display 2 (not snapping back to main).
	bRes, err := fn(context.Background(), `{"action":"batch","actions":[{"do":"click","x":500,"y":500}]}`)
	if err != nil || len(bRes.Parts) < 2 {
		t.Fatalf("batch on display 2 failed: %+v, err=%v", bRes, err)
	}
	if !strings.Contains(bRes.Parts[0].Text, "(2600, 500)") {
		t.Fatalf("expected click mapped to Display 2 center (2600, 500), got: %s", bRes.Parts[0].Text)
	}
	if lf := svc.LastFrame(); lf.DisplayIndex != 2 {
		t.Fatalf("observe screenshot should stay on display 2, got %+v", lf)
	}
}
