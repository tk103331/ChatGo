package computeruse

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"strings"

	"golang.org/x/image/draw"
	_ "image/gif"
)

// PrepareScreenshot loads a screenshot and prepares it for a vision model:
// oversized dimensions are downscaled and a large PNG is re-encoded as JPEG
// so the tool result stays under maxBytes. It returns the encoded bytes and
// MIME type.
func PrepareScreenshot(path string, maxDim, maxBytes int) ([]byte, string, error) {
	data, mime, _, _, err := PrepareScreenshotWithSize(path, maxDim, maxBytes)
	return data, mime, err
}

// PrepareScreenshotWithSize loads and prepares a screenshot like
// PrepareScreenshot, also returning the encoded image's pixel width and height
// so callers can build an accurate Frame for coordinate mapping.
func PrepareScreenshotWithSize(path string, maxDim, maxBytes int) ([]byte, string, int, int, error) {
	if maxDim <= 0 {
		maxDim = 1280
	}
	if maxBytes <= 0 {
		maxBytes = 3 << 20
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", 0, 0, err
	}
	ext := strings.ToLower(path)
	if len(raw) <= maxBytes && !strings.HasSuffix(ext, ".jpg") && !strings.HasSuffix(ext, ".jpeg") {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil && cfg.Width <= maxDim && cfg.Height <= maxDim {
			return raw, "image/png", cfg.Width, cfg.Height, nil
		}
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		if len(raw) <= maxBytes {
			mime := "image/png"
			if strings.HasSuffix(ext, ".jpg") || strings.HasSuffix(ext, ".jpeg") {
				mime = "image/jpeg"
			}
			return raw, mime, 0, 0, nil
		}
		return nil, "", 0, 0, errors.New("无法解码截图")
	}
	return EncodeImageForModel(img, maxDim, maxBytes)
}

// EncodeImageForModel downscales img to fit within maxDim and encodes it under
// maxBytes (preferring JPEG for desktop screenshots when PNG is larger),
// returning the encoded bytes, MIME type, and final pixel dimensions.
func EncodeImageForModel(img image.Image, maxDim, maxBytes int) ([]byte, string, int, int, error) {
	if maxDim <= 0 {
		maxDim = 1280
	}
	if maxBytes <= 0 {
		maxBytes = 3 << 20
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxDim || h > maxDim {
		scale := float64(maxDim) / float64(max(w, h))
		nw, nh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
		img = dst
		w, h = nw, nh
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, "", 0, 0, err
	}
	if buf.Len() <= maxBytes && buf.Len() <= 512<<10 {
		return buf.Bytes(), "image/png", w, h, nil
	}
	for quality := 82; quality >= 40; quality -= 10 {
		buf.Reset()
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", 0, 0, err
		}
		if buf.Len() <= maxBytes {
			return buf.Bytes(), "image/jpeg", w, h, nil
		}
	}
	return nil, "", 0, 0, errors.New("截图压缩后仍超过大小限制")
}
