package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/pkg/models"
)

func readStoredDrafts(t *testing.T, path string) storedDrafts {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var st storedDrafts
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatalf("decode drafts: %v\n%s", err, data)
	}
	return st
}

func TestDraftsUndoCancelsPendingSave(t *testing.T) {
	cw := testWindow()
	cw.draftPath = filepath.Join(t.TempDir(), "drafts.json")
	cw.create.draft = "original"
	cw.flushDrafts()
	cw.create.draft = "undone"
	cw.scheduleDraftSave()
	cw.create.draft = "original"
	cw.scheduleDraftSave()
	cw.draftMu.Lock()
	pending := cw.draftTimer != nil
	cw.draftMu.Unlock()
	if pending || readStoredDrafts(t, cw.draftPath).NewChat != "original" {
		t.Fatal("undo left a stale write pending")
	}
	if n := testing.AllocsPerRun(100, cw.scheduleDraftSave); n != 0 {
		t.Fatalf("idle autosave allocated %v times per frame", n)
	}
}

func TestDraftsRetrySavesLatestText(t *testing.T) {
	cw := testWindow()
	dir := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(dir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	cw.draftPath = filepath.Join(dir, "drafts.json")
	cw.create.draft = "first"
	callbacks := make(chan func(), 1)
	cw.dispatch = func(fn func()) { callbacks <- fn }
	cw.scheduleDraftSave()
	select {
	case fn := <-callbacks:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("missing autosave warning")
	}
	if cw.toastAction != "重试保存" || cw.toastActionFn == nil {
		t.Fatal("missing retry")
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	cw.create.draft = "latest"
	cw.toastActionFn()
	if readStoredDrafts(t, cw.draftPath).NewChat != "latest" {
		t.Fatal("retry saved stale draft")
	}
}

func TestDraftsReturnToSourceAfterSwitch(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager, cw.draftPath = cm, defaultDraftPath()
	a := workspaceConv(t, cm, "来源", "")
	cw.openConversation(a)
	cw.draft = "先写的内容"
	old := openFilesDialog
	openFilesDialog = func(mygo.OpenDialogOptions) ([]string, error) { return []string{"/project/a.go"}, nil }
	t.Cleanup(func() { openFilesDialog = old })
	callbacks := make(chan func(), 1)
	cw.dispatch = func(fn func()) { callbacks <- fn }
	cw.pickExternalFiles(&cw.draft, "/project")
	var complete func()
	select {
	case complete = <-callbacks:
	case <-time.After(time.Second):
		t.Fatal("missing picker callback")
	}
	cw.dispatch = nil
	cw.newConversation()
	if cw.draft != "" {
		t.Fatal("new chat inherited previous draft")
	}
	cw.draft = "另外的草稿"
	complete()
	cw.appendDraftResult(a.ID, "插件结果")
	st := readStoredDrafts(t, cw.draftPath)
	if cw.draft != "另外的草稿" || !strings.Contains(st.Conversations[a.ID], "先写的内容 @a.go") || !strings.HasSuffix(st.Conversations[a.ID], "插件结果") {
		t.Fatalf("wrong draft: %+v", st)
	}
	cw.openConversation(a)
	cw.askDeleteConversation(a.ID, a.Title)
	cw.confirm.action()
	if cw.appendDraftResult(a.ID, "迟到的结果") || readStoredDrafts(t, cw.draftPath).Conversations[a.ID] != "" {
		t.Fatal("deleted draft resurrected")
	}
}

func TestDraftsQuickOpenRestoresQuoteAndFocus(t *testing.T) {
	isolateHome(t)
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := workspaceConv(t, cm, "归档项目", "")
	a.Archived = true
	a.Messages = []models.Message{{ID: "reply", Role: "assistant", Content: "引用的原文"}}
	if err := cm.SaveConversation(a); err != nil {
		t.Fatal(err)
	}
	cw := testWindow()
	cw.convManager, cw.draftPath = cm, defaultDraftPath()
	cw.openConversation(a)
	cw.quoteMessage(0, a.Messages[0])
	cw.draft = "未发送的文字"
	cw.flushDrafts()
	if strings.Contains(string(cw.draftSaved), "引用的原文") {
		t.Fatal("quote body copied to disk")
	}
	w := testWindow()
	w.convManager, w.draftPath = cm, cw.draftPath
	w.loadDrafts()
	w.reloadConvs()
	tr := mgo.NewTester(w.view, 800, 560)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyK)
	settleUI(tr)
	if err := tr.Click("草稿 (1)"); err != nil {
		t.Fatalf("%v %v", err, tr.Texts())
	}
	settleUI(tr)
	if len(w.jump.matches) != 1 || !tr.HasText(a.Title) || strings.Contains(w.jump.matches[0].search, cw.draft) {
		t.Fatalf("unexpected results %v", tr.Texts())
	}
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	tr.Type("继续")
	settleUI(tr)
	q, ok := w.draftQuote()
	if !ok || q.text != "引用的原文" || !strings.Contains(w.draft, "继续") || !strings.Contains(w.draft, cw.draft) {
		t.Fatalf("quote=%+v draft=%q %v", q, w.draft, tr.Texts())
	}
	w.cur.Messages[0].ID = "other"
	if _, ok := w.draftQuote(); ok {
		t.Fatal("quote attached to replacement message")
	}
	w.flushDrafts()
}

func TestDraftsSurviveRestartAndConversationSwitch(t *testing.T) {
	home := isolateHome(t)
	path := filepath.Join(home, ".chatgo", "drafts.json")
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := workspaceConv(t, cm, "草稿 A", "")
	b := workspaceConv(t, cm, "草稿 B", "")
	cw := testWindow()
	cw.convManager = cm
	cw.draftPath = path
	cw.create.draft = "首页的新会话草稿"
	cw.selectConversation(a.ID)
	cw.draft = "A 还没发出去"
	cw.openConversation(b)
	cw.draft = "B 还没发出去"
	cw.flushDrafts()

	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("draft file mode = %v, err = %v", info, err)
	}

	// A fresh window sees the same drafts without any other live state.
	restarted := testWindow()
	restarted.convManager = cm
	restarted.draftPath = path
	restarted.loadDrafts()
	if restarted.create.draft != "首页的新会话草稿" || restarted.drafts[a.ID] != "A 还没发出去" || restarted.drafts[b.ID] != "B 还没发出去" {
		t.Fatalf("loaded drafts = home:%q chats:%v", restarted.create.draft, restarted.drafts)
	}
	restarted.selectConversation(a.ID)
	if restarted.draft != "A 还没发出去" {
		t.Fatalf("reopened chat lost its draft: %q", restarted.draft)
	}

	// Sending clears only that conversation's stored draft.
	restarted.draft = ""
	restarted.flushDrafts()
	st := readStoredDrafts(t, path)
	if _, exists := st.Conversations[a.ID]; exists || st.Conversations[b.ID] != "B 还没发出去" {
		t.Fatalf("cleared draft still stored: %+v", st)
	}
	restarted.openConversation(b)
	restarted.draft = ""
	restarted.create.draft = ""
	restarted.flushDrafts()
	st = readStoredDrafts(t, path)
	if len(st.Conversations) != 0 || st.NewChat != "" {
		t.Fatalf("empty snapshot kept stale text: %+v", st)
	}
}

func TestDraftsDebounceAndCorruptFileRecovery(t *testing.T) {
	home := isolateHome(t)
	path := filepath.Join(home, ".chatgo", "drafts.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	cw := testWindow()
	cw.draftPath = path
	cw.loadDrafts()
	if cw.create.draft != "" || len(cw.drafts) != 0 {
		t.Fatal("corrupt draft file populated state")
	}
	oldDelay := draftSaveDelay
	draftSaveDelay = 15 * time.Millisecond
	t.Cleanup(func() {
		draftSaveDelay = oldDelay
		cw.flushDrafts()
	})

	cw.mode = modeChat
	cw.cur = &models.Conversation{ID: "c1", Title: "会话"}
	cw.draft = "写着写着就重启"
	tr := mgo.NewTester(cw.view, 900, 600)
	tr.Frame()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && strings.Contains(string(data), "写着写着就重启") {
			return
		}
		time.Sleep(3 * time.Millisecond)
		// Ordinary frames (animations or streaming updates) must not
		// postpone the debounced write forever.
		tr.Frame()
	}
	t.Fatal("debounced draft was not written")
}
