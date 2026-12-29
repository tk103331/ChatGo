package computeruse

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Rect is a rectangle in logical desktop points.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Display describes one active monitor on the desktop.
type Display struct {
	ID   uint32 `json:"id"`
	Main bool   `json:"main"`
	Rect `json:"rect"`
}

// Frame maps between the pixels of a screenshot sent to a vision model and the
// logical desktop points used by input injection APIs.
type Frame struct {
	Width   int  `json:"width"`
	Height  int  `json:"height"`
	Display Rect `json:"display"`
}

// Valid reports whether the frame has non-zero screenshot and display bounds.
func (f Frame) Valid() bool {
	return f.Width > 0 && f.Height > 0 && f.Display.W > 0 && f.Display.H > 0
}

// Scale returns how many desktop points one screenshot pixel spans on X and Y.
func (f Frame) Scale() (sx, sy float64) {
	if !f.Valid() {
		return 1, 1
	}
	return f.Display.W / float64(f.Width), f.Display.H / float64(f.Height)
}

// ToDesktop converts a screenshot pixel coordinate (px, py) to desktop points.
// It returns ok=false when the point falls outside the screenshot bounds.
func (f Frame) ToDesktop(px, py float64) (gx, gy float64, ok bool) {
	if !f.Valid() {
		return px, py, true
	}
	if px < 0 || py < 0 || px > float64(f.Width) || py > float64(f.Height) {
		return 0, 0, false
	}
	sx, sy := f.Scale()
	return f.Display.X + px*sx, f.Display.Y + py*sy, true
}

// ToPicture converts a desktop point (gx, gy) into screenshot pixel coordinates.
func (f Frame) ToPicture(gx, gy float64) (px, py float64) {
	if !f.Valid() {
		return gx, gy
	}
	sx, sy := f.Scale()
	return (gx - f.Display.X) / sx, (gy - f.Display.Y) / sy
}

// Clamp keeps a desktop point inside the display's bounds.
func (f Frame) Clamp(gx, gy float64) (float64, float64) {
	if !f.Valid() {
		return gx, gy
	}
	maxX := f.Display.X + math.Max(0, f.Display.W-1)
	maxY := f.Display.Y + math.Max(0, f.Display.H-1)
	return min(max(gx, f.Display.X), maxX), min(max(gy, f.Display.Y), maxY)
}

// MapModelPoint translates coordinates reported by a model into desktop points.
// When grid > 0 (e.g. 1000 for Gemini / Qwen3+ / GLM-V), x and y are interpreted
// on a [0, grid] normalized grid across the screenshot; otherwise they are
// screenshot pixels. When the frame is unset, x and y pass through as-is.
func (f Frame) MapModelPoint(x, y float64, grid int) (gx, gy float64, err error) {
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
		return 0, 0, fmt.Errorf("无效坐标 (%v, %v)", x, y)
	}
	if !f.Valid() {
		return x, y, nil
	}
	px, py := x, y
	if grid > 0 {
		if x < 0 || y < 0 || x > float64(grid) || y > float64(grid) {
			return 0, 0, fmt.Errorf("坐标 (%.1f, %.1f) 超出 0~%d 网格范围", x, y, grid)
		}
		px = x * float64(f.Width) / float64(grid)
		py = y * float64(f.Height) / float64(grid)
	}
	gx, gy, ok := f.ToDesktop(px, py)
	if !ok {
		return 0, 0, fmt.Errorf("坐标 (%.1f, %.1f) 超出截图范围 (%dx%d)", x, y, f.Width, f.Height)
	}
	return gx, gy, nil
}

// Describe returns a concise coordinate system hint to attach alongside a
// screenshot so the model knows what space x/y should be given in.
func (f Frame) Describe(grid int) string {
	if !f.Valid() {
		return ""
	}
	if grid > 0 {
		return fmt.Sprintf("截图尺寸 %dx%d（对应屏幕 %.0fx%.0f）；请使用 0~%d 归一化网格坐标（左上角 0,0，右下角 %d,%d）",
			f.Width, f.Height, f.Display.W, f.Display.H, grid, grid, grid)
	}
	return fmt.Sprintf("截图尺寸 %dx%d（对应屏幕 %.0fx%.0f）；请直接按截图像素坐标（0~%d, 0~%d）提供 x, y，系统会自动换算为屏幕点位",
		f.Width, f.Height, f.Display.W, f.Display.H, f.Width, f.Height)
}

// GridOf returns the normalized coordinate grid size a vision model uses by
// default (1000 for Gemini, Qwen3-VL and later, and GLM-V), or 0 for models
// that output raw screenshot pixel coordinates.
func GridOf(model string) int {
	id := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndexByte(id, '/'); i >= 0 {
		id = id[i+1:]
	}
	if strings.HasPrefix(id, "gemini-") {
		return 1000
	}
	if v, ok := strings.CutPrefix(id, "qwen"); ok {
		if n, err := strconv.ParseFloat(leadingNumber(v), 64); err == nil && n >= 3 {
			return 1000
		}
	}
	if v, ok := strings.CutPrefix(id, "glm-"); ok && strings.HasPrefix(v[len(leadingNumber(v)):], "v") {
		return 1000
	}
	return 0
}

func leadingNumber(s string) string {
	i := 0
	for i < len(s) && ((s[i] >= '0' && s[i] <= '9') || s[i] == '.') {
		i++
	}
	return strings.TrimSuffix(s[:i], ".")
}
