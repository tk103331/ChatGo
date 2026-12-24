package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/kit"
	"chatgo/pkg/models"
)

// Clicking the composer's attachment button opens the native file picker
// directly, without an intermediate popover.
func TestComposerAttachmentOpensFilePickerDirectly(t *testing.T) {
	cw := testWindow()
	cw.quickMode = true
	cw.mode = modeChat
	cw.cur = &models.Conversation{ID: "c1", Title: "测试"}
	cw.convs = []models.Conversation{*cw.cur}

	called := make(chan mygo.OpenDialogOptions, 1)
	old := openFilesDialog
	openFilesDialog = func(opts mygo.OpenDialogOptions) ([]string, error) {
		called <- opts
		return nil, nil
	}
	t.Cleanup(func() { openFilesDialog = old })

	tr := mgo.NewTester(cw.view, 900, 640)
	for range 4 {
		tr.Frame()
	}
	if err := tr.Click("添加引用"); err != nil {
		t.Fatalf("click attachment button: %v", err)
	}
	for range 3 {
		tr.Frame()
	}
	for _, hidden := range []string{"外部文件", "外部目录", "选择目录", "选择外部目录", "选择 Webview", "引用当前打开的网页"} {
		if tr.HasText(hidden) {
			t.Fatalf("attachment popover text %q should not appear: %v", hidden, tr.Texts())
		}
	}
	select {
	case opts := <-called:
		if opts.Title != "选择外部文件" || opts.Directory || !opts.Multiple {
			t.Fatalf("unexpected file picker options: %+v", opts)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("clicking the attachment button did not open the file picker")
	}
}

func TestComposerExternalContextRejectsDirectory(t *testing.T) {
	cw := testWindow()
	cw.cur = &models.Conversation{ID: "c1"}
	cw.workspace = t.TempDir()
	dir := filepath.Join(cw.workspace, "folder")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cw.addExternalContext(dir)
	if cw.draft != "" {
		t.Fatalf("directory was added as an attachment: %q", cw.draft)
	}
	file := filepath.Join(cw.workspace, "note.md")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	cw.addExternalContext(file)
	if !strings.Contains(cw.draft, "@note.md ") {
		t.Fatalf("file was not added: %q", cw.draft)
	}
}

// Open pages stay referenceable through the @ mention picker after the
// attachment popover is removed.
func TestComposerMentionsKeepOpenWebviews(t *testing.T) {
	cw := testWindow()
	cw.center = newCenterState()
	tab := &centerTab{
		Kind: centerWeb, ID: "webview:w1", Title: "Example Docs",
		Web: &webTab{ID: "w1", Title: "Example Docs", URL: "https://example.com/guide"},
	}
	cw.center.panes[0].tabs = []*centerTab{tab}
	cw.center.panes[0].sel = 0
	cw.draft = "@example"

	items, _ := cw.contextItems()
	for _, it := range items {
		if it.ID == "webview:w1" && it.Label == "webview:w1" && it.Kind == kit.ContextWeb {
			return
		}
	}
	t.Fatalf("open webview missing from mentions: %+v", items)
}
