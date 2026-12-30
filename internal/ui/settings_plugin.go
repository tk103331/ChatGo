package ui

import (
	"maps"
	"strconv"
	"strings"

	cdisp "github.com/ELY-Open-Source/CrychicUI/display"
	cfdbk "github.com/ELY-Open-Source/CrychicUI/feedback"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/plugin"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// pluginsTab manages installed plugins and browses the market, the MCP
// page's shape: one segmented control, 我的插件 and 插件市场, each with
// its own type filter and search.
func (cw *ChatWindow) pluginsTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	if cw.plugins == nil {
		mgo.Text(c, "插件系统未初始化").TextColor(k.TextMuted)
		return
	}
	settingsColumn(c, func() {
		settingsHeader(c, "插件", "管理已安装的扩展插件，或从插件市场添加模型目录、ACP、渠道与工具。", func() {
			kit.SegmentedControl(c, &cw.pluginUI.marketTab, []kit.Segment{
				{Label: "我的插件"}, {Label: "插件市场"},
			}, kit.SegmentedControlOptions{Label: "插件"})
			if kit.Button(c, "安装插件", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus")}).Clicked() {
				cw.pluginUI.installOpen = !cw.pluginUI.installOpen
			}
		})
		if cw.pluginUI.marketTab == 1 {
			cw.pluginMarketTab(c)
			return
		}
		cw.myPluginsTab(c)
	})
	cw.pluginInstallDialog(c)
}

// myPluginsTab lists the installed plugins with the type filter and the
// name search.
func (cw *ChatWindow) myPluginsTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	infos := cw.plugins.List()
	st := &cw.pluginUI
	oldFilter, oldStatus, oldQuery := st.filter, st.status, st.query
	mgo.Column(c).Fill().MinWidth(0).Gap(u * 2).Children(func() {
		mgo.Row(c).FillWidth().Gap(u * 1.5).AlignItems(mgo.Center).Wrap().Children(func() {
			cw.pluginFilterControl(c)
			in := kit.SearchInput(c, &cw.pluginUI.query, kit.SearchInputOptions{Placeholder: "名称、作者、功能或权限", Label: "搜索插件"})
			in.Element.Grow(1).MinWidth(170)
			if in.Submitted() {
				st.selected = ""
				st.list = mgo.ListState{}
			}
			kit.SegmentedControl(c, &st.status, []kit.Segment{{Label: "全部"}, {Label: "已启用"}, {Label: "已禁用"}, {Label: "异常"}}, kit.SegmentedControlOptions{Label: "插件状态"})
			if (st.status != 0 || st.query != "" || st.filter != "") && kit.Button(c, "重置", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				st.query, st.filter, st.status = "", "", 0
			}
		})
		if oldQuery != st.query || oldStatus != st.status || oldFilter != st.filter {
			st.list = mgo.ListState{}
			st.selected = ""
		}
		visible := filterPlugins(infos, st.filter, st.query, st.status)
		if len(infos) > 0 && len(visible) == 0 {
			emptyFilterHint(c, "没有符合过滤条件的插件")
			return
		}
		if len(infos) == 0 {
			emptyState(c, emptyStateOptions{
				Icon:  "layout-grid",
				Title: "还没有插件",
				Hint:  "从插件市场安装，或支持目录、ZIP、Git 与 npm 四种来源",
				Actions: func() {
					if kit.Button(c, "浏览插件市场", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("layout-grid")}).Clicked() {
						cw.pluginUI.marketTab = 1
					}
					if kit.Button(c, "安装插件", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() {
						cw.pluginUI.installOpen = true
					}
				},
			})
			return
		}
		mgo.Text(c, taskCount(len(visible), len(infos))).FontSize(small).TextColor(k.TextMuted)
		mgo.Row(c).Grow(1).MinWidth(0).MinHeight(0).Gap(u * 3).AlignItems(mgo.Stretch).Children(func() {
			cw.pluginList(c, visible)
			cw.pluginDetail(c, visible)
		})
	})
}

// pluginFilterControl is the category segmented control.
func (cw *ChatWindow) pluginFilterControl(c *mgo.Context) {
	filters := pluginFilterCategories()
	opts := make([]kit.SelectOption[string], 0, len(filters))
	for _, f := range filters {
		opts = append(opts, kit.SelectOption[string]{Value: f.id, Label: f.label})
	}
	kit.Select(c, &cw.pluginUI.filter, opts, kit.SelectOptions{
		Label: "插件类型", Placeholder: "全部类型",
	})
}

// pluginFilter is one selectable category of the plugins page.
type pluginFilter struct {
	id    string
	label string
	// match reports whether an info belongs to the category.
	match func(plugin.Info) bool
}

// pluginFilterCategories lists the filters in display order: everything,
// then the kinds the built-in catalogs and importers fill, then the rest.
func pluginFilterCategories() []pluginFilter {
	return []pluginFilter{
		{"", "全部", func(plugin.Info) bool { return true }},
		{"catalog-providers", "模型", func(i plugin.Info) bool { return i.Counts.CatalogProviders > 0 }},
		{"catalog-acp", "ACP", func(i plugin.Info) bool { return i.Counts.CatalogACP > 0 }},
		{"importers", "导入器", func(i plugin.Info) bool { return i.Counts.Importers > 0 }},
		{"builtin", "内置", func(i plugin.Info) bool { return i.Builtin }},
		{"installed", "已安装", func(i plugin.Info) bool { return !i.Builtin }},
	}
}

// filterPlugins narrows the list by the chosen category and the name query.
func filterPlugins(infos []plugin.Info, filterID, query string, status int) []plugin.Info {
	var category *pluginFilter
	cats := pluginFilterCategories()
	for i := range cats {
		if cats[i].id == filterID {
			category = &cats[i]
			break
		}
	}
	words := strings.Fields(strings.ToLower(query))
	out := make([]plugin.Info, 0, len(infos))
	for _, info := range infos {
		if category != nil && category.id != "" && !category.match(info) {
			continue
		}
		if status == 1 && info.Status != plugin.StatusLoaded || status == 2 && info.Status != plugin.StatusDisabled || status == 3 && info.Status != plugin.StatusError {
			continue
		}
		if len(words) > 0 && !matchesAllWords(words, info.Name, info.Description, info.ID, info.Author, pluginCountsText(info.Counts), strings.Join(info.Permissions, " "), strings.Join(info.Missing, " ")) {
			continue
		}
		out = append(out, info)
	}
	return out
}

// pluginList is the left column of installed plugins.
func (cw *ChatWindow) pluginList(c *mgo.Context, infos []plugin.Info) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	width := float32(240)
	if managementColumns(c) == 1 {
		width = 168
	}
	mgo.Column(c).Width(width).Shrink(0).Gap(u).Children(func() {
		list := mgo.List(c, &cw.pluginUI.list, len(infos), func(i int) {
			info := infos[i]
			selected := cw.pluginUI.selected == info.ID
			b := mgo.ButtonBase(c).Key("plugin:"+info.ID).FillWidth().
				Padding(u*1.75, u*3).Gap(u).AlignItems(mgo.Center).Justify(mgo.Start).
				Radius(mtheme.ControlRadius).TextColor(k.Text).Selected(selected).
				FocusRing(false).Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
			if selected {
				b.Background(k.Selection)
			} else if b.Hovered() {
				b.Background(k.SurfaceHover)
			}
			accent, focus := k.Accent, k.Focus
			ringVisible := b.FocusVisible()
			b.DrawOver(func(p *mgo.Painter, r mgo.Rect) {
				if selected {
					barW, inset := float32(3), u*1.5
					if r.H > inset*2 {
						p.Fill(mgo.Rect{X: r.X + 3, Y: r.Y + inset, W: barW, H: r.H - 2*inset}, accent, barW/2)
					}
				}
				if ringVisible {
					mcore.FocusRing(p, r, mtheme.ControlRadius, focus)
				}
			})
			b.Children(func() {
				mgo.Column(c).Grow(1).MinWidth(0).Gap(u * 0.5).Children(func() {
					mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
						mgo.Text(c, info.Name).FontWeight(600).TextColor(k.Text).SingleLine().Grow(1).MinWidth(0).Ellipsis("…")
						if info.Builtin {
							uiToneTag(c, "内置", k.Accent)
						}
					})
					state := "已禁用"
					color := k.TextMuted
					switch info.Status {
					case plugin.StatusLoaded:
						state, color = "已启用", k.Success
					case plugin.StatusError:
						state, color = "错误", k.Danger
					}
					line := state + " · v" + info.Version
					if cw.pluginUI.drafts[info.ID] != nil {
						line = "未保存 · " + line
					}
					// A catalog plugin's line names what it offers, so the
					// filter's categories read on the rows too.
					if info.Counts.CatalogProviders > 0 {
						line += " · 模型目录"
					}
					if info.Counts.CatalogACP > 0 {
						line += " · ACP 目录"
					}
					if info.Counts.Importers > 0 {
						line += " · 导入器"
					}
					mgo.Text(c, line).FontSize(small).TextColor(color).SingleLine().Ellipsis("…")
				})
			})
			if b.Clicked() {
				cw.pluginUI.selected = info.ID
				cw.invalidate()
			}
		})
		list.Grow(1).MinHeight(0)
	})
}

// pluginDetail is the right column for the selected plugin.
func (cw *ChatWindow) pluginDetail(c *mgo.Context, infos []plugin.Info) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	var info plugin.Info
	found := false
	for _, in := range infos {
		if in.ID == cw.pluginUI.selected {
			info, found = in, true
			break
		}
	}
	if !found && len(infos) > 0 {
		info, found = infos[0], true
		cw.pluginUI.selected = info.ID
	}
	if !found {
		return
	}
	mgo.Scroll(c).Key("plugin-detail:" + info.ID).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
		mgo.Column(c).FillWidth().Padding(0, 0, u*4, 0).Children(func() {
			cardShell(c, "plugin-card:"+info.ID, func() {
				mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
					mgo.Row(c).FillWidth().AlignItems(mgo.Center).Wrap().Gap(u * 1.5).Children(func() {
						icons.DrawKubaiBadge(c, "plugins", 30, 17, k.Accent, info.Status == plugin.StatusLoaded, false)
						mgo.Text(c, info.Name).FontSize(mcore.FontSize(c, mtheme.H3Size)).FontWeight(600)
						switch info.Status {
						case plugin.StatusLoaded:
							cdisp.StatusBadge(c, "已启用", true)
						case plugin.StatusError:
							uiToneTag(c, "异常", k.Danger)
						default:
							cdisp.StatusBadge(c, "已禁用", false)
						}
						if info.Version != "" {
							cdisp.Version(c, "v"+info.Version)
						}
					})
					if strings.TrimSpace(info.Description) != "" {
						mgo.Text(c, info.Description).FontSize(small).TextColor(k.TextMuted)
					}
					if !info.Builtin {
						mgo.Row(c).FillWidth().Wrap().Gap(u).Children(func() {
							label, variant := "启用", kit.Primary
							if info.Status == plugin.StatusError {
								label = "重试启用"
							}
							if info.Status == plugin.StatusLoaded {
								label, variant = "禁用", kit.Secondary
							}
							if kit.Button(c, label, kit.ButtonOptions{Variant: variant}).Clicked() {
								cw.togglePlugin(info.ID)
							}
							if kit.Button(c, "重新加载", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw"), Disabled: info.Status != plugin.StatusLoaded}).Clicked() {
								if err := cw.plugins.Reload(info.ID); err != nil {
									cw.toastErrorDetail("重新加载失败", err.Error())
								} else {
									cw.afterPluginChange()
									cw.toast("插件已重新加载", mcore.SeveritySuccess)
								}
							}
							if kit.Button(c, "卸载", kit.ButtonOptions{Variant: kit.Danger, Icon: icons.Must("trash")}).Clicked() {
								cw.uninstallPlugin(info)
							}
						})
					}
				})
				if info.Error != "" {
					inlineBanner(c, mcore.SeverityError, info.Error)
				}
				for _, w := range info.Warnings {
					inlineBanner(c, mcore.SeverityWarning, w)
				}
				mgo.Box(c).FillWidth().Height(1).Background(k.Border)
				mgo.Column(c).FillWidth().Gap(u * 1.5).Children(func() {
					cw.pluginFactRow(c, "作者", info.Author)
					cw.pluginFactRow(c, "来源", pluginSourceText(info))
					cw.pluginFactRow(c, "贡献", pluginCountsText(info.Counts))
					cw.pluginFactRow(c, "目录", info.Dir)
					perms := info.Permissions
					if len(perms) == 0 {
						perms = []string{"store"}
					}
					cw.pluginFactRow(c, "已授权", strings.Join(perms, " · "))
				})
				if len(info.Missing) > 0 {
					inlineBanner(c, mcore.SeverityWarning, "待授权："+strings.Join(info.Missing, " · "))
				}
				if len(info.Settings) > 0 {
					mgo.Box(c).FillWidth().Height(1).Background(k.Border)
					mgo.Text(c, "插件设置").FontWeight(600)
					cw.pluginSettingsForm(c, info)
				}
				cw.pluginChannelSection(c, info)
			})
		})
	})
}

// pluginSettingsForm renders the manifest-declared settings fields.
func (cw *ChatWindow) pluginSettingsForm(c *mgo.Context, info plugin.Info) {
	values := cw.pluginSettingsFor(info)
	u := mcore.Density(c).Unit()
	mgo.Column(c).Gap(u).MaxWidth(560).Children(func() {
		for _, f := range info.Settings {
			key := f.Key
			label := f.Label
			if label == "" {
				label = key
			}
			v := values[key]
			switch f.Type {
			case "secret":
				kit.PasswordInput(c, &v, kit.PasswordInputOptions{Label: label, Placeholder: f.Placeholder})
			case "bool":
				on := strings.EqualFold(v, "true")
				switchRow(c, &on, label, f.Placeholder)
				v = strconv.FormatBool(on)
			default:
				placeholder := f.Placeholder
				if f.Type == "select" && len(f.Options) > 0 {
					placeholder = strings.Join(f.Options, " / ")
				}
				kit.TextInput(c, &v, kit.TextInputOptions{Label: label, Placeholder: placeholder})
			}
			values[key] = v
		}
		if maps.Equal(values, pluginSavedValues(info)) {
			delete(cw.pluginUI.drafts, info.ID)
			return
		}
		inlineBanner(c, mcore.SeverityWarning, "有未保存的更改，仅保留在当前窗口")
		mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
			if kit.Button(c, "保存设置", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save")}).Clicked() {
				cw.savePluginSettings(info)
			}
			if kit.Button(c, "撤销更改", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				delete(cw.pluginUI.drafts, info.ID)
				cw.invalidate()
			}
		})
	})
}

// pluginFactRow shows one label/value line.
func (cw *ChatWindow) pluginFactRow(c *mgo.Context, label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	k := mcore.Tokens(c)
	small := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Row(c).FillWidth().Gap(mcore.Density(c).Unit() * 2).AlignItems(mgo.Start).Children(func() {
		mgo.Text(c, label).Width(60).Shrink(0).FontSize(small).TextColor(k.TextMuted)
		mgo.Text(c, value).Grow(1).MinWidth(0).FontSize(small).MaxLines(2).Ellipsis("…").Tooltip(value)
	})
}

// pluginInstallDialog is the modal install form. It stages the source and
// only closes once the install succeeds; errors stay visible in the dialog.
func (cw *ChatWindow) pluginInstallDialog(c *mgo.Context) {
	if !cw.pluginUI.installOpen {
		return
	}
	st := &cw.pluginUI
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	kinds := []string{"dir", "zip", "git", "npm"}
	idx := 0
	for i, kind := range kinds {
		if st.installKind == kind {
			idx = i
		}
	}
	kit.Dialog(c, &st.installOpen, kit.DialogOptions{
		Title:       "安装插件",
		Icon:        "plugins",
		Description: "支持目录、ZIP、Git 与 npm 四种来源。安装后默认禁用，确认权限后再启用。",
		Width:       560,
		Actions: func() {
			if kit.Button(c, "取消", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				st.installOpen = false
			}
			if kit.Button(c, "开始安装", kit.ButtonOptions{
				Variant: kit.Primary, Icon: icons.Must("arrow-down"), Disabled: st.installBusy, Loading: st.installBusy,
			}).Clicked() {
				cw.installPluginFromUI()
			}
		},
	}, func() {
		if st.installBusy {
			cfdbk.IndeterminateBar(c, "正在安装插件").Height(2.5)
		}
		mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
			kit.SegmentedControl(c, &idx, []kit.Segment{
				{Label: "目录"}, {Label: "ZIP"}, {Label: "Git"}, {Label: "npm"},
			}, kit.SegmentedControlOptions{Label: "来源", Equal: true})
			st.installKind = kinds[idx]
			placeholder := "本地目录路径"
			switch st.installKind {
			case "zip":
				placeholder = "/path/to/plugin.zip"
			case "git":
				placeholder = "https://github.com/user/repo.git"
			case "npm":
				placeholder = "chatgo-plugin-weather@1.0.0"
			}
			kit.TextInput(c, &st.installPath, kit.TextInputOptions{
				Label: "路径 / 地址", Placeholder: placeholder,
			})
			if st.installBusy {
				mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
					mcore.Spinner(c, mcore.SpinnerOptions{Size: 14})
					mgo.Text(c, "安装中…").FontSize(small).TextColor(k.TextMuted)
				})
			}
			if st.installErr != "" {
				mgo.Text(c, st.installErr).FontSize(small).TextColor(k.Danger).MaxLines(4)
			}
			mgo.Text(c, "安装只复制文件，不会执行插件代码；启用时才编译并请求权限。").
				FontSize(small).TextColor(k.TextMuted)
		})
	})
}

func pluginSourceText(info plugin.Info) string {
	src := info.Source
	if src.Kind == "" {
		return "本地"
	}
	parts := []string{pluginKindLabel(src.Kind)}
	if src.URL != "" {
		parts = append(parts, src.URL)
	} else if src.Path != "" {
		parts = append(parts, src.Path)
	}
	if src.Ref != "" {
		parts = append(parts, src.Ref)
	}
	return strings.Join(parts, " · ")
}

func pluginCountsText(c plugin.Counts) string {
	var parts []string
	add := func(n int, label string) {
		if n > 0 {
			parts = append(parts, strconv.Itoa(n)+" "+label)
		}
	}
	add(c.Tools, "工具")
	add(c.CatalogProviders, "模型目录")
	add(c.CatalogACP, "ACP")
	add(c.Importers, "导入器")
	add(c.Providers, "模型")
	add(c.Middleware, "中间件")
	add(c.MCPServers, "MCP")
	add(c.Skills, "Skill")
	add(c.Agents, "Agent")
	add(c.ACPAgents, "ACP Agent")
	add(c.Themes, "主题")
	add(c.Commands, "命令")
	add(c.Contexts, "上下文")
	add(c.Triggers, "触发器")
	add(c.Channels, "渠道")
	add(c.Events, "事件")
	return strings.Join(parts, " · ")
}

// pluginChannelSection offers one "add channel" action per channel type.
func (cw *ChatWindow) pluginChannelSection(c *mgo.Context, info plugin.Info) {
	if cw.plugins == nil {
		return
	}
	var chans []plugin.ChannelContribution
	for _, ch := range cw.plugins.Channels() {
		if ch.PluginID == info.ID {
			chans = append(chans, ch)
		}
	}
	if len(chans) == 0 {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Text(c, "消息渠道").FontWeight(600).Padding(u*2, 0, 0, 0)
	mgo.Text(c, "添加后到设置 → 渠道填写凭证；Webhook 地址在渠道卡片里显示。").
		FontSize(small).TextColor(k.TextMuted)
	for _, ch := range chans {
		ch := ch
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
			mgo.Text(c, ch.Spec.Name+"（"+ch.Spec.Type+"）").Grow(1).MinWidth(0).SingleLine()
			if kit.Button(c, "添加渠道", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() {
				cw.addPluginChannel(ch)
			}
		})
	}
}
