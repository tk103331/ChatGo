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
