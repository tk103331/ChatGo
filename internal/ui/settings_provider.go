package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/llm"
	"chatgo/internal/providerauth"
	"chatgo/internal/ui/assets"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

func (cw *ChatWindow) providersTab(c *mgo.Context) {
	u := mcore.Density(c).Unit()
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).FillWidth().Shrink(0).Gap(u * 2).Padding(u).MaxWidth(640).Children(func() {
			mgo.Row(c).FillWidth().Justify(mgo.SpaceBetween).AlignItems(mgo.Center).Children(func() {
				mgo.Text(c, "模型").
					FontSize(mcore.FontSize(c, mtheme.H2Size)).FontWeight(600)
				mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
					if kit.Button(c, "从插件添加", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("layout-grid")}).Clicked() {
						// The catalog lives in the plugins page's market tab;
						// hand the user over there instead of a dialog here.
						cw.goPluginMarket("catalog-providers")
					}
					if kit.Button(c, "导入", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("arrow-down")}).Clicked() {
						cw.openImportDialog(importProviders)
					}
					if kit.Button(c, "新增模型", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() {
						cw.addNewProvider()
					}
					if kit.Button(c, "新增组", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() {
						cw.addNewGroup()
					}
				})
			})
			cw.toolModelSection(c)
			if msg := cw.modelSetupError(); msg != "" {
				k := mcore.Tokens(c)
				mgo.Row(c).FillWidth().MinWidth(0).Gap(u).AlignItems(mgo.Center).
					Padding(u, u*2).Radius(mtheme.ControlRadius).Background(k.Surface).Children(func() {
					mgo.Icon(c, icons.Must("triangle-alert")).Size(16, 16).TextColor(k.Danger).Shrink(0)
					mgo.Text(c, msg).TextColor(k.Danger).
						FontSize(mcore.FontSize(c, mtheme.CaptionSize)).Grow(1).MinWidth(0).MaxLines(2)
				})
			}
			if len(cw.cfg.Providers) == 0 {
				cw.providerEmptyState(c)
			} else {
				settingsFormLabel(c, "模型服务")
				for i := range cw.cfg.Providers {
					cw.providerCard(c, i)
				}
			}
			cw.providerPluginSuggestions(c)
			if len(cw.cfg.ProviderGroups) > 0 {
				mgo.Box(c).FillWidth().Height(1).Background(mcore.Tokens(c).Border)
				mgo.Text(c, "模型组").
					FontSize(mcore.FontSize(c, mtheme.H3Size)).FontWeight(600)
				for i := range cw.cfg.ProviderGroups {
					cw.groupCard(c, i)
				}
			}
		})
	})
}

// providerEmptyState shows a centered placeholder when no providers exist.
func (cw *ChatWindow) providerEmptyState(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Column(c).Grow(1).AlignItems(mgo.Center).Justify(mgo.Center).Gap(u*2).
		Padding(u*8, 0).Children(func() {
		mgo.Icon(c, icons.Must("brain")).Size(48, 48).TextColor(k.TextMuted)
		mgo.Text(c, "还没有模型").
			FontSize(mcore.FontSize(c, mtheme.H3Size)).TextColor(k.TextMuted)
		mgo.Text(c, "添加 OpenAI、Anthropic、Ollama 等模型提供商").TextColor(k.TextMuted).
			FontSize(mcore.FontSize(c, mtheme.CaptionSize))
		if kit.Button(c, "新增模型", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus")}).Clicked() {
			cw.addNewProvider()
		}
	})
}

func (cw *ChatWindow) addNewProvider() {
	cw.cfg.Providers = append(cw.cfg.Providers, config.Provider{
		Name: "New Provider", Type: config.ProviderTypeOpenAI, Enabled: false,
	})
	_ = config.SaveConfig(cw.cfg)
	cw.loadProviderForm(len(cw.cfg.Providers) - 1)
}

func (cw *ChatWindow) providerCard(c *mgo.Context, i int) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	p := cw.cfg.Providers[i]
	expanded := cw.settings.prov.editing == i
	card := mgo.Column(c).Key(fmt.Sprintf("prov:%d", i)).FillWidth().Gap(u * 2).Padding(u * 2).Radius(mtheme.ControlRadius)
	if expanded {
		card.Background(k.Selection)
	} else {
		card.Background(k.Surface)
	}
	card.Children(func() {
		mgo.Row(c).FillWidth().Justify(mgo.SpaceBetween).AlignItems(mgo.Center).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				if svg := assets.ProviderLogo(p.Type); svg != nil {
					mgo.Icon(c, svg).Size(18, 18).TextColor(k.Text).Shrink(0)
				} else {
					mgo.Icon(c, icons.Must("sliders-horizontal")).Size(18, 18).TextColor(k.TextMuted).Shrink(0)
				}
				mgo.Text(c, p.Name).FontWeight(600).Shrink(0)
				mgo.Text(c, p.Type).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
			})
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				en := p.Enabled
				if mgo.Switch(c, &en).Changed() {
					cw.cfg.Providers[i].Enabled = en
					cw.settings.prov.enabled = en
					_ = config.SaveConfig(cw.cfg)
					if cw.provider == p.Name {
						cw.clientDirty.Store(true)
					}
				}
				if mcore.IconAction(c, icons.Must("chevron-down"), "展开").Clicked() {
					if expanded {
						cw.clearProviderForm()
					} else {
						cw.loadProviderForm(i)
					}
				}
			})
		})
		if expanded {
			mgo.Box(c).FillWidth().Height(1).Background(k.Border)
			cw.providerFormFields(c)
		}
	})
}

func (cw *ChatWindow) providerFormFields(c *mgo.Context) {
	f := &cw.settings.prov
	u := mcore.Density(c).Unit()
	changed := false
	mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
		settingsFormLabel(c, "连接")
		if r := kit.TextInput(c, &f.name, kit.TextInputOptions{Label: "名称", Placeholder: "Provider 名称", ReadOnly: f.preset}); r.Changed() {
			changed = true
		}
		types := config.ProviderTypes()
		opts := make([]kit.SelectOption[string], 0, len(types))
		for _, t := range types {
			opts = append(opts, kit.SelectOption[string]{Value: t, Label: t})
		}
		prevType := f.typ
		if r := kit.Select(c, &f.typ, opts, kit.SelectOptions{Placeholder: "类型", Label: "类型", Disabled: f.preset}); r.Changed() {
			if f.typ == config.ProviderTypeCustom && prevType != config.ProviderTypeCustom {
				f.apiType = config.ProviderTypeOpenAI
			}
			changed = true
		}
		if f.typ == config.ProviderTypeCustom {
			apiOpts := make([]kit.SelectOption[string], 0, len(config.APITypes()))
			for _, t := range config.APITypes() {
				apiOpts = append(apiOpts, kit.SelectOption[string]{Value: t, Label: config.GetAPITypeDisplayName(t)})
			}
			if r := kit.Select(c, &f.apiType, apiOpts, kit.SelectOptions{Placeholder: "API 类型", Label: "API 类型"}); r.Changed() {
				changed = true
			}
		}
		if r := kit.PasswordInput(c, &f.apiKey, kit.PasswordInputOptions{Label: "API Key", Placeholder: "API Key"}); r.Changed() {
			changed = true
		}
		if r := kit.TextInput(c, &f.baseURL, kit.TextInputOptions{Label: "Base URL", Placeholder: "Base URL"}); r.Changed() {
			changed = true
		}
		if f.editing >= 0 && f.editing < len(cw.cfg.Providers) && cw.cfg.Providers[f.editing].OAuth != nil {
			p := cw.cfg.Providers[f.editing]
			settingsFormLabel(c, "OAuth 登录")
			mgo.Text(c, providerOAuthStatus(p)).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).TextMuted)
			if f.oauthStatus != "" {
				mgo.Text(c, f.oauthStatus).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).TextMuted)
			}
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Wrap().Children(func() {
				if kit.Button(c, "登录", kit.ButtonOptions{
					Variant: kit.Secondary, Loading: f.oauthBusy, Disabled: f.oauthBusy,
				}).Clicked() {
					cw.loginProviderOAuth(f.editing)
				}
				if kit.Button(c, "退出登录", kit.ButtonOptions{Variant: kit.Outline}).Clicked() {
					providerauth.Logout(&cw.cfg.Providers[f.editing])
					_ = config.SaveConfig(cw.cfg)
					f.oauthStatus = "已退出登录"
					if cw.provider == p.Name {
						cw.clientDirty.Store(true)
					}
					cw.invalidate()
				}
			})
		}
		mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
			mgo.Text(c, "模型").FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).TextMuted)
			mgo.Spacer(c)
			if kit.Button(c, "刷新列表", kit.ButtonOptions{
				Variant: kit.Ghost, Icon: icons.Must("refresh-cw"),
				Disabled: cw.modelRef.loading || !cw.providerFormCanList(),
				Loading:  cw.modelRef.loading,
			}).Clicked() {
				cw.startModelRefresh()
			}
		})
		for _, m := range f.models {
			m := m
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				mgo.Text(c, m).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				if r, ok := f.probeResults[m]; ok {
					cw.probeMark(c, r)
				}
				if mcore.IconAction(c, icons.Must("x"), "移除模型").Clicked() {
					f.models = removeStr(f.models, m)
					changed = true
				}
			})
		}
		mgo.Row(c).Gap(u).AlignItems(mgo.End).Children(func() {
			in := kit.TextInput(c, &f.newModel, kit.TextInputOptions{Placeholder: "添加模型名"})
			in.Element.Grow(1)
			if kit.Button(c, "添加", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
				if name := strings.TrimSpace(f.newModel); name != "" {
					if !containsStr(f.models, name) {
						f.models = append(f.models, name)
					}
					f.newModel = ""
					changed = true
				}
			}
		})
		settingsFormLabel(c, "配额与能力")
		if r := kit.TextInput(c, &f.budget, kit.TextInputOptions{
			Label: "月度预算（USD，可选）", Placeholder: "月度预算 USD（可选），例如 20",
		}); r.Changed() {
			changed = true
		}
		if r := kit.TextInput(c, &f.contextWindow, kit.TextInputOptions{
			Label: "上下文窗口覆盖（tokens，可选）", Placeholder: "上下文窗口覆盖 tokens（可选，留空用能力表）",
		}); r.Changed() {
			changed = true
		}
		mgo.Row(c).Grow(0).Gap(u).AlignItems(mgo.Center).Children(func() {
			if kit.Button(c, "测试模型", kit.ButtonOptions{
				Variant: kit.Secondary, Icon: icons.Must("globe"),
				Loading: f.testing, Disabled: f.testing,
			}).Clicked() {
				cw.testProvider()
			}
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary}).Clicked() {
				cw.saveProvider()
			}
			if kit.Button(c, "删除", kit.ButtonOptions{Variant: kit.Danger}).Clicked() {
				cw.deleteProvider()
			}
		})
	})
	if changed && f.editing >= 0 {
		cw.persistProvider()
	}
}

// testProvider probes every model the form lists, one request each, so a
// wrong key, URL or a model the upstream has disabled is found before the
// provider is saved. It uses the form's own values, not the saved ones.
func (cw *ChatWindow) testProvider() {
	f := &cw.settings.prov
	if f.testing {
		return
	}
	if len(f.models) == 0 {
		cw.fail("请先添加至少一个模型")
		return
	}
	p := config.Provider{
		Name: f.name, Type: f.typ, APIType: f.apiType,
		APIKey: f.apiKey, BaseURL: f.baseURL,
		Models:  append([]string(nil), f.models...),
		Enabled: true,
	}
	f.testing = true
	f.probeResults = nil
	cw.invalidate()
	go func() {
		results := cw.probeModels(p)
		cw.postMain(func() {
			f.testing = false
			f.probeResults = results
			failed := 0
			var detail strings.Builder
			for _, m := range p.Models {
				r := results[m]
				if r.ok {
					detail.WriteString("✓ " + m + "\n")
					continue
				}
				failed++
				detail.WriteString("✗ " + m + "：" + r.err + "\n")
			}
			if failed == 0 {
				cw.toast("连接正常："+p.Name+" 的 "+strconv.Itoa(len(p.Models))+" 个模型全部可用",
					mcore.SeveritySuccess)
			} else {
				cw.toastErrorDetail(
					"连接失败："+p.Name+" 有 "+strconv.Itoa(failed)+" 个模型不可用",
					strings.TrimSpace(detail.String()))
			}
			cw.invalidate()
		})
	}()
}

// probeModels sends one minimal message per model and reports each result.
func (cw *ChatWindow) probeModels(p config.Provider) map[string]modelProbe {
	out := make(map[string]modelProbe, len(p.Models))
	for _, m := range p.Models {
		out[m] = cw.probeModel(p, m)
	}
	return out
}

// probeModel tries one model, reporting the failure text when it fails.
func (cw *ChatWindow) probeModel(p config.Provider, model string) modelProbe {
	one := p
	one.Model = model
	one.Models = []string{model}
	client, err := llm.NewClient(one)
	if err != nil {
		return modelProbe{err: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resp, err := client.ChatNonBlocking(ctx, []llm.ChatMessage{{Role: "user", Content: "ping"}})
	if err != nil {
		return modelProbe{err: err.Error()}
	}
	if resp == nil || (strings.TrimSpace(resp.Content) == "" && strings.TrimSpace(resp.Reasoning) == "") {
		return modelProbe{err: "模型没有返回内容"}
	}
	return modelProbe{ok: true}
}

// probeMark shows one model's probe result beside its name.
func (cw *ChatWindow) probeMark(c *mgo.Context, r modelProbe) {
	k := mcore.Tokens(c)
	if r.ok {
		mgo.Icon(c, icons.Must("circle-check")).Size(14, 14).Shrink(0).TextColor(k.Success)
		return
	}
	mgo.Icon(c, icons.Must("circle-alert")).Size(14, 14).Shrink(0).
		TextColor(k.Danger).Tooltip(roomErrorSummary(r.err))
}

// providerFormCanList reports whether the provider being edited could be
// asked for its models, so the refresh button is only offered when a click
// would do something.
func (cw *ChatWindow) providerFormCanList() bool {
	f := &cw.settings.prov
	p := config.Provider{Name: f.name, Type: f.typ, APIType: f.apiType, APIKey: f.apiKey, BaseURL: f.baseURL}
	return llm.SupportsListModels(p)
}

func (cw *ChatWindow) loadProviderForm(i int) {
	p := cw.cfg.Providers[i]
	// Only a custom provider has an api_type; for every other type the field
	// is unused, and seeding it with the provider type would make switching to
	// custom produce an invalid api_type.
	apiType := config.ProviderTypeOpenAI
	if p.Type == config.ProviderTypeCustom {
		apiType = p.EffectiveAPIType()
	}
	budget := ""
	if p.MonthlyBudgetUSD > 0 {
		budget = strconv.FormatFloat(p.MonthlyBudgetUSD, 'f', -1, 64)
	}
	contextWindow := ""
	if p.ContextWindow > 0 {
		contextWindow = strconv.Itoa(p.ContextWindow)
	}
	cw.settings.prov = providerForm{
		editing: i, name: p.Name, typ: p.Type, apiType: apiType, apiKey: p.APIKey,
		baseURL: p.BaseURL, models: append([]string(nil), p.ModelsList()...), enabled: p.Enabled,
		preset: p.Preset || providerIsPreset(p), budget: budget, contextWindow: contextWindow,
	}
}

// providerIsPreset reports whether a provider matches a shipped example.

func providerIsPreset(p config.Provider) bool {
	for _, pr := range config.ProviderPresets() {
		if pr.Name == p.Name && pr.Type == p.Type {
			return true
		}
	}
	return false
}

func (cw *ChatWindow) clearProviderForm() {
	cw.settings.prov = providerForm{editing: -1, typ: config.ProviderTypeOpenAI, apiType: config.ProviderTypeOpenAI, enabled: false}
}

func (cw *ChatWindow) saveProvider() {
	if cw.persistProvider() {
		cw.toast("已保存模型 "+cw.settings.prov.name, mcore.SeveritySuccess)
	}
}

// persistProvider writes the edited provider into cfg and saves it.

func (cw *ChatWindow) persistProvider() bool {
	f := &cw.settings.prov
	if strings.TrimSpace(f.name) == "" {
		return false
	}
	model := ""
	if len(f.models) > 0 {
		model = f.models[0]
	}
	p := config.Provider{}
	if f.editing >= 0 && f.editing < len(cw.cfg.Providers) {
		// Preserve fields not edited in the form (OAuth tokens, headers,
		// model-list URL and plugin source) across saves.
		p = cw.cfg.Providers[f.editing]
	}
	p.Name = f.name
	p.Type = f.typ
	p.APIKey = f.apiKey
	p.BaseURL = f.baseURL
	p.Model = model
	p.Models = append([]string(nil), f.models...)
	p.Enabled = f.enabled
	p.Preset = f.preset
	if raw := strings.TrimSpace(f.budget); raw == "" {
		p.MonthlyBudgetUSD = 0
	} else if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 {
		p.MonthlyBudgetUSD = v
	}
	if raw := strings.TrimSpace(f.contextWindow); raw == "" {
		p.ContextWindow = 0
	} else if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
		p.ContextWindow = v
	}
	p.APIType = f.apiType
	if p.Type != config.ProviderTypeCustom {
		p.APIType = ""
	}
	if f.editing >= 0 && f.editing < len(cw.cfg.Providers) {
		cw.cfg.Providers[f.editing] = p
	} else {
		cw.cfg.Providers = append(cw.cfg.Providers, p)
		f.editing = len(cw.cfg.Providers) - 1
	}
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.fail("保存失败: " + err.Error())
		return false
	}
	if cw.provider == p.Name {
		cw.clientDirty.Store(true)
	}
	return true
}

// removeStr returns s without v.

func (cw *ChatWindow) deleteProvider() {
	f := &cw.settings.prov
	if f.editing < 0 || f.editing >= len(cw.cfg.Providers) {
		return
	}
	idx := f.editing
	name := cw.cfg.Providers[idx].Name
	cw.askConfirm("删除模型", "确定删除「"+name+"」？", func() {
		cw.cfg.Providers = append(cw.cfg.Providers[:idx], cw.cfg.Providers[idx+1:]...)
		_ = config.SaveConfig(cw.cfg)
		cw.clearProviderForm()
		if cw.provider == name {
			cw.clientDirty.Store(true)
		}
	})
}

// mcpTab shows the configured MCP servers as a card grid.

// providerOAuthStatus describes a provider's saved OAuth token state.
func providerOAuthStatus(p config.Provider) string {
	if p.OAuth == nil {
		return "未配置 OAuth"
	}
	if strings.TrimSpace(p.OAuth.AccessToken) == "" {
		return "未登录"
	}
	if !p.OAuth.ExpiresAt.IsZero() {
		if time.Now().After(p.OAuth.ExpiresAt) {
			return "已过期（将自动刷新）"
		}
		return "已登录，有效期至 " + p.OAuth.ExpiresAt.Local().Format("01-02 15:04")
	}
	return "已登录"
}

// loginProviderOAuth runs the device-code login for one provider and saves
// the resulting tokens into the config.
func (cw *ChatWindow) loginProviderOAuth(index int) {
	if cw.cfg == nil || index < 0 || index >= len(cw.cfg.Providers) {
		return
	}
	f := &cw.settings.prov
	if f.oauthBusy {
		return
	}
	provider := cw.cfg.Providers[index]
	if provider.OAuth == nil {
		return
	}
	f.oauthBusy = true
	f.oauthStatus = "正在请求设备码…"
	cw.invalidate()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		err := providerauth.Login(ctx, &provider, nil, func(line string) {
			cw.postMain(func() {
				cw.settings.prov.oauthStatus = line
				cw.invalidate()
			})
		}, openPath)
		cw.postMain(func() {
			cw.settings.prov.oauthBusy = false
			if err != nil {
				cw.settings.prov.oauthStatus = "登录失败：" + err.Error()
				cw.toast("OAuth 登录失败："+err.Error(), mcore.SeverityError)
			} else if index < len(cw.cfg.Providers) {
				cw.cfg.Providers[index].OAuth = provider.OAuth
				_ = config.SaveConfig(cw.cfg)
				cw.settings.prov.oauthStatus = "登录成功"
				cw.toast("OAuth 登录成功", mcore.SeveritySuccess)
				if cw.provider == provider.Name {
					cw.clientDirty.Store(true)
				}
			}
			cw.invalidate()
		})
	}()
}
