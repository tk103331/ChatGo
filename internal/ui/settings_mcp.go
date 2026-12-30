package ui

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"chatgo/internal/config"
	"chatgo/internal/mcp"
	"chatgo/internal/ui/assets"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

func (cw *ChatWindow) mcpTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Column(c).Grow(1).MinWidth(0).MinHeight(0).Gap(u * 2.5).Children(func() {
		if len(cw.cfg.MCPServers) == 0 {
			cw.mcpEmptyState(c)
			return
		}
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Wrap().Gap(u * 1.5).Children(func() {
			in := kit.SearchInput(c, &cw.mcp.myQuery, kit.SearchInputOptions{Placeholder: "搜索服务、主机、命令或工具", Label: "搜索服务"})
			in.Element.Grow(1).MinWidth(180)
			if c.Shortcut(mgo.Cmd, mgo.KeyF) {
				in.Input.Focus()
			}
			kit.SegmentedControl(c, &cw.mcp.filter, []kit.Segment{{Label: "全部"}, {Label: "已连接"}, {Label: "未连接"}, {Label: "异常"}, {Label: "已禁用"}}, kit.SegmentedControlOptions{Label: "服务状态"})
			if (cw.mcp.filter != 0 || cw.mcp.myQuery != "") && kit.Button(c, "重置", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				cw.mcp.filter, cw.mcp.myQuery = 0, ""
			}
		})
		items := cw.filteredMCPServers()
		if len(items) == 0 {
			emptyFilterHint(c, "没有匹配的服务")
			return
		}
		mgo.Text(c, fmt.Sprintf("共 %d 个服务", len(items))).TextColor(k.TextMuted).
			FontSize(mcore.FontSize(c, mtheme.CaptionSize))
		mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			cardRows(c, managementColumns(c), len(items), func(i int) { cw.mcpServerCard(c, items[i]) })
		})
	})
}

// mcpEmptyState shows a centered call-to-action when no servers are configured.

func (cw *ChatWindow) mcpEmptyState(c *mgo.Context) {
	emptyState(c, emptyStateOptions{
		Icon:  "layout-grid",
		Title: "还没有配置 MCP 服务",
		Hint:  "从市场安装，或手动添加一个服务器",
		Actions: func() {
			if kit.Button(c, "浏览市场", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("layout-grid")}).Clicked() {
				cw.mcp.tabSel = 1
			}
			if kit.Button(c, "手动添加", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("plus")}).Clicked() {
				cw.clearMCPForm()
				cw.mcp.editorOpen = true
			}
		},
	})
}

// filteredMCPServers returns indices of configured servers matching the search query.

func (cw *ChatWindow) filteredMCPServers() []int {
	words := strings.Fields(strings.ToLower(cw.mcp.myQuery))
	var out []int
	for i, s := range cw.cfg.MCPServers {
		st, ok := cw.mcpManager.GetServerStatus(s.Name)
		connected, failed := ok && st.Status == "initialized", ok && st.Status == "error"
		switch cw.mcp.filter {
		case 1:
			if !connected {
				continue
			}
		case 2:
			if connected || failed || !s.Enabled {
				continue
			}
		case 3:
			if !failed {
				continue
			}
		case 4:
			if s.Enabled {
				continue
			}
		}
		if len(words) > 0 {
			fields := []string{s.Name, string(s.Type), mcpServerSummary(s)}
			if connected {
				for _, tool := range st.Tools {
					fields = append(fields, tool.Name, tool.Description)
				}
			}
			if !matchesAllWords(words, fields...) {
				continue
			}
		}
		out = append(out, i)
	}
	return out
}

func mcpServerSummary(s config.MCPServer) string {
	if s.Command != "" {
		return s.Command
	}
	if u, err := url.Parse(s.URL); err == nil && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return ""
}

func (cw *ChatWindow) mcpServerCard(c *mgo.Context, i int) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	s := cw.cfg.MCPServers[i]
	typ := string(s.Type)
	if typ == "" {
		typ = "stdio"
	}
	status, note := mcpStatus(cw, s.Name)
	st, hasSt := cw.mcpManager.GetServerStatus(s.Name)
	connected := hasSt && st.Status == "initialized"
	tools := 0
	if connected {
		tools = len(st.Tools)
	}
	detail := mcpServerSummary(s)
	pending := cw.mcp.pending[s.Name]
	cardShell(c, "mcp:"+s.Name, func() {
		cardTitleRow(c, func() {
			if svg := assets.MCPLogo(); svg != nil {
				mgo.Icon(c, svg).Size(18, 18).TextColor(k.Text).Shrink(0)
			}
			cardTitle(c, s.Name)
			switch {
			case status == kit.StatusError && note != "":
				b := mgo.ButtonBase(c.Key("mcp:err:" + s.Name)).Label("查看错误").Shrink(0).
					AlignItems(mgo.Center).Padding(u / 2).Radius(mtheme.ControlRadius).
					Cursor(mgo.CursorPointer).Tooltip("点击查看错误")
				if b.Hovered() {
					b.Background(k.SurfaceHover)
				}
				b.Children(func() { kit.StatusIndicator(c, status, kit.StatusIndicatorOptions{Label: "初始化失败"}) })
				if b.Clicked() {
					cw.mcp.errServer = s.Name
					cw.mcp.errMsg = note
					cw.mcp.errOpen = true
				}
			case pending:
				kit.StatusIndicator(c, kit.StatusBusy, kit.StatusIndicatorOptions{Label: "连接中"}).Shrink(0)
			case connected:
				kit.StatusIndicator(c, kit.StatusSuccess, kit.StatusIndicatorOptions{Label: "已连接"}).Shrink(0)
			case !s.Enabled:
				uiTag(c, "已禁用")
			default:
				uiTag(c, "未连接")
			}
		})
		cardMetaRow(c, func() {
			uiTag(c, mcpTypeLabel(typ))
			if detail != "" {
				mgo.Text(c, detail).TextColor(k.TextMuted).
					FontSize(caption).Font(mtheme.MonoFont).MinWidth(0).SingleLine().Ellipsis("…")
			}
		})
		cardActionRow(c, func() {
			if tools > 0 {
				if kit.Button(c, "工具 ("+strconv.Itoa(tools)+")", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("wrench")}).Clicked() {
					cw.openMCPTools(s.Name)
				}
			}
			if s.Source == "" && kit.Button(c, "编辑", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("pencil"), Disabled: pending}).Clicked() {
				cw.loadMCPForm(i)
				cw.mcp.editorOpen = true
			}
			if connected {
				if kit.Button(c, "断开", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("wifi-off")}).Clicked() {
					if err := cw.mcpManager.DisconnectServer(s.Name); err != nil {
						cw.toastErrorDetail("断开失败", err.Error())
						return
					}
					cw.clientDirty.Store(true)
					cw.toast("已断开 "+s.Name, mcore.SeverityInfo)
				}
			} else {
				label := "初始化"
				if status == kit.StatusError {
					label = "重试"
				}
				if kit.Button(c, label, kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("play"), Loading: pending}).Clicked() {
					cw.initMCPServer(s.Name)
				}
			}
			if s.Source != "" {
				mgo.Spacer(c)
				uiTag(c, "来自插件 · "+s.Source)
				return
			}
			if cardDeleteButton(c, pending).Clicked() {
				cw.deleteMCPServer(s.Name)
			}
		})
	})
}

// openMCPTools snapshots an initialized server's tools for the dialog.

func (cw *ChatWindow) openMCPTools(name string) {
	st, ok := cw.mcpManager.GetServerStatus(name)
	if !ok {
		return
	}
	cw.mcp.toolsServer = name
	cw.mcp.toolQuery = ""
	cw.mcp.tools = append([]mcp.MCPTool(nil), st.Tools...)
	cw.mcp.toolsOpen = true
}

// mcpToolsDialog lists the tools an initialized server exposes.

// mcpErrorDialog shows why a server failed to initialize.
func (cw *ChatWindow) mcpErrorDialog(c *mgo.Context) {
	if !cw.mcp.errOpen {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	kit.Dialog(c, &cw.mcp.errOpen, kit.DialogOptions{
		Title: cw.mcp.errServer + " · 初始化失败",
		Icon:  "circle-alert",
		Width: 560,
	}, func() {
		mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
			if cw.mcp.errMsg == "" {
				mgo.Text(c, "没有更多错误信息").TextColor(k.TextMuted)
				return
			}
			mgo.Box(c).FillWidth().Padding(u * 2.5).Radius(mtheme.ControlRadius).
				Background(k.Danger.Alpha(0.08)).Border(mtheme.BorderWidth, k.Danger.Alpha(0.32)).Children(func() {
				mgo.Text(c, cw.mcp.errMsg).Selectable().TextColor(k.Danger).Font(mtheme.MonoFont).
					FontSize(mcore.FontSize(c, mtheme.CaptionSize))
			})
		})
	})
}

func (cw *ChatWindow) mcpToolsDialog(c *mgo.Context) {
	if !cw.mcp.toolsOpen {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	kit.Dialog(c, &cw.mcp.toolsOpen, kit.DialogOptions{
		Title: cw.mcp.toolsServer + " · 工具 (" + strconv.Itoa(len(cw.mcp.tools)) + ")",
		Icon:  "wrench",
		Width: 640,
		Header: func() {
			in := kit.SearchInput(c, &cw.mcp.toolQuery, kit.SearchInputOptions{Label: "搜索工具", Placeholder: "搜索工具名称或说明"})
			in.Element.FillWidth()
			mcore.AutoFocus(c, in.Input)
		},
	}, func() {
		mgo.Scroll(c).MaxHeight(420).Children(func() {
			mgo.Column(c).Gap(u * 2).Children(func() {
				if len(cw.mcp.tools) == 0 {
					mgo.Text(c, "该服务器没有可用工具").TextColor(k.TextMuted)
					return
				}
				words := strings.Fields(strings.ToLower(cw.mcp.toolQuery))
				found := false
				for _, tl := range cw.mcp.tools {
					if !matchesAllWords(words, tl.Name, tl.Description) {
						continue
					}
					found = true
					tl := tl
					open := mgo.Local(c.Root(), "mcp.tool:"+cw.mcp.toolsServer+":"+tl.Name, func() bool { return false })
					kit.Collapsible(c, open, kit.CollapsibleOptions{
						Title: tl.Name,
						Trigger: func() {
							mgo.Text(c, tl.Name).FontWeight(600).Font(mtheme.MonoFont).SingleLine()
							if tl.UIResourceURI != "" {
								mgo.Text(c, "交互界面").FontSize(caption).TextColor(k.Success).Shrink(0)
							}
						},
					}, func() {
						mgo.Column(c).Gap(u).Padding(u, 0).Children(func() {
							if tl.Description != "" {
								mgo.Text(c, tl.Description).TextColor(k.TextMuted).FontSize(caption)
							}
							if tl.UIResourceURI != "" {
								vis := "model / app"
								if len(tl.UIVisibility) > 0 {
									vis = strings.Join(tl.UIVisibility, " / ")
								}
								mgo.Text(c, "MCP Apps：").FontWeight(600).FontSize(caption)
								mgo.Text(c, tl.UIResourceURI+"（"+vis+"）").FontSize(caption).
									Font(mtheme.MonoFont).TextColor(k.TextMuted)
							}
							if len(tl.Annotations) > 0 {
								mgo.Text(c, "标注").FontWeight(600).FontSize(caption)
								kit.CodeBlock(c, prettyJSON(tl.Annotations), kit.CodeBlockOptions{Language: "json"})
							}
							mgo.Text(c, "输入参数").FontWeight(600).FontSize(caption)
							if schema := tl.InputSchema; len(schema) > 0 {
								kit.CodeBlock(c, prettyJSON(schema), kit.CodeBlockOptions{Language: "json"})
							} else {
								mgo.Text(c, "（无）").TextColor(k.TextMuted).FontSize(caption)
							}
							mgo.Text(c, "输出参数").FontWeight(600).FontSize(caption)
							if len(tl.OutputSchema) > 0 {
								kit.CodeBlock(c, prettyJSON(tl.OutputSchema), kit.CodeBlockOptions{Language: "json"})
							} else {
								mgo.Text(c, "该工具未声明输出 schema，结果以内容块返回").
									TextColor(k.TextMuted).FontSize(caption)
							}
						})
					})
				}
				if !found {
					mgo.Text(c, "没有匹配的工具").TextColor(k.TextMuted)
				}
			})
		})
	})
}

func (cw *ChatWindow) initMCPServer(name string) {
	s, ok := cw.findMCPServer(name)
	if !ok || cw.mcp.pending[name] {
		return
	}
	if cw.mcp.pending == nil {
		cw.mcp.pending = map[string]bool{}
	}
	cw.mcp.pending[name] = true
	if s.Type == "" {
		s.Type = config.MCPServerTypeStdIO
	}
	go func() {
		status, err := cw.mcpManager.manager.InitializeServer(s)
		cw.postMain(func() {
			delete(cw.mcp.pending, name)
			switch {
			case err != nil:
				cw.toastErrorDetail(name+" 初始化失败", err.Error())
			default:
				cw.toast(fmt.Sprintf("%s 初始化成功（%d 个工具）", name, len(status.Tools)), mcore.SeveritySuccess)
			}
			cw.clientDirty.Store(true)
		})
	}()
}

func (cw *ChatWindow) findMCPServer(name string) (config.MCPServer, bool) {
	for _, s := range cw.cfg.MCPServers {
		if s.Name == name {
			return s, true
		}
	}
	return config.MCPServer{}, false
}

func (cw *ChatWindow) deleteMCPServer(name string) {
	cw.askConfirm("删除 MCP 服务器", "确定删除「"+name+"」？", func() {
		old := cw.cfg.MCPServers
		idx := slices.IndexFunc(old, func(s config.MCPServer) bool { return s.Name == name })
		if idx < 0 {
			return
		}
		cw.cfg.MCPServers = slices.Delete(slices.Clone(old), idx, idx+1)
		if err := config.SaveConfig(cw.cfg); err != nil {
			cw.cfg.MCPServers = old
			cw.toastErrorDetail("删除 MCP 服务失败", err.Error())
			return
		}
		_ = cw.mcpManager.DisconnectServer(name)
		cw.clearMCPForm()
		cw.mcp.editorOpen = false
		cw.clientDirty.Store(true)
		cw.toast("已删除 "+name, mcore.SeveritySuccess)
	})
}

// mcpEditor is the create/edit dialog for a server.

func (cw *ChatWindow) mcpEditor(c *mgo.Context) {
	f := &cw.settings.mcp
	kit.Dialog(c, &cw.mcp.editorOpen, kit.DialogOptions{
		Title: "MCP 服务配置",
		Icon:  "layout-grid",
		Width: 560,
		Actions: func() {
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save")}).Clicked() {
				if cw.saveMCP() {
					cw.mcp.editorOpen = false
				}
			}
			if kit.Button(c, "删除", kit.ButtonOptions{Variant: kit.Danger, Icon: icons.Must("trash"), Disabled: f.editing < 0}).Clicked() {
				cw.deleteMCP()
			}
		},
	}, func() { cw.mcpFormFields(c) })
}

func (cw *ChatWindow) mcpFormFields(c *mgo.Context) {
	f := &cw.settings.mcp
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Column(c).Gap(u * 3).Children(func() {
		if f.hint != "" {
			mgo.Text(c, f.hint).TextColor(k.TextMuted).
				FontSize(caption).Font(mtheme.MonoFont).MaxLines(4)
		}
		formField(c, "名称", func() {
			kit.TextInput(c, &f.name, kit.TextInputOptions{Label: "名称", Placeholder: "服务器名称"})
		})
		formField(c, "类型", func() {
			typ := 0
			for i, t := range mcpTypes {
				if t == f.typ {
					typ = i
				}
			}
			kit.SegmentedControl(c, &typ, []kit.Segment{
				{Label: "STDIO"}, {Label: "SSE"}, {Label: "HTTP"},
			}, kit.SegmentedControlOptions{Label: "类型", Equal: true})
			f.typ = mcpTypes[typ]
		})
		if switchRow(c, &f.enabled, "启用", "关闭后不再连接此服务") {
			cw.saveMCP()
		}
		mgo.Divider(c)
		if f.typ == "stdio" {
			formField(c, "命令", func() {
				kit.TextInput(c, &f.command, kit.TextInputOptions{Label: "命令", Placeholder: "如 npx"})
			})
			formField(c, "参数", func() {
				kit.TextArea(c, &f.args, kit.TextAreaOptions{Label: "参数", Placeholder: "每行一个参数", MinHeight: 72})
			})
			formField(c, "环境变量", func() {
				kit.KeyValueInput(c, &f.env, kit.KeyValueInputOptions{Label: "环境变量", KeyPlaceholder: "KEY", ValuePlaceholder: "VALUE"})
			})
		} else {
			formField(c, "URL", func() {
				kit.TextInput(c, &f.url, kit.TextInputOptions{Label: "URL", Placeholder: "https://..."})
			})
			formField(c, "请求头", func() {
				kit.KeyValueInput(c, &f.headers, kit.KeyValueInputOptions{Label: "请求头", KeyPlaceholder: "Header", ValuePlaceholder: "Value"})
			})
			formField(c, "超时（秒）", func() {
				kit.TextInput(c, &f.timeout, kit.TextInputOptions{Label: "超时（秒）", Placeholder: "30"})
			})
		}
		if f.editing >= 0 && f.editing < len(cw.cfg.MCPServers) {
			if old := cw.cfg.MCPServers[f.editing]; old.OAuth != nil && (old.URL != strings.TrimSpace(f.url) || f.typ == "stdio") {
				mgo.Text(c, "更换服务地址或改用本地命令后，将移除原地址的 OAuth 配置。").TextColor(k.Danger).FontSize(caption)
			}
			status, note := mcpStatus(cw, cw.cfg.MCPServers[f.editing].Name)
			mgo.Divider(c)
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				kit.StatusIndicator(c, status, kit.StatusIndicatorOptions{})
				if note != "" {
					mgo.Text(c, note).TextColor(k.TextMuted).FontSize(caption).
						Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				}
			})
		}
	})
}

func (cw *ChatWindow) loadMCPForm(i int) {
	s := cw.cfg.MCPServers[i]
	typ := string(s.Type)
	if typ == "" {
		typ = "stdio"
	}
	timeout := ""
	if s.TimeoutSeconds > 0 {
		timeout = fmt.Sprintf("%d", s.TimeoutSeconds)
	}
	cw.settings.mcp = mcpForm{
		editing: i, name: s.Name, typ: typ, enabled: s.Enabled,
		command: s.Command, args: strings.Join(s.Args, "\n"), env: kvList(s.Env),
		url: s.URL, headers: kvList(s.Headers), timeout: timeout,
	}
}

func (cw *ChatWindow) clearMCPForm() {
	cw.settings.mcp = mcpForm{editing: -1, typ: "stdio", enabled: true, timeout: "30"}
}

func (cw *ChatWindow) saveMCP() bool {
	f := &cw.settings.mcp
	f.name = strings.TrimSpace(f.name)
	for i, server := range cw.cfg.MCPServers {
		if i != f.editing && server.Name == f.name {
			cw.fail("已有同名 MCP 服务，请换一个名称")
			return false
		}
	}
	if strings.TrimSpace(f.name) == "" {
		cw.fail("名称不能为空")
		return false
	}
	s := config.MCPServer{Name: f.name, Type: config.MCPServerType(f.typ), Enabled: f.enabled}
	if f.typ == "stdio" {
		if strings.TrimSpace(f.command) == "" {
			cw.fail("stdio 类型需要命令")
			return false
		}
		s.Command = f.command
		s.Args = splitLines(f.args)
		s.Env = kvMap(f.env)
	} else {
		if strings.TrimSpace(f.url) == "" {
			cw.fail("该类型需要 URL")
			return false
		}
		s.URL = strings.TrimSpace(f.url)
		u, err := url.Parse(s.URL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			cw.fail("请输入完整的 HTTP 或 HTTPS 服务地址")
			return false
		}
		s.Headers = kvMap(f.headers)
		if value := strings.TrimSpace(f.timeout); value != "" {
			s.TimeoutSeconds, err = strconv.Atoi(value)
			if err != nil || s.TimeoutSeconds < 0 {
				cw.fail("超时秒数应为非负整数")
				return false
			}
		}
	}
	before, idx := slices.Clone(cw.cfg.MCPServers), f.editing
	var disconnect string
	if f.editing >= 0 && f.editing < len(cw.cfg.MCPServers) {
		old := before[idx]
		if old.Type == "" {
			old.Type = config.MCPServerTypeStdIO
		}
		if old.URL == s.URL {
			s.OAuth = old.OAuth
		}
		if !reflect.DeepEqual(old, s) {
			disconnect = old.Name
		}
		cw.cfg.MCPServers[f.editing] = s
	} else {
		cw.cfg.MCPServers = append(cw.cfg.MCPServers, s)
		f.editing = len(cw.cfg.MCPServers) - 1
	}
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.cfg.MCPServers, f.editing = before, idx
		cw.toastErrorDetail("保存 MCP 服务失败", err.Error())
		return false
	}
	if idx < 0 {
		cw.mcp.myQuery, cw.mcp.filter, cw.mcp.tabSel = "", 0, 0
	}
	if disconnect != "" {
		_ = cw.mcpManager.DisconnectServer(disconnect)
	}
	if s.Enabled && disconnect != "" {
		cw.toastWithAction("已保存 "+s.Name+"，重新连接后生效", mcore.SeveritySuccess, "重新连接", func() { cw.initMCPServer(s.Name) })
	} else {
		cw.toast("已保存 MCP 服务器 "+s.Name, mcore.SeveritySuccess)
	}
	cw.clientDirty.Store(true)
	return true
}

func (cw *ChatWindow) deleteMCP() {
	f := &cw.settings.mcp
	if f.editing < 0 || f.editing >= len(cw.cfg.MCPServers) {
		return
	}
	cw.deleteMCPServer(cw.cfg.MCPServers[f.editing].Name)
}

func splitLines(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "\n")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func mcpTypeLabel(typ string) string {
	switch typ {
	case "stdio":
		return "STDIO"
	case "sse":
		return "SSE"
	default:
		return "HTTP"
	}
}

func kvList(m map[string]string) []kit.KeyValue {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]kit.KeyValue, 0, len(keys))
	for _, k := range keys {
		out = append(out, kit.KeyValue{Key: k, Value: m[k], Enabled: true})
	}
	return out
}

func kvMap(rows []kit.KeyValue) map[string]string {
	m := map[string]string{}
	for _, r := range rows {
		if r.Enabled && strings.TrimSpace(r.Key) != "" {
			m[strings.TrimSpace(r.Key)] = r.Value
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func parseKV(s string) map[string]string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	m := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		kv := strings.SplitN(line, "=", 2)
		if len(kv) == 2 {
			m[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		}
	}
	return m
}

func joinKV(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	lines := make([]string, 0, len(m))
	for k, v := range m {
		lines = append(lines, k+"="+v)
	}
	return strings.Join(lines, "\n")
}

// builtinTab lists the built-in tools and edits the selected one.

func mcpStatus(cw *ChatWindow, name string) (kit.Status, string) {
	st, ok := cw.mcpManager.GetServerStatus(name)
	if !ok {
		return kit.StatusOffline, "未初始化"
	}
	switch st.Status {
	case "initialized":
		return kit.StatusSuccess, fmt.Sprintf("%d 个工具", len(st.Tools))
	case "error":
		note := "初始化失败"
		if st.Error != nil {
			note = st.Error.Error()
		}
		return kit.StatusError, note
	case "disconnected":
		return kit.StatusOffline, "已断开"
	default:
		return kit.StatusBusy, st.Status
	}
}

// askDeleteConversation opens the delete confirmation for a conversation.

type mcpState struct {
	filter         int
	toolQuery      string
	pending        map[string]bool
	tabSel         int
	editorOpen     bool
	myQuery        string
	myList         mgo.ListState
	market         []mcpMarketServer
	marketList     mgo.ListState
	marketLoading  bool
	marketLoaded   bool
	marketErr      string
	marketQuery    string
	marketCategory string
	detailOpen     bool
	detail         mcpMarketServer
	toolsOpen      bool
	toolsServer    string
	errOpen        bool
	errServer      string
	errMsg         string
	tools          []mcp.MCPTool
}

// prettyJSON renders v as indented JSON for the tool details.
func prettyJSON(v interface{}) string {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(data)
}
