package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	cdisp "github.com/ELY-Open-Source/CrychicUI/display"
	ctypo "github.com/ELY-Open-Source/CrychicUI/typography"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/computeruse"
	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// computerUseTab shows permissions, safety controls and recent audit entries.
func (cw *ChatWindow) computerUseTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	svc := cw.computerUseService()
	info := svc.Info()
	status := cw.cuPageStatus
	if cw.cuPageStatus == "" {
		cw.cuPageStatus = ""
	}
	_ = status
	str := func(key string) string {
		if v, ok := info[key]; ok {
			return fmt.Sprintf("%v", v)
		}
		return "-"
	}
	settingsScroll(c, func() {
		settingsHeader(c, "桌面自动化（Computer Use）",
			"macOS 原生 CGEvent 驱动（免 cliclick），支持批量动作、画面静止等待与用户优先接管（动键鼠立即让权，双击 Esc 或快捷键急停）。", nil)
		cardShell(c, "cu:status", func() {
			stopped, _ := info["stopped"].(bool)
			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u * 1.5).Children(func() {
				icons.DrawKubaiBadge(c, "computeruse", 28, 16, k.Accent, !stopped, false)
				mgo.Text(c, "状态与权限").FontWeight(600).Grow(1)
				if stopped {
					cdisp.StatusBadge(c, "已紧急停止", false)
				} else {
					cdisp.StatusBadge(c, "运行就绪", true)
				}
			})
			mgo.Row(c).FillWidth().Gap(u * 2).Wrap().Children(func() {
				cuTag(c, "平台", str("platform"))
				cuTag(c, "原生输入", str("native_input"))
				cuTag(c, "辅助功能", str("accessibility"))
				cuTag(c, "屏幕录制", str("screen_recording"))
				cuTag(c, "安全输入", str("secure_input"))
				cuTag(c, "已停止", str("stopped"))
			})
			mgo.Row(c).FillWidth().Gap(u).Wrap().Children(func() {
				if kit.Button(c, "请求权限", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("lock-open")}).Clicked() {
					out := svc.RequestPermissions()
					cw.cuPageStatus = fmt.Sprintf("已发起权限请求：辅助功能=%v 屏幕录制=%v", out["accessibility"], out["screen_recording"])
					cw.invalidate()
				}
				if kit.Button(c, "刷新", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw")}).Clicked() {
					cw.cuPageStatus = "状态已刷新"
					cw.invalidate()
				}
				if kit.Button(c, "释放卡住按键", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("key-round")}).Clicked() {
					if err := svc.LetGo(); err != nil {
						cw.cuPageStatus = "释放按键失败：" + err.Error()
					} else {
						cw.cuPageStatus = "已释放所有按住的键盘与鼠标按键"
					}
					cw.invalidate()
				}
				if stopped, _ := info["stopped"].(bool); stopped {
					if kit.Button(c, "恢复启用", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("play")}).Clicked() {
						_ = svc.Resume()
						cw.cuPageStatus = "已清除紧急停止标记"
						cw.invalidate()
					}
				} else if kit.Button(c, "紧急停止", kit.ButtonOptions{Variant: kit.Danger, Icon: icons.Must("square")}).Clicked() {
					_ = svc.Stop()
					cw.cuPageStatus = "已紧急停止；恢复前所有 Computer Use 操作都会被拒绝"
					cw.invalidate()
				}
			})
			if cw.cuPageStatus != "" {
				mgo.Text(c, cw.cuPageStatus).FontSize(caption).TextColor(k.TextMuted)
			}
		})
		cardShell(c, "cu:shortcut", func() {
			activeShortcut := strings.TrimSpace(cw.cfg.ComputerUse.StopShortcut)
			if activeShortcut == "" {
				activeShortcut = defaultComputerUseStopShortcut
			}
			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
				mgo.Text(c, "紧急停止快捷键").FontWeight(600).FontSize(caption).Grow(1)
				ctypo.Kbd(c, activeShortcut, false)
			})
			kit.TextInput(c, &cw.cfg.ComputerUse.StopShortcut, kit.TextInputOptions{
				Label: "紧急停止快捷键", Placeholder: defaultComputerUseStopShortcut,
			})
			mgo.Text(c, "默认 "+defaultComputerUseStopShortcut+"；留空使用默认值。可在任何应用前台按下立即停止桌面自动化。").FontSize(caption).TextColor(k.TextMuted)
			mgo.Row(c).Gap(u).Children(func() {
				if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save")}).Clicked() {
					_ = config.SaveConfig(cw.cfg)
					cw.applyComputerUseShortcut()
					cw.cuPageStatus = "已保存快捷键"
					cw.invalidate()
				}
				if kit.Button(c, "恢复默认", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("refresh-cw")}).Clicked() {
					cw.cfg.ComputerUse.StopShortcut = ""
					_ = config.SaveConfig(cw.cfg)
					cw.applyComputerUseShortcut()
					cw.cuPageStatus = "已恢复默认快捷键"
					cw.invalidate()
				}
			})
		})
		cardShell(c, "cu:audit", func() {
			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
				mgo.Text(c, "最近操作审计").FontWeight(600).FontSize(caption).Grow(1)
				if kit.Button(c, "清空审计", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("trash")}).Clicked() {
					_ = os.Remove(svc.AuditFile())
					cw.cuPageStatus = "已清空审计日志"
					cw.invalidate()
				}
				if kit.Button(c, "清理截图缓存", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("trash")}).Clicked() {
					cw.cleanupComputerUseScreenshots()
				}
			})
			lines := tailLines(svc.AuditFile(), 12)
			if len(lines) == 0 {
				mgo.Text(c, "暂无审计记录").FontSize(caption).TextColor(k.TextMuted)
			} else {
				for _, line := range lines {
					mgo.Text(c, line).Font(mtheme.MonoFont).FontSize(caption).TextColor(k.TextMuted).SingleLine().Ellipsis("…")
				}
			}
			mgo.Text(c, "日志位置："+svc.AuditFile()).FontSize(caption).TextColor(k.TextMuted).SingleLine().Ellipsis("…")
		})
	})
}

func cuTag(c *mgo.Context, label, value string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	valColor := k.Text
	borderCol := k.Border
	switch value {
	case "true":
		valColor = k.Success
		borderCol = k.Success.Alpha(0.35)
	case "false":
		if label == "辅助功能" || label == "屏幕录制" {
			valColor = k.Danger
			borderCol = k.Danger.Alpha(0.35)
		} else {
			valColor = k.TextMuted
		}
	}
	if label == "已停止" && value == "true" {
		valColor = k.Danger
		borderCol = k.Danger.Alpha(0.45)
	}
	mgo.Row(c).AlignItems(mgo.Center).Gap(u/2).Padding(u/2, u*1.5).Radius(mtheme.ControlRadius).
		Background(k.Background).Border(mtheme.BorderWidth, borderCol).Children(func() {
		mgo.Text(c, label+"：").FontSize(caption).TextColor(k.TextMuted)
		mgo.Text(c, value).FontSize(caption).FontWeight(500).TextColor(valColor)
	})
}

func tailLines(path string, n int) []string {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// cleanupComputerUseScreenshots removes temp screenshots and the current
// conversation workspace's screenshot folder.
func (cw *ChatWindow) cleanupComputerUseScreenshots() {
	removed := 0
	removeMatching := func(dir, glob string) {
		matches, _ := filepath.Glob(filepath.Join(dir, glob))
		for _, m := range matches {
			if os.Remove(m) == nil {
				removed++
			}
		}
	}
	removeMatching(os.TempDir(), "chatgo-screen-*")
	if cw.cur != nil && cw.cur.Workspace != "" {
		removeMatching(filepath.Join(cw.cur.Workspace, ".chatgo-screenshots"), "*")
	}
	cw.cuPageStatus = fmt.Sprintf("已清理 %d 个截图文件", removed)
	cw.invalidate()
}

var _ = computeruse.StopSentinelPath
