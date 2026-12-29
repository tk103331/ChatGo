package ui

import (
	"context"
	"os"
	"testing"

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
