package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"chatgo/internal/channel"
	"chatgo/internal/config"
	memstore "chatgo/internal/memory"
	"chatgo/internal/plugin"
	mgo "github.com/egoist/mygo/ui"
)

func TestMemoryManagementWorkflow(t *testing.T) {
	isolateHome(t)
	st, err := memstore.Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Seed 515 memories so we verify items past the old 500-item limit are searchable.
	longCJK := strings.Repeat("中文长记忆内容测试", 20)
	oldest, err := st.RememberFull("/proj/demo", "coder", longCJK, "preference", "", 0.6, "permanent", []string{"oldest-tag"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 515; i++ {
		dur := "permanent"
		if i%50 == 0 {
			dur = "temporary"
		}
		if _, err := st.RememberFull("/proj/demo", "coder", fmt.Sprintf("memory item %03d", i), "fact", "", 0.5, dur, nil); err != nil {
			t.Fatal(err)
		}
	}

	cw := testWindow()
	cw.memStore = st
	cw.openSettingsTab("memory")
	tr := mgo.NewTester(cw.view, 920, 680)
	settleUI(tr)

	if err := tr.Click("管理记忆"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if len(cw.memPage.items) != 515 {
		t.Fatalf("loaded %d memories, want 515", len(cw.memPage.items))
	}

	// Pagination advances to page 2 and back.
	if err := tr.Click("下一页"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if cw.memPage.page != 1 {
		t.Fatalf("page = %d, want 1", cw.memPage.page)
	}

	// Search locates the oldest item beyond 500 by tag and resets to page 0.
	cw.memPage.filter.query = "oldest-tag"
	settleUI(tr)
	if cw.memPage.page != 0 {
		t.Fatalf("filter change should reset page, got %d", cw.memPage.page)
	}
	if err := tr.Click("编辑"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if cw.memPage.edit == nil || cw.memPage.edit.original.ID != oldest.ID {
		t.Fatalf("unexpected edit target: %+v", cw.memPage.edit)
	}

	// Concurrent background update causes save conflict and keeps the editor open.
	if err := st.SetMeta(oldest.ID, 0.9, "permanent", []string{"oldest-tag", "bg"}); err != nil {
		t.Fatal(err)
	}
	cw.memPage.edit.text = "手动修改后的记忆"
	if err := tr.Click("保存记忆"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if cw.memPage.edit == nil || cw.memPage.edit.text != "手动修改后的记忆" {
		t.Fatalf("conflict should keep draft open, got %+v", cw.memPage.edit)
	}

	// Cancel, reload fresh version, and edit cleanly including importance rounding.
	if err := tr.Click("取消"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if err := tr.Click("刷新"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if err := tr.Click("编辑"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if err := tr.Click("降低"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	cw.memPage.edit.tags = "oldest-tag，中文标签"
	if err := tr.Click("保存记忆"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	updated, err := st.Get(oldest.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Importance != 0.8 || !slices.Equal(updated.Tags, []string{"oldest-tag", "中文标签"}) {
		t.Fatalf("updated memory = %+v", updated)
	}

	// Delete asks for confirmation with valid UTF-8 CJK truncation, then removes the record.
	if err := tr.Click("删除"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if !cw.confirm.open {
		t.Fatal("delete memory must require confirmation")
	}
	if !utf8.ValidString(cw.confirm.desc) {
		t.Fatalf("confirm desc contains invalid UTF-8: %q", cw.confirm.desc)
	}
	cw.confirm.action()
	if _, err := st.Get(oldest.ID); err == nil {
		t.Fatal("confirmed delete should remove memory")
	}
}

func TestPromptsWorkflowDuplicateUseAndRollback(t *testing.T) {
	home := isolateHome(t)
	cw := testWindow()
	cw.draftPath = filepath.Join(home, ".chatgo", "drafts.json")
	cw.create.draft = "已有草稿"
	cw.cfg.Prompts = []config.PromptTemplate{
		{Name: "Code Review", Content: "请审查这段代码并列出风险"},
	}
	cw.cfg.PromptApps = []config.PromptApp{
		{
			ID: "app-1", Name: "Translate", Description: "文档翻译",
			Template: "把以下内容翻译成 {{lang}}：\n{{text}}",
			Fields: []config.PromptAppField{
				{Name: "lang", Label: "目标语言", Type: "select", Options: []string{"英文", "日文"}, Default: "英文", Required: true},
				{Name: "text", Label: "待翻译文本", Type: "textarea", Required: true},
			},
		},
	}

	cw.openSettingsTab("prompts")
	tr := mgo.NewTester(cw.view, 920, 680)
	settleUI(tr)

	// Search matches PromptApp field labels too.
	cw.settings.promptFilter.query = "目标语言"
	settleUI(tr)
	if !strings.Contains(strings.Join(tr.Texts(), "\n"), "Translate") {
		t.Fatalf("expected Translate to match field label, got %v", tr.Texts())
	}
	cw.settings.promptFilter.query = ""
	settleUI(tr)

	// Duplicating a PromptApp preserves custom field options and generates a unique name.
	cw.duplicatePrompt("app", 0)
	if !cw.settings.promptEdit.open || cw.settings.promptEdit.name != "Translate 副本" || len(cw.settings.promptEdit.fields) != 2 {
		t.Fatalf("duplicate state = %+v", cw.settings.promptEdit)
	}
	cw.savePromptEditor()
	if len(cw.cfg.PromptApps) != 2 || !slices.Equal(cw.cfg.PromptApps[1].Fields[0].Options, []string{"英文", "日文"}) {
		t.Fatalf("duplicated app did not preserve fields: %+v", cw.cfg.PromptApps)
	}

	// Duplicate slash token is rejected.
	cw.openPromptEditor("prompt", -1)
	cw.settings.promptEdit.name = "code review"
	cw.settings.promptEdit.content = "重复名称"
	cw.savePromptEditor()
	if len(cw.cfg.Prompts) != 1 {
		t.Fatalf("duplicate slash command should be rejected: %+v", cw.cfg.Prompts)
	}
	cw.settings.promptEdit = promptEditState{}

	// Using a prompt appends to the existing new-chat draft without sending, and flushes to disk.
	cw.insertNewPrompt(cw.cfg.Prompts[0].Content)
	if cw.create.draft != "已有草稿\n\n请审查这段代码并列出风险" {
		t.Fatalf("draft = %q", cw.create.draft)
	}
	data, err := os.ReadFile(cw.draftPath)
	if err != nil || !strings.Contains(string(data), "请审查这段代码并列出风险") {
		t.Fatalf("inserted prompt was not flushed to drafts.json: err=%v data=%q", err, string(data))
	}

	// Using a PromptApp renders into new-chat draft after form submission.
	cw.openPromptApp(0, cw.cfg.PromptApps[0], &cw.create.draft)
	cw.promptApp.newChat = true
	cw.promptApp.values["text"] = "你好世界"
	settleUI(tr)
	if err := tr.Click("生成提示词"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if !strings.Contains(cw.create.draft, "把以下内容翻译成 英文：\n你好世界") {
		t.Fatalf("rendered prompt app missing from draft: %q", cw.create.draft)
	}

	// Save & delete failures roll back in-memory Prompts and PromptApps.
	if err := os.RemoveAll(filepath.Join(home, ".chatgo")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".chatgo"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	cw.openPromptEditor("prompt", -1)
	cw.settings.promptEdit.name = "Should Fail"
	cw.settings.promptEdit.content = "内容"
	cw.savePromptEditor()
	if len(cw.cfg.Prompts) != 1 {
		t.Fatalf("failed save mutated Prompts: %+v", cw.cfg.Prompts)
	}
	cw.removePrompt("prompt", 0)
	if len(cw.cfg.Prompts) != 1 {
		t.Fatalf("failed delete mutated Prompts: %+v", cw.cfg.Prompts)
	}
}

func TestChannelWorkflowIsolationOptionsDraftsAndScanCancel(t *testing.T) {
	home := isolateHome(t)

	// Register a 3-field plugin channel to exercise Options persistence (field index >= 2).
	const customType = "plugin:demo:tri"
	pluginChannelMu.Lock()
	prevSpec, hadPrev := pluginChannelSpecs[customType]
	pluginChannelSpecs[customType] = plugin.ChannelContribution{
		PluginID: "demo",
		Spec: plugin.ChannelSpec{
			Type: "tri",
			Name: "三字段渠道",
			Fields: []plugin.SettingField{
				{Key: "app_id", Label: "字段一"},
				{Key: "app_secret", Label: "字段二", Type: "secret"},
				{Key: "tenant", Label: "租户标识", Placeholder: "输入租户"},
			},
		},
	}
	pluginChannelMu.Unlock()
	if channel.NewDriver(customType) == nil {
		channel.RegisterDriver(customType, func() channel.Driver { return &pluginChannelDriver{typ: customType} })
	}
	t.Cleanup(func() {
		pluginChannelMu.Lock()
		if hadPrev {
			pluginChannelSpecs[customType] = prevSpec
		} else {
			delete(pluginChannelSpecs, customType)
		}
		pluginChannelMu.Unlock()
	})

	cw := testWindow()
	cw.channels = newChannelManager()
	cw.cfg.Channels = []config.Channel{
		{ID: "ch-a", Type: "telegram", Name: "Alpha", AppID: "tok-a", Enabled: true},
		{ID: "ch-b", Type: customType, Name: "Beta", AppID: "id-b", AppSecret: "sec-b", Options: map[string]string{"tenant": "old-tenant"}, Enabled: false},
	}
	cw.channels.runtimes["ch-a"] = &channelRuntime{id: "ch-a", driver: &plainDriver{}}
	cw.setChannelNote("ch-a", channel.StateError, "timeout")

	// Status filter finds errored channel.
	cw.settings.channelFilter.status = 3
	if rows := cw.filteredChannels(nil); !slices.Equal(rows, []int{0}) {
		t.Fatalf("error filter rows = %v, want [0]", rows)
	}
	cw.settings.channelFilter.status = 0

	// Expand Beta, edit 3rd credential field via UI, and ensure it does not revert on redraw.
	cw.openSettingsTab("channels")
	cw.loadChannelForm(1)
	tr := mgo.NewTester(cw.view, 920, 900)
	settleUI(tr)
	if err := tr.Click("租户标识"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	tr.Key(mgo.Cmd, mgo.KeyA)
	tr.Type("new-tenant")
	settleUI(tr)
	if got := cw.settings.channel.options["tenant"]; got != "new-tenant" {
		t.Fatalf("3rd credential field reverted to %q, want %q", got, "new-tenant")
	}

	// Toggling Alpha while Beta is expanded must NOT overwrite Beta's enabled state.
	cw.toggleChannel(0, false)
	if cw.cfg.Channels[0].Enabled {
		t.Fatal("Alpha should be disabled")
	}
	if cw.settings.channel.editing != 1 || cw.settings.channel.enabled {
		t.Fatalf("toggling Alpha corrupted Beta form enabled=%v", cw.settings.channel.enabled)
	}

	// Switching from dirty Beta to Alpha preserves Beta's draft and shows "未保存".
	cw.loadChannelForm(0)
	settleUI(tr)
	if _, ok := cw.settings.channelDrafts["ch-b"]; !ok {
		t.Fatal("dirty Beta form was not preserved in channelDrafts")
	}
	if !strings.Contains(strings.Join(tr.Texts(), "\n"), "未保存") {
		t.Fatalf("expected 未保存 badge for Beta draft, got %v", tr.Texts())
	}

	// Switching back restores Beta's draft, and "撤销更改" restores saved config.
	cw.loadChannelForm(1)
	if cw.settings.channel.options["tenant"] != "new-tenant" {
		t.Fatalf("restored draft lost tenant=%q", cw.settings.channel.options["tenant"])
	}
	settleUI(tr)
	if err := tr.Click("撤销更改"); err != nil {
		t.Fatal(err, tr.Texts())
	}
	settleUI(tr)
	if cw.settings.channel.options["tenant"] != "old-tenant" {
		t.Fatalf("undo did not restore saved tenant: %q", cw.settings.channel.options["tenant"])
	}

	// Active scan is cancelled on cancel button or channel switch, and late callbacks are dropped.
	cw.loadChannelForm(0)
	ctx, post, finish := cw.channelScan()
	cw.settings.channel.scanning = true
	cw.cancelChannelScan()
	if ctx.Err() == nil || cw.settings.channel.scanning {
		t.Fatalf("cancelChannelScan did not cancel scan: err=%v scanning=%v", ctx.Err(), cw.settings.channel.scanning)
	}
	post(func() { cw.settings.channel.appID = "stale-post" })
	finish(func() { cw.settings.channel.appSecret = "stale-finish" })
	if cw.settings.channel.appID == "stale-post" || cw.settings.channel.appSecret == "stale-finish" {
		t.Fatalf("cancelled scan leaked credentials into form: %+v", cw.settings.channel)
	}

	// Switching channels while a scan is active also cancels the old scan.
	ctx2, _, finish2 := cw.channelScan()
	cw.settings.channel.scanning = true
	cw.loadChannelForm(1)
	if ctx2.Err() == nil {
		t.Fatal("switching channels must cancel active scan")
	}
	finish2(func() { cw.settings.channel.appID = "wrong-channel" })
	if cw.settings.channel.appID != "id-b" {
		t.Fatalf("late callback from previous channel polluted Beta: %q", cw.settings.channel.appID)
	}

	// Save / toggle / delete failures roll back cw.cfg.Channels.
	if err := os.RemoveAll(filepath.Join(home, ".chatgo")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".chatgo"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	cw.toggleChannel(0, true)
	if cw.cfg.Channels[0].Enabled {
		t.Fatal("failed toggle should roll back Enabled")
	}
	cw.settings.channel.appID = "unsaved-id"
	cw.saveChannel()
	if cw.cfg.Channels[1].AppID != "id-b" {
		t.Fatalf("failed save mutated Channels: %+v", cw.cfg.Channels[1])
	}
	cw.deleteChannel()
	if !cw.confirm.open {
		t.Fatal("deleteChannel should open confirm")
	}
	cw.confirm.action()
	if len(cw.cfg.Channels) != 2 {
		t.Fatalf("failed delete mutated Channels: %+v", cw.cfg.Channels)
	}
}
