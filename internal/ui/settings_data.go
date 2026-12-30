package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	cdisp "github.com/ELY-Open-Source/CrychicUI/display"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/backup"
	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// dataTab configures automatic backups and offers manual export/import.
func (cw *ChatWindow) dataTab(c *mgo.Context) {
	if cw.cfg == nil {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	ab := &cw.cfg.AutoBackup
	if ab.IntervalHours <= 0 {
		ab.IntervalHours = 24
	}
	if ab.Keep <= 0 {
		ab.Keep = 14
	}
	save := func() { _ = config.SaveConfig(cw.cfg) }
	settingsScroll(c, func() {
		settingsGroup(c, "data:location", "数据位置",
			"配置、会话、看板和 hooks 都保存在这里；API Key 目前以明文保存在 config.yaml 中。",
			func() {
				dir, err := backup.DefaultDir()
				if err != nil {
					dir = "~/.chatgo"
				}
				mgo.Row(c).FillWidth().Gap(u * 1.5).AlignItems(mgo.Center).
					Padding(u*1.5, u*2).Radius(mtheme.ControlRadius).
					Background(k.Background).Border(mtheme.BorderWidth, k.Border).Children(func() {
					icons.DrawKubai(c, "hard-drive", 16, k.Accent, true, false).Shrink(0)
					mgo.Text(c, dir).Font(mtheme.MonoFont).FontSize(small).TextColor(k.Text).
						Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(dir)
					if mcore.IconAction(c, icons.Must("copy"), "复制路径").Tooltip("复制数据目录路径").Clicked() {
						c.WriteClipboard(dir)
						cw.toast("已复制路径", mcore.SeveritySuccess)
					}
					if kit.Button(c, "打开目录", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("folder")}).Clicked() {
						openPath(dir)
					}
				})
			})

		settingsGroup(c, "data:autobackup", "自动备份",
			"定期导出包含 config.yaml、会话、看板和 hooks 的 zip 备份到同步目录。数据库和插件代码不包含在内。",
			func() {
				mgo.Row(c).AlignItems(mgo.Center).Gap(u).Children(func() {
					if ab.Enabled {
						cdisp.StatusBadge(c, "自动备份已开启", true)
					} else {
						cdisp.StatusBadge(c, "自动备份未开启", false)
					}
				})
				if kit.SwitchRow(c, &ab.Enabled, "启用自动备份", kit.SwitchRowOptions{
					Hint: "修改后在下次启动 ChatGo 时生效；可先点下方「立即备份」验证目录。",
				}).Changed() {
					save()
				}
				mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.End).Children(func() {
					in := kit.TextInput(c, &ab.Dir, kit.TextInputOptions{
						Label: "备份目录", Placeholder: "备份目录，例如 ~/Dropbox/ChatGoBackups",
					})
					in.Element.Grow(1)
					if kit.Button(c, "选择目录…", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("folder")}).Clicked() {
						cw.pickDirectory("选择自动备份目录", func(chosen string) {
							ab.Dir = chosen
							save()
							cw.invalidate()
						})
					}
				})
				interval := ab.IntervalHours
				intervalOpts := []kit.SelectOption[int]{
					{Value: 1, Label: "每 1 小时"},
					{Value: 6, Label: "每 6 小时"},
					{Value: 12, Label: "每 12 小时"},
					{Value: 24, Label: "每 24 小时（默认）"},
					{Value: 72, Label: "每 3 天"},
				}
				if !hasIntOption(intervalOpts, interval) {
					intervalOpts = append(intervalOpts, kit.SelectOption[int]{Value: interval, Label: fmt.Sprintf("每 %d 小时（当前）", interval)})
				}
				if r := kit.Select(c, &interval, intervalOpts, kit.SelectOptions{Label: "备份间隔", Placeholder: "选择间隔"}); r.Changed() {
					ab.IntervalHours = interval
					save()
				}
				keep := ab.Keep
				keepOpts := []kit.SelectOption[int]{
					{Value: 3, Label: "保留 3 份"},
					{Value: 7, Label: "保留 7 份"},
					{Value: 14, Label: "保留 14 份（默认）"},
					{Value: 30, Label: "保留 30 份"},
					{Value: 60, Label: "保留 60 份"},
				}
				if !hasIntOption(keepOpts, keep) {
					keepOpts = append(keepOpts, kit.SelectOption[int]{Value: keep, Label: fmt.Sprintf("保留 %d 份（当前）", keep)})
				}
				if r := kit.Select(c, &keep, keepOpts, kit.SelectOptions{Label: "保留份数", Placeholder: "选择份数"}); r.Changed() {
					ab.Keep = keep
					save()
				}
				mgo.Row(c).Gap(u).AlignItems(mgo.Center).Wrap().Children(func() {
					if kit.Button(c, "保存自动备份设置", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save")}).Clicked() {
						ab.Dir = strings.TrimSpace(ab.Dir)
						save()
						cw.toast("自动备份设置已保存", mcore.SeveritySuccess)
					}
					if kit.Button(c, "立即备份", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("save")}).Clicked() {
						cw.runAutoBackupNow()
					}
				})
				if cw.settings.dataStatus != "" {
					sev := mcore.SeverityInfo
					if strings.Contains(cw.settings.dataStatus, "失败") {
						sev = mcore.SeverityError
					} else if strings.HasPrefix(cw.settings.dataStatus, "已") {
						sev = mcore.SeveritySuccess
					}
					inlineBanner(c, sev, cw.settings.dataStatus)
				}
			})

		settingsGroup(c, "data:transfer", "导出与导入",
			"导出一个完整备份 zip，或从备份恢复。导入不会覆盖较新的会话，已有文件会先备份为 .bak-时间戳。",
			func() {
				mgo.Row(c).Gap(u).Wrap().Children(func() {
					if kit.Button(c, "导出备份…", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("arrow-up")}).Clicked() {
						home, _ := os.UserHomeDir()
						initial := filepath.Join(home, "chatgo-backup-"+time.Now().Format("20060102-150405")+".zip")
						cw.askInput("导出备份", "备份 zip 保存路径", initial, func(path string) {
							path = strings.TrimSpace(path)
							if path == "" {
								return
							}
							res, err := backup.Export("", path)
							if err != nil {
								cw.settings.dataStatus = "导出失败：" + err.Error()
								cw.toast("导出失败："+err.Error(), mcore.SeverityError)
							} else {
								cw.settings.dataStatus = fmt.Sprintf("已导出 %d 个文件到 %s", res.Exported, path)
								cw.toast(cw.settings.dataStatus, mcore.SeveritySuccess)
							}
							cw.invalidate()
						})
					}
					if kit.Button(c, "导入备份…", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("arrow-down")}).Clicked() {
						cw.askInput("导入备份", "备份 zip 路径", "", func(path string) {
							path = strings.TrimSpace(path)
							if path == "" {
								return
							}
							cw.askConfirm("导入备份", "确定从「"+path+"」导入？这会备份并覆盖已有的同名配置文件。", func() {
								res, err := backup.Import("", path, false)
								if err != nil {
									cw.settings.dataStatus = "导入失败：" + err.Error()
									cw.toast("导入失败："+err.Error(), mcore.SeverityError)
								} else {
									cw.settings.dataStatus = fmt.Sprintf("已导入 %d 个文件，跳过 %d 个，重启 ChatGo 后生效", res.Imported, res.Skipped)
									cw.toast(cw.settings.dataStatus, mcore.SeveritySuccess)
								}
								cw.invalidate()
							})
						})
					}
				})
			})
	})
}

func (cw *ChatWindow) runAutoBackupNow() {
	ab := &cw.cfg.AutoBackup
	dir := strings.TrimSpace(ab.Dir)
	if dir == "" {
		cw.toast("请先填写备份目录", mcore.SeverityWarning)
		return
	}
	ab.Dir = dir
	_ = config.SaveConfig(cw.cfg)
	keep := ab.Keep
	cw.settings.dataStatus = "正在备份…"
	cw.invalidate()
	go func() {
		src, err := backup.DefaultDir()
		var dest string
		if err == nil {
			dest, err = backup.AutoBackupDir(src, dir, keep)
		}
		cw.postMain(func() {
			if err != nil {
				cw.settings.dataStatus = "备份失败：" + err.Error()
				cw.toast("备份失败："+err.Error(), mcore.SeverityError)
			} else {
				cw.settings.dataStatus = "已备份到 " + dest
				cw.toast("备份完成", mcore.SeveritySuccess)
			}
			cw.invalidate()
		})
	}()
}
