package computeruse

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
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

// DisplayCapture pairs one display's logical rectangle with its captured image.
type DisplayCapture struct {
	Display Display
	Image   image.Image
}

// StitchDisplays composites multiple individual monitor screenshots onto a
// single canvas aligned to union (in logical desktop coordinates). Mixed-DPI
// displays (e.g. 2x Retina + 1x external) are resampled proportionally so
// Frame.ToDesktop maps any composite pixel back to exact global coordinates.
func StitchDisplays(captures []DisplayCapture, union Rect, maxDim int) (image.Image, error) {
	if len(captures) == 0 || union.W <= 0 || union.H <= 0 {
		return nil, errors.New("无可拼接的屏幕截图")
	}
	if maxDim <= 0 {
		maxDim = 1920
	}
	scale := 1.0
	if longest := max(union.W, union.H); longest > float64(maxDim) {
		scale = float64(maxDim) / longest
	}
	cw := max(1, int(math.Round(union.W*scale)))
	ch := max(1, int(math.Round(union.H*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, cw, ch))
	bg := color.RGBA{18, 18, 22, 255}
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			dst.SetRGBA(x, y, bg)
		}
	}
	drawn := 0
	for _, cap := range captures {
		if cap.Image == nil || cap.Display.W <= 0 || cap.Display.H <= 0 {
			continue
		}
		x0 := int(math.Round((cap.Display.X - union.X) * scale))
		y0 := int(math.Round((cap.Display.Y - union.Y) * scale))
		x1 := int(math.Round((cap.Display.X + cap.Display.W - union.X) * scale))
		y1 := int(math.Round((cap.Display.Y + cap.Display.H - union.Y) * scale))
		if x1 <= x0 {
			x1 = x0 + 1
		}
		if y1 <= y0 {
			y1 = y0 + 1
		}
		target := image.Rect(x0, y0, x1, y1).Intersect(dst.Bounds())
		if target.Empty() {
			continue
		}
		draw.ApproxBiLinear.Scale(dst, target, cap.Image, cap.Image.Bounds(), draw.Over, nil)
		drawn++
	}
	if drawn == 0 {
		return nil, errors.New("屏幕截图内容为空")
	}
	return dst, nil
}

// CropRect returns a new RGBA image cropped to the portion of src covering
// target within full (both in logical desktop coordinates). Used on X11 Linux
// where root-window captures span all monitors.
func CropRect(src image.Image, full, target Rect) (image.Image, error) {
	if src == nil || full.W <= 0 || full.H <= 0 || target.W <= 0 || target.H <= 0 {
		return nil, errors.New("裁剪区域无效")
	}
	sb := src.Bounds()
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	if sw <= 0 || sh <= 0 {
		return nil, errors.New("源图像为空")
	}
	sx := sw / full.W
	sy := sh / full.H
	x0 := sb.Min.X + int(math.Round((target.X-full.X)*sx))
	y0 := sb.Min.Y + int(math.Round((target.Y-full.Y)*sy))
	x1 := sb.Min.X + int(math.Round((target.X+target.W-full.X)*sx))
	y1 := sb.Min.Y + int(math.Round((target.Y+target.H-full.Y)*sy))
	crop := image.Rect(x0, y0, x1, y1).Intersect(sb)
	if crop.Empty() {
		return nil, errors.New("目标屏幕超出截图边界")
	}
	dst := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	draw.Copy(dst, image.Point{}, src, crop, draw.Src, nil)
	return dst, nil
}
