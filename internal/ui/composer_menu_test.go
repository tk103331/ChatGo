package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/kit"
	"chatgo/pkg/models"
)

func TestHomeComposerMentionsAndPrompts(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	for _, file := range []string{"notes.md", "second.md"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("example"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cw := worktreeWindow(t, root)
	cw.mode = modeHome
	cw.draft = "existing chat"
	cw.cfg.Prompts = []config.PromptTemplate{{Name: "Check", Content: "检查变更"}}
	cw.cfg.PromptApps = []config.PromptApp{{Name: "Translate", Template: "翻译为{{lang}}", Fields: []config.PromptAppField{{Name: "lang", Default: "中文", Required: true}}}}
	tr := mgo.NewTester(cw.view, 980, 720)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyN)
	settleUI(tr)
	tr.Type("检查 ")
	if cw.mentionRoot != "" {
		t.Fatal("plain text triggered workspace scan")
	}
	tr.Type("@not")
	settleUI(tr)
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	if cw.create.draft != "检查 @notes.md " {
		t.Fatalf("mention: %q, %v", cw.create.draft, tr.Texts())
	}
	box, ok := tr.Find("消息")
	if !ok || !tr.DropFiles(box.X+10, box.Y+10, filepath.Join(root, "notes.md"), filepath.Join(root, "second.md")) {
		t.Fatalf("drop missed: %v", tr.Texts())
	}
	if cw.create.draft != "检查 @notes.md @second.md " {
		t.Fatalf("drop: %q", cw.create.draft)
	}
	tr.Key(mgo.Cmd, mgo.KeyA)
	tr.Type("/prompt-ch")
	settleUI(tr)
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	if cw.create.draft != "检查变更" {
		t.Fatalf("template: %q %v", cw.create.draft, tr.Texts())
	}
	tr.Key(mgo.Cmd, mgo.KeyA)
	tr.Type("/app-tra")
	settleUI(tr)
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	if err := tr.Click("生成提示词"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if cw.create.draft != "翻译为中文" || cw.draft != "existing chat" || cw.section != sectionChat {
		t.Fatalf("wrong destination: new=%q chat=%q", cw.create.draft, cw.draft)
	}
}

func TestHomeMentionFindsDeepWorkspaceFile(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	bulk := filepath.Join(root, "a", "buried-reference-dir")
	if err := os.MkdirAll(bulk, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 340; i++ {
		name := filepath.Join(bulk, fmt.Sprintf("entry-%03d.txt", i))
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	deepDir := filepath.Join(root, "z", "deep")
	if err := os.MkdirAll(deepDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deepDir, "buried-reference.md"), []byte("deep"), 0o600); err != nil {
		t.Fatal(err)
	}
	cw := worktreeWindow(t, root)
	matches := cw.filesMatching(root, "buried-reference")
	if len(matches) > workspaceMentionResultLimit {
		t.Fatalf("mention results were not capped: %d", len(matches))
	}
	deepListed := false
	for _, item := range matches {
		if item.Label == "z/deep/buried-reference.md" {
			deepListed = true
			break
		}
	}
	if !deepListed {
		t.Fatalf("deep filename match was pushed out by earlier path matches: %+v", matches[:min(3, len(matches))])
	}
	cw.mode = modeHome
	tr := mgo.NewTester(cw.view, 1000, 720)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyN)
	settleUI(tr)
	tr.Type("@buried-reference.md")
	settleUI(tr)
	if !tr.HasText("z/deep/buried-reference.md") {
		t.Fatalf("deep file missing from mention menu: %v", tr.Texts())
	}
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	if cw.create.draft != "@z/deep/buried-reference.md " {
		t.Fatalf("deep mention was not inserted: %q", cw.create.draft)
	}
}

func TestGitMentionsIncludeUntrackedAndNestedFiles(t *testing.T) {
	root := newTestRepo(t)
	deep := filepath.Join(root, "nested", "deeper")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deep, "untracked.go"), []byte("package x"), 0o600); err != nil {
		t.Fatal(err)
	}
	items := listWorkspaceFiles(root)
	for _, want := range []string{"nested", "nested/deeper", "nested/deeper/untracked.go"} {
		found := false
		for _, item := range items {
			if item.Label == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("git mention list lacks %q: %+v", want, items)
		}
	}
}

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
	addExternalContext(&cw.draft, cw.workspace, dir)
	if cw.draft != "" {
		t.Fatalf("directory was added as an attachment: %q", cw.draft)
	}
	file := filepath.Join(cw.workspace, "note.md")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	addExternalContext(&cw.draft, cw.workspace, file)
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
