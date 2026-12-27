// Package computeruse is a small pure-Go desktop automation backend. It uses
// each operating system's own tools (screencapture/osascript on macOS,
// xdotool/scrot on Linux, PowerShell on Windows) so it stays CGO-free and
// cross-compilable. Mouse/keyboard actions require Accessibility permission on
// macOS and are meant to be gated by ChatGo's tool approval.
package computeruse

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Service executes desktop actions.
type Service struct {
	// Run runs an external command (injectable in tests).
	Run func(ctx context.Context, name string, args ...string) (string, error)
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

// Info describes supported capabilities for the current platform.
func (s *Service) Info() map[string]any {
	return map[string]any{
		"platform":   runtime.GOOS,
		"cliclick":   s.hasBinary("cliclick"),
		"osascript":  s.hasBinary("osascript"),
		"xdotool":    s.hasBinary("xdotool"),
		"screenshot": runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows",
	}
}

// Screenshot captures the main display to a PNG file and returns its path.
func (s *Service) Screenshot(ctx context.Context, dir string) (string, error) {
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
		// Use clipboard paste for reliable unicode input.
		script := `$t=[Console]::In.ReadToEnd(); Set-Clipboard -Value $t; Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.SendKeys]::SendWait("^v")`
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
