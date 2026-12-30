package ui

// Provider presets from the plugin catalog: the model page's "从插件添加"
// button hands over to the plugins page's market tab; the entries here are
// what a plugin's catalog contributes once installed.

import (
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/plugin"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// providerNameTaken reports whether a provider of that name exists.
func (cw *ChatWindow) providerNameTaken(name string) bool {
	for _, p := range cw.cfg.Providers {
		if p.Name == name {
			return true
		}
	}
	return false
}

// pluginProviderCatalog reads the provider suggestions from the plugin
// manager, nil when no manager is up (tests without plugins).
func (cw *ChatWindow) pluginProviderCatalog() []plugin.ProviderPresetEntry {
	if cw.plugins == nil {
		return nil
	}
	return cw.plugins.ProviderCatalog()
}

// addProviderPreset adds one catalog suggestion as a disabled provider,
// ready for its API key and model to be filled in through the normal form.
func (cw *ChatWindow) addProviderPreset(entry plugin.ProviderPresetEntry) bool {
	name := strings.TrimSpace(entry.Name)
	if name == "" || cw.providerNameTaken(name) {
		return false
	}
	p := config.Provider{
		Name: name, Type: entry.Type, BaseURL: entry.BaseURL,
		Enabled: false,
	}
	if p.Type == "" {
		p.Type = config.ProviderTypeCustom
	}
	if p.Type == config.ProviderTypeCustom {
		p.APIType = entry.APIType
		if p.APIType == "" {
			p.APIType = config.ProviderTypeOpenAI
		}
	}
	cw.cfg.Providers = append(cw.cfg.Providers, p)
	_ = config.SaveConfig(cw.cfg)
	return true
}

// addProviderCatalogForPlugin adds every provider suggestion a just-installed
// catalog plugin offers, so installing it has an immediate effect on the
// model page.
func (cw *ChatWindow) addProviderCatalogForPlugin(pluginName string) {
	for _, entry := range cw.pluginProviderCatalog() {
		if entry.Plugin == pluginName {
			cw.addProviderPreset(entry)
		}
	}
}

// providerPluginSuggestions lists model providers offered by installed
// catalog plugins that are not in the configuration yet.
func (cw *ChatWindow) providerPluginSuggestions(c *mgo.Context) {
	entries := cw.pluginProviderCatalog()
	if len(entries) == 0 {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	shown := false
	for _, entry := range entries {
		if cw.providerNameTaken(entry.Name) {
			continue
		}
		if !shown {
			mgo.Text(c, "插件提供的模型").FontWeight(600)
			shown = true
		}
		line := entry.Plugin
		if entry.BaseURL != "" {
			line += " · " + entry.BaseURL
		}
		mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Padding(u*2).
			Radius(mtheme.ControlRadius).Background(k.Surface).Border(mtheme.BorderWidth, k.Border).Children(func() {
			mgo.Column(c).Grow(1).MinWidth(0).Gap(u / 2).Children(func() {
				mgo.Text(c, entry.Name).FontWeight(600)
				mgo.Text(c, line).FontSize(caption).TextColor(k.TextMuted).
					SingleLine().Ellipsis("…")
			})
			if kit.Button(c, "添加", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() {
				if cw.addProviderPreset(entry) {
					cw.toast("已添加模型："+entry.Name, mcore.SeveritySuccess)
					cw.invalidate()
				}
			}
		})
	}
}
