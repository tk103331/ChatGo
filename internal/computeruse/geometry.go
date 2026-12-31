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
	Index int    `json:"index"`
	ID    uint32 `json:"id"`
	Name  string `json:"name,omitempty"`
	Main  bool   `json:"main"`
	Rect         `json:"rect"`
}

// Frame maps between the pixels of a screenshot sent to a vision model and the
// logical desktop points used by input injection APIs.
type Frame struct {
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Display      Rect   `json:"display"`
	DisplayIndex int    `json:"display_index,omitempty"`
	DisplayID    uint32 `json:"display_id,omitempty"`
	DisplayName  string `json:"display_name,omitempty"`
	AllDisplays  bool   `json:"all_displays,omitempty"`
}

// NormalizeDisplays ensures valid display rectangles, places the main display
// first, and assigns consecutive 1-based Index values (1 = main display).
func NormalizeDisplays(ds []Display) []Display {
	if len(ds) == 0 {
		return nil
	}
	valid := make([]Display, 0, len(ds))
	mainIdx := -1
	for _, d := range ds {
		if d.W <= 0 || d.H <= 0 {
			continue
		}
		if d.Main && mainIdx < 0 {
			mainIdx = len(valid)
		}
		valid = append(valid, d)
	}
	if len(valid) == 0 {
		return nil
	}
	if mainIdx > 0 {
		main := valid[mainIdx]
		copy(valid[1:mainIdx+1], valid[0:mainIdx])
		valid[0] = main
	}
	if mainIdx < 0 {
		valid[0].Main = true
	}
	for i := range valid {
		valid[i].Index = i + 1
		if valid[i].ID == 0 {
			valid[i].ID = uint32(i + 1)
		}
		valid[i].Main = i == 0
	}
	return valid
}

// UnionRect returns the smallest bounding rectangle covering all displays.
func UnionRect(ds []Display) (Rect, bool) {
	if len(ds) == 0 {
		return Rect{}, false
	}
	var minX, minY, maxX, maxY float64
	found := false
	for _, d := range ds {
		if d.W <= 0 || d.H <= 0 {
			continue
		}
		if !found {
			minX, minY = d.X, d.Y
			maxX, maxY = d.X+d.W, d.Y+d.H
			found = true
			continue
		}
		minX = min(minX, d.X)
		minY = min(minY, d.Y)
		maxX = max(maxX, d.X+d.W)
		maxY = max(maxY, d.Y+d.H)
	}
	if !found || maxX <= minX || maxY <= minY {
		return Rect{}, false
	}
	return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}, true
}

// Contains reports whether point (x, y) lies within r.
func (r Rect) Contains(x, y float64) bool {
	return r.W > 0 && r.H > 0 && x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// DisplayAtPoint returns the display containing (x, y), or the nearest display
// when the point falls just outside all bounds.
func DisplayAtPoint(ds []Display, x, y float64) (Display, bool) {
	if len(ds) == 0 {
		return Display{}, false
	}
	for _, d := range ds {
		if d.Rect.Contains(x, y) {
			return d, true
		}
	}
	best := ds[0]
	bestDist := math.Inf(1)
	for _, d := range ds {
		cx := min(max(x, d.X), d.X+d.W)
		cy := min(max(y, d.Y), d.Y+d.H)
		dist := math.Hypot(x-cx, y-cy)
		if dist < bestDist {
			bestDist = dist
			best = d
		}
	}
	return best, true
}

// DisplayForRect returns the display with the largest intersection area with r
// (falling back to the display nearest r's center).
func DisplayForRect(ds []Display, r Rect) (Display, bool) {
	if len(ds) == 0 || r.W <= 0 || r.H <= 0 {
		return Display{}, false
	}
	bestIdx := -1
	bestArea := 0.0
	for i, d := range ds {
		ix := max(0, min(r.X+r.W, d.X+d.W)-max(r.X, d.X))
		iy := max(0, min(r.Y+r.H, d.Y+d.H)-max(r.Y, d.Y))
		if area := ix * iy; area > bestArea {
			bestArea = area
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		return ds[bestIdx], true
	}
	return DisplayAtPoint(ds, r.X+r.W/2, r.Y+r.H/2)
}

// ResolveDisplay resolves a user/model display selector against ds.
// Supported selectors:
//   - "" / "main" / "primary" / "0": primary display (index 1)
//   - "all" / "combined" / "virtual" / "*": all displays combined (all=true)
//   - "cursor" / "mouse": display containing cursorPt
//   - "active" / "front" / "window": display containing activeRect (fallback cursorPt, then main)
//   - "left" / "right" / "top" / "bottom": display at that edge of the layout
//   - positive integer: 1-based Display.Index (or matching Display.ID)
//   - substring match on Display.Name (case-insensitive)
func ResolveDisplay(ds []Display, selector string, cursorPt *[2]float64, activeRect *Rect) (Display, bool, error) {
	ds = NormalizeDisplays(ds)
	sel := strings.ToLower(strings.TrimSpace(selector))
	if sel == "all" || sel == "combined" || sel == "virtual" || sel == "*" {
		if len(ds) == 0 {
			return Display{}, true, nil
		}
		if len(ds) == 1 {
			return ds[0], false, nil
		}
		return Display{}, true, nil
	}
	if len(ds) == 0 {
		if sel == "" || sel == "main" || sel == "primary" || sel == "0" || sel == "1" {
			return Display{}, false, nil
		}
		return Display{}, false, fmt.Errorf("当前环境未检测到可用显示器列表，无法选择屏幕 %q", selector)
	}
	switch sel {
	case "", "main", "primary", "0":
		return ds[0], false, nil
	case "cursor", "mouse":
		if cursorPt != nil {
			if d, ok := DisplayAtPoint(ds, cursorPt[0], cursorPt[1]); ok {
				return d, false, nil
			}
		}
		return ds[0], false, nil
	case "active", "front", "window":
		if activeRect != nil {
			if d, ok := DisplayForRect(ds, *activeRect); ok {
				return d, false, nil
			}
		}
		if cursorPt != nil {
			if d, ok := DisplayAtPoint(ds, cursorPt[0], cursorPt[1]); ok {
				return d, false, nil
			}
		}
		return ds[0], false, nil
	case "left":
		best := ds[0]
		for _, d := range ds[1:] {
			if d.X < best.X || (d.X == best.X && d.Y < best.Y) {
				best = d
			}
		}
		return best, false, nil
	case "right":
		best := ds[0]
		for _, d := range ds[1:] {
			if d.X+d.W > best.X+best.W || (d.X+d.W == best.X+best.W && d.Y < best.Y) {
				best = d
			}
		}
		return best, false, nil
	case "top":
		best := ds[0]
		for _, d := range ds[1:] {
			if d.Y < best.Y || (d.Y == best.Y && d.X < best.X) {
				best = d
			}
		}
		return best, false, nil
	case "bottom":
		best := ds[0]
		for _, d := range ds[1:] {
			if d.Y+d.H > best.Y+best.H || (d.Y+d.H == best.Y+best.H && d.X < best.X) {
				best = d
			}
		}
		return best, false, nil
	}

	// Strip optional leading "#" or "display" / "screen" prefix (e.g. "#2", "display2", "屏幕2").
	numStr := strings.TrimPrefix(sel, "#")
	for _, pfx := range []string{"display ", "display", "screen ", "screen", "屏幕 ", "屏幕", "显示器 ", "显示器"} {
		if trimmed, ok := strings.CutPrefix(numStr, pfx); ok {
			numStr = strings.TrimSpace(trimmed)
			break
		}
	}
	if n, err := strconv.ParseUint(numStr, 10, 32); err == nil && n > 0 {
		for _, d := range ds {
			if uint64(d.Index) == n {
				return d, false, nil
			}
		}
		for _, d := range ds {
			if uint64(d.ID) == n {
				return d, false, nil
			}
		}
		return Display{}, false, fmt.Errorf("未找到屏幕 %q（当前共 %d 块屏幕：%s）", selector, len(ds), FormatDisplaysSummary(ds))
	}

	// Case-insensitive name match.
	for _, d := range ds {
		if d.Name != "" && strings.Contains(strings.ToLower(d.Name), sel) {
			return d, false, nil
		}
	}
	return Display{}, false, fmt.Errorf("未找到匹配的屏幕 %q（可用：%s，或使用 all/cursor/active/left/right/top/bottom）", selector, FormatDisplaysSummary(ds))
}

// FormatDisplaysSummary renders a compact single-line summary of displays for
// tool results and error messages.
func FormatDisplaysSummary(ds []Display) string {
	ds = NormalizeDisplays(ds)
	if len(ds) == 0 {
		return "无"
	}
	parts := make([]string, 0, len(ds))
	for _, d := range ds {
		label := fmt.Sprintf("#%d", d.Index)
		if d.Main {
			label += " 主屏"
		}
		if d.Name != "" {
			label += " " + d.Name
		}
		parts = append(parts, fmt.Sprintf("[%s %.0fx%.0f@(%.0f,%.0f)]", label, d.W, d.H, d.X, d.Y))
	}
	return strings.Join(parts, ", ")
}

// TargetSelector returns a display selector string representing this Frame so
// subsequent observation screenshots stay on the same display.
func (f Frame) TargetSelector() string {
	if f.AllDisplays {
		return "all"
	}
	if f.DisplayIndex > 0 {
		return strconv.Itoa(f.DisplayIndex)
	}
	if f.DisplayID > 0 {
		return strconv.FormatUint(uint64(f.DisplayID), 10)
	}
	return ""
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
	var scope string
	switch {
	case f.AllDisplays:
		scope = fmt.Sprintf("全部屏幕全景（区域 %.0f,%.0f 尺寸 %.0fx%.0f），", f.Display.X, f.Display.Y, f.Display.W, f.Display.H)
	case f.DisplayIndex > 0:
		name := ""
		if f.DisplayName != "" {
			name = " " + f.DisplayName
		}
		scope = fmt.Sprintf("屏幕 #%d%s（起点 %.0f,%.0f 尺寸 %.0fx%.0f），", f.DisplayIndex, name, f.Display.X, f.Display.Y, f.Display.W, f.Display.H)
	default:
		scope = fmt.Sprintf("屏幕 %.0fx%.0f（起点 %.0f,%.0f），", f.Display.W, f.Display.H, f.Display.X, f.Display.Y)
	}
	if grid > 0 {
		return fmt.Sprintf("%s截图尺寸 %dx%d；请使用 0~%d 归一化网格坐标（左上角 0,0，右下角 %d,%d），系统会自动换算为全局屏幕点位",
			scope, f.Width, f.Height, grid, grid, grid)
	}
	return fmt.Sprintf("%s截图尺寸 %dx%d；请直接按截图像素坐标（0~%d, 0~%d）提供 x, y，系统会自动换算为全局屏幕点位",
		scope, f.Width, f.Height, f.Width, f.Height)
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
