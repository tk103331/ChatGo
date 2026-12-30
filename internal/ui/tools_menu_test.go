package ui

import (
	"math"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/pkg/models"
)

func TestToolsMenuPopoverFixedHeightAcrossTabs(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.cfg.BuiltinTools = []config.BuiltinTool{
		{Name: "httprequest", Type: "httprequest", Enabled: true},
		{Name: "commandline", Type: "commandline", Enabled: true},
		{Name: "filesystem", Type: "filesystem", Enabled: true},
		{Name: "webview", Type: "webview", Enabled: true},
		{Name: "knowledge_search", Type: "knowledge_search", Enabled: true},
		{Name: "update_plan", Type: "update_plan", Enabled: true},
		{Name: "ask_question", Type: "ask_question", Enabled: true},
	}
	cw.cfg.MCPServers = []config.MCPServer{
		{Name: "filesystem", Type: config.MCPServerTypeStdIO, Enabled: true},
	}
	cw.mode = modeHome
	tr := mgo.NewTester(cw.view, 1200, 900)
	settleUI(tr)

	if err := tr.Click("工具与技能"); err != nil {
		t.Fatalf("open tools popover: %v", err)
	}
	settleUI(tr)

	popTools, ok := tr.Find("工具与技能")
	if !ok {
		t.Fatalf("missing tools popover; texts=%v", tr.Texts())
	}
	// Check popover panel height via the MCP tab button vs bottom edge:
	// find the popover bounds by checking the panel's role/label.
	_ = popTools

	// Switch from 工具 (7 items) to MCP (1 item) to Skills (0 items) and verify
	// the segmented tab bar stays at the exact same Y position (meaning the
	// fixed-height popover never jumps as tab content changes).
	tabBefore, ok := tr.Find("工具 (7)")
	if !ok {
		t.Fatalf("missing 工具 (7) tab; texts=%v", tr.Texts())
	}
	if err := tr.Click("MCP (1)"); err != nil {
		t.Fatalf("click MCP (1) tab: %v", err)
	}
	settleUI(tr)
	tabAfterMCP, ok := tr.Find("工具 (7)")
	if !ok {
		t.Fatalf("missing 工具 (7) tab after switching to MCP")
	}
	if math.Abs(float64(tabBefore.Y-tabAfterMCP.Y)) > 1 {
		t.Fatalf("popover jumped vertically on MCP tab: before Y=%.1f after Y=%.1f", tabBefore.Y, tabAfterMCP.Y)
	}

	if err := tr.Click("Skills"); err != nil {
		t.Fatalf("click Skills tab: %v", err)
	}
	settleUI(tr)
	tabAfterSkills, ok := tr.Find("工具 (7)")
	if !ok {
		t.Fatalf("missing 工具 (7) tab after switching to Skills")
	}
	if math.Abs(float64(tabBefore.Y-tabAfterSkills.Y)) > 1 {
		t.Fatalf("popover jumped vertically on Skills tab: before Y=%.1f after Y=%.1f", tabBefore.Y, tabAfterSkills.Y)
	}
}

func TestComposerToolApprovalMenuSwitch(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.mode = modeHome
	tr := mgo.NewTester(cw.view, 1200, 900)
	settleUI(tr)

	if err := tr.Click("工具审批：危险询问"); err != nil {
		t.Fatalf("click approval menu button: %v", err)
	}
	settleUI(tr)
	if !tr.HasText("关闭（自动执行）") || !tr.HasText("全部询问") {
		t.Fatalf("approval popover missing options; texts=%v", tr.Texts())
	}

	if err := tr.Click("关闭（自动执行）"); err != nil {
		t.Fatalf("pick off approval mode: %v", err)
	}
	settleUI(tr)
	if cw.cfg.ToolApprovalMode() != "off" {
		t.Fatalf("ToolApprovalMode() = %q, want \"off\"", cw.cfg.ToolApprovalMode())
	}
	if !tr.HasText("自动执行") {
		t.Fatalf("button label did not update to 自动执行; texts=%v", tr.Texts())
	}
}

func TestContextUsageRingOnlyAndPopover(t *testing.T) {
	cw := testWindow()
	cw.cfg.Context.Ensure()
	cw.mode = modeChat
	cw.cur = &models.Conversation{
		ID: "ctx-1", Title: "测试会话", Provider: "OpenAI", Model: "gpt-4",
		Messages: []models.Message{
			{ID: "m1", Role: "user", Content: "你好，请分析一下上下文压缩机制"},
			{ID: "m2", Role: "assistant", Content: "好的，上下文压缩会在接近窗口上限时自动摘要早期对话。"},
		},
	}
	cw.convs = []models.Conversation{*cw.cur}
	cw.focusConvTab(cw.cur)

	tr := mgo.NewTester(cw.view, 1200, 900)
	settleUI(tr)

	// Ring-only button should not show inline "立即压缩" or detail rows before clicking.
	if tr.HasText("立即压缩") || tr.HasText("剩余可用") {
		t.Fatalf("context usage popover should stay closed initially")
	}
	if err := tr.Click("上下文 0%"); err != nil {
		t.Fatalf("click context ring button: %v; texts=%v", err, tr.Texts())
	}
	settleUI(tr)
	if !tr.HasText("上下文占用") || !tr.HasText("剩余可用") || !tr.HasText("立即压缩") {
		t.Fatalf("context usage popover missing details or compact button; texts=%v", tr.Texts())
	}
}
