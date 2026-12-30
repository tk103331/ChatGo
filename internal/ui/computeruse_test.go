package ui

import (
	"context"
	"math"
	"os"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/computeruse"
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
