package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
)

func TestToolNeedsApprovalPolicy(t *testing.T) {
	cw := testWindow()
	cw.cfg.BuiltinTools = []config.BuiltinTool{
		{Name: "commandline", Type: "commandline", Enabled: true},
		{Name: "filesystem", Type: "filesystem", Enabled: true},
		{Name: "websearch", Type: "duckduckgo", Enabled: true},
	}
	if !cw.toolNeedsApproval("commandline", `{"command":"ls"}`) {
		t.Fatal("commandline should need approval by default")
	}
	if !cw.toolNeedsApproval("filesystem", `{"action":"write","path":"a"}`) {
		t.Fatal("filesystem write should need approval")
	}
	if cw.toolNeedsApproval("filesystem", `{"action":"read","path":"a"}`) {
		t.Fatal("filesystem read should not need approval")
	}
	if cw.toolNeedsApproval("websearch", `{}`) {
		t.Fatal("search should not need approval")
	}
	if cw.toolNeedsApproval("mcp__remote__delete", `{}`) == false {
		t.Fatal("unknown external tool should need approval")
	}
	cw.cfg.ToolApproval = "off"
	if cw.toolNeedsApproval("commandline", `{"command":"ls"}`) {
		t.Fatal("off policy should allow everything")
	}
	cw.cfg.ToolApproval = "all"
	if !cw.toolNeedsApproval("websearch", `{}`) {
		t.Fatal("all policy should ask for every tool")
	}
	cw.cfg.ToolApproval = "dangerous"
	cw.cfg.ApprovedTools = []string{"commandline"}
	if cw.toolNeedsApproval("commandline", `{}`) {
		t.Fatal("approved tool should skip approval")
	}
}

func TestRedactSecrets(t *testing.T) {
	cw := testWindow()
	cw.cfg.Providers[0].APIKey = "sk-super-secret-123"
	cw.cfg.Channels = []config.Channel{{AppSecret: "channel-secret-456"}}
	got := cw.redactSecrets("key=sk-super-secret-123 channel=channel-secret-456 ok")
	if strings.Contains(got, "sk-super-secret-123") || strings.Contains(got, "channel-secret-456") {
		t.Fatalf("secrets not redacted: %s", got)
	}
	if !strings.Contains(got, "key=") || !strings.Contains(got, "ok") {
		t.Fatalf("unrelated text lost: %s", got)
	}
}

func TestToolApprovalAnswerParsing(t *testing.T) {
	cases := []struct {
		answer  string
		allowed bool
		always  bool
	}{
		{"允许一次", true, false},
		{"始终允许", true, true},
		{"拒绝", false, false},
		{"用户取消了提问", false, false},
	}
	for _, c := range cases {
		if toolApprovalAllowed(c.answer) != c.allowed {
			t.Fatalf("%q allowed=%v want %v", c.answer, toolApprovalAllowed(c.answer), c.allowed)
		}
		if toolApprovalAlways(c.answer) != c.always {
			t.Fatalf("%q always=%v want %v", c.answer, toolApprovalAlways(c.answer), c.always)
		}
	}
}

func TestToolApprovalRules(t *testing.T) {
	cw := testWindow()
	cw.cfg.BuiltinTools = []config.BuiltinTool{{Name: "commandline", Type: "commandline", Enabled: true}}
	cw.cfg.ApprovalRules = []config.ApprovalRule{
		{Tool: "commandline", ArgsPattern: `git status`, Decision: "allow"},
		{Tool: "commandline", ArgsPattern: `rm -rf`, Decision: "deny"},
	}
	if d := cw.toolApprovalDecision("commandline", `{"command":"git status"}`); d != "allow" {
		t.Fatalf("allow rule decision = %q", d)
	}
	if d := cw.toolApprovalDecision("commandline", `{"command":"rm -rf /tmp/x"}`); d != "deny" {
		t.Fatalf("deny rule decision = %q", d)
	}
	if d := cw.toolApprovalDecision("commandline", `{"command":"ls"}`); d != "ask" {
		t.Fatalf("fallback decision = %q", d)
	}
	cw.cfg.ApprovedTools = []string{"commandline"}
	if d := cw.toolApprovalDecision("commandline", `{"command":"ls"}`); d != "allow" {
		t.Fatalf("approved tool decision = %q", d)
	}
}

func TestComputerUseAndVoiceNeedApproval(t *testing.T) {
	cw := testWindow()
	cw.cfg.BuiltinTools = []config.BuiltinTool{
		{Name: "computeruse", Type: "computeruse", Enabled: true},
		{Name: "voice", Type: "voice", Enabled: true},
	}
	if d := cw.toolApprovalDecision("computeruse", `{"action":"click","x":1,"y":2}`); d != "ask" {
		t.Fatalf("computeruse click decision = %q, want ask", d)
	}
	if d := cw.toolApprovalDecision("computeruse", `{"action":"screenshot"}`); d != "ask" {
		t.Fatalf("computeruse screenshot decision = %q, want ask", d)
	}
	if d := cw.toolApprovalDecision("computeruse", `{"action":"status"}`); d != "allow" {
		t.Fatalf("computeruse status decision = %q, want allow", d)
	}
	if d := cw.toolApprovalDecision("voice", `{"action":"speak","text":"hi"}`); d != "ask" {
		t.Fatalf("voice decision = %q, want ask", d)
	}
}

func TestToolApprovalRulesSettingsUI(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.cfg.ApprovedTools = []string{"commandline", "computeruse"}
	cw.openSettingsTab("tools")

	tr := mgo.NewTester(cw.view, 1200, 1000)
	settleUI(tr)

	// Remove a single always-allowed tool without clearing the rest.
	if err := tr.Click("移除授权 commandline"); err != nil {
		t.Fatalf("remove single approved tool: %v; texts=%v", err, tr.Texts())
	}
	settleUI(tr)
	if len(cw.cfg.ApprovedTools) != 1 || cw.cfg.ApprovedTools[0] != "computeruse" {
		t.Fatalf("ApprovedTools = %v, want [computeruse]", cw.cfg.ApprovedTools)
	}

	// Open Add Rule dialog, pick a preset, and save.
	if err := tr.Click("新增规则"); err != nil {
		t.Fatalf("click 新增规则: %v", err)
	}
	settleUI(tr)
	if err := tr.Click("放行 git 只读命令"); err != nil {
		t.Fatalf("click preset: %v", err)
	}
	settleUI(tr)
	if err := tr.Click("保存规则"); err != nil {
		t.Fatalf("click 保存规则: %v", err)
	}
	settleUI(tr)

	if len(cw.cfg.ApprovalRules) != 1 {
		t.Fatalf("ApprovalRules len = %d, want 1", len(cw.cfg.ApprovalRules))
	}
	r := cw.cfg.ApprovalRules[0]
	if r.Tool != "commandline" || r.Decision != "allow" || r.ArgsPattern == "" {
		t.Fatalf("saved rule = %+v", r)
	}
	if d := cw.toolApprovalDecision("commandline", `{"command":"git status"}`); d != "allow" {
		t.Fatalf("saved rule did not allow git status: got %q", d)
	}

	// Delete the rule from the UI list.
	if err := tr.Click("删除规则"); err != nil {
		t.Fatalf("click 删除规则: %v", err)
	}
	settleUI(tr)
	if len(cw.cfg.ApprovalRules) != 0 {
		t.Fatalf("ApprovalRules after delete = %+v, want empty", cw.cfg.ApprovalRules)
	}
}
