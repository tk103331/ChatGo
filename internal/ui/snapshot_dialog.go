package ui

import (
	"fmt"
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/snapshot"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

type snapshotDialogState struct {
	open   bool
	dir    string
	snapID string
	diff   snapshot.Diff
	err    string
}

// openSnapshotDialog loads the diff between a reply's pre-turn snapshot and
// the current workspace.
func (cw *ChatWindow) openSnapshotDialog(dir, snapID string) {
	if dir == "" || snapID == "" {
		return
	}
	st, err := snapshot.Open(dir, "")
	if err != nil {
		cw.toast("打开快照失败："+err.Error(), mcore.SeverityWarning)
		return
	}
	diff, err := st.Diff(snapID)
	if err != nil {
		cw.toast("读取快照失败："+err.Error(), mcore.SeverityWarning)
		return
	}
	cw.snapView = snapshotDialogState{open: true, dir: dir, snapID: snapID, diff: diff}
	cw.invalidate()
}

func (cw *ChatWindow) refreshSnapshotDialog() {
	if cw.snapView.dir == "" || cw.snapView.snapID == "" {
		return
	}
	st, err := snapshot.Open(cw.snapView.dir, "")
	if err != nil {
		cw.snapView.err = err.Error()
		return
	}
	diff, err := st.Diff(cw.snapView.snapID)
	if err != nil {
		cw.snapView.err = err.Error()
		return
	}
	cw.snapView.diff = diff
	cw.snapView.err = ""
}

// snapshotDialog shows the changed files and allows restoring one file (or
// removing a file that was added after the snapshot).
func (cw *ChatWindow) snapshotDialog(c *mgo.Context) {
	if !cw.snapView.open {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	kit.Dialog(c, &cw.snapView.open, kit.DialogOptions{
		Title: "快照改动",
		Icon:  "history",
		Width: 720,
		Actions: func() {
			if kit.Button(c, "关闭", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
				cw.snapView.open = false
			}
		},
	}, func() {
		d := cw.snapView.diff
		if d.Empty() {
			mgo.Column(c).FillWidth().Padding(u*4, 0).Gap(u * 2).AlignItems(mgo.Center).Children(func() {
				icons.DrawKubaiBadge(c, "circle-check", 48, 26, k.Success, true, false)
				mgo.Text(c, "当前工作区与该快照一致，没有文件改动。").FontSize(caption).TextColor(k.TextMuted)
			})
			return
		}
		if cw.snapView.err != "" {
			inlineBanner(c, mcore.SeverityError, cw.snapView.err)
		}
		show := func(title string, paths []string, remove bool, tone mgo.Color) {
			if len(paths) == 0 {
				return
			}
			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Margin(u, 0, 0, 0).Children(func() {
				uiToneTag(c, fmt.Sprintf("%s · %d", title, len(paths)), tone)
			})
			for _, p := range paths {
				p := p
				if strings.TrimSpace(p) == "" {
					continue
				}
				mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u * 1.5).
					Padding(u, u*2).Radius(mtheme.ControlRadius).
					Background(k.Surface).Border(mtheme.BorderWidth, k.Border).Children(func() {
					icons.DrawKubai(c, "file-text", 15, tone, true, false).Shrink(0)
					mgo.Text(c, p).Font(mtheme.MonoFont).FontSize(caption).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					label, btnIcon := "恢复此文件", icons.Must("refresh-cw")
					if remove {
						label, btnIcon = "移除此文件", icons.Must("trash")
					}
					if kit.Button(c, label, kit.ButtonOptions{Variant: kit.Ghost, Icon: btnIcon}).Clicked() {
						st, err := snapshot.Open(cw.snapView.dir, "")
						if err != nil {
							cw.snapView.err = err.Error()
							return
						}
						if err := st.RestoreFile(cw.snapView.snapID, p, remove); err != nil {
							cw.snapView.err = err.Error()
							return
						}
						cw.refreshSnapshotDialog()
						cw.toast("已处理 "+p, mcore.SeveritySuccess)
						cw.invalidate()
					}
				})
			}
		}
		show("已修改", d.Modified, false, k.Accent)
		show("已删除", d.Deleted, false, k.Danger)
		show("新增", d.Added, true, k.Success)
	})
}
