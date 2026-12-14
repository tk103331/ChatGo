package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/plugin"
)

func TestProviderCatalogInstallAndUse(t *testing.T) {
	isolateHome(t)
	cw := catalogTestWindow(t)
	if len(cw.pluginProviderCatalog()) == 0 {
		t.Skip("the provider catalog sources are not present")
	}
	if !cw.providerNameTaken("OpenAI") {
		t.Fatalf("expected the test window's provider, got %+v", cw.cfg.Providers)
	}
	cw.addProviderCatalogForPlugin("Groq")
	idx := -1
	for i, p := range cw.cfg.Providers {
		if p.Name == "Groq" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("the installed catalog offered no provider: %+v", cw.cfg.Providers)
	}
	p := cw.cfg.Providers[idx]
	if p.Type != config.ProviderTypeCustom || p.APIType != config.ProviderTypeOpenAI ||
		p.BaseURL != "https://api.groq.com/openai/v1" || p.Enabled || p.APIKey != "" ||
		p.Model != "" || len(p.Models) != 0 {
		t.Fatalf("provider preset = %+v", p)
	}
	cw.addProviderCatalogForPlugin("Groq")
	if got := len(cw.cfg.Providers); got != 2 {
		t.Fatalf("re-adding must not duplicate providers: %d", got)
	}

	// The normal provider form takes it from here: key, model, enable, save.
	cw.loadProviderForm(idx)
	cw.settings.prov.apiKey = "gsk-test"
	cw.settings.prov.models = []string{"llama-3.3-70b"}
	cw.settings.prov.enabled = true
	if !cw.persistProvider() {
		t.Fatal("saving the catalog provider failed")
	}
	loaded, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	var saved *config.Provider
	for i := range loaded.Providers {
		if loaded.Providers[i].Name == "Groq" {
			saved = &loaded.Providers[i]
		}
	}
	if saved == nil || saved.APIKey != "gsk-test" || saved.Model != "llama-3.3-70b" ||
		!saved.Enabled || saved.BaseURL != "https://api.groq.com/openai/v1" ||
		saved.APIType != config.ProviderTypeOpenAI {
		t.Fatalf("saved provider = %+v", saved)
	}

	// Remaining catalog entries are offered on the model page, not the one
	// already added.
	cw.section = sectionSettings
	cw.settings.tab = settingsModelsTab
	tr := mgo.NewTester(cw.view, 1200, 1200)
	tr.Frame()
	if !tr.HasText("插件提供的模型") {
		t.Fatalf("the model page lacks plugin suggestions; texts: %v", tr.Texts())
	}
}

func TestProviderPresetRejectsDuplicateName(t *testing.T) {
	isolateHome(t)
	cw := testWindow()
	if cw.addProviderPreset(pluginEntry("OpenAI", "openai", "", "https://example.test")) {
		t.Fatal("a duplicate provider name must be rejected")
	}
	if !cw.addProviderPreset(pluginEntry("Local", "", "", "http://localhost:1234/v1")) {
		t.Fatal("a new provider should be added")
	}
	p := cw.cfg.Providers[len(cw.cfg.Providers)-1]
	if p.Type != config.ProviderTypeCustom || p.APIType != config.ProviderTypeOpenAI || p.Enabled {
		t.Fatalf("defaults = %+v", p)
	}
}

func pluginEntry(name, typ, apiType, baseURL string) plugin.ProviderPresetEntry {
	return plugin.ProviderPresetEntry{Plugin: "p", Name: name, Type: typ, APIType: apiType, BaseURL: baseURL}
}
