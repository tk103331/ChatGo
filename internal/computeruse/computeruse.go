// Package computeruse is a small pure-Go desktop automation backend. It uses
// each operating system's own tools (screencapture/osascript on macOS,
// xdotool/scrot on Linux, PowerShell on Windows) so it stays CGO-free and
// cross-compilable. Mouse/keyboard actions require Accessibility permission on
// macOS and are meant to be gated by ChatGo's tool approval.
package computeruse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"chatgo/internal/capture"
)

// Service executes desktop actions.
type Service struct {
	// Run runs an external command (injectable in tests). When non-nil,
	// actions dispatch through Run instead of native OS event injection.
	Run func(ctx context.Context, name string, args ...string) (string, error)
	// MaxBatchSteps caps the number of actions in a single batch call (default 32).
	MaxBatchSteps int
	// MaxPerMinute caps automation actions per rolling minute (default 60).
	MaxPerMinute int
	// AuditPath is the JSONL audit log path (default
	// ~/.chatgo/computeruse-audit.log).
	AuditPath string
	// Takeover tracks real user input so automated actions yield immediately
	// when the user touches the mouse or keyboard.
	Takeover *TakeoverTracker
	// OnMain runs a closure synchronously on the OS main thread when available
	// (required on macOS for Carbon HIToolbox input-source APIs).
	OnMain func(func())
	// DisplaysFn optionally supplies the active display list (used in tests or
	// host integrations).
	DisplaysFn func() []Display
	// DisplayLabels optionally maps OS display IDs to human-readable monitor
	// names (e.g. NSScreen.localizedName on macOS).
	DisplayLabels func() map[uint32]string

	mu        sync.Mutex
	actions   []time.Time
	lastFrame Frame
	heldMods  Mod
	heldKeys  []KeySpec
	heldNames map[KeySpec]string
}

// WindowInfo describes a desktop window and optionally its bounds and monitor.
type WindowInfo struct {
	App     string `json:"app"`
	Title   string `json:"title"`
	Display int    `json:"display,omitempty"`
	Bounds  *Rect  `json:"bounds,omitempty"`
}

// ScreenshotResult describes a captured screenshot and the desktop coordinate
// region it covers.
type ScreenshotResult struct {
	Path        string    `json:"path"`
	Display     Rect      `json:"display"`
	DisplayInfo *Display  `json:"display_info,omitempty"`
	AllDisplays bool      `json:"all_displays,omitempty"`
	Displays    []Display `json:"displays,omitempty"`
}

// EffectiveMaxBatchSteps returns the configured batch step cap (default 32).
func (s *Service) EffectiveMaxBatchSteps() int {
	if s == nil || s.MaxBatchSteps <= 0 {
		return 32
	}
	return s.MaxBatchSteps
}

// EffectiveMaxPerMinute returns the configured per-minute action cap (default 60).
func (s *Service) EffectiveMaxPerMinute() int {
	if s == nil || s.MaxPerMinute <= 0 {
		return 60
	}
	return s.MaxPerMinute
}

// StopSentinelPath is the cross-process emergency stop flag.
func StopSentinelPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".chatgo", "computeruse.stop")
}

// IsStopped reports whether the emergency stop flag is set.
func (s *Service) IsStopped() bool {
	if p := StopSentinelPath(); p != "" {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// Stop engages the emergency stop: every Computer Use action is refused
// (across processes) until Resume is called. Any held keys are released.
func (s *Service) Stop() error {
	_ = s.ReleaseAll()
	if s.useNativeDarwin() {
		_ = nativeLetGo()
	}
	p := StopSentinelPath()
	if p == "" {
		return errors.New("无法定位停止标记文件")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o600)
}

// useNativeDarwin reports whether live macOS CGEvent injection should be used.
func (s *Service) useNativeDarwin() bool {
	return s.Run == nil && runtime.GOOS == "darwin" && nativeInputAvailable()
}

// StartTakeoverMonitor starts listening for real user mouse/keyboard activity
// so automated actions yield immediately and double-Esc engages emergency stop.
func (s *Service) StartTakeoverMonitor() bool {
	s.mu.Lock()
	if s.Takeover == nil {
		s.Takeover = &TakeoverTracker{}
	}
	tr := s.Takeover
	if tr.OnEmergencyStop == nil {
		tr.OnEmergencyStop = func() {
			_ = s.Stop()
		}
	}
	s.mu.Unlock()
	if s.Run != nil {
		return false
	}
	return startNativeTakeoverMonitor(tr)
}

// StopTakeoverMonitor removes the OS user-input monitor.
func (s *Service) StopTakeoverMonitor() {
	stopNativeTakeoverMonitor()
}

// SetLastFrame records the coordinate frame of the most recent screenshot.
func (s *Service) SetLastFrame(f Frame) {
	s.mu.Lock()
	s.lastFrame = f
	s.mu.Unlock()
}

// LastFrame returns the coordinate frame of the most recent screenshot.
func (s *Service) LastFrame() Frame {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastFrame
}

// Displays returns the active displays on the machine (best effort).
func (s *Service) Displays() []Display {
	if s.DisplaysFn != nil {
		return NormalizeDisplays(s.DisplaysFn())
	}
	if s.Run != nil {
		return nil
	}
	var ds []Display
	switch runtime.GOOS {
	case "darwin":
		ds = nativeDisplays()
		if len(ds) > 0 && s.DisplayLabels != nil {
			if labels := s.DisplayLabels(); len(labels) > 0 {
				for i := range ds {
					if name := strings.TrimSpace(labels[ds[i].ID]); name != "" {
						ds[i].Name = name
					}
				}
			}
		}
	case "linux":
		if s.hasBinary("xrandr") {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			out, err := s.run(ctx, "xrandr", "--query")
			cancel()
			if err == nil {
				ds = parseXrandrDisplays(out)
			}
		}
	case "windows":
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		script := `Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.Screen]::AllScreens | ForEach-Object { "$($_.Primary)` + "`t" + `$($_.DeviceName)` + "`t" + `$($_.Bounds.X)` + "`t" + `$($_.Bounds.Y)` + "`t" + `$($_.Bounds.Width)` + "`t" + `$($_.Bounds.Height)" }`
		out, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		cancel()
		if err == nil {
			ds = parseWindowsDisplays(out)
		}
	}
	return NormalizeDisplays(ds)
}

var xrandrLineRe = regexp.MustCompile(`^(\S+)\s+connected\s+(primary\s+)?(\d+)x(\d+)\+(-?\d+)\+(-?\d+)`)

func parseXrandrDisplays(out string) []Display {
	var ds []Display
	for _, line := range strings.Split(out, "\n") {
		m := xrandrLineRe.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		w, _ := strconv.Atoi(m[3])
		h, _ := strconv.Atoi(m[4])
		x, _ := strconv.Atoi(m[5])
		y, _ := strconv.Atoi(m[6])
		if w <= 0 || h <= 0 {
			continue
		}
		ds = append(ds, Display{
			Name: m[1],
			Main: strings.TrimSpace(m[2]) == "primary",
			Rect: Rect{X: float64(x), Y: float64(y), W: float64(w), H: float64(h)},
		})
	}
	return NormalizeDisplays(ds)
}

func parseWindowsDisplays(out string) []Display {
	var ds []Display
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 6 {
			continue
		}
		x, err1 := strconv.Atoi(strings.TrimSpace(parts[2]))
		y, err2 := strconv.Atoi(strings.TrimSpace(parts[3]))
		w, err3 := strconv.Atoi(strings.TrimSpace(parts[4]))
		h, err4 := strconv.Atoi(strings.TrimSpace(parts[5]))
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || w <= 0 || h <= 0 {
			continue
		}
		ds = append(ds, Display{
			Name: strings.TrimSpace(parts[1]),
			Main: strings.EqualFold(strings.TrimSpace(parts[0]), "true"),
			Rect: Rect{X: float64(x), Y: float64(y), W: float64(w), H: float64(h)},
		})
	}
	return NormalizeDisplays(ds)
}

// CursorDisplay returns the display currently containing the mouse cursor.
func (s *Service) CursorDisplay() (Display, bool) {
	ds := s.Displays()
	if len(ds) == 0 {
		return Display{}, false
	}
	if s.useNativeDarwin() {
		if x, y, err := nativeCursor(); err == nil {
			return DisplayAtPoint(ds, x, y)
		}
	}
	return ds[0], true
}

func (s *Service) resolveDisplayTarget(ctx context.Context, ds []Display, selector string) (Display, bool, error) {
	sel := strings.ToLower(strings.TrimSpace(selector))
	var cursorPt *[2]float64
	var activeRect *Rect
	if (sel == "cursor" || sel == "mouse" || sel == "active" || sel == "front" || sel == "window") && s.useNativeDarwin() {
		if x, y, err := nativeCursor(); err == nil {
			pt := [2]float64{x, y}
			cursorPt = &pt
		}
	}
	if sel == "active" || sel == "front" || sel == "window" {
		if info, err := s.activeWindowNoBegin(ctx); err == nil && info.Bounds != nil {
			r := *info.Bounds
			activeRect = &r
		}
	}
	return ResolveDisplay(ds, selector, cursorPt, activeRect)
}

// FrameForDisplay resolves selector into a coordinate Frame. When selector is
// empty it returns fallback unchanged. When selector matches fallback's display
// it preserves fallback's screenshot pixel dimensions.
func (s *Service) FrameForDisplay(ctx context.Context, selector string, fallback Frame) (Frame, error) {
	if strings.TrimSpace(selector) == "" {
		return fallback, nil
	}
	ds := s.Displays()
	target, all, err := s.resolveDisplayTarget(ctx, ds, selector)
	if err != nil {
		return Frame{}, err
	}
	if all {
		if fallback.Valid() && fallback.AllDisplays {
			return fallback, nil
		}
		if u, ok := UnionRect(ds); ok {
			return Frame{
				Width:       max(1, int(math.Round(u.W))),
				Height:      max(1, int(math.Round(u.H))),
				Display:     u,
				AllDisplays: true,
			}, nil
		}
		return fallback, nil
	}
	if target.W <= 0 || target.H <= 0 {
		return fallback, nil
	}
	if fallback.Valid() && !fallback.AllDisplays &&
		((fallback.DisplayIndex > 0 && fallback.DisplayIndex == target.Index) ||
			(target.ID != 0 && fallback.DisplayID == target.ID)) {
		return fallback, nil
	}
	return Frame{
		Width:        max(1, int(math.Round(target.W))),
		Height:       max(1, int(math.Round(target.H))),
		Display:      target.Rect,
		DisplayIndex: target.Index,
		DisplayID:    target.ID,
		DisplayName:  target.Name,
	}, nil
}

// MainDisplay returns the primary display bounds when available.
func (s *Service) MainDisplay() (Display, bool) {
	ds := s.Displays()
	for _, d := range ds {
		if d.Main {
			return d, true
		}
	}
	if len(ds) > 0 {
		return ds[0], true
	}
	return Display{}, false
}

// LetGo releases any mouse buttons and keyboard keys currently held in OS HID
// state (useful to recover if an automation process crashed mid-hold).
func (s *Service) LetGo() error {
	_ = s.ReleaseAll()
	if s.useNativeDarwin() {
		return nativeLetGo()
	}
	return nil
}

// HeldKeys returns the names of keys currently held down by the automation.
func (s *Service) HeldKeys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.heldKeys))
	for _, k := range s.heldKeys {
		if name := s.heldNames[k]; name != "" {
			out = append(out, name)
		}
	}
	return out
}

func (s *Service) currentMods() Mod {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.heldMods
}

// checkTakeover ensures the user has not claimed the required input hand(s).
func (s *Service) checkTakeover(need Hands) error {
	s.mu.Lock()
	tr := s.Takeover
	s.mu.Unlock()
	if tr == nil {
		return nil
	}
	return tr.CheckAllowed(need)
}

// glideTo smoothly moves the macOS cursor to (x, y) using logarithmic timing
// and smoothstep interpolation, cancelling immediately if ctx ends or the user
// grabs the mouse.
func (s *Service) glideTo(ctx context.Context, x, y float64, heldButton string) error {
	x0, y0, err := nativeCursor()
	if err != nil {
		return nativeMouseMove(x, y, heldButton, s.currentMods())
	}
	dist := math.Hypot(x-x0, y-y0)
	if dist < 2 {
		return nativeMouseMove(x, y, heldButton, s.currentMods())
	}
	const baseRate = 5200.0
	const refDist = 600.0
	dur := time.Duration((refDist / baseRate) * math.Log1p(dist/60) / math.Log1p(refDist/60) * float64(time.Second))
	if heldButton != "" && dur < 120*time.Millisecond {
		dur = 120 * time.Millisecond
	}
	if dur > 2*time.Second {
		dur = 2 * time.Second
	}
	const step = 8 * time.Millisecond
	steps := int(dur / step)
	for i := 1; i < steps; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.checkTakeover(OnMouse); err != nil {
			return err
		}
		t := float64(i) / float64(steps)
		t = t * t * (3 - 2*t)
		if err := nativeMouseMove(x0+(x-x0)*t, y0+(y-y0)*t, heldButton, s.currentMods()); err != nil {
			return err
		}
		if err := sleepContext(ctx, step); err != nil {
			return err
		}
	}
	if err := s.checkTakeover(OnMouse); err != nil {
		return err
	}
	return nativeMouseMove(x, y, heldButton, s.currentMods())
}

// Resume clears the emergency stop flag.
func (s *Service) Resume() error {
	p := StopSentinelPath()
	if p == "" {
		return nil
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *Service) auditPath() string {
	if strings.TrimSpace(s.AuditPath) != "" {
		return s.AuditPath
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".chatgo", "computeruse-audit.log")
}

// begin enforces permissions, secure-input and rate limits and appends an
// audit record for every action attempt.
func (s *Service) begin(ctx context.Context, action string, input bool, detail map[string]any) error {
	if action != "status" && action != "request_permissions" && s.IsStopped() {
		return errors.New("Computer Use 已被紧急停止；请在设置 → 桌面自动化中恢复，或运行 chatgo computeruse resume")
	}
	if s.Run == nil {
		if input && capture.SecureInputEnabled() {
			return errors.New("当前处于安全输入状态（例如密码输入），已拒绝模拟输入")
		}
		if input && capture.New().Permission().State != capture.PermissionGranted {
			return errors.New("缺少辅助功能权限：请在系统设置 → 隐私与安全性 → 辅助功能中授权 ChatGo")
		}
	}
	s.mu.Lock()
	now := time.Now()
	cut := now.Add(-time.Minute)
	kept := s.actions[:0]
	for _, t := range s.actions {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	s.actions = kept
	max := s.EffectiveMaxPerMinute()
	if len(s.actions) >= max {
		s.mu.Unlock()
		return fmt.Errorf("Computer Use 操作过于频繁（每分钟上限 %d 次）", max)
	}
	s.actions = append(s.actions, now)
	s.mu.Unlock()
	if path := s.auditPath(); path != "" {
		rec := map[string]any{"time": now.UTC().Format(time.RFC3339), "action": action}
		for k, v := range detail {
			rec[k] = v
		}
		if data, err := json.Marshal(rec); err == nil {
			_ = os.MkdirAll(filepath.Dir(path), 0o700)
			if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
				_, _ = f.Write(append(data, '\n'))
				_ = f.Close()
			}
		}
	}
	return nil
}

func (s *Service) run(ctx context.Context, name string, args ...string) (string, error) {
	if s.Run != nil {
		return s.Run(ctx, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s 失败: %v %s", name, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func (s *Service) hasBinary(name string) bool {
	if s.Run != nil {
		return true
	}
	_, err := exec.LookPath(name)
	return err == nil
}

// AuditFile returns the active audit log path.
func (s *Service) AuditFile() string { return s.auditPath() }

// Info describes supported capabilities for the current platform.
func (s *Service) Info() map[string]any {
	perm := "unsupported"
	switch capture.New().Permission().State {
	case capture.PermissionGranted:
		perm = "granted"
	case capture.PermissionDenied:
		perm = "denied"
	}
	s.mu.Lock()
	tr := s.Takeover
	s.mu.Unlock()
	userActive := false
	if tr != nil {
		userActive = tr.ActiveHands() != 0
	}
	return map[string]any{
		"platform":         runtime.GOOS,
		"native_input":     s.useNativeDarwin(),
		"cliclick":         s.hasBinary("cliclick"),
		"osascript":        s.hasBinary("osascript"),
		"xdotool":          s.hasBinary("xdotool"),
		"screenshot":       runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows",
		"accessibility":    perm,
		"screen_recording": ScreenRecordingPermission(),
		"secure_input":     capture.SecureInputEnabled(),
		"stopped":          s.IsStopped(),
		"user_active":      userActive,
		"held_keys":        s.HeldKeys(),
		"displays":         s.Displays(),
		"max_batch_steps":  s.EffectiveMaxBatchSteps(),
		"max_per_minute":   s.EffectiveMaxPerMinute(),
	}
}

// RequestPermissions asks the operating system to show its Accessibility and
// Screen Recording permission prompts (macOS).
func (s *Service) RequestPermissions() map[string]any {
	capture.New().RequestPermission()
	RequestScreenRecordingPermission()
	return s.Info()
}

// Screenshot captures the main display to a PNG file and returns its path.
func (s *Service) Screenshot(ctx context.Context, dir string) (string, error) {
	res, err := s.ScreenshotForDisplay(ctx, dir, "")
	if err != nil {
		return "", err
	}
	return res.Path, nil
}

// ScreenshotForDisplay captures the selected display (or all displays stitched
// together when displaySelector is "all") to a PNG file and returns both the
// file path and the logical desktop rectangle it covers.
func (s *Service) ScreenshotForDisplay(ctx context.Context, dir string, displaySelector string) (ScreenshotResult, error) {
	detail := map[string]any{}
	if sel := strings.TrimSpace(displaySelector); sel != "" {
		detail["display"] = sel
	}
	if err := s.begin(ctx, "screenshot", false, detail); err != nil {
		return ScreenshotResult{}, err
	}
	if s.Run == nil && runtime.GOOS == "darwin" && ScreenRecordingPermission() == "denied" {
		return ScreenshotResult{}, errors.New("缺少屏幕录制权限：请在系统设置 → 隐私与安全性 → 屏幕录制中授权 ChatGo（可调用 chatgo computeruse permissions --request）")
	}
	ds := s.Displays()
	target, all, err := s.resolveDisplayTarget(ctx, ds, displaySelector)
	if err != nil {
		return ScreenshotResult{}, err
	}
	var targetPtr *Display
	var bounds Rect
	if all {
		if u, ok := UnionRect(ds); ok {
			bounds = u
		}
	} else if target.W > 0 && target.H > 0 {
		cp := target
		targetPtr = &cp
		bounds = target.Rect
	}

	if strings.TrimSpace(dir) == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ScreenshotResult{}, err
	}
	path := filepath.Join(dir, "chatgo-screen-"+time.Now().Format("20060102-150405.000")+".png")
	switch runtime.GOOS {
	case "darwin":
		if all && len(ds) > 1 {
			if err := s.captureDarwinAllDisplays(ctx, dir, ds, bounds, path); err != nil {
				return ScreenshotResult{}, err
			}
		} else if targetPtr != nil && targetPtr.Index > 0 && (len(ds) > 1 || strings.TrimSpace(displaySelector) != "") {
			if _, err := s.run(ctx, "screencapture", "-x", "-t", "png", "-D", strconv.Itoa(targetPtr.Index), path); err != nil {
				return ScreenshotResult{}, err
			}
		} else {
			if _, err := s.run(ctx, "screencapture", "-x", "-t", "png", path); err != nil {
				return ScreenshotResult{}, err
			}
		}
	case "linux":
		capturePath := path
		needCrop := !all && targetPtr != nil && len(ds) > 1
		if needCrop {
			capturePath = filepath.Join(dir, "chatgo-screen-root-"+time.Now().Format("20060102-150405.000")+".png")
			defer os.Remove(capturePath)
		}
		if err := s.captureLinuxRoot(ctx, capturePath); err != nil {
			return ScreenshotResult{}, err
		}
		if needCrop {
			union, ok := UnionRect(ds)
			if !ok {
				union = targetPtr.Rect
			}
			if err := cropPNGFile(capturePath, path, union, targetPtr.Rect); err != nil {
				// Fallback to uncropped root capture if decoding fails (e.g. mock test).
				if data, rErr := os.ReadFile(capturePath); rErr == nil {
					_ = os.WriteFile(path, data, 0o644)
				} else {
					return ScreenshotResult{}, err
				}
			}
		}
	case "windows":
		var script string
		if all {
			script = `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[System.Windows.Forms.SystemInformation]::VirtualScreen; $bmp=New-Object System.Drawing.Bitmap $b.Width,$b.Height; $g=[System.Drawing.Graphics]::FromImage($bmp); $g.CopyFromScreen($b.Location,[System.Drawing.Point]::Empty,$b.Size); $bmp.Save('` + path + `')`
		} else if targetPtr != nil && targetPtr.W > 0 && targetPtr.H > 0 {
			script = fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=New-Object System.Drawing.Rectangle(%d,%d,%d,%d); $bmp=New-Object System.Drawing.Bitmap $b.Width,$b.Height; $g=[System.Drawing.Graphics]::FromImage($bmp); $g.CopyFromScreen($b.Location,[System.Drawing.Point]::Empty,$b.Size); $bmp.Save('%s')`,
				int(math.Round(targetPtr.X)), int(math.Round(targetPtr.Y)), int(math.Round(targetPtr.W)), int(math.Round(targetPtr.H)), path)
		} else {
			script = `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[System.Windows.Forms.Screen]::PrimaryScreen.Bounds; $bmp=New-Object System.Drawing.Bitmap $b.Width,$b.Height; $g=[System.Drawing.Graphics]::FromImage($bmp); $g.CopyFromScreen($b.Location,[System.Drawing.Point]::Empty,$b.Size); $bmp.Save('` + path + `')`
		}
		if _, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script); err != nil {
			return ScreenshotResult{}, err
		}
	default:
		return ScreenshotResult{}, fmt.Errorf("当前平台不支持截图: %s", runtime.GOOS)
	}
	if _, err := os.Stat(path); err != nil {
		return ScreenshotResult{}, fmt.Errorf("截图文件未生成: %w", err)
	}
	return ScreenshotResult{
		Path:        path,
		Display:     bounds,
		DisplayInfo: targetPtr,
		AllDisplays: all && len(ds) > 1,
		Displays:    ds,
	}, nil
}

func (s *Service) captureDarwinAllDisplays(ctx context.Context, dir string, ds []Display, union Rect, outPath string) error {
	var temps []string
	defer func() {
		for _, p := range temps {
			_ = os.Remove(p)
		}
	}()
	captures := make([]DisplayCapture, 0, len(ds))
	stamp := time.Now().Format("20060102-150405.000")
	for _, d := range ds {
		tmp := filepath.Join(dir, fmt.Sprintf("chatgo-screen-%s-d%d.png", stamp, d.Index))
		temps = append(temps, tmp)
		if _, err := s.run(ctx, "screencapture", "-x", "-t", "png", "-D", strconv.Itoa(d.Index), tmp); err != nil {
			return err
		}
		f, err := os.Open(tmp)
		if err != nil {
			return err
		}
		img, _, decErr := image.Decode(f)
		_ = f.Close()
		if decErr != nil {
			return fmt.Errorf("解码屏幕 #%d 截图失败: %w", d.Index, decErr)
		}
		captures = append(captures, DisplayCapture{Display: d, Image: img})
	}
	stitched, err := StitchDisplays(captures, union, 1920)
	if err != nil {
		return err
	}
	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	encErr := png.Encode(out, stitched)
	closeErr := out.Close()
	if encErr != nil {
		return encErr
	}
	return closeErr
}

func (s *Service) captureLinuxRoot(ctx context.Context, path string) error {
	switch {
	case s.hasBinary("gnome-screenshot"):
		_, err := s.run(ctx, "gnome-screenshot", "-f", path)
		return err
	case s.hasBinary("scrot"):
		_, err := s.run(ctx, "scrot", "-o", path)
		return err
	case s.hasBinary("import"):
		_, err := s.run(ctx, "import", "-window", "root", path)
		return err
	default:
		return errors.New("未找到截图工具（gnome-screenshot/scrot/import）")
	}
}

func cropPNGFile(srcPath, dstPath string, full, target Rect) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	img, _, decErr := image.Decode(f)
	_ = f.Close()
	if decErr != nil {
		return decErr
	}
	cropped, err := CropRect(img, full, target)
	if err != nil {
		return err
	}
	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	encErr := png.Encode(out, cropped)
	closeErr := out.Close()
	if encErr != nil {
		return encErr
	}
	return closeErr
}

// ScreenshotSettled waits until the screen stops changing for quiet (up to
// maxWait) before returning the final screenshot path. When quiet <= 0 or the
// test Run hook is set, it captures once immediately.
func (s *Service) ScreenshotSettled(ctx context.Context, dir string, quiet, maxWait time.Duration) (string, error) {
	res, err := s.ScreenshotSettledForDisplay(ctx, dir, "", quiet, maxWait)
	if err != nil {
		return "", err
	}
	return res.Path, nil
}

// ScreenshotSettledForDisplay is like ScreenshotSettled but captures the
// specified display selector.
func (s *Service) ScreenshotSettledForDisplay(ctx context.Context, dir string, displaySelector string, quiet, maxWait time.Duration) (ScreenshotResult, error) {
	if quiet <= 0 || maxWait <= 0 || s.Run != nil {
		return s.ScreenshotForDisplay(ctx, dir, displaySelector)
	}
	var lastRes ScreenshotResult
	var cleanup []string
	defer func() {
		for _, p := range cleanup {
			if p != lastRes.Path {
				_ = os.Remove(p)
			}
		}
	}()
	_, err := WaitSettled(ctx, quiet, maxWait, 120*time.Millisecond, func(c context.Context) (image.Image, error) {
		r, err := s.ScreenshotForDisplay(c, dir, displaySelector)
		if err != nil {
			return nil, err
		}
		cleanup = append(cleanup, r.Path)
		lastRes = r
		f, err := os.Open(r.Path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil {
			return nil, err
		}
		return img, nil
	})
	if err != nil && lastRes.Path == "" {
		return ScreenshotResult{}, err
	}
	return lastRes, nil
}

func cliclickPoint(x, y int) string {
	xs := strconv.Itoa(x)
	if x < 0 {
		xs = "=" + xs
	}
	ys := strconv.Itoa(y)
	if y < 0 {
		ys = "=" + ys
	}
	return xs + "," + ys
}

func xdotoolMouseMoveArgs(x, y int, rest ...string) []string {
	args := []string{"mousemove"}
	if x < 0 || y < 0 {
		args = append(args, "--")
	}
	args = append(args, strconv.Itoa(x), strconv.Itoa(y))
	return append(args, rest...)
}

// Move moves the pointer to (x, y).
func (s *Service) Move(ctx context.Context, x, y int) error {
	if err := s.begin(ctx, "move", true, map[string]any{"x": x, "y": y}); err != nil {
		return err
	}
	if err := s.checkTakeover(OnMouse); err != nil {
		return err
	}
	if s.useNativeDarwin() {
		return s.glideTo(ctx, float64(x), float64(y), "")
	}
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick", "m:"+cliclickPoint(x, y))
			return err
		}
		return errors.New("macOS 鼠标移动需要原生 CGEvent 或 cliclick")
	case "linux":
		_, err := s.run(ctx, "xdotool", xdotoolMouseMoveArgs(x, y)...)
		return err
	case "windows":
		script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point(%d,%d)`, x, y)
		_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		return err
	default:
		return fmt.Errorf("当前平台不支持鼠标操作: %s", runtime.GOOS)
	}
}

// Click clicks at (x, y).
func (s *Service) Click(ctx context.Context, x, y int) error {
	if err := s.begin(ctx, "click", true, map[string]any{"x": x, "y": y}); err != nil {
		return err
	}
	if err := s.checkTakeover(OnBoth); err != nil {
		return err
	}
	if s.useNativeDarwin() {
		if err := s.glideTo(ctx, float64(x), float64(y), ""); err != nil {
			return err
		}
		if err := sleepContext(ctx, 15*time.Millisecond); err != nil {
			return err
		}
		if err := s.checkTakeover(OnBoth); err != nil {
			return err
		}
		mods := s.currentMods()
		if err := nativeMouseButton("left", true, float64(x), float64(y), 1, mods); err != nil {
			return err
		}
		werr := sleepContext(ctx, 25*time.Millisecond)
		if upErr := nativeMouseButton("left", false, float64(x), float64(y), 1, mods); upErr != nil && werr == nil {
			return upErr
		}
		return werr
	}
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick", "c:"+cliclickPoint(x, y))
			return err
		}
		script := fmt.Sprintf(`tell application "System Events" to click at {%d, %d}`, x, y)
		_, err := s.run(ctx, "osascript", "-e", script)
		return err
	case "linux":
		_, err := s.run(ctx, "xdotool", xdotoolMouseMoveArgs(x, y, "click", "1")...)
		return err
	case "windows":
		script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point(%d,%d); Add-Type '[DllImport("user32.dll")] public static extern void mouse_event(uint f,uint dx,uint dy,uint d,UIntPtr e);' -Name M; [M]::mouse_event(2,0,0,0,[UIntPtr]::Zero); [M]::mouse_event(4,0,0,0,[UIntPtr]::Zero)`, x, y)
		_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		return err
	default:
		return fmt.Errorf("当前平台不支持鼠标点击: %s", runtime.GOOS)
	}
}

// Type types text into the focused element.
func (s *Service) Type(ctx context.Context, text string) error {
	if text == "" {
		return errors.New("输入文本为空")
	}
	if err := s.begin(ctx, "type", true, map[string]any{"length": len([]rune(text))}); err != nil {
		return err
	}
	if err := s.checkTakeover(OnKeys); err != nil {
		return err
	}
	if s.useNativeDarwin() {
		return nativeTypeText(ctx, s.OnMain, text)
	}
	switch runtime.GOOS {
	case "darwin":
		escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ").Replace(text)
		script := fmt.Sprintf(`tell application "System Events" to keystroke "%s"`, escaped)
		_, err := s.run(ctx, "osascript", "-e", script)
		return err
	case "linux":
		_, err := s.run(ctx, "xdotool", "type", "--", text)
		return err
	case "windows":
		// Use clipboard paste for reliable unicode input, restoring the
		// previous clipboard text afterwards.
		script := `$old = Get-Clipboard -Raw -ErrorAction SilentlyContinue; $t=[Console]::In.ReadToEnd(); Set-Clipboard -Value $t; Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.SendKeys]::SendWait("^v"); Start-Sleep -Milliseconds 150; if ($null -ne $old) { Set-Clipboard -Value $old }`
		cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", script)
		cmd.Stdin = strings.NewReader(text)
		if s.Run != nil {
			_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
			return err
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("输入失败: %v %s", err, out)
		}
		return nil
	default:
		return fmt.Errorf("当前平台不支持键盘输入: %s", runtime.GOOS)
	}
}

var macKeyCodes = map[string]int{
	"return": 36, "enter": 36, "tab": 48, "space": 49, "delete": 51, "backspace": 51,
	"escape": 53, "esc": 53, "left": 123, "right": 124, "down": 125, "up": 126,
	"home": 115, "end": 119, "pageup": 116, "pagedown": 121,
}

// Hold presses a key and leaves it held down until Release or ReleaseAll.
func (s *Service) Hold(ctx context.Context, keyName string) error {
	keyName = strings.ToLower(strings.TrimSpace(keyName))
	if keyName == "" {
		return errors.New("按键不能为空")
	}
	if err := s.begin(ctx, "hold", true, map[string]any{"key": keyName}); err != nil {
		return err
	}
	if err := s.checkTakeover(OnKeys); err != nil {
		return err
	}
	spec, ok := ResolveDarwinKey(keyName, nil)
	if !ok {
		return fmt.Errorf("不支持的按键: %s", keyName)
	}
	spec = spec.Bare()
	cmdQCheck := func(code uint16) bool { return nativeCmdQ(s.OnMain, code) }
	if IsDeniedShortcut(s.currentMods(), spec, cmdQCheck) {
		return errors.New("已拒绝会锁屏或注销系统的快捷键")
	}
	if s.Run == nil && capture.IsSelfFrontmost() && IsSelfQuitShortcut(s.currentMods(), spec, cmdQCheck) {
		return errors.New("当前前台窗口是 ChatGo 自身，已拒绝发送会关闭或退出 ChatGo 的快捷键；请先通过 activate 切换到目标应用")
	}
	s.mu.Lock()
	if slices.Contains(s.heldKeys, spec) {
		s.mu.Unlock()
		return nil
	}
	nextMods := s.heldMods | spec.Mod
	s.mu.Unlock()

	if s.useNativeDarwin() {
		if err := nativeKey(spec, true, nextMods); err != nil {
			return err
		}
	}
	s.mu.Lock()
	if s.heldNames == nil {
		s.heldNames = map[KeySpec]string{}
	}
	s.heldKeys = append(s.heldKeys, spec)
	s.heldNames[spec] = keyName
	s.heldMods = nextMods
	s.mu.Unlock()
	return nil
}

// Release releases one held key, or every held key when keyName is empty.
func (s *Service) Release(ctx context.Context, keyName string) error {
	keyName = strings.ToLower(strings.TrimSpace(keyName))
	if keyName == "" {
		return s.ReleaseAll()
	}
	if err := s.begin(ctx, "release", true, map[string]any{"key": keyName}); err != nil {
		return err
	}
	spec, ok := ResolveDarwinKey(keyName, nil)
	if !ok {
		return fmt.Errorf("不支持的按键: %s", keyName)
	}
	return s.releaseSpec(spec.Bare())
}

func (s *Service) releaseSpec(spec KeySpec) error {
	s.mu.Lock()
	idx := slices.Index(s.heldKeys, spec)
	if idx < 0 {
		s.mu.Unlock()
		return nil
	}
	s.heldKeys = slices.Delete(s.heldKeys, idx, idx+1)
	delete(s.heldNames, spec)
	s.heldMods &^= spec.Mod
	mods := s.heldMods
	s.mu.Unlock()
	if s.useNativeDarwin() {
		return nativeKey(spec, false, mods)
	}
	return nil
}

// ReleaseAll releases every key held down via Hold, in reverse order.
func (s *Service) ReleaseAll() error {
	var first error
	for {
		s.mu.Lock()
		if len(s.heldKeys) == 0 {
			s.heldMods = 0
			s.mu.Unlock()
			return first
		}
		k := s.heldKeys[len(s.heldKeys)-1]
		s.mu.Unlock()
		if err := s.releaseSpec(k); err != nil && first == nil {
			first = err
		}
	}
}

// Key presses a key or key combination such as "enter", "cmd+c" or
// "cmd+shift+p".
func (s *Service) Key(ctx context.Context, combo string) error {
	combo = strings.ToLower(strings.TrimSpace(combo))
	if combo == "" {
		return errors.New("按键不能为空")
	}
	if err := s.begin(ctx, "key", true, map[string]any{"key": combo}); err != nil {
		return err
	}
	if err := s.checkTakeover(OnKeys); err != nil {
		return err
	}
	chord, chordErr := ParseChord(combo)
	if chordErr == nil {
		if spec, ok := ResolveDarwinKey(chord.Key, nil); ok {
			mods := s.currentMods() | chord.Mods
			if spec.Shift {
				mods |= ModShift
			}
			cmdQCheck := func(code uint16) bool { return nativeCmdQ(s.OnMain, code) }
			if IsDeniedShortcut(mods, spec.Bare(), cmdQCheck) {
				return errors.New("已拒绝会锁屏或注销系统的快捷键")
			}
			if s.Run == nil && capture.IsSelfFrontmost() && IsSelfQuitShortcut(mods, spec.Bare(), cmdQCheck) {
				return errors.New("当前前台窗口是 ChatGo 自身，已拒绝发送会关闭或退出 ChatGo 的快捷键；请先通过 activate 切换到目标应用")
			}
			if s.useNativeDarwin() {
				return s.nativePressChord(ctx, chord.Mods, spec)
			}
		}
	}
	parts := strings.Split(combo, "+")
	key := strings.TrimSpace(parts[len(parts)-1])
	mods := map[string]bool{}
	for _, p := range parts[:len(parts)-1] {
		mods[strings.TrimSpace(p)] = true
	}
	switch runtime.GOOS {
	case "darwin":
		var using []string
		if mods["cmd"] || mods["command"] || mods["meta"] {
			using = append(using, "command down")
		}
		if mods["ctrl"] || mods["control"] {
			using = append(using, "control down")
		}
		if mods["alt"] || mods["option"] {
			using = append(using, "option down")
		}
		if mods["shift"] {
			using = append(using, "shift down")
		}
		var stmt string
		if code, ok := macKeyCodes[key]; ok {
			if len(using) > 0 {
				stmt = fmt.Sprintf(`tell application "System Events" to key code %d using {%s}`, code, strings.Join(using, ", "))
			} else {
				stmt = fmt.Sprintf(`tell application "System Events" to key code %d`, code)
			}
		} else if len([]rune(key)) == 1 {
			escaped := strings.ReplaceAll(key, `"`, `\"`)
			if len(using) > 0 {
				stmt = fmt.Sprintf(`tell application "System Events" to keystroke "%s" using {%s}`, escaped, strings.Join(using, ", "))
			} else {
				stmt = fmt.Sprintf(`tell application "System Events" to keystroke "%s"`, escaped)
			}
		} else {
			return fmt.Errorf("不支持的按键: %s", key)
		}
		_, err := s.run(ctx, "osascript", "-e", stmt)
		return err
	case "windows":
		// Map common keys onto SendKeys syntax.
		special := map[string]string{
			"enter": "{ENTER}", "return": "{ENTER}", "tab": "{TAB}", "esc": "{ESC}", "escape": "{ESC}",
			"backspace": "{BACKSPACE}", "delete": "{DELETE}", "up": "{UP}", "down": "{DOWN}",
			"left": "{LEFT}", "right": "{RIGHT}", "home": "{HOME}", "end": "{END}",
			"pageup": "{PGUP}", "pagedown": "{PGDN}", "space": " ",
		}
		var b strings.Builder
		if mods["ctrl"] || mods["control"] || mods["cmd"] || mods["command"] || mods["meta"] {
			b.WriteString("^")
		}
		if mods["alt"] || mods["option"] {
			b.WriteString("%")
		}
		if mods["shift"] {
			b.WriteString("+")
		}
		if sp, ok := special[key]; ok {
			b.WriteString(sp)
		} else if len([]rune(key)) == 1 {
			b.WriteString(strings.ToUpper(key))
			if len(parts) > 1 && mods["shift"] {
				// SendKeys shift prefix already lowers/uppers the character.
				b.Reset()
				if mods["ctrl"] || mods["control"] || mods["cmd"] {
					b.WriteString("^")
				}
				if mods["alt"] || mods["option"] {
					b.WriteString("%")
				}
				if mods["shift"] {
					b.WriteString("+")
				}
				b.WriteString(strings.ToLower(key))
			}
		} else {
			return fmt.Errorf("不支持的按键: %s", key)
		}
		script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.SendKeys]::SendWait('%s')`, strings.ReplaceAll(b.String(), "'", "''"))
		_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		return err
	case "linux":
		xdotoolKey := key
		var prefix []string
		if mods["cmd"] || mods["command"] || mods["meta"] {
			prefix = append(prefix, "super")
		}
		if mods["ctrl"] || mods["control"] {
			prefix = append(prefix, "ctrl")
		}
		if mods["alt"] || mods["option"] {
			prefix = append(prefix, "alt")
		}
		if mods["shift"] {
			prefix = append(prefix, "shift")
		}
		if len(prefix) > 0 {
			xdotoolKey = strings.Join(prefix, "+") + "+" + key
		}
		_, err := s.run(ctx, "xdotool", "key", xdotoolKey)
		return err
	default:
		return fmt.Errorf("当前平台不支持按键模拟: %s", runtime.GOOS)
	}
}

// ActiveWindow returns the frontmost application, window title, and (best
// effort) window bounds and display index.
func (s *Service) ActiveWindow(ctx context.Context) (WindowInfo, error) {
	if err := s.begin(ctx, "active_window", false, nil); err != nil {
		return WindowInfo{}, err
	}
	return s.activeWindowNoBegin(ctx)
}

func (s *Service) activeWindowNoBegin(ctx context.Context) (WindowInfo, error) {
	ds := s.Displays()
	attachDisplay := func(info *WindowInfo) {
		if info.Bounds != nil && len(ds) > 0 {
			if d, ok := DisplayForRect(ds, *info.Bounds); ok {
				info.Display = d.Index
			}
		}
	}
	switch runtime.GOOS {
	case "darwin":
		script := `tell application "System Events" to set frontApp to first application process whose frontmost is true
set appName to name of frontApp
set winTitle to ""
set winBounds to ""
try
  set w to front window of frontApp
  set winTitle to name of w
  set p to position of w
  set sz to size of w
  set winBounds to (item 1 of p as text) & "," & (item 2 of p as text) & "," & (item 1 of sz as text) & "," & (item 2 of sz as text)
end try
return appName & linefeed & winTitle & linefeed & winBounds`
		out, err := s.run(ctx, "osascript", "-e", script)
		if err != nil {
			return WindowInfo{}, err
		}
		parts := strings.Split(strings.TrimRight(out, "\r\n"), "\n")
		info := WindowInfo{}
		if len(parts) > 0 {
			info.App = strings.TrimSpace(parts[0])
		}
		if len(parts) > 1 {
			info.Title = strings.TrimSpace(parts[1])
		}
		if len(parts) > 2 {
			info.Bounds = parseBoundsCSV(parts[2])
		}
		attachDisplay(&info)
		return info, nil
	case "linux":
		app, _ := s.run(ctx, "xdotool", "getactivewindow", "getwindowclassname")
		title, err := s.run(ctx, "xdotool", "getactivewindow", "getwindowname")
		if err != nil {
			return WindowInfo{}, err
		}
		info := WindowInfo{App: strings.TrimSpace(app), Title: strings.TrimSpace(title)}
		if geo, gErr := s.run(ctx, "xdotool", "getactivewindow", "getwindowgeometry", "--shell"); gErr == nil {
			info.Bounds = parseXdotoolGeometry(geo)
			attachDisplay(&info)
		}
		return info, nil
	case "windows":
		script := `Add-Type @'
using System;
using System.Runtime.InteropServices;
using System.Text;
public class W {
 [StructLayout(LayoutKind.Sequential)] public struct RECT { public int Left, Top, Right, Bottom; }
 [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
 [DllImport("user32.dll")] public static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
 [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
 [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
}
'@
$h=[W]::GetForegroundWindow(); $sb=New-Object System.Text.StringBuilder 512; [W]::GetWindowText($h,$sb,512) | Out-Null; $pid=0; [W]::GetWindowThreadProcessId($h,[ref]$pid) | Out-Null; $p=Get-Process -Id $pid -ErrorAction SilentlyContinue; $r=New-Object W+RECT; $ok=[W]::GetWindowRect($h,[ref]$r); Write-Output $p.ProcessName; Write-Output $sb.ToString(); if ($ok) { Write-Output "$($r.Left),$($r.Top),$($r.Right-$r.Left),$($r.Bottom-$r.Top)" }`
		out, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		if err != nil {
			return WindowInfo{}, err
		}
		parts := strings.Split(strings.TrimRight(out, "\r\n"), "\n")
		info := WindowInfo{}
		if len(parts) > 0 {
			info.App = strings.TrimSpace(parts[0])
		}
		if len(parts) > 1 {
			info.Title = strings.TrimSpace(parts[1])
		}
		if len(parts) > 2 {
			info.Bounds = parseBoundsCSV(parts[2])
		}
		attachDisplay(&info)
		return info, nil
	default:
		return WindowInfo{}, fmt.Errorf("当前平台不支持获取前台窗口: %s", runtime.GOOS)
	}
}

func parseBoundsCSV(s string) *Rect {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 4 {
		return nil
	}
	x, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	w, err3 := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	h, err4 := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || w <= 0 || h <= 0 {
		return nil
	}
	return &Rect{X: x, Y: y, W: w, H: h}
}

func parseXdotoolGeometry(out string) *Rect {
	vals := map[string]float64{}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			vals[strings.TrimSpace(k)] = n
		}
	}
	if vals["WIDTH"] <= 0 || vals["HEIGHT"] <= 0 {
		return nil
	}
	return &Rect{X: vals["X"], Y: vals["Y"], W: vals["WIDTH"], H: vals["HEIGHT"]}
}

// nativePressChord presses a key with temporary modifiers on macOS CGEvent.
func (s *Service) nativePressChord(ctx context.Context, extra Mod, spec KeySpec) error {
	if spec.Shift {
		extra |= ModShift
		spec = spec.Bare()
	}
	baseMods := s.currentMods()
	var down []KeySpec
	cur := baseMods
	releaseTemp := func() {
		for i := len(down) - 1; i >= 0; i-- {
			cur &^= down[i].Mod
			_ = nativeKey(down[i], false, cur)
		}
	}
	for _, m := range modKeyCodes {
		if extra&m.mod != 0 && baseMods&m.mod == 0 {
			mk := KeySpec{Code: m.code, Mod: m.mod}
			cur |= m.mod
			if err := nativeKey(mk, true, cur); err != nil {
				releaseTemp()
				return err
			}
			down = append(down, mk)
			time.Sleep(10 * time.Millisecond)
		}
	}
	defer releaseTemp()
	if err := nativeKey(spec, true, cur); err != nil {
		return err
	}
	werr := sleepContext(ctx, 20*time.Millisecond)
	if upErr := nativeKey(spec, false, cur); upErr != nil && werr == nil {
		return upErr
	}
	return werr
}

// RightClick right-clicks at (x, y).
func (s *Service) RightClick(ctx context.Context, x, y int) error {
	if err := s.begin(ctx, "rightclick", true, map[string]any{"x": x, "y": y}); err != nil {
		return err
	}
	if err := s.checkTakeover(OnBoth); err != nil {
		return err
	}
	if s.useNativeDarwin() {
		if err := s.glideTo(ctx, float64(x), float64(y), ""); err != nil {
			return err
		}
		if err := sleepContext(ctx, 15*time.Millisecond); err != nil {
			return err
		}
		mods := s.currentMods()
		if err := nativeMouseButton("right", true, float64(x), float64(y), 1, mods); err != nil {
			return err
		}
		werr := sleepContext(ctx, 25*time.Millisecond)
		if upErr := nativeMouseButton("right", false, float64(x), float64(y), 1, mods); upErr != nil && werr == nil {
			return upErr
		}
		return werr
	}
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick", "rc:"+cliclickPoint(x, y))
			return err
		}
		return errors.New("macOS 右键点击需要原生 CGEvent 或 cliclick")
	case "linux":
		_, err := s.run(ctx, "xdotool", xdotoolMouseMoveArgs(x, y, "click", "3")...)
		return err
	case "windows":
		script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point(%d,%d); Add-Type '[DllImport("user32.dll")] public static extern void mouse_event(uint f,uint dx,uint dy,uint d,UIntPtr e);' -Name M; [M]::mouse_event(8,0,0,0,[UIntPtr]::Zero); [M]::mouse_event(16,0,0,0,[UIntPtr]::Zero)`, x, y)
		_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		return err
	default:
		return fmt.Errorf("当前平台不支持右键点击: %s", runtime.GOOS)
	}
}

// DoubleClick double-clicks at (x, y).
func (s *Service) DoubleClick(ctx context.Context, x, y int) error {
	if err := s.begin(ctx, "doubleclick", true, map[string]any{"x": x, "y": y}); err != nil {
		return err
	}
	if err := s.checkTakeover(OnBoth); err != nil {
		return err
	}
	if s.useNativeDarwin() {
		if err := s.glideTo(ctx, float64(x), float64(y), ""); err != nil {
			return err
		}
		if err := sleepContext(ctx, 15*time.Millisecond); err != nil {
			return err
		}
		mods := s.currentMods()
		for click := 1; click <= 2; click++ {
			if err := nativeMouseButton("left", true, float64(x), float64(y), click, mods); err != nil {
				return err
			}
			_ = sleepContext(ctx, 20*time.Millisecond)
			if err := nativeMouseButton("left", false, float64(x), float64(y), click, mods); err != nil {
				return err
			}
			if click == 1 {
				if err := sleepContext(ctx, 50*time.Millisecond); err != nil {
					return err
				}
			}
		}
		return nil
	}
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick", "dc:"+cliclickPoint(x, y))
			return err
		}
		return errors.New("macOS 双击需要原生 CGEvent 或 cliclick")
	case "linux":
		_, err := s.run(ctx, "xdotool", xdotoolMouseMoveArgs(x, y, "click", "--repeat", "2", "--delay", "80", "1")...)
		return err
	case "windows":
		script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point(%d,%d); Add-Type '[DllImport("user32.dll")] public static extern void mouse_event(uint f,uint dx,uint dy,uint d,UIntPtr e);' -Name M; [M]::mouse_event(2,0,0,0,[UIntPtr]::Zero); [M]::mouse_event(4,0,0,0,[UIntPtr]::Zero); Start-Sleep -Milliseconds 80; [M]::mouse_event(2,0,0,0,[UIntPtr]::Zero); [M]::mouse_event(4,0,0,0,[UIntPtr]::Zero)`, x, y)
		_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		return err
	default:
		return fmt.Errorf("当前平台不支持双击: %s", runtime.GOOS)
	}
}

// Drag drags from (x1, y1) to (x2, y2).
func (s *Service) Drag(ctx context.Context, x1, y1, x2, y2 int) error {
	if err := s.begin(ctx, "drag", true, map[string]any{"x1": x1, "y1": y1, "x2": x2, "y2": y2}); err != nil {
		return err
	}
	if err := s.checkTakeover(OnBoth); err != nil {
		return err
	}
	if s.useNativeDarwin() {
		if err := s.glideTo(ctx, float64(x1), float64(y1), ""); err != nil {
			return err
		}
		mods := s.currentMods()
		if err := nativeMouseButton("left", true, float64(x1), float64(y1), 1, mods); err != nil {
			return err
		}
		if err := sleepContext(ctx, 40*time.Millisecond); err != nil {
			_ = nativeMouseButton("left", false, float64(x1), float64(y1), 1, mods)
			return err
		}
		err := s.glideTo(ctx, float64(x2), float64(y2), "left")
		cx, cy, cErr := nativeCursor()
		if cErr != nil {
			cx, cy = float64(x2), float64(y2)
		}
		if upErr := nativeMouseButton("left", false, cx, cy, 1, mods); upErr != nil && err == nil {
			err = upErr
		}
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick",
				"dd:"+cliclickPoint(x1, y1), "w:80", "dm:"+cliclickPoint(x2, y2), "w:80", "du:"+cliclickPoint(x2, y2))
			return err
		}
		return errors.New("macOS 拖拽需要原生 CGEvent 或 cliclick")
	case "linux":
		args := xdotoolMouseMoveArgs(x1, y1, "mousedown", "1")
		args = append(args, xdotoolMouseMoveArgs(x2, y2, "mouseup", "1")...)
		_, err := s.run(ctx, "xdotool", args...)
		return err
	case "windows":
		script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; Add-Type '[DllImport("user32.dll")] public static extern void mouse_event(uint f,uint dx,uint dy,uint d,UIntPtr e);' -Name M; [System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point(%d,%d); [M]::mouse_event(2,0,0,0,[UIntPtr]::Zero); Start-Sleep -Milliseconds 80; [System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point(%d,%d); Start-Sleep -Milliseconds 80; [M]::mouse_event(4,0,0,0,[UIntPtr]::Zero)`, x1, y1, x2, y2)
		_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		return err
	default:
		return fmt.Errorf("当前平台不支持拖拽: %s", runtime.GOOS)
	}
}

// Scroll scrolls the wheel vertically by delta (positive scrolls down). On
// macOS with native CGEvent, small deltas (|delta| <= 30) are treated as wheel
// notches (~32px each) while larger values are pixel offsets.
func (s *Service) Scroll(ctx context.Context, delta int) error {
	return s.ScrollXY(ctx, 0, delta)
}

// ScrollXY scrolls horizontally by dx and vertically by dy (positive dy down,
// positive dx right).
func (s *Service) ScrollXY(ctx context.Context, dx, dy int) error {
	if dx == 0 && dy == 0 {
		return nil
	}
	if err := s.begin(ctx, "scroll", true, map[string]any{"dx": dx, "dy": dy}); err != nil {
		return err
	}
	if err := s.checkTakeover(OnMouse); err != nil {
		return err
	}
	if s.useNativeDarwin() {
		pxX, pxY := float64(dx), float64(dy)
		if dx == 0 && math.Abs(pxY) <= 30 {
			pxY *= 32
		}
		return nativeScroll(pxX, pxY, s.currentMods())
	}
	delta := dy
	if delta == 0 {
		return fmt.Errorf("当前平台暂不支持水平滚动: %s", runtime.GOOS)
	}
	dir := "5"
	if delta < 0 {
		dir = "4"
	}
	n := delta
	if n < 0 {
		n = -n
	}
	switch runtime.GOOS {
	case "linux":
		_, err := s.run(ctx, "xdotool", "click", "--repeat", strconv.Itoa(n), dir)
		return err
	case "windows":
		amount := 120 * n
		if delta < 0 {
			amount = -amount
		}
		script := fmt.Sprintf(`Add-Type '[DllImport("user32.dll")] public static extern void mouse_event(uint f,uint dx,uint dy,int d,UIntPtr e);' -Name M; [M]::mouse_event(2048,0,0,%d,[UIntPtr]::Zero)`, amount)
		_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		return err
	default:
		return fmt.Errorf("当前平台暂不支持滚轮滚动: %s", runtime.GOOS)
	}
}

// Activate brings an application to the foreground by name.
func (s *Service) Activate(ctx context.Context, app string) error {
	app = strings.TrimSpace(app)
	if app == "" {
		return errors.New("需要应用名称")
	}
	if err := s.begin(ctx, "activate", true, map[string]any{"app": app}); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		escaped := strings.ReplaceAll(app, `"`, `\"`)
		_, err := s.run(ctx, "osascript", "-e", fmt.Sprintf(`tell application "%s" to activate`, escaped))
		return err
	case "linux":
		if s.hasBinary("wmctrl") {
			if _, err := s.run(ctx, "wmctrl", "-a", app); err == nil {
				return nil
			}
		}
		_, err := s.run(ctx, "xdotool", "search", "--onlyvisible", "--name", app, "windowactivate", "--sync")
		return err
	case "windows":
		script := fmt.Sprintf(`$ws = New-Object -ComObject WScript.Shell; $null = $ws.AppActivate('%s')`, strings.ReplaceAll(app, "'", "''"))
		_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		return err
	default:
		return fmt.Errorf("当前平台不支持激活窗口: %s", runtime.GOOS)
	}
}

// AXSnapshot returns a text outline of the frontmost window's UI elements
// (roles/names/descriptions) as a cheap accessibility tree for models. It is
// implemented via System Events on macOS and is best-effort elsewhere.
func (s *Service) AXSnapshot(ctx context.Context) (string, error) {
	if err := s.begin(ctx, "ax_snapshot", false, nil); err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "darwin":
		script := `tell application "System Events"
  set frontApp to first application process whose frontmost is true
  set appName to name of frontApp
  try
    set win to front window of frontApp
    set winTitle to name of win
  on error
    return appName & " (no window)"
  end try
  set out to "APP: " & appName & " | WINDOW: " & winTitle & linefeed
  try
    set els to entire contents of win
  on error
    return out
  end try
  set count to 0
  repeat with e in els
    if count > 250 then exit repeat
    try
      set r to role of e
      set n to ""
      try
        set n to name of e
      end try
      set d to ""
      try
        set d to description of e
      end try
      set v to ""
      try
        set v to value of e as text
      end try
      if n is not "" or d is not "" or v is not "" then
        set out to out & r & " | " & n & " | " & d & " | " & v & linefeed
        set count to count + 1
      end if
    end try
  end repeat
  return out
end tell`
		out, err := s.run(ctx, "osascript", "-e", script)
		if err != nil {
			return "", fmt.Errorf("读取可访问性树失败: %w", err)
		}
		if r := []rune(out); len(r) > 12000 {
			out = string(r[:12000]) + "\n…（已截断）"
		}
		return strings.TrimSpace(out), nil
	case "linux":
		if s.hasBinary("xwininfo") {
			out, err := s.run(ctx, "xwininfo", "-root", "-tree")
			if err != nil {
				return "", err
			}
			if r := []rune(out); len(r) > 12000 {
				out = string(r[:12000]) + "\n…（已截断）"
			}
			return strings.TrimSpace(out), nil
		}
		return "", errors.New("Linux 可访问性树需要 xwininfo；Wayland 暂不支持")
	default:
		return "", fmt.Errorf("当前平台暂不支持可访问性树: %s", runtime.GOOS)
	}
}

// Windows lists visible top-level windows (best effort per platform), annotated
// with display index when window bounds and displays are available.
func (s *Service) Windows(ctx context.Context) ([]WindowInfo, error) {
	if err := s.begin(ctx, "windows", false, nil); err != nil {
		return nil, err
	}
	ds := s.Displays()
	var out []WindowInfo
	switch runtime.GOOS {
	case "darwin":
		script := `tell application "System Events"
  set out to ""
  repeat with p in (application processes whose visible is true)
    try
      set pn to name of p
      repeat with w in windows of p
        try
          set wt to name of w
          if wt is not "" then
            set wb to ""
            try
              set pos to position of w
              set sz to size of w
              set wb to (item 1 of pos as text) & "," & (item 2 of pos as text) & "," & (item 1 of sz as text) & "," & (item 2 of sz as text)
            end try
            set out to out & pn & "\t" & wt & "\t" & wb & linefeed
          end if
        end try
      end repeat
    end try
  end repeat
  return out
end tell`
		raw, err := s.run(ctx, "osascript", "-e", script)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
			parts := strings.SplitN(line, "\t", 3)
			if len(parts) >= 2 {
				wi := WindowInfo{App: strings.TrimSpace(parts[0]), Title: strings.TrimSpace(parts[1])}
				if len(parts) == 3 {
					wi.Bounds = parseBoundsCSV(parts[2])
					if wi.Bounds != nil && len(ds) > 0 {
						if d, ok := DisplayForRect(ds, *wi.Bounds); ok {
							wi.Display = d.Index
						}
					}
				}
				out = append(out, wi)
			}
		}
	case "linux":
		if s.hasBinary("wmctrl") {
			raw, err := s.run(ctx, "wmctrl", "-lG")
			if err == nil {
				for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
					fields := strings.Fields(line)
					if len(fields) >= 8 {
						x, _ := strconv.ParseFloat(fields[2], 64)
						y, _ := strconv.ParseFloat(fields[3], 64)
						w, _ := strconv.ParseFloat(fields[4], 64)
						h, _ := strconv.ParseFloat(fields[5], 64)
						wi := WindowInfo{App: fields[6], Title: strings.Join(fields[7:], " ")}
						if w > 0 && h > 0 {
							wi.Bounds = &Rect{X: x, Y: y, W: w, H: h}
							if len(ds) > 0 {
								if d, ok := DisplayForRect(ds, *wi.Bounds); ok {
									wi.Display = d.Index
								}
							}
						}
						out = append(out, wi)
					}
				}
			}
		}
		if len(out) == 0 {
			raw, err := s.run(ctx, "xdotool", "search", "--onlyvisible", "--name", "", "getwindowname", "%@")
			if err != nil {
				return nil, err
			}
			for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
				if strings.TrimSpace(line) != "" {
					out = append(out, WindowInfo{Title: strings.TrimSpace(line)})
				}
			}
		}
	case "windows":
		script := `Get-Process | Where-Object { $_.MainWindowTitle -ne '' } | ForEach-Object { $_.ProcessName + "\t" + $_.MainWindowTitle }`
		raw, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
			parts := strings.SplitN(line, "\t", 2)
			if len(parts) == 2 {
				out = append(out, WindowInfo{App: strings.TrimSpace(parts[0]), Title: strings.TrimSpace(parts[1])})
			}
		}
	default:
		return nil, fmt.Errorf("当前平台不支持窗口列表: %s", runtime.GOOS)
	}
	if len(out) > 80 {
		out = out[:80]
	}
	return out, nil
}
