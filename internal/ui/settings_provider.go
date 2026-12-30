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

	cdisp "github.com/ELY-Open-Source/CrychicUI/display"
	cfdbk "github.com/ELY-Open-Source/CrychicUI/feedback"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

func (cw *ChatWindow) providersTab(c *mgo.Context) {
	settingsScroll(c, func() {
		settingsHeader(c, "模型", "", func() {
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
		_, provider := cw.firstEnabled()
		_, group := cw.firstGroup()
		first := !provider && !group
		if !first {
			cw.toolModelSection(c)
		} else {
			mgo.Text(c, "选择一个模型服务，填写连接信息，再点「启用并返回 Chat」。").TextColor(mcore.Tokens(c).TextMuted)
		}
		if msg := cw.modelSetupError(); msg != "" {
			inlineBanner(c, mcore.SeverityError, msg)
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
		if first {
			cw.toolModelSection(c)
		}
		if len(cw.cfg.ProviderGroups) > 0 {
			settingsFormLabel(c, "模型组")
			for i := range cw.cfg.ProviderGroups {
				cw.groupCard(c, i)
			}
		}
	})
}

// providerEmptyState shows a centered placeholder when no providers exist.
func (cw *ChatWindow) providerEmptyState(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Column(c).Grow(1).AlignItems(mgo.Center).Justify(mgo.Center).Gap(u*2).
		Padding(u*8, 0).Children(func() {
		icons.DrawKubaiBadge(c, "models", 72, 38, k.Accent, true, false)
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
	name := "New Provider"
	for i := 2; cw.providerNameTaken(name); i++ {
		name = "New Provider " + strconv.Itoa(i)
	}
	cw.cfg.Providers = append(cw.cfg.Providers, config.Provider{
		Name: name, Type: config.ProviderTypeOpenAI, Enabled: false,
	})
	_ = config.SaveConfig(cw.cfg)
	cw.loadProviderForm(len(cw.cfg.Providers) - 1)
	cw.settings.prov.reveal = true
}

func (cw *ChatWindow) openProviderSettings(i int) {
	cw.openSettingsTab("models")
	if i >= 0 && i < len(cw.cfg.Providers) {
		cw.loadProviderForm(i)
		cw.settings.prov.reveal = true
	}
}

func (cw *ChatWindow) configureCurrentModel() {
	for i, p := range cw.cfg.Providers {
		if p.Name == cw.provider && p.Enabled {
			cw.openProviderSettings(i)
			if cw.cur != nil {
				cw.settings.prov.returnChat = cw.cur.ID
			}
			return
		}
	}
	cw.openSettingsTab("models")
}

func (cw *ChatWindow) providerCard(c *mgo.Context, i int) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	p := cw.cfg.Providers[i]
	expanded := cw.settings.prov.editing == i
	border := k.Border
	if expanded {
		border = k.Accent
	}
	card := mgo.Column(c).Key(fmt.Sprintf("prov:%d", i)).FillWidth().MinWidth(0).
		Gap(u*2).Padding(u*3).Background(k.Surface).Border(mtheme.BorderWidth, border).
		Radius(mtheme.CardRadius).Transition(mcore.ColorFade)
	if !expanded {
		applyCardHoverGlow(card, k)
	}
	card.Children(func() {
		mgo.Row(c).FillWidth().Justify(mgo.SpaceBetween).AlignItems(mgo.Center).Children(func() {
			name := mgo.ButtonBase(c).Grow(1).MinWidth(0).Gap(u).Justify(mgo.Start).AlignItems(mgo.Center).
				Label("配置 " + p.Name).Expanded(expanded).Cursor(mgo.CursorPointer)
			name.Children(func() {
				if svg := assets.ProviderLogo(p.Type); svg != nil {
					mgo.Icon(c, svg).Size(18, 18).TextColor(k.Text).Shrink(0)
				} else {
					icons.DrawKubai(c, "models", 18, k.Accent, p.Enabled, name.Hovered()).Shrink(0)
				}
				mgo.Text(c, p.Name).FontWeight(600).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(p.Name)
				if p.Name == cw.cfg.Chat.Provider && p.Enabled {
					cdisp.StatusBadge(c, "Chat 默认", true)
				} else {
					info := p.Type
					if !expanded && len(p.ModelsList()) == 1 {
						info = p.ModelsList()[0]
					} else if len(p.ModelsList()) > 1 {
						info = fmt.Sprintf("%d 个模型", len(p.ModelsList()))
					}
					mgo.Text(c, info).Margin(0, u).MinWidth(0).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted).SingleLine().Ellipsis("…").Tooltip(info)
				}
			})
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				en := p.Enabled
				if mgo.Switch(c, &en).Label("启用 " + p.Name).Changed() {
					cw.toggleProvider(i, en)
				}
				icon, label := "chevron-right", "展开"
				if expanded {
					icon, label = "chevron-down", "收起"
				}
				if mcore.IconAction(c, icons.Must(icon), label+" "+p.Name).Clicked() || name.Clicked() {
					if expanded {
						cw.clearProviderForm()
					} else {
						cw.loadProviderForm(i)
						cw.settings.prov.reveal = true
					}
				}
			})
		})
		if cw.settings.prov.editing == i {
			if cw.settings.prov.reveal {
				card.ScrollIntoView(mgo.ScrollIntoViewOptions{Block: mgo.ScrollStart})
			}
			mgo.Box(c).FillWidth().Height(1).Background(k.Border)
			cw.providerFormFields(c)
		}
	})
}

func (cw *ChatWindow) toggleProvider(i int, enabled bool) {
	p := &cw.cfg.Providers[i]
	if enabled {
		if err := validateProviderModel(*p, cw.firstModelOf(p.Name)); err != nil {
			cw.openProviderSettings(i)
			cw.toast(err.Error(), mcore.SeverityWarning)
			return
		}
	}
	previous := p.Enabled
	p.Enabled = enabled
	if err := config.SaveConfig(cw.cfg); err != nil {
		p.Enabled = previous
		cw.fail("保存失败：" + err.Error())
		return
	}
	if cw.settings.prov.editing == i {
		cw.settings.prov.enabled = enabled
	}
	if cw.provider == p.Name || cw.provider == "" || cw.modelSetupError() != "" {
		cw.clientDirty.Store(true)
	}
}

func (cw *ChatWindow) providerFormFields(c *mgo.Context) {
	f := &cw.settings.prov
	u := mcore.Density(c).Unit()
	changed := false
	var removed string
	mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
		if !f.preset {
			if r := kit.TextInput(c, &f.name, kit.TextInputOptions{Label: "名称", Placeholder: "Provider 名称"}); r.Changed() {
				changed = true
			}
			var opts []kit.SelectOption[string]
			for _, t := range config.ProviderTypes() {
				opts = append(opts, kit.SelectOption[string]{Value: t, Label: t})
			}
			if r := kit.Select(c, &f.typ, opts, kit.SelectOptions{Placeholder: "类型", Label: "类型"}); r.Changed() {
				if f.typ == config.ProviderTypeCustom {
					f.apiType = config.ProviderTypeOpenAI
				}
				changed = true
			}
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
		keyLabel := "API Key"
		needsKey := (config.Provider{Type: f.typ}).NeedsAPIKey()
		if !needsKey {
			keyLabel += "（可选）"
		}
		settingsFormLabel(c, keyLabel)
		key := kit.PasswordInput(c, &f.apiKey, kit.PasswordInputOptions{Label: "API Key", Placeholder: keyLabel})
		if f.reveal && (len(f.models) > 0 || needsKey && f.apiKey == "") {
			key.Input.ScrollIntoView()
			key.Input.Focus()
			f.reveal = false
		}
		if key.Changed() {
			changed = true
		}
		settingsFormLabel(c, "Base URL")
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
					Variant: kit.Secondary, Icon: icons.Must("key-round"), Loading: f.oauthBusy, Disabled: f.oauthBusy,
				}).Clicked() {
					cw.loginProviderOAuth(f.editing)
				}
				if kit.Button(c, "退出登录", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("lock")}).Clicked() {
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
			if f.testing && f.probeTotal > 0 {
				done := f.probeTotal - len(f.probePending)
				mgo.Text(c, fmt.Sprintf("测试中 %d / %d", done, f.probeTotal)).
					FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).Accent).SingleLine()
				if len(f.models) > modelPageSize && kit.Button(c, "停止测试", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("square")}).Clicked() {
					cw.stopProviderProbe()
				}
			}
			mgo.Spacer(c)
			if kit.Button(c, "刷新列表", kit.ButtonOptions{
				Variant: kit.Ghost, Icon: icons.Must("refresh-cw"),
				Disabled: cw.modelRef.loading || !cw.providerFormCanList() || f.testing,
				Loading:  cw.modelRef.loading,
			}).Clicked() {
				cw.startModelRefresh()
			}
		})
		failed := f.failedModels()
		if len(f.models) > modelPageSize || len(failed) > 0 || f.failedOnly || f.modelQuery != "" {
			mgo.Row(c).FillWidth().Gap(u).Wrap().AlignItems(mgo.Center).Children(func() {
				in := kit.SearchInput(c, &f.modelQuery, kit.SearchInputOptions{Label: "搜索已配置模型", Placeholder: "搜索已配置模型"})
				in.Element.Grow(1).MinWidth(130)
				if in.Changed() {
					f.modelPage = 0
				}
				if len(failed) > 0 || f.failedOnly {
					label := fmt.Sprintf("只看失败 (%d)", len(failed))
					if f.failedOnly {
						label = "显示全部状态"
					}
					if kit.Button(c, label, kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
						f.failedOnly = !f.failedOnly
						f.modelPage = 0
					}
				}
				if len(failed) > 0 && kit.Button(c, "重试全部失败项", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw"), Disabled: f.testing}).Tooltip("重试该服务所有失败的模型，包括搜索范围外的模型").Clicked() {
					cw.startProviderProbe(failed)
				}
			})
		}
		if f.testing {
			cfdbk.IndeterminateBar(c, "正在测试模型").Height(2.5)
		}
		indices := f.matchingModels()
		if len(indices) == 0 && len(f.models) > 0 {
			mgo.Text(c, "没有匹配的模型").TextColor(mcore.Tokens(c).TextMuted)
		}
		lastPage := max(0, len(indices)-1) / modelPageSize
		f.modelPage = min(f.modelPage, lastPage)
		if lastPage > 0 {
			mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
				mgo.Text(c, fmt.Sprintf("共 %d 个模型 · 第 %d / %d 页", len(indices), f.modelPage+1, lastPage+1)).TextColor(mcore.Tokens(c).TextMuted)
				mgo.Spacer(c)
				if mcore.IconAction(c, icons.Must("chevron-left"), "上一页模型").Disabled(f.modelPage == 0).Clicked() {
					f.modelPage--
				}
				if mcore.IconAction(c, icons.Must("chevron-right"), "下一页模型").Disabled(f.modelPage == lastPage).Clicked() {
					f.modelPage++
				}
			})
		}
		start := f.modelPage * modelPageSize
		for _, i := range indices[start:min(start+modelPageSize, len(indices))] {
			m := f.models[i]
			mgo.Row(c).Key("configured-model:" + m).Gap(u).AlignItems(mgo.Center).Children(func() {
				mgo.Text(c, m).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(m)
				if i == 0 {
					mgo.Text(c, "首选").FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).TextMuted)
				} else if kit.Button(c, "设为首选", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("star")}).Clicked() {
					copy(f.models[1:i+1], f.models[:i])
					f.models[0] = m
					f.modelPage = 0
					changed = true
				}
				if f.probePending[m] {
					mcore.Spinner(c, mcore.SpinnerOptions{Size: 14, Label: "正在测试 " + m})
				} else if r, ok := f.probeResults[m]; ok {
					cw.probeMark(c, r)
				}
				if mcore.IconAction(c, icons.Must("globe"), "测试模型 "+m).Tooltip("只测试此模型").Disabled(f.testing).Clicked() {
					cw.testProviderModel(m)
				}
				if mcore.IconAction(c, icons.Must("x"), "移除模型").Tooltip("移除 " + m).Disabled(f.testing).Clicked() {
					removed = m
				}
			})
		}
		if removed != "" {
			f.models = removeStr(f.models, removed)
			delete(f.probeResults, removed)
			changed = true
		}
		mgo.Row(c).Gap(u).AlignItems(mgo.End).Children(func() {
			in := kit.TextInput(c, &f.newModel, kit.TextInputOptions{Label: "添加模型名", Placeholder: "模型名，多个用逗号分隔，回车添加"})
			in.Element.Grow(1).MinWidth(0)
			if f.reveal {
				in.Input.ScrollIntoView()
				in.Input.Focus()
				f.reveal = false
			}
			if kit.Button(c, "添加", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() || in.Submitted() {
				changed = f.addPendingModels() || changed
				in.Input.Focus()
			}
		})
		mgo.Row(c).Grow(0).Gap(u).Wrap().AlignItems(mgo.Center).Children(func() {
			label, hint := "启用并返回 Chat", "将首选模型设为 Chat 默认模型，保留草稿"
			if cw.returnToProviderChat() {
				label, hint = "保存并返回对话", "继续编辑原对话中的消息"
			}
			if kit.Button(c, label, kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("check")}).Tooltip(hint).Clicked() {
				cw.activateChatProvider()
			}
			if f.testing {
				if kit.Button(c, "停止测试", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("x")}).Clicked() {
					cw.stopProviderProbe()
				}
			} else {
				label := "测试模型"
				if lastPage > 0 || f.failedOnly || f.modelQuery != "" {
					label = fmt.Sprintf("测试全部 (%d)", len(f.models))
				}
				if kit.Button(c, label, kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("globe")}).Clicked() {
					cw.testProvider()
				}
			}
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("save")}).Clicked() {
				cw.saveProvider()
			}
			if kit.Button(c, "删除", kit.ButtonOptions{Variant: kit.Danger, Icon: icons.Must("trash")}).Clicked() {
				cw.deleteProvider()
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
	})
	if changed && f.editing >= 0 {
		if f.editing < len(cw.cfg.Providers) {
			p := cw.cfg.Providers[f.editing]
			if p.APIKey != f.apiKey || p.BaseURL != f.baseURL || p.Type != f.typ || p.Type == config.ProviderTypeCustom && p.EffectiveAPIType() != f.apiType {
				f.cancelProbe()
				f.probeResults = nil
				f.failedOnly = false
			}
		}
		cw.persistProvider()
	}
}

const modelPageSize = 10

func (f *providerForm) failedModels() []string {
	var failed []string
	for _, m := range f.models {
		if result, ok := f.probeResults[m]; ok && !result.ok {
			failed = append(failed, m)
		}
	}
	return failed
}

func (f *providerForm) matchingModels() []int {
	words := strings.Fields(strings.ToLower(f.modelQuery))
	indices := make([]int, 0, len(f.models))
	for i, m := range f.models {
		if f.failedOnly {
			if result, ok := f.probeResults[m]; !f.probePending[m] && (!ok || result.ok) {
				continue
			}
		}
		if matchesAllWords(words, m) {
			indices = append(indices, i)
		}
	}
	return indices
}

func (f *providerForm) addPendingModels() bool {
	before := len(f.models)
	for _, name := range strings.FieldsFunc(f.newModel, func(r rune) bool {
		return r == ',' || r == '，' || r == '\n' || r == '\r'
	}) {
		if name = strings.TrimSpace(name); name != "" && !containsStr(f.models, name) {
			f.models = append(f.models, name)
		}
	}
	f.newModel = ""
	if len(f.models) > before {
		f.modelQuery, f.failedOnly, f.modelPage = "", false, before/modelPageSize
	}
	return len(f.models) > before
}

func validateProviderModel(p config.Provider, model string) error {
	p.Model = strings.TrimSpace(model)
	if p.OAuth != nil && p.OAuth.AccessToken != "" {
		p.APIKey = p.OAuth.AccessToken
	}
	return p.Validate()
}

func (cw *ChatWindow) returnToProviderChat() bool {
	f := &cw.settings.prov
	return f.returnChat != "" && cw.cur != nil && cw.cur.ID == f.returnChat && f.name == cw.provider
}

// Enable only on explicit request. Never send the draft as part of setup.
func (cw *ChatWindow) activateChatProvider() {
	f := &cw.settings.prov
	f.addPendingModels()
	if f.editing < 0 || f.editing >= len(cw.cfg.Providers) || strings.TrimSpace(f.name) == "" {
		cw.toast("请填写模型服务名称", mcore.SeverityWarning)
		return
	}
	if len(f.models) == 0 {
		f.reveal = true
		cw.toast("请添加模型名，或通过「刷新列表」选择模型", mcore.SeverityWarning)
		return
	}
	p := cw.cfg.Providers[f.editing]
	if err := validateProviderModel(config.Provider{Name: f.name, Type: f.typ, APIKey: f.apiKey, OAuth: p.OAuth}, f.models[0]); err != nil {
		f.reveal = true
		cw.toast(err.Error(), mcore.SeverityWarning)
		return
	}
	oldChat, oldCurrent := cw.cfg.Chat, cw.cfg.CurrentProvider
	f.enabled = true
	resume := cw.returnToProviderChat()
	if !resume {
		cw.cfg.Chat.Provider, cw.cfg.Chat.Model = f.name, f.models[0]
		cw.cfg.CurrentProvider = f.name
	}
	if !cw.persistProvider() {
		cw.cfg.Chat, cw.cfg.CurrentProvider = oldChat, oldCurrent
		cw.cfg.Providers[f.editing], f.enabled = p, p.Enabled
		return
	}
	if resume {
		f.returnChat = ""
		cw.goSection(sectionChat)
		cw.focusConvTab(cw.cur)
		if tab := cw.center.activeTab(); tab != nil {
			tab.msgList.focusComposer = true
		}
		cw.invalidate()
		return
	}
	cw.pickCreateAgent("")
	cw.create.modelRef = ""
	if cw.cur == nil {
		cw.model, cw.provider = f.models[0], f.name
		cw.clientDirty.Store(true)
	}
	cw.startNewChat()
	cw.toast("已启用 "+f.name+" · "+f.models[0], mcore.SeveritySuccess)
}

func (f *providerForm) cancelProbe() {
	if f.probeCancel != nil {
		f.probeCancel()
		f.probeCancel = nil
	}
	f.testing = false
	f.probeID = ""
	f.probePending = nil
	f.probeTotal = 0
}

// stopProviderProbe cancels the in-flight request and keeps completed rows.
func (cw *ChatWindow) stopProviderProbe() {
	f := &cw.settings.prov
	if !f.testing {
		return
	}
	f.cancelProbe()
	cw.toast("已停止测试，保留已完成的模型结果", mcore.SeverityInfo)
	cw.invalidate()
}

// testProvider probes every model the form lists, one request each, so a
// wrong key, URL or a model the upstream has disabled is found before the
// provider is saved. It uses the form's own values, not the saved ones.
func (cw *ChatWindow) testProvider() {
	f := &cw.settings.prov
	if f.testing {
		return
	}
	if f.addPendingModels() && !cw.persistProvider() {
		return
	}
	if len(f.models) == 0 {
		f.reveal = true
		cw.fail("请先添加至少一个模型")
		return
	}
	cw.startProviderProbe(append([]string(nil), f.models...))
}

// testProviderModel checks one row without waiting for every other model.
func (cw *ChatWindow) testProviderModel(model string) {
	f := &cw.settings.prov
	if f.testing {
		return
	}
	if f.addPendingModels() && !cw.persistProvider() {
		return
	}
	if !containsStr(f.models, model) {
		return
	}
	cw.startProviderProbe([]string{model})
}

func (cw *ChatWindow) startProviderProbe(models []string) {
	f := &cw.settings.prov
	p := config.Provider{
		Name: f.name, Type: f.typ, APIType: f.apiType,
		APIKey: f.apiKey, BaseURL: f.baseURL,
		Models: append([]string(nil), models...), Enabled: true,
	}
	ctx, cancel := context.WithCancel(context.Background())
	probeID := cw.newID()
	f.cancelProbe()
	if f.probeResults == nil {
		f.probeResults = map[string]modelProbe{}
	}
	f.probePending = map[string]bool{}
	for _, m := range models {
		delete(f.probeResults, m)
		f.probePending[m] = true
	}
	f.testing, f.probeID, f.probeCancel, f.probeTotal = true, probeID, cancel, len(models)
	cw.invalidate()
	go cw.runProviderProbe(ctx, probeID, p, models)
}

func (cw *ChatWindow) runProviderProbe(ctx context.Context, probeID string, p config.Provider, models []string) {
	results := make([]modelProbe, len(models))
	for i, m := range models {
		if ctx.Err() != nil {
			break
		}
		result := cw.probeModelContext(ctx, p, m)
		if ctx.Err() != nil {
			break
		}
		results[i] = result
		model, res := m, result
		cw.postMain(func() {
			f := &cw.settings.prov
			if f.probeID != probeID {
				return
			}
			delete(f.probePending, model)
			f.probeResults[model] = res
			cw.invalidate()
		})
	}
	cw.postMain(func() {
		f := &cw.settings.prov
		if f.probeID != probeID {
			return
		}
		f.testing, f.probeID, f.probeCancel, f.probePending, f.probeTotal = false, "", nil, nil, 0
		if f.failedOnly && len(f.failedModels()) == 0 {
			f.failedOnly = false
		}
		if ctx.Err() != nil {
			return
		}
		failed := 0
		var detail strings.Builder
		for i, m := range models {
			r := results[i]
			if r.ok {
				detail.WriteString("✓ " + m + "\n")
				continue
			}
			failed++
			detail.WriteString("✗ " + m + "：" + r.err + "\n")
		}
		if failed == 0 {
			if len(models) == 1 {
				cw.toast("连接正常："+p.Name+" · "+models[0], mcore.SeveritySuccess)
			} else {
				cw.toast("连接正常："+p.Name+" 的 "+strconv.Itoa(len(models))+" 个模型全部可用",
					mcore.SeveritySuccess)
			}
		} else if len(models) == 1 {
			cw.toastErrorDetail("连接失败："+p.Name+" · "+models[0], strings.TrimSpace(detail.String()))
		} else {
			cw.toastErrorDetail(
				"连接失败："+p.Name+" 有 "+strconv.Itoa(failed)+" 个模型不可用",
				strings.TrimSpace(detail.String()))
		}
		cw.invalidate()
	})
}

// probeModelContext tries one model, reporting the failure text when it fails.
func (cw *ChatWindow) probeModelContext(parent context.Context, p config.Provider, model string) modelProbe {
	one := p
	one.Model = model
	one.Models = []string{model}
	client, err := llm.NewClient(one)
	if err != nil {
		return modelProbe{err: err.Error()}
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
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
		icons.DrawKubai(c, "circle-check", 15, k.Success, true, false).Shrink(0)
		return
	}
	icons.DrawKubai(c, "circle-alert", 15, k.Danger, true, false).Shrink(0).
		Tooltip(roomErrorSummary(r.err))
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
	cw.settings.prov.cancelProbe()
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
	cw.settings.prov.cancelProbe()
	cw.settings.prov = providerForm{editing: -1, typ: config.ProviderTypeOpenAI, apiType: config.ProviderTypeOpenAI, enabled: false}
}

func (cw *ChatWindow) saveProvider() {
	cw.settings.prov.addPendingModels()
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
	oldIndex := f.editing
	oldProviders := append([]config.Provider(nil), cw.cfg.Providers...)
	if f.editing >= 0 && f.editing < len(cw.cfg.Providers) {
		cw.cfg.Providers[f.editing] = p
	} else {
		cw.cfg.Providers = append(cw.cfg.Providers, p)
		f.editing = len(cw.cfg.Providers) - 1
	}
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.cfg.Providers, f.editing = oldProviders, oldIndex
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
