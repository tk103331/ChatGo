package ui

import (
	"testing"

	"chatgo/internal/config"
)

func TestSavePromptAppDerivesFields(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cw := testWindow()
	cw.settings.promptEdit = promptEditState{
		open: true, kind: "app", editing: -1,
		name: "翻译", description: "翻译文本",
		content: "把以下内容翻译成 {{language}}：\n\n{{text}}",
	}
	cw.savePromptEditor()
	if len(cw.cfg.PromptApps) != 1 {
		t.Fatalf("prompt apps = %+v", cw.cfg.PromptApps)
	}
	app := cw.cfg.PromptApps[0]
	if app.Name != "翻译" || len(app.Fields) != 2 || app.Fields[0].Name != "language" || app.Fields[1].Name != "text" || !app.Fields[0].Required {
		t.Fatalf("app = %+v", app)
	}
	// Editing keeps the generated fields and updates the template.
	cw.settings.promptEdit = promptEditState{
		open: true, kind: "app", editing: 0, name: "翻译", description: "新说明",
		content: "翻译成 {{language}}：{{text}}",
	}
	cw.savePromptEditor()
	if len(cw.cfg.PromptApps) != 1 || cw.cfg.PromptApps[0].Description != "新说明" || len(cw.cfg.PromptApps[0].Fields) != 2 {
		t.Fatalf("edited app = %+v", cw.cfg.PromptApps)
	}
}

func TestSavePromptTemplate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cw := testWindow()
	cw.settings.promptEdit = promptEditState{open: true, kind: "prompt", editing: -1, name: "审查", content: "请审查这段代码"}
	cw.savePromptEditor()
	if len(cw.cfg.Prompts) != 1 || cw.cfg.Prompts[0].Name != "审查" {
		t.Fatalf("prompts = %+v", cw.cfg.Prompts)
	}
}

func TestPersistProviderPreservesOAuthAndBudget(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cw := testWindow()
	cw.cfg.Providers[0].OAuth = &config.ProviderOAuthConfig{ClientID: "cid", AccessToken: "tok"}
	cw.cfg.Providers[0].Headers = map[string]string{"X-Test": "1"}
	cw.cfg.Providers[0].ModelsURL = "https://example.test/models"
	cw.loadProviderForm(0)
	cw.settings.prov.budget = "25.5"
	cw.settings.prov.contextWindow = "64000"
	if !cw.persistProvider() {
		t.Fatal("persist failed")
	}
	p := cw.cfg.Providers[0]
	if p.OAuth == nil || p.OAuth.AccessToken != "tok" || p.Headers["X-Test"] != "1" || p.ModelsURL != "https://example.test/models" {
		t.Fatalf("preserved fields lost: %+v", p)
	}
	if p.MonthlyBudgetUSD != 25.5 || p.ContextWindow != 64000 {
		t.Fatalf("budget/context = %v/%v", p.MonthlyBudgetUSD, p.ContextWindow)
	}
}
