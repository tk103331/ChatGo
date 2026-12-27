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
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"chatgo/internal/capture"
)

// Service executes desktop actions.
type Service struct {
	// Run runs an external command (injectable in tests).
	Run func(ctx context.Context, name string, args ...string) (string, error)
	// MaxPerMinute caps automation actions per rolling minute (default 60).
	MaxPerMinute int
	// AuditPath is the JSONL audit log path (default
	// ~/.chatgo/computeruse-audit.log).
	AuditPath string
	mu        sync.Mutex
	actions   []time.Time
}

// WindowInfo describes the foreground window.
type WindowInfo struct {
	App   string `json:"app"`
	Title string `json:"title"`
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
// (across processes) until Resume is called.
func (s *Service) Stop() error {
	p := StopSentinelPath()
	if p == "" {
		return errors.New("无法定位停止标记文件")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o600)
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
	max := s.MaxPerMinute
	if max <= 0 {
		max = 60
	}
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
	return map[string]any{
		"platform":         runtime.GOOS,
		"cliclick":         s.hasBinary("cliclick"),
		"osascript":        s.hasBinary("osascript"),
		"xdotool":          s.hasBinary("xdotool"),
		"screenshot":       runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows",
		"accessibility":    perm,
		"screen_recording": ScreenRecordingPermission(),
		"secure_input":     capture.SecureInputEnabled(),
		"stopped":          s.IsStopped(),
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
	if err := s.begin(ctx, "screenshot", false, nil); err != nil {
		return "", err
	}
	if s.Run == nil && runtime.GOOS == "darwin" && ScreenRecordingPermission() == "denied" {
		return "", errors.New("缺少屏幕录制权限：请在系统设置 → 隐私与安全性 → 屏幕录制中授权 ChatGo（可调用 chatgo computeruse permissions --request）")
	}
	if strings.TrimSpace(dir) == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "chatgo-screen-"+time.Now().Format("20060102-150405.000")+".png")
	switch runtime.GOOS {
	case "darwin":
		if _, err := s.run(ctx, "screencapture", "-x", "-t", "png", path); err != nil {
			return "", err
		}
	case "linux":
		switch {
		case s.hasBinary("gnome-screenshot"):
			_, err := s.run(ctx, "gnome-screenshot", "-f", path)
			if err != nil {
				return "", err
			}
		case s.hasBinary("scrot"):
			_, err := s.run(ctx, "scrot", "-o", path)
			if err != nil {
				return "", err
			}
		case s.hasBinary("import"):
			_, err := s.run(ctx, "import", "-window", "root", path)
			if err != nil {
				return "", err
			}
		default:
			return "", errors.New("未找到截图工具（gnome-screenshot/scrot/import）")
		}
	case "windows":
		script := `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[System.Windows.Forms.Screen]::PrimaryScreen.Bounds; $bmp=New-Object System.Drawing.Bitmap $b.Width,$b.Height; $g=[System.Drawing.Graphics]::FromImage($bmp); $g.CopyFromScreen($b.Location,[System.Drawing.Point]::Empty,$b.Size); $bmp.Save('` + path + `')`
		if _, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("当前平台不支持截图: %s", runtime.GOOS)
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("截图文件未生成: %w", err)
	}
	return path, nil
}

// Move moves the pointer to (x, y).
func (s *Service) Move(ctx context.Context, x, y int) error {
	if err := s.begin(ctx, "move", true, map[string]any{"x": x, "y": y}); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick", fmt.Sprintf("m:%d,%d", x, y))
			return err
		}
		return errors.New("macOS 鼠标移动需要 cliclick（brew install cliclick）")
	case "linux":
		_, err := s.run(ctx, "xdotool", "mousemove", strconv.Itoa(x), strconv.Itoa(y))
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
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick", fmt.Sprintf("c:%d,%d", x, y))
			return err
		}
		script := fmt.Sprintf(`tell application "System Events" to click at {%d, %d}`, x, y)
		_, err := s.run(ctx, "osascript", "-e", script)
		return err
	case "linux":
		_, err := s.run(ctx, "xdotool", "mousemove", strconv.Itoa(x), strconv.Itoa(y), "click", "1")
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

// ActiveWindow returns the frontmost application and window title.
func (s *Service) ActiveWindow(ctx context.Context) (WindowInfo, error) {
	if err := s.begin(ctx, "active_window", false, nil); err != nil {
		return WindowInfo{}, err
	}
	switch runtime.GOOS {
	case "darwin":
		script := `tell application "System Events" to set frontApp to first application process whose frontmost is true
set appName to name of frontApp
try
  set winTitle to name of front window of frontApp
on error
  set winTitle to ""
end try
return appName & "
" & winTitle`
		out, err := s.run(ctx, "osascript", "-e", script)
		if err != nil {
			return WindowInfo{}, err
		}
		parts := strings.SplitN(strings.TrimSpace(out), "\n", 2)
		info := WindowInfo{App: parts[0]}
		if len(parts) > 1 {
			info.Title = parts[1]
		}
		return info, nil
	case "linux":
		app, _ := s.run(ctx, "xdotool", "getactivewindow", "getwindowclassname")
		title, err := s.run(ctx, "xdotool", "getactivewindow", "getwindowname")
		if err != nil {
			return WindowInfo{}, err
		}
		return WindowInfo{App: strings.TrimSpace(app), Title: strings.TrimSpace(title)}, nil
	case "windows":
		script := `Add-Type @'
using System;
using System.Runtime.InteropServices;
using System.Text;
public class W {
 [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
 [DllImport("user32.dll")] public static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
 [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
}
'@
$h=[W]::GetForegroundWindow(); $sb=New-Object System.Text.StringBuilder 512; [W]::GetWindowText($h,$sb,512) | Out-Null; $pid=0; [W]::GetWindowThreadProcessId($h,[ref]$pid) | Out-Null; $p=Get-Process -Id $pid -ErrorAction SilentlyContinue; Write-Output $p.ProcessName; Write-Output $sb.ToString()`
		out, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		if err != nil {
			return WindowInfo{}, err
		}
		parts := strings.SplitN(strings.TrimSpace(out), "\n", 2)
		info := WindowInfo{App: strings.TrimSpace(parts[0])}
		if len(parts) > 1 {
			info.Title = strings.TrimSpace(parts[1])
		}
		return info, nil
	default:
		return WindowInfo{}, fmt.Errorf("当前平台不支持获取前台窗口: %s", runtime.GOOS)
	}
}

// RightClick right-clicks at (x, y).
func (s *Service) RightClick(ctx context.Context, x, y int) error {
	if err := s.begin(ctx, "rightclick", true, map[string]any{"x": x, "y": y}); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick", fmt.Sprintf("rc:%d,%d", x, y))
			return err
		}
		return errors.New("macOS 右键点击需要 cliclick（brew install cliclick）")
	case "linux":
		_, err := s.run(ctx, "xdotool", "mousemove", strconv.Itoa(x), strconv.Itoa(y), "click", "3")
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
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick", fmt.Sprintf("dc:%d,%d", x, y))
			return err
		}
		return errors.New("macOS 双击需要 cliclick（brew install cliclick）")
	case "linux":
		_, err := s.run(ctx, "xdotool", "mousemove", strconv.Itoa(x), strconv.Itoa(y), "click", "--repeat", "2", "--delay", "80", "1")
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
	switch runtime.GOOS {
	case "darwin":
		if s.hasBinary("cliclick") {
			_, err := s.run(ctx, "cliclick",
				fmt.Sprintf("dd:%d,%d", x1, y1), "w:80", fmt.Sprintf("dm:%d,%d", x2, y2), "w:80", fmt.Sprintf("du:%d,%d", x2, y2))
			return err
		}
		return errors.New("macOS 拖拽需要 cliclick（brew install cliclick）")
	case "linux":
		_, err := s.run(ctx, "xdotool", "mousemove", strconv.Itoa(x1), strconv.Itoa(y1),
			"mousedown", "1", "mousemove", "--sync", strconv.Itoa(x2), strconv.Itoa(y2), "mouseup", "1")
		return err
	case "windows":
		script := fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; Add-Type '[DllImport("user32.dll")] public static extern void mouse_event(uint f,uint dx,uint dy,uint d,UIntPtr e);' -Name M; [System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point(%d,%d); [M]::mouse_event(2,0,0,0,[UIntPtr]::Zero); Start-Sleep -Milliseconds 80; [System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point(%d,%d); Start-Sleep -Milliseconds 80; [M]::mouse_event(4,0,0,0,[UIntPtr]::Zero)`, x1, y1, x2, y2)
		_, err := s.run(ctx, "powershell", "-NoProfile", "-Command", script)
		return err
	default:
		return fmt.Errorf("当前平台不支持拖拽: %s", runtime.GOOS)
	}
}

// Scroll scrolls the wheel by delta wheel clicks (positive scrolls down).
func (s *Service) Scroll(ctx context.Context, delta int) error {
	if delta == 0 {
		return nil
	}
	if err := s.begin(ctx, "scroll", true, map[string]any{"delta": delta}); err != nil {
		return err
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

// Windows lists visible top-level windows (best effort per platform).
func (s *Service) Windows(ctx context.Context) ([]WindowInfo, error) {
	if err := s.begin(ctx, "windows", false, nil); err != nil {
		return nil, err
	}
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
          if wt is not "" then set out to out & pn & "\t" & wt & linefeed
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
			parts := strings.SplitN(line, "\t", 2)
			if len(parts) == 2 {
				out = append(out, WindowInfo{App: strings.TrimSpace(parts[0]), Title: strings.TrimSpace(parts[1])})
			}
		}
	case "linux":
		if s.hasBinary("wmctrl") {
			raw, err := s.run(ctx, "wmctrl", "-l")
			if err == nil {
				for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
					fields := strings.Fields(line)
					if len(fields) >= 4 {
						title := strings.Join(fields[3:], " ")
						out = append(out, WindowInfo{App: fields[2], Title: title})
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
