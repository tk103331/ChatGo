package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
)

func TestAgentKubaiIconPickerSelectionAndRender(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	cw.cfg.Agents = []config.AgentDef{
		{Name: "代码助手", Description: "负责写代码"},
	}
	cw.section = sectionAgent
	cw.loadAgentForm(0)
	cw.agentEditorOpen = true

	tr := mgo.NewTester(cw.view, 1200, 820)
	settleUI(tr)

	if err := tr.Click("选择 Kubai 图标"); err != nil {
		t.Fatalf("click Kubai icon picker button: %v", err)
	}
	settleUI(tr)
	if !tr.HasText("开发工程") {
		t.Fatalf("Kubai icon picker dialog missing category tabs; texts=%v", tr.Texts())
	}

	if err := tr.Click("开发工程"); err != nil {
		t.Fatalf("click dev category tab: %v", err)
	}
	settleUI(tr)

	if err := tr.Click("极速发布"); err != nil {
		t.Fatalf("click rocket Kubai icon: %v", err)
	}
	settleUI(tr)

	if cw.agentForm.icon != icons.KubaiRef("rocket") {
		t.Fatalf("agentForm.icon = %q, want %q", cw.agentForm.icon, icons.KubaiRef("rocket"))
	}
	if !tr.HasText("Kubai · 极速发布") {
		t.Fatalf("editor missing Kubai label after selection; texts=%v", tr.Texts())
	}

	if err := tr.Click("保存"); err != nil {
		t.Fatalf("save agent: %v", err)
	}
	settleUI(tr)

	if cw.cfg.Agents[0].Icon != icons.KubaiRef("rocket") {
		t.Fatalf("saved Agent.Icon = %q, want %q", cw.cfg.Agents[0].Icon, icons.KubaiRef("rocket"))
	}
	// Back on the Agents grid: ensure card renders the saved Kubai icon cleanly.
	tr.Frame()
	if !tr.HasText("代码助手") {
		t.Fatalf("agent card missing after save; texts=%v", tr.Texts())
	}
}

func TestFilterAgentKubaiPresets(t *testing.T) {
	all := filterAgentKubaiPresets("all", "")
	if len(all) != len(icons.AgentKubaiPresets) {
		t.Fatalf("all count = %d, want %d", len(all), len(icons.AgentKubaiPresets))
	}
	dev := filterAgentKubaiPresets("dev", "")
	if len(dev) == 0 || len(dev) >= len(all) {
		t.Fatalf("unexpected dev category count %d (all=%d)", len(dev), len(all))
	}
	// Query searches across all categories even when a specific category is active.
	cats := filterAgentKubaiPresets("dev", "猫咪")
	if len(cats) != 1 || cats[0].ID != "cat" {
		t.Fatalf("search '猫咪' = %+v, want [cat]", cats)
	}
	if got := agentIconDisplayLabel(icons.KubaiRef("cat")); got != "Kubai · 灵巧猫咪" {
		t.Fatalf("agentIconDisplayLabel(kubai:cat) = %q, want \"Kubai · 灵巧猫咪\"", got)
	}
	if got := agentIconDisplayLabel("/tmp/avatar.png"); got != "avatar.png" {
		t.Fatalf("agentIconDisplayLabel(file) = %q, want \"avatar.png\"", got)
	}
}
