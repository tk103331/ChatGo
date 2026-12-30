package ui

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"chatgo/internal/capture"
	"chatgo/internal/ui/assets"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"

	cfdbk "github.com/ELY-Open-Source/CrychicUI/feedback"
	ctypo "github.com/ELY-Open-Source/CrychicUI/typography"
	mgo "github.com/egoist/mygo/ui"
)

// view draws the panel in whichever shape it currently has.
func (qp *quickPanel) view(c *mgo.Context) {
	mcore.Use(c, mcore.Settings{
		Mode:    qp.cw.themeMode,
		Density: qp.cw.density,
		Locale:  qp.cw.locale,
		Theme:   qp.cw.colorTheme,
	})
	switch qp.mode {
	case quickPanelBar:
		qp.bar(c)
	case quickPanelRunning:
		qp.running(c)
	case quickPanelCompose:
		qp.compose(c)
	}
	// Popovers consume Escape first. Hiding a running panel leaves its task alive.
	if c.Shortcut(0, mgo.KeyEscape) && !c.ShortcutRepeated() {
		qp.hide()
	}
}

// panelFrame paints the floating surface the window draws over transparency.
// Radius matches the native panel window's CornerRadius so borders align cleanly.
func (qp *quickPanel) panelFrame(c *mgo.Context) mgo.Element {
	k := mcore.Tokens(c)
	return mgo.Column(c).Key(fmt.Sprintf("quick:%d:%d", qp.seq, qp.mode)).Fill().
		Background(k.Background).
		Radius(quickPanelRadius).
		Border(mtheme.BorderWidth, k.Border.Mix(k.Accent, 0.24))
}

func quickBrandBadge(c *mgo.Context) {
	k := mcore.Tokens(c)
	mgo.Box(c).Size(24, 24).Radius(8).Shrink(0).
		Background(k.Accent.Alpha(0.12)).
		Border(mtheme.BorderWidth, k.Accent.Alpha(0.18)).
		Justify(mgo.Center).AlignItems(mgo.Center).
		Children(func() {
			mgo.Icon(c, assets.BrandMark()).Size(13, 13).TextColor(k.Accent)
		})
}

// bar is the compact strip that appears next to a selection.
func (qp *quickPanel) bar(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	root := qp.panelFrame(c).Padding(0, u*1.8, 0, u*2).Children(func() {
		mgo.Row(c).Fill().Gap(u * 1.5).AlignItems(mgo.Center).Children(func() {
			// Clicking anywhere on the excerpt opens the composer as well.
			preview := mgo.ButtonBase(c).Label("引用预览").Tooltip("点击向 ChatGo 提问").
				Grow(1).MinWidth(0).Height(32).Radius(10).
				Padding(0, u*1.5, 0, u*0.8).Gap(u * 1.8).
				AlignItems(mgo.Center).Cursor(mgo.CursorPointer).FocusRing(false).
				Transition(mcore.ColorFade)
			if preview.Hovered() {
				preview.Background(k.Surface)
			}
			preview.Children(func() {
				quickBrandBadge(c)
				mgo.Box(c).Padding(1.5, 6).Radius(999).Shrink(0).
					Background(k.Surface).Border(mtheme.BorderWidth, k.Border.Alpha(0.7)).
					Children(func() {
						mgo.Text(c, qp.quoteCount()).FontSize(max(10, caption-1)).
							FontWeight(500).TextColor(k.TextMuted).SingleLine()
					})
				mgo.Text(c, quotePreview(qp.selection.Text)).FontSize(caption).
					TextColor(k.Text).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			})
			if preview.Clicked() {
				qp.showCompose()
			}

			ask := kit.Button(c, "提问", kit.ButtonOptions{
				Variant: kit.Primary,
				Icon:    icons.Must("send"),
			})
			ask.Height(28).Radius(999).Padding(0, u*2.5).Shrink(0)
			if ask.Clicked() {
				qp.showCompose()
			}
		})
	})
	qp.barHovered = root.Hovered()
}

// compose is the input panel: the captured context, the agent and project
// pickers, and the prompt. The model follows the selected agent.
func (qp *quickPanel) compose(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	qp.panelFrame(c).Padding(u*2, u*3).Gap(u * 2).Justify(mgo.SpaceBetween).Children(func() {
		mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
			quickBrandBadge(c)
			qp.agentPicker(c)
			if mcore.IconAction(c, icons.Must("maximize"), "进入主程序").Tooltip("进入主程序").Clicked() {
				qp.enterMain()
			}
			if mcore.IconAction(c, icons.Must("x"), "关闭").Tooltip("关闭 (Esc)").Clicked() {
				qp.hide()
			}
		})

		_, height := c.Size()
		// Reserve the header, composer toolbar, footer and their padding.
		control := mcore.Density(c).ControlHeight()
		editorHeight := height - control - 2*min(control, 34) - 14*u - 4
		if qp.hasSelection {
			qp.quoteRow(c)
			editorHeight -= mtheme.MinHitSize + 2*u
		}
		editorHeight = max(32, editorHeight)
		attached := qp.hasSelection && strings.TrimSpace(qp.selection.Text) != ""
		in := composer(c, &qp.draft, composerOptions{
			Placeholder:    qp.placeholder(),
			HasAttachments: attached,
			MaxHeight:      editorHeight,
			Tools:          func() { qp.modelPicker(c) },
			Actions: func() {
				r := kit.SendButton(c, kit.SendButtonOptions{
					Disabled: !attached && strings.TrimSpace(qp.draft) == "",
					Shortcut: "Enter",
				})
				if r.Sent() {
					qp.submit()
				}
			},
		})
		in.Element.FillWidth().Shrink(0)
		in.Input.MinHeight(editorHeight)
		if qp.focusInput {
			in.Input.Focus()
			qp.focusInput = false
		}
		if in.Submitted() {
			qp.submit()
		}

		mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
			qp.workspacePicker(c)
			mgo.Spacer(c)
			if qp.problem != "" {
				mgo.Text(c, qp.problem).FontSize(caption).TextColor(k.Danger).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(qp.problem)
			} else {
				mgo.Row(c).Gap(u).AlignItems(mgo.Center).Shrink(0).Children(func() {
					ctypo.Kbd(c, "Enter", false)
					mgo.Text(c, "发送").FontSize(caption).TextColor(k.TextMuted).SingleLine()
					ctypo.Kbd(c, "Shift+Enter", false)
					mgo.Text(c, "换行").FontSize(caption).TextColor(k.TextMuted).SingleLine()
				})
			}
		})
	})
}

func (qp *quickPanel) agentPicker(c *mgo.Context) {
	u, k := mcore.Unit(c), mcore.Tokens(c)
	agents := qp.agents()
	mgo.ScrollHorizontal(c).Grow(1).MinWidth(0).Children(func() {
		mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
			for _, a := range agents {
				selected := a.Ref == qp.agent
				fg := k.TextMuted
				if selected {
					fg = k.Accent
				}
				chip := kit.Button(c, a.Name, kit.ButtonOptions{
					Variant: kit.Ghost, Foreground: fg, Leading: qp.cw.agentChipLeading(c, a),
				}).MaxWidth(210).Selected(selected).Tooltip(a.Name)
				if selected {
					chip.Background(k.Accent.Alpha(0.12))
					if qp.revealAgent {
						chip.ScrollIntoView()
						qp.revealAgent = false
					}
				}
				if chip.Clicked() {
					qp.setAgent(a.Ref)
				}
			}
		})
	})
	if len(agents) < 3 {
		return
	}
	opts := make([]kit.SearchSelectOption[string], 0, len(agents))
	for _, a := range agents {
		opts = append(opts, kit.SearchSelectOption[string]{Value: a.Ref, Label: a.Name, Leading: qp.cw.agentChipLeading(c, a)})
	}
	current := qp.agent
	pick := kit.SearchSelect(c, &current, opts, kit.SearchSelectOptions[string]{
		Label: "选择 Agent", SearchPlaceholder: "搜索 Agent", IconOnly: true, Icon: icons.Must("chevron-down"), EnterSelectsChoice: true,
	})
	if pick.Changed() {
		qp.setAgent(current)
	} else if pick.Closed {
		qp.focusInput = true
	}
}

func (qp *quickPanel) quoteCount() string {
	n := utf8.RuneCountInString(qp.selection.Text)
	if n > quickQuoteLimit {
		return fmt.Sprintf("截取前 %d 字", quickQuoteLimit)
	}
	return fmt.Sprintf("%d 字", n)
}

func quotePreview(text string) string {
	// A single line in the strip or composer only fits a short excerpt.
	for i := range text {
		if i >= 160 {
			text = text[:i] + "…"
			break
		}
	}
	return strings.Join(strings.Fields(text), " ")
}

func (qp *quickPanel) quoteRow(c *mgo.Context) {
	u, k := mcore.Unit(c), mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Row(c).FillWidth().Height(mtheme.MinHitSize).AlignItems(mgo.Center).Gap(u).
		Background(k.Surface).Radius(mtheme.ControlRadius).Children(func() {
		anchor := mgo.ButtonBase(c).Label("编辑引用").Tooltip("查看或编辑引用").Grow(1).MinWidth(0).
			Height(mtheme.MinHitSize).Padding(0, 2*u).Gap(2 * u).AlignItems(mgo.Center)
		anchor.Children(func() {
			label, count := qp.contextLabel(), qp.quoteCount()
			mgo.Text(c, label).FontSize(caption).TextColor(k.Accent).SingleLine().MaxWidth(130).Ellipsis("…").Tooltip(label)
			mgo.Text(c, count).FontSize(caption).TextColor(k.TextMuted).Shrink(0).SingleLine()
			mgo.Text(c, quotePreview(qp.selection.Text)).FontSize(caption).TextColor(k.TextMuted).SingleLine().MinWidth(0).Grow(1).Ellipsis("…")
			mgo.Icon(c, icons.Must("chevron-down")).Size(12, 12).TextColor(k.TextMuted).Shrink(0)
		})
		wasOpen := qp.quoteOpen
		if anchor.Clicked() {
			qp.quoteOpen = !qp.quoteOpen
		}
		if mcore.IconAction(c, icons.Must("x"), "移除引用").Tooltip("移除引用").Clicked() {
			qp.clearSelection()
		}
		if !wasOpen && !qp.quoteOpen {
			return
		}
		kit.Popover(c, anchor, &qp.quoteOpen, kit.PopoverOptions{Label: "编辑引用", Width: quickPanelWidth - 32}, func() {
			in := kit.TextArea(c, &qp.selection.Text, kit.TextAreaOptions{Label: "引用原文", MinHeight: 96, MaxHeight: 96})
			in.Element.FillWidth()
			mcore.AutoFocus(c, in.Input)
			if kit.Button(c, "完成", kit.ButtonOptions{Variant: kit.Secondary}).AlignSelf(mgo.End).Clicked() || in.Submitted() {
				qp.quoteOpen = false
			}
		})
		if !qp.quoteOpen {
			qp.setSelection(qp.selection)
			qp.focusInput = true
		}
	})
}

// Keep linked worktrees distinct and include a captured directory even when
// it hasn't been used in the main window yet. Add and clear project actions
// sit inside the dropdown with distinct icons so the footer stays uncluttered.
func (qp *quickPanel) workspacePicker(c *mgo.Context) {
	choices := []kit.SearchSelectOption[string]{
		{Value: projectAddSentinel, Label: "新增项目", Tooltip: "浏览并添加本地目录", Leading: projectActionLeading(c, "add")},
	}
	if qp.workspace != "" {
		choices = append(choices, kit.SearchSelectOption[string]{
			Value: "", Label: "清除项目", Tooltip: "不使用项目目录", Leading: projectActionLeading(c, "clear"),
		})
	} else {
		choices = append(choices, kit.SearchSelectOption[string]{
			Value: "", Label: "无项目", Leading: projectActionLeading(c, "none"),
		})
	}
	workspaces := qp.cw.workspaces()
	if qp.workspace != "" && !containsStr(workspaces, qp.workspace) {
		workspaces = append([]string{qp.workspace}, workspaces...)
	}
	for _, dir := range workspaces {
		iconKind := "dir"
		if qp.cw.convGitProject(dir) != nil {
			iconKind = "git"
		}
		choices = append(choices, kit.SearchSelectOption[string]{
			Value: dir, Label: workspaceTitle(dir), SearchText: dir, Tooltip: dir,
			Leading: projectActionLeading(c, iconKind),
		})
	}
	current := qp.workspace
	sel := kit.SearchSelect(c, &current, choices, kit.SearchSelectOptions[string]{
		Label: "项目", SearchPlaceholder: "搜索项目或路径", NoSearch: len(choices) < 4, EnterSelectsChoice: true,
		Up: true, Ghost: true, Icon: icons.Must("folder"), Chevron: true, Foreground: mcore.Tokens(c).Text,
	})
	sel.Element.MaxWidth(200).MinWidth(0)
	if qp.problem != "" {
		sel.Element.MaxWidth(140)
	}
	if qp.workspace != "" {
		sel.Element.Tooltip(qp.workspace)
	}
	if sel.Changed() {
		if current == projectAddSentinel {
			qp.pickWorkspace()
		} else {
			qp.setWorkspace(current)
		}
	} else if sel.Closed {
		qp.focusInput = true
		c.Invalidate()
	}
}

// modelPicker chooses the model this task runs with. It lists the models the
// selected agent allows; an ACP agent picks its own, so there is nothing to
// show for one.
func (qp *quickPanel) modelPicker(c *mgo.Context) {
	refs := qp.cw.modelRefsForAgent(qp.agent)
	if len(refs) == 0 {
		return
	}
	cur := qp.model
	if !containsStr(refs, cur) {
		cur = refs[0]
		qp.model = cur
	}
	opts := make([]kit.SearchSelectOption[string], 0, len(refs))
	for _, ref := range refs {
		opts = append(opts, kit.SearchSelectOption[string]{
			Value:   ref,
			Label:   qp.cw.refLabel(ref),
			Leading: qp.cw.providerLeading(c, ref),
		})
	}
	r := kit.SearchSelect(c, &cur, opts, kit.SearchSelectOptions[string]{
		Label: "模型", Placeholder: "选择模型", SearchPlaceholder: "搜索模型", Up: true, EnterSelectsChoice: true,
		Ghost: true, Chevron: true, Foreground: mcore.Tokens(c).Text,
	})
	r.Element.MaxWidth(300).MinWidth(0).Tooltip(qp.cw.refLabel(cur))
	if r.Changed() {
		qp.setModel(cur)
	} else if r.Closed {
		qp.focusInput = true
	}
}

// running shows the reply as it streams.
func (qp *quickPanel) running(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	task := qp.task
	if task == nil {
		qp.compose(c)
		return
	}
	busy := task.running(qp.cw)
	body, hasReply := quickTaskProgress(task, busy)
	frame := qp.panelFrame(c).Padding(u*2, u*3).Gap(u * 2)
	frame.Children(func() {
		mgo.Row(c).FillWidth().Gap(u * 2).AlignItems(mgo.Center).Children(func() {
			qp.cw.agentChipLeading(c, quickAgentOption{Ref: task.Agent, Name: authorNameOf(task.Agent)})()
			mgo.Text(c, quickTaskSummary(task.Prompt)).FontSize(caption).
				Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			if busy {
				cfdbk.LiveDot(c, cfdbk.LiveDotOptions{Text: "生成中"}).AlignSelf(mgo.Center).Shrink(0)
			}
			if hasReply {
				until := mgo.Local(frame, "copied", func() time.Time { return time.Time{} })
				icon, label := "copy", "复制回复"
				if left := until.Sub(c.Now()); left > 0 {
					icon, label = "check", "已复制"
					c.After(left)
				}
				if mcore.IconAction(c, icons.Must(icon), label).Tooltip(label).Clicked() {
					c.WriteClipboard(body)
					*until = c.Now().Add(1500 * time.Millisecond)
					c.Invalidate()
				}
			}
			if !busy {
				if mcore.IconAction(c, icons.Must("pencil"), "重新编辑").Tooltip("重新编辑任务").Clicked() {
					qp.editTask()
				}
			} else if task.Conv != nil {
				if mcore.IconAction(c, icons.Must("maximize"), "在主窗口打开").Tooltip("在主窗口打开").Clicked() {
					qp.openInMain()
				}
			}
			if mcore.IconAction(c, icons.Must("plus"), "新建任务").Tooltip("新建任务").Clicked() {
				qp.newTask()
			}
			if mcore.IconAction(c, icons.Must("x"), "关闭").Tooltip("关闭 (Esc)").Clicked() {
				qp.hide()
			}
		})

		if busy {
			cfdbk.IndeterminateBar(c, "正在生成回复").Height(2.5)
		}

		// Follow a streaming answer until the reader scrolls up. Reasoning
		// and the answer have independent positions when one replaces the other.
		scroll := mgo.Local(frame, hasReply, func() mgo.ScrollState { return mgo.ScrollState{} })
		away := scroll.Y < scroll.MaxY-1
		if busy && !away {
			scroll.Y = math.MaxFloat32
		}
		mgo.Scroll(c).FillWidth().Grow(1).MinHeight(0).TrackScroll(scroll).Children(func() {
			if hasReply {
				kit.MarkdownView(c, body, kit.MarkdownViewOptions{WrapCode: true}).FillWidth()
			} else {
				mgo.Text(c, body).Selectable().FillWidth().FontSize(mcore.FontSize(c, mtheme.BodySize)).TextColor(k.TextMuted)
			}
		})

		status := quickTaskStatus(qp.cw, task)
		mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
			color := k.TextMuted
			if busy {
				color = k.Accent
			} else if status == "已失败" {
				color = k.Danger
			}
			mgo.Text(c, status).FontSize(caption).TextColor(color).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(status)
			if away && mcore.IconAction(c, icons.Must("arrow-down"), "滚动到底部").Tooltip("滚动到底部").Clicked() {
				scroll.Y = math.MaxFloat32
				c.Invalidate()
			}
			if busy {
				if kit.Button(c, "停止", kit.ButtonOptions{Variant: kit.Danger, Icon: icons.Must("square")}).Clicked() {
					task.stop(qp.cw)
				}
			} else if quickTaskRetryable(qp.cw, task) {
				if task.Conv != nil && kit.Button(c, "在主窗口打开", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("external-link")}).Clicked() {
					qp.openInMain()
				}
				if kit.Button(c, "重试", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("refresh-cw")}).Clicked() {
					qp.retryTask()
				}
			} else if task.Conv != nil {
				if kit.Button(c, "在主窗口打开", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("external-link")}).Clicked() {
					qp.openInMain()
				}
			} else if kit.Button(c, "关闭", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
				qp.hide()
			}
		})
	})
}

// contextLabel says where the prompt's context came from.
func (qp *quickPanel) contextLabel() string {
	switch {
	case qp.hasSelection && qp.selection.Source == capture.SourceClipboard:
		return "来自剪贴板"
	case qp.hasSelection && qp.selection.Source == capture.SourcePrimary:
		return "来自选中文本"
	case qp.hasSelection && qp.selection.Source == capture.SourceService:
		return "来自服务"
	case qp.hasSelection && qp.selection.App != "":
		return "来自 " + qp.selection.App
	case qp.hasSelection:
		return "已读取选中文本"
	case qp.workspace != "":
		return "工作目录 · " + workspaceTitle(qp.workspace)
	default:
		return "快捷任务"
	}
}
