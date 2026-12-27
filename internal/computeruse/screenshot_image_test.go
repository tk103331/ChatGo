package computeruse

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestPrepareScreenshotDownscales(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 400; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/shot.png"
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	data, mime, err := PrepareScreenshot(path, 100, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if mime != "image/png" && mime != "image/jpeg" {
		t.Fatalf("mime = %s", mime)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width > 100 || cfg.Height > 100 {
		t.Fatalf("not downscaled: %dx%d", cfg.Width, cfg.Height)
	}
}
