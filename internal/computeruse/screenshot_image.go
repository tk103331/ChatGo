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
	if maxDim <= 0 {
		maxDim = 1600
	}
	if maxBytes <= 0 {
		maxBytes = 3 << 20
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	ext := strings.ToLower(path)
	if len(raw) <= maxBytes && !strings.HasSuffix(ext, ".jpg") && !strings.HasSuffix(ext, ".jpeg") {
		// Need dimensions to know if scaling is required; decode lazily.
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil && cfg.Width <= maxDim && cfg.Height <= maxDim {
			return raw, "image/png", nil
		}
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		// Not decodable: return the original if it is within the byte cap.
		if len(raw) <= maxBytes {
			mime := "image/png"
			if strings.HasSuffix(ext, ".jpg") || strings.HasSuffix(ext, ".jpeg") {
				mime = "image/jpeg"
			}
			return raw, mime, nil
		}
		return nil, "", errors.New("无法解码截图")
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxDim || h > maxDim {
		scale := float64(maxDim) / float64(max(w, h))
		nw, nh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
		img = dst
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, "", err
	}
	if buf.Len() <= maxBytes {
		return buf.Bytes(), "image/png", nil
	}
	buf.Reset()
	quality := 80
	for quality >= 40 {
		buf.Reset()
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", err
		}
		if buf.Len() <= maxBytes {
			return buf.Bytes(), "image/jpeg", nil
		}
		quality -= 10
	}
	return nil, "", errors.New("截图压缩后仍超过大小限制")
}
