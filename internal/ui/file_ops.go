package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/kit"
	mcore "chatgo/internal/ui/uikit"
)

// inputState is a reusable single-field prompt dialog.
type inputState struct {
	open   bool
	active bool
	title  string
	label  string
	value  string
	action func(string)
}

func (cw *ChatWindow) askInput(title, label, initial string, action func(string)) {
	cw.input = inputState{open: true, active: true, title: title, label: label, value: initial, action: action}
}

// inputDialog shows the pending prompt and runs its action on confirm.
func (cw *ChatWindow) inputDialog(c *mgo.Context) {
	if !cw.input.open && !cw.input.active {
		return
	}
	submit, cancel := false, false
	kit.Dialog(c, &cw.input.open, kit.DialogOptions{
		Title: cw.input.title,
		Icon:  "pencil",
		Width: 440,
		Actions: func() {
			if kit.Button(c, "取消", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				cancel = true
			}
			if kit.Button(c, "确定", kit.ButtonOptions{Variant: kit.Primary}).Clicked() {
				submit = true
			}
		},
	}, func() {
		in := kit.TextInput(c, &cw.input.value, kit.TextInputOptions{Label: cw.input.label, Placeholder: cw.input.label})
		in.Input.AutoFocus()
		if in.Submitted() {
			submit = true
		}
	})
	cw.input.active = cw.input.open
	if cancel {
		cw.input.open, cw.input.action = false, nil
		return
	}
	if submit && cw.input.action != nil {
		action := cw.input.action
		cw.input.action = nil
		cw.input.open = false
		action(strings.TrimSpace(cw.input.value))
	}
}

// treeContextMenu adds the file tree's right-click actions for a file or directory.
func (cw *ChatWindow) treeContextMenu(c *mgo.Context, target mgo.Element, path string, isDir bool) {
	if !target.Valid() {
		return
	}
	kit.ContextMenu(c, target, kit.ContextMenuOptions{}, func(m *kit.PopupMenu) {
		if !isDir && m.Item("打开预览", kit.PopupMenuItemOptions{}) {
			cw.openPreview(path)
		}
		if !isDir && m.Item("在编辑器中打开", kit.PopupMenuItemOptions{}) {
			cw.openEditor(path)
		}
		if m.Item("添加到输入框上下文", kit.PopupMenuItemOptions{}) {
			cw.addWorkspaceContext(path)
		}
		if isDir {
			if m.Item("在此打开终端", kit.PopupMenuItemOptions{}) {
				cw.openTerminalTabIn(cw.center.focus, path)
			}
			if m.Item("新建文件", kit.PopupMenuItemOptions{}) {
				cw.newFileIn(path)
			}
			if m.Item("新建文件夹", kit.PopupMenuItemOptions{}) {
				cw.newDirIn(path)
			}
		}
		if m.Item("复制相对路径", kit.PopupMenuItemOptions{}) {
			c.WriteClipboard(cw.workspaceRel(path))
		}
		if m.Item("复制绝对路径", kit.PopupMenuItemOptions{}) {
			abs := path
			if v, err := filepath.Abs(path); err == nil {
				abs = v
			}
			c.WriteClipboard(abs)
		}
		if m.Item("在文件管理器中显示", kit.PopupMenuItemOptions{}) {
			revealPath(path)
		}
		if !isDir && m.Item("用默认程序打开", kit.PopupMenuItemOptions{}) {
			openPath(path)
		}
		if m.Item("重命名", kit.PopupMenuItemOptions{}) {
			cw.renamePath(path)
		}
		if m.Item("删除", kit.PopupMenuItemOptions{}) {
			cw.deletePath(path)
		}
	})
}

func (cw *ChatWindow) renamePath(path string) {
	cw.askInput("重命名", "新名称", filepath.Base(path), func(name string) {
		if name == "" || name == filepath.Base(path) {
			return
		}
		if !validTreeName(name) {
			cw.toast("请输入单个文件或文件夹名称", mcore.SeverityError)
			return
		}
		dst := filepath.Join(filepath.Dir(path), name)
		if err := renameTreeEntry(path, dst); err != nil {
			cw.treeOpError("重命名", err)
			return
		}
		cw.retargetFileTabs(path, dst)
		cw.invalidateMentionIndex()
		cw.invalidate()
	})
}

func validTreeName(name string) bool {
	return name != "." && filepath.IsLocal(name) && filepath.Base(name) == name
}

func (cw *ChatWindow) treeOpError(action string, err error) {
	if os.IsExist(err) {
		cw.toast("已存在同名文件或文件夹，请换一个名称", mcore.SeverityWarning)
		return
	}
	cw.toastErrorDetail(action+"失败", err.Error())
}

// Keep unsaved buffers attached to their file across directory renames.
func (cw *ChatWindow) retargetFileTabs(src, dst string) {
	visit := func(state *centerState) {
		if state == nil {
			return
		}
		for _, pi := range state.visiblePanes() {
			for _, tab := range state.panes[pi].tabs {
				if tab.Path == "" || (tab.ID != "file:"+tab.Path && tab.ID != "editor:"+tab.Path) {
					continue
				}
				rel, err := filepath.Rel(src, tab.Path)
				if err != nil || !filepath.IsLocal(rel) {
					continue
				}
				prefix := strings.TrimSuffix(tab.ID, tab.Path)
				tab.Path = filepath.Join(dst, rel)
				tab.ID, tab.Title = prefix+tab.Path, titleOfPath(tab.Path)
				tab.Lang = langOfExt(strings.ToLower(filepath.Ext(tab.Path)))
				if tab.Edit != nil {
					tab.Edit.st.Buffer.SetLanguage(editorLanguageOf(tab.Path))
				}
			}
		}
	}
	visit(cw.center)
	for _, state := range cw.centerStates {
		if state != cw.center {
			visit(state)
		}
	}
}

func (cw *ChatWindow) deletePath(path string) {
	cw.askConfirm("删除", "确定删除「"+filepath.Base(path)+"」？此操作不可撤销。", func() {
		if err := os.RemoveAll(path); err != nil {
			cw.toast("删除失败："+err.Error(), mcore.SeverityError)
			return
		}
		cw.invalidateMentionIndex()
		cw.invalidate()
	})
}

func (cw *ChatWindow) newFileIn(dir string) {
	cw.askInput("新建文件", "文件名", "", func(name string) {
		if name == "" {
			return
		}
		if !validTreeName(name) {
			cw.toast("请输入单个文件名", mcore.SeverityError)
			return
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			cw.treeOpError("新建文件", err)
			return
		}
		if err := f.Close(); err != nil {
			cw.treeOpError("关闭文件", err)
			return
		}
		cw.invalidateMentionIndex()
		cw.openEditor(path)
		cw.invalidate()
	})
}

func (cw *ChatWindow) newDirIn(dir string) {
	cw.askInput("新建文件夹", "文件夹名", "", func(name string) {
		if name == "" {
			return
		}
		if !filepath.IsLocal(name) || filepath.Clean(name) == "." {
			cw.toast("请输入当前目录下的文件夹路径", mcore.SeverityError)
			return
		}
		name = filepath.Clean(name)
		root, err := os.OpenRoot(dir)
		if err != nil {
			cw.treeOpError("打开目录", err)
			return
		}
		defer root.Close()
		if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			cw.treeOpError("新建文件夹", err)
			return
		}
		if err := root.Mkdir(name, 0o755); err != nil {
			cw.treeOpError("新建文件夹", err)
			return
		}
		cw.invalidateMentionIndex()
		cw.invalidate()
	})
}

// workspaceRel is path relative to the workspace root, or path when outside it.
func (cw *ChatWindow) workspaceRel(path string) string {
	return relativeToRoot(cw.fileRoot(), path)
}

func relativeToRoot(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "" || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func revealPath(path string) {
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("open", "-R", path).Start()
	case "windows":
		_ = exec.Command("explorer", "/select,"+path).Start()
	default:
		dir := path
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			dir = filepath.Dir(path)
		}
		_ = exec.Command("xdg-open", dir).Start()
	}
}

func openPath(path string) {
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("open", path).Start()
	case "windows":
		_ = exec.Command("cmd", "/c", "start", "", path).Start()
	default:
		_ = exec.Command("xdg-open", path).Start()
	}
}
