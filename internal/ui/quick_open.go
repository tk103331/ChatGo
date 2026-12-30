package ui

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	ctypo "github.com/ELY-Open-Source/CrychicUI/typography"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

type quickOpenItem struct {
	draft               bool
	title, detail, icon string
	convID              string
	excerpt             string
	name, search        string
	run                 func()
}

type quickOpenState struct {
	draftCount         int
	open, settingsOnly bool
	history            bool
	scanned, message   int
	refocus            bool
	restoreID          string
	query              string
	selected           int
	items, matches     []quickOpenItem
	defaults           int
}

func (s *quickOpenState) add(title, detail, icon, keywords string, run func()) {
	s.items = append(s.items, quickOpenItem{
		title: title, detail: detail, icon: icon, run: run,
		name: strings.ToLower(title), search: strings.ToLower(title + " " + detail + " " + keywords),
	})
}

func (s *quickOpenState) markDraft() {
	item := &s.items[len(s.items)-1]
	item.draft = true
	item.search += " draft 草稿"
	s.draftCount++
}

// Only index local metadata. Opening the picker never loads a conversation,
// reads message contents, probes a workspace or starts an agent.
func (cw *ChatWindow) showQuickOpen(settingsOnly bool) {
	s := &cw.jump
	*s = quickOpenState{open: true, settingsOnly: settingsOnly}
	recent := 0
	if !settingsOnly {
		detail := "操作"
		if cw.create.draft != "" {
			detail = "继续草稿"
		}
		s.add("新建会话", detail, "plus", "new chat 新会话 新对话", cw.startNewChat)
		if cw.create.draft != "" {
			s.markDraft()
		}
		for i := range cw.convs {
			if !cw.convs[i].Archived {
				cw.addQuickConversation(i)
				recent++
				if recent == 5 {
					break
				}
			}
		}
		for _, page := range navPages {
			s.add(page.label, "功能", page.icon, page.keywords, func() { cw.goSection(page.section) })
		}
		if cw.mode == modeChat && cw.section != sectionApps {
			addTab := func(title, icon, keywords string, open func(int)) {
				s.add(title, workspaceTitle(cw.workspace), icon, keywords, func() {
					cw.goSection(sectionChat)
					open(cw.center.focus)
				})
			}
			addTab("新建终端", "terminal", "shell terminal 命令行", cw.openTerminalTab)
			if cw.workspace != "" {
				addTab("搜索代码", "search", "code search 文件搜索", cw.openCodeSearchTab)
				addTab("Git 历史", "git-branch", "gitgraph 提交 分支", cw.openGitGraphTab)
				addTab("Git 工作树", "git-fork", "worktree", cw.openWorktreeTab)
			}
		}
	}
	for _, tab := range settingsTabMetas {
		s.add(tab.label, "设置 · "+tab.group, "settings", tab.id+" "+settingsKeywords[tab.id], func() {
			cw.openSettingsTab(tab.id)
		})
	}
	for _, sub := range []struct{ id, title, parent, keywords string }{
		{"mobile", "手机连接", "远程访问", "移动端 配对 中继 relay ios android"},
		{"web", "Web 服务", "远程访问", "网页 端口 网页版"},
		{"acp", "ACP", "Agent 接入", "cli 编码 本地"},
		{"a2a", "A2A", "Agent 接入", "远程智能体"},
		{"agui", "AG-UI", "Agent 接入", "ag ui"},
	} {
		s.add(sub.title, "设置 · "+sub.parent, "settings", sub.id+" "+sub.keywords, func() { cw.openSettingsTab(sub.id) })
	}
	for i := range cw.cfg.Providers {
		p := &cw.cfg.Providers[i]
		s.add(p.Name, "设置 · 模型服务", "sliders-horizontal", p.Type+" "+strings.Join(p.ModelsList(), " "), func() {
			cw.openProviderSettings(i)
		})
	}
	s.defaults = len(s.items)
	if !settingsOnly {
		for i := range cw.convs {
			if !cw.convs[i].Archived && recent > 0 {
				recent--
				continue
			}
			cw.addQuickConversation(i)
		}
	}
	s.filter()
}

var settingsKeywords = map[string]string{
	"appearance":   "主题 配色 深色 浅色 布局 界面密度 图标 音效 背景 特效 极光 星空 点阵 网格 流星 光束 气泡 涟漪 等离子 雨 雪 矩阵 地球 kubai lucide sound backdrop theme dark",
	"quick":        "快捷键 快捷对话 快捷任务 浮窗 划词 shortcuts hotkey",
	"models":       "模型服务 工具模型 模型组 供应商 提供商 密钥 预算 provider api key apikey oauth openai ollama deepseek",
	"context":      "上下文压缩 自动压缩 阈值 总结 compact token",
	"memory":       "长期记忆 向量检索 相似度 embedding",
	"prompts":      "提示词应用 斜杠命令 模板 prompt",
	"voice":        "朗读 转写 识别 tts stt whisper",
	"tools":        "工具审批 危险工具 权限 授权 技能 skill approval",
	"computeruse":  "桌面控制 紧急停止 截图 computer use",
	"channels":     "微信 飞书 钉钉 slack discord telegram wechat feishu",
	"plugins":      "插件市场 扩展 plugin",
	"browser":      "浏览器中继 安装扩展 chrome token",
	"system":       "启动 后台 托盘 网络代理 更新 关于 proxy update",
	"experimental": "checkpoint 检查点 rtk 命令输出压缩",
	"data":         "数据位置 自动备份 导出 导入 恢复 backup",
}

func (cw *ChatWindow) addQuickConversation(i int) {
	conv := &cw.convs[i]
	id, title := conv.ID, conv.Title
	if title == "" {
		title = defaultTitle
	}
	kind := "会话"
	if conv.Archived {
		kind = "已归档会话"
	}
	keywords := conv.Workspace + " " + conv.Folder + " " + conv.Agent
	draft := cw.hasDraft(id)
	if draft {
		kind = "草稿 · " + kind
	}
	cw.jump.add(title, kind+" · "+workspaceTitle(conv.Workspace), "message-square",
		keywords, func() {
			cw.openSearchResult(id, "")
		})
	if draft {
		cw.jump.markDraft()
	}
}

func (cw *ChatWindow) openSearchResult(id, query string) {
	chat, err := cw.loadChatConversation(id)
	if err != nil {
		cw.toastErrorDetail("无法打开会话", err.Error())
		return
	}
	cw.goSection(sectionChat)
	cw.openConversation(chat)
	if tab := cw.center.activeTab(); tab != nil && tab.ConvID == id {
		if query != "" {
			tab.msgList.find = chatFind{open: true, focus: true, focusDelay: 1, query: query, historyQuery: query}
		} else if cw.hasDraft(id) {
			tab.msgList.focusComposer = true
		}
	}
}

func (cw *ChatWindow) searchHistory(query string) {
	cw.jump = quickOpenState{open: true, history: true, query: query, refocus: cw.jump.open}
	cw.invalidate()
}

func (s *quickOpenState) resetHistory() {
	if s.selected < len(s.matches) && s.restoreID == "" {
		s.restoreID = s.matches[s.selected].convID
	}
	s.matches, s.scanned, s.message, s.selected = nil, 0, 0, 0
}

// Match the text shown by in-chat Find, including substrings and punctuation
// the token index may skip. Work in small batches on the UI thread so the
// loaded message slices never need to cross a goroutine boundary.
func (cw *ChatWindow) scanHistory(c *mgo.Context) {
	s := &cw.jump
	query := strings.TrimSpace(s.query)
	needle := strings.ToLower(query)
	deadline := time.Now().Add(3 * time.Millisecond)
	for s.scanned < len(cw.convs) {
		conv := &cw.convs[s.scanned]
		id := conv.ID
		var excerpt, find string
		if needle != "" {
			for s.message < len(conv.Messages) {
				if time.Now().After(deadline) {
					c.AnimationFrame()
					return
				}
				m := &conv.Messages[s.message]
				s.message++
				if m.Role == "system" {
					continue
				}
				text := messageCopyText(*m)
				if strings.Contains(strings.ToLower(text), needle) {
					excerpt, find = snippet(text, needle), query
					break
				}
			}
		}
		s.scanned++
		s.message = 0
		if find != "" || strings.Contains(strings.ToLower(conv.Title), needle) && (needle != "" || !conv.Archived) {
			title := conv.Title
			if title == "" {
				title = defaultTitle
			}
			detail := workspaceTitle(conv.Workspace)
			if conv.Archived {
				detail = "已归档 · " + detail
			}
			if s.restoreID != "" && s.restoreID == id {
				s.selected, s.restoreID, s.refocus = len(s.matches), "", true
				c.Invalidate()
			}
			s.matches = append(s.matches, quickOpenItem{
				convID: id,
				title:  title, detail: detail, icon: "message-square", excerpt: excerpt,
				run: func() { cw.openSearchResult(id, find) },
			})
		}
		if time.Now().After(deadline) {
			c.AnimationFrame()
			return
		}
	}
	s.restoreID = ""
}

// Keep recency within each rank, even when multiple projects have the same title.
func (s *quickOpenState) filter() {
	s.selected = 0
	q := strings.ToLower(strings.TrimSpace(s.query))
	if q == "" {
		s.matches = s.items[:s.defaults]
		return
	}
	words := strings.Fields(q)
	var ranked [4][]quickOpenItem
items:
	for _, item := range s.items {
		if (q == "草稿" || q == "draft") && !item.draft {
			continue
		}
		for _, word := range words {
			if !strings.Contains(item.search, word) {
				continue items
			}
		}
		rank := 3
		switch {
		case item.name == q:
			rank = 0
		case strings.HasPrefix(item.name, q):
			rank = 1
		case strings.Contains(item.name, q):
			rank = 2
		}
		ranked[rank] = append(ranked[rank], item)
	}
	s.matches = nil
	for _, group := range ranked {
		s.matches = append(s.matches, group...)
	}
}

func (cw *ChatWindow) startNewChat() {
	cw.goSection(sectionChat)
	if cw.mode == modeChat {
		cw.openCreateTab()
	} else {
		cw.create.focus = true
	}
}

func (cw *ChatWindow) quickOpenButton(c *mgo.Context) {
	k, u := mcore.Tokens(c), mcore.Density(c).Unit()
	keys := []string{"Ctrl", "K"}
	if runtime.GOOS == "darwin" {
		keys = []string{"⌘", "K"}
	}
	triggered := c.Shortcut(mgo.Cmd, mgo.KeyK) && !c.ShortcutRepeated()
	b := mgo.ButtonBase(c).Height(26).Shrink(0).Padding(0, u*2).Gap(u*1.5).
		AlignItems(mgo.Center).Radius(mtheme.ControlRadius).
		Background(k.Surface).Border(mtheme.BorderWidth, k.Border).
		Label("快速打开").Cursor(mgo.CursorPointer).Transition(mcore.ColorFade).
		KeyShortcuts(mgo.Cmd, mgo.KeyK)
	mcore.Ring(b, k.Focus, mtheme.ControlRadius)
	if b.Hovered() {
		b.Background(k.SurfaceHover).BorderColor(k.Border.Mix(k.Accent, 0.45))
	}
	b.Children(func() {
		icons.DrawKubai(c, "search", 14, k.TextMuted, false, b.Hovered()).Shrink(0)
		mgo.Text(c, "快速打开").FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
			TextColor(k.TextMuted).SingleLine()
		mgo.Row(c).Gap(2).AlignItems(mgo.Center).Children(func() {
			for _, key := range keys {
				mgo.Text(c, key).Font(mtheme.MonoFont).FontSize(10).TextColor(k.TextMuted).
					Padding(1, 4).Radius(4).Background(k.Background).Border(1, k.Border).SingleLine()
			}
		})
	})
	if b.Clicked() || triggered {
		sound.Play(sound.Open)
		cw.showQuickOpen(false)
	}
	if c.Shortcut(mgo.Cmd, mgo.KeyN) && !c.ShortcutRepeated() {
		cw.startNewChat()
	}
	if c.Shortcut(mgo.Cmd|mgo.Shift, mgo.KeyF) && !c.ShortcutRepeated() {
		cw.searchHistory("")
	}
}

const quickOpenPageSize = 50

func (s *quickOpenState) pageStart() int {
	return s.selected / quickOpenPageSize * quickOpenPageSize
}

func (s *quickOpenState) changePage(direction int) {
	s.selected = min(len(s.matches)-1, max(0, s.pageStart()+direction*quickOpenPageSize))
	s.restoreID, s.refocus = "", true
}

func (cw *ChatWindow) quickOpenDialog(c *mgo.Context) {
	s := &cw.jump
	k, u := mcore.Tokens(c), mcore.Unit(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	title, hint := "快速打开", "搜索会话标题、项目、功能或设置"
	if s.settingsOnly {
		title, hint = "搜索设置", "输入设置名称或关键词，如 API Key、代理、备份"
	} else if s.history {
		title, hint = "搜索历史消息", "输入消息原文或会话标题，打开后可逐条查看匹配内容"
	}
	var run func()
	var moved, switchSearch bool
	dlgIcon := "search"
	if s.history {
		dlgIcon = "history"
	}
	kit.Dialog(c, &s.open, kit.DialogOptions{
		Title: title, Icon: dlgIcon, Width: 560, MaxHeight: 520,
		Header: func() {
			// A native SearchField consumes Escape to clear the query first.
			in := kit.TextInput(c, &s.query, kit.TextInputOptions{Label: hint, Placeholder: hint})
			in.Element.FillWidth().Shrink(0)
			mcore.AutoFocus(c, in.Input)
			if s.refocus {
				in.Input.Focus()
				s.refocus, moved = false, true
			}
			if s.history {
				if in.Changed() {
					s.resetHistory()
					moved = true
				}
				cw.scanHistory(c)
			} else if in.Changed() {
				s.filter()
				moved = true
			}
			if n := len(s.matches); n > 0 {
				switch {
				case in.Input.Shortcut(0, mgo.KeyPageDown) && s.pageStart()+quickOpenPageSize < n:
					s.changePage(1)
				case in.Input.Shortcut(0, mgo.KeyPageUp) && s.pageStart() > 0:
					s.changePage(-1)
				case in.Input.Shortcut(0, mgo.KeyDown):
					s.selected, moved = (s.selected+1)%n, true
				case in.Input.Shortcut(0, mgo.KeyUp):
					s.selected, moved = (s.selected+n-1)%n, true
				case in.Submitted():
					run = s.matches[s.selected].run
				}
				if moved {
					s.restoreID = ""
				}
			}
		},
		Actions: func() {
			if s.history {
				switchSearch = kit.Button(c, "返回快速打开", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("chevron-left")}).Clicked()
			} else if !s.settingsOnly {
				if s.draftCount > 0 && kit.Button(c, fmt.Sprintf("草稿 (%d)", s.draftCount), kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
					s.query, s.refocus = "草稿", true
					s.filter()
					c.Invalidate()
				}
				switchSearch = kit.Button(c, "搜索历史消息", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("history")}).
					Tooltip("搜索历史消息 (Cmd/Ctrl+Shift+F)").Clicked()
			}
			mgo.Spacer(c)
			n, first := len(s.matches), s.pageStart()
			if n > quickOpenPageSize {
				if mcore.IconAction(c, icons.Must("chevron-left"), "上一页").Tooltip("上一页 (Page Up)").Disabled(first == 0).Clicked() {
					s.changePage(-1)
				}
				count := fmt.Sprintf("%d–%d / %d", first+1, min(first+quickOpenPageSize, n), n)
				if s.history && s.scanned < len(cw.convs) {
					count += "+"
				}
				mgo.Text(c, count).FontSize(caption).TextColor(k.TextMuted)
				if mcore.IconAction(c, icons.Must("chevron-right"), "下一页").Tooltip("下一页 (Page Down)").Disabled(first+quickOpenPageSize >= n).Clicked() {
					s.changePage(1)
				}
			} else if s.history && s.scanned < len(cw.convs) {
				mgo.Text(c, fmt.Sprintf("已搜索 %d / %d 个会话", s.scanned, len(cw.convs))).FontSize(caption).TextColor(k.TextMuted)
			} else {
				mgo.Row(c).Gap(u).AlignItems(mgo.Center).Shrink(0).Children(func() {
					ctypo.Kbd(c, "↑↓", false)
					mgo.Text(c, "选择").FontSize(caption).TextColor(k.TextMuted).SingleLine()
					ctypo.Kbd(c, "Enter", false)
					mgo.Text(c, "打开").FontSize(caption).TextColor(k.TextMuted).SingleLine()
					ctypo.Kbd(c, "Esc", false)
					mgo.Text(c, "关闭").FontSize(caption).TextColor(k.TextMuted).SingleLine()
				})
			}
		},
	}, func() {
		if len(s.matches) == 0 {
			msg := "没有匹配结果，试试更短的关键词"
			if s.history && s.scanned < len(cw.convs) {
				msg = "正在搜索历史消息…"
			} else if s.history && len(cw.convs) == 0 {
				msg = "还没有会话记录"
			}
			mgo.Text(c, msg).Padding(u * 3).TextColor(k.TextMuted)
			return
		}
		mgo.Column(c).FillWidth().Gap(1).Children(func() {
			first := s.pageStart()
			for offset, item := range s.matches[first:min(first+quickOpenPageSize, len(s.matches))] {
				i := first + offset
				row := mgo.ButtonBase(c).FillWidth().MinHeight(mcore.Density(c).ControlHeight()+u*2).
					Padding(u, u*2).Gap(u * 2).Radius(mtheme.ControlRadius).AlignItems(mgo.Center).
					Label(item.title).Description(item.detail).Selected(i == s.selected).Cursor(mgo.CursorPointer)
				if i == s.selected {
					row.Background(k.Selection)
					if moved {
						row.ScrollIntoView()
					}
				} else if row.Hovered() || row.FocusVisible() {
					row.Background(k.SurfaceHover)
				}
				row.Children(func() {
					icCol := k.TextMuted
					active := i == s.selected
					if active {
						icCol = k.Accent
					}
					icons.DrawKubai(c, item.icon, 16, icCol, active, row.Hovered()).Shrink(0)
					mgo.Column(c).Grow(1).MinWidth(0).Gap(u / 2).Children(func() {
						mgo.Text(c, item.title).TextColor(k.Text).SingleLine().Ellipsis("…").Tooltip(item.title)
						if item.excerpt != "" {
							mgo.Text(c, item.excerpt).TextColor(k.TextMuted).FontSize(caption).SingleLine().Ellipsis("…").Tooltip(item.excerpt)
						}
					})
					mgo.Text(c, item.detail).FontSize(caption).TextColor(k.TextMuted).MaxWidth(200).SingleLine().Ellipsis("…")
				})
				if row.Clicked() {
					run = item.run
				}
			}
		})
	})
	if switchSearch {
		if s.history {
			query := s.query
			cw.showQuickOpen(false)
			s.query, s.refocus = query, true
			s.filter()
			c.Invalidate()
		} else {
			cw.searchHistory(s.query)
		}
		return
	}
	if run != nil || !s.open && (s.items != nil || s.history) {
		*s = quickOpenState{}
		if run != nil {
			sound.Play(sound.Select)
			run()
		}
		c.Invalidate()
	}
}
