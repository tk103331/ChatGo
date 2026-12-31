package ui

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"chatgo/internal/a2a"
	"chatgo/internal/config"
	"chatgo/internal/llm"
	"chatgo/internal/plugin"
	"chatgo/internal/relay"
	"chatgo/pkg/models"
	sdk "github.com/a2aproject/a2a-go/v2/a2a"

	cfdbk "github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/cloudwego/eino/components/tool"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// autoForm is the auto-task editor's working copy.
type autoForm struct {
	editingID string
	name      string
	agent     string
	prompt    string
	workspace string
	kind      string
	// triggerValues are the fields of a plugin trigger, keyed by manifest key.
	triggerValues map[string]string
	tod           kit.TimeOfDay
	weekday       int
	day           int
	reuse         bool
	enabled       bool
	notifyChannel string
	notifyTarget  string
	manualTarget  bool
	notifyTestID  string
}

// autoTasksPage lists auto tasks, or the editor page.
func (cw *ChatWindow) autoTasksPage(c *mgo.Context) {
	if cw.autoTaskEditorOpen {
		cw.autoTaskEditor(c)
		return
	}
	k := mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	pageShell(c, "自动任务", "按计划自动运行 Agent，支持每天 / 每周 / 每月", func() {
		if kit.Button(c, "新建任务", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus")}).Clicked() {
			cw.clearAutoForm()
			cw.autoTaskEditorOpen = true
		}
	}, func() {
		var indices []int
		if len(cw.cfg.AutoTasks) > 0 {
			words := cw.autoFilter.bar(c, "搜索任务、提示词、项目或错误", "全部", "运行中", "失败", "已启用", "已停用")
			indices = cw.filteredTasks(words)
			mgo.Text(c, taskCount(len(indices), len(cw.cfg.AutoTasks))).FontSize(caption).TextColor(k.TextMuted)
		}
		mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			if len(cw.cfg.AutoTasks) == 0 {
				cw.autoTaskEmptyState(c)
				return
			}
			if len(indices) == 0 {
				emptyFilterHint(c, "没有匹配的任务，试试其他关键词或重置筛选")
				return
			}
			cardRows(c, managementColumns(c), len(indices), func(i int) { cw.autoTaskCard(c, indices[i]) })
		})
	})
	cw.autoTaskConvsDialog(c)
}

// autoTaskEmptyState shows a centered placeholder when no tasks exist.
func (cw *ChatWindow) autoTaskEmptyState(c *mgo.Context) {
	emptyState(c, emptyStateOptions{
		Icon:  "clock",
		Title: "还没有自动任务",
		Hint:  "创建任务后，Agent 会按计划自动执行",
		Actions: func() {
			if kit.Button(c, "新建任务", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus")}).Clicked() {
				cw.clearAutoForm()
				cw.autoTaskEditorOpen = true
			}
		},
	})
}

// autoTaskCard shows one task with status, schedule, and controls.
func (cw *ChatWindow) autoTaskCard(c *mgo.Context, i int) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	t := cw.cfg.AutoTasks[i]
	running := cw.autoRunning[t.ID]

	var dotIcon string
	var dotCol mgo.Color
	switch {
	case running:
		dotIcon, dotCol = "loader-circle", k.Accent
	case strings.HasPrefix(t.LastNote, "失败"):
		dotIcon, dotCol = "circle-x", k.Danger
	case strings.HasPrefix(t.LastNote, "成功"):
		dotIcon, dotCol = "circle-check", k.Success
	case t.Enabled:
		dotIcon, dotCol = "circle", k.Success
	default:
		dotIcon, dotCol = "circle", k.TextMuted
	}

	cardShell(c, "task:"+t.ID, func() {
		cardTitleRow(c, func() {
			if running {
				mcore.Spinner(c, mcore.SpinnerOptions{Size: 16, Color: dotCol, Label: "运行中"})
			} else {
				icons.DrawKubai(c, dotIcon, 17, dotCol, t.Enabled || strings.HasPrefix(t.LastNote, "失败"), false).Shrink(0)
			}
			cardTitle(c, t.Name)
			switch {
			case running:
				cfdbk.LiveDot(c, cfdbk.LiveDotOptions{Text: "运行中"}).AlignSelf(mgo.Center).Shrink(0)
			case strings.HasPrefix(t.LastNote, "失败"):
				uiToneTag(c, "失败", k.Danger)
			case strings.HasPrefix(t.LastNote, "成功"):
				uiToneTag(c, "成功", k.Success)
			case t.LastNote == "已停止":
				uiTag(c, "已停止")
			default:
				uiTag(c, "尚未运行")
			}
			enabled := t.Enabled
			if mgo.Switch(c, &enabled).Changed() {
				cw.setAutoTaskEnabled(i, enabled)
			}
		})

		mgo.Row(c).FillWidth().MinWidth(0).Gap(u * 2).Wrap().AlignItems(mgo.Center).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Shrink(0).Children(func() {
				icons.DrawKubai(c, "clock", 14, k.TextMuted, false, false).Shrink(0)
				mgo.Text(c, cw.scheduleTextFor(t)).FontSize(caption).TextColor(k.TextMuted)
			})
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Shrink(0).Children(func() {
				icons.DrawKubai(c, "bot", 14, k.TextMuted, false, false).Shrink(0)
				mgo.Text(c, agentLabel(t.Agent)).FontSize(caption).TextColor(k.TextMuted)
			})
			uiTag(c, reuseLabel(t.Reuse))
			if t.NotifyChannel != "" {
				mgo.Row(c).Gap(u / 2).MinWidth(0).AlignItems(mgo.Center).Children(func() {
					label := "通知渠道不可用"
					ch := cw.channelByID(t.NotifyChannel)
					if ch != nil {
						channelIcon(c, ch.Type, 16)
					}
					if taskChannelAvailable(ch) {
						label = "通知 · " + firstNonEmptyStr(ch.Name, channelTypeName(ch.Type))
					}
					mgo.Text(c, label).SingleLine().Ellipsis("…").MinWidth(0).FontSize(caption).TextColor(k.TextMuted)
				})
			}
		})

		if running {
			mgo.Text(c, "正在执行任务…").FontSize(caption).TextColor(k.Accent)
		} else {
			var parts []string
			if !t.LastRun.IsZero() {
				parts = append(parts, "上次 "+t.LastRun.Format("01-02 15:04"))
			}
			from := t.LastRun
			if from.IsZero() {
				from = time.Now()
			}
			if _, _, pluginTrigger := splitTriggerType(t.Trigger.Type); !t.Enabled {
				parts = append(parts, "已停用")
			} else if !pluginTrigger {
				if nr := nextRun(t.Schedule, from); !nr.IsZero() {
					parts = append(parts, "下次 "+nr.Format("01-02 15:04"))
				}
			}
			if len(parts) > 0 {
				mgo.Text(c, strings.Join(parts, " · ")).FontSize(caption).TextColor(k.TextMuted)
			}
		}

		failed := !running && strings.HasPrefix(t.LastNote, "失败")
		if failed {
			inlineBanner(c, mcore.SeverityError, t.LastNote)
		}
		cardActionRow(c, func() {
			if running {
				id := cw.autoSessions[t.ID]
				if id == "" {
					mgo.Text(c, "请在发起端停止").FontSize(caption).TextColor(k.TextMuted)
				} else if kit.Button(c, "停止", kit.ButtonOptions{Variant: kit.Danger, Icon: icons.Must("square")}).Clicked() {
					cw.stopLocalRun(id)
				}
			} else {
				label := "运行"
				if failed {
					label = "重试"
				}
				if kit.Button(c, label, kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("play")}).Clicked() {
					cw.startAutoTask(i)
				}
			}
			if kit.Button(c, "会话", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("message-square")}).Clicked() {
				cw.openAutoTaskConvs(t.ID)
			}
			if kit.Button(c, "编辑", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("pencil")}).Clicked() {
				cw.loadAutoForm(i)
				cw.autoTaskEditorOpen = true
			}
			if kit.Button(c, "复制", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("copy")}).Tooltip("复制为默认停用的新任务").Clicked() {
				cw.loadAutoForm(i)
				cw.autoForm.editingID = ""
				cw.autoForm.name += " 副本"
				cw.autoForm.enabled = false
				cw.autoTaskEditorOpen = true
			}
			if cardDeleteButton(c, running).Clicked() {
				cw.deleteAutoTask(i)
			}
		})
	})
}

// openAutoTaskConvs snapshots the task's conversations for the dialog.
func (cw *ChatWindow) openAutoTaskConvs(taskID string) {
	var convs []models.Conversation
	for _, conv := range cw.taskConvs {
		if conv.TaskID == taskID {
			convs = append(convs, conv)
		}
	}
	cw.autoConvs = convs
	cw.autoConvsTaskID = taskID
	cw.autoConvsOpen = true
}

// autoTaskConvsDialog lists the conversations a task produced.
func (cw *ChatWindow) autoTaskConvsDialog(c *mgo.Context) {
	if !cw.autoConvsOpen {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	title := "任务会话"
	if name := taskNameOf(cw, cw.autoConvsTaskID); name != "" {
		title = name + " · 会话"
	}
	kit.Dialog(c, &cw.autoConvsOpen, kit.DialogOptions{
		Title: title,
		Icon:  "clock",
		Width: 640,
	}, func() {
		mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
			if len(cw.autoConvs) == 0 {
				mgo.Column(c).FillWidth().Padding(u*4, 0).Gap(u * 1.5).AlignItems(mgo.Center).Children(func() {
					icons.DrawKubaiBadge(c, "clock", 44, 24, k.Accent, true, false)
					mgo.Text(c, "该任务还没有会话").TextColor(k.TextMuted)
				})
				return
			}
			mgo.Scroll(c).MaxHeight(400).Children(func() {
				mgo.Column(c).Gap(u).Children(func() {
					for _, conv := range cw.autoConvs {
						conv := conv
						open := mgo.Local(c.Root(), "autoconv:"+conv.ID, func() bool { return false })
						last := ""
						if n := len(conv.Messages); n > 0 {
							last = strings.TrimSpace(conv.Messages[n-1].Content)
						}
						mgo.Column(c).FillWidth().Gap(u).Children(func() {
							mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
								trig := mgo.ButtonBase(c).Key(conv.ID).Grow(1).Basis(0).MinWidth(0).
									Gap(u).AlignItems(mgo.Center).Justify(mgo.Start).
									Padding(u, u*2).Radius(mtheme.ControlRadius).
									Label(conv.Title)
								if trig.Hovered() {
									trig.Background(k.SurfaceHover)
								}
								trig.Children(func() {
									arrow := "chevron-right"
									if *open {
										arrow = "chevron-down"
									}
									mgo.Icon(c, icons.Must(arrow)).Size(14, 14).TextColor(k.TextMuted).Shrink(0)
									mgo.Icon(c, icons.Must("message-square")).Size(14, 14).TextColor(k.TextMuted).Shrink(0)
									mgo.Text(c, conv.Title).SingleLine().Grow(1).MinWidth(0).Ellipsis("…")
									switch conv.TaskStatus {
									case "failed":
										mgo.Icon(c, icons.Must("circle-x")).Size(14, 14).TextColor(k.Danger).Shrink(0)
										mgo.Text(c, "失败").FontSize(caption).TextColor(k.Danger).Shrink(0)
									case "success":
										mgo.Icon(c, icons.Must("circle-check")).Size(14, 14).TextColor(k.Success).Shrink(0)
										mgo.Text(c, "成功").FontSize(caption).TextColor(k.Success).Shrink(0)
									default:
										mgo.Icon(c, icons.Must("circle")).Size(14, 14).TextColor(k.TextMuted).Shrink(0)
										mgo.Text(c, "未运行").FontSize(caption).TextColor(k.TextMuted).Shrink(0)
									}
									mgo.Text(c, convLast(conv).Format("01-02 15:04")).FontSize(caption).TextColor(k.TextMuted).Shrink(0)
								})
								if trig.Clicked() && last != "" {
									*open = !*open
								}
								if kit.Button(c, "进入对话", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("message-square")}).Clicked() {
									cw.autoConvsOpen = false
									cw.openConversationByID(conv.ID)
								}
							})
							if *open && last != "" {
								mgo.Column(c).FillWidth().Padding(u*2, u*3).Gap(u).
									Radius(mtheme.ControlRadius).Background(k.Surface).
									Children(func() {
										color := k.Text
										if strings.HasPrefix(last, "⚠️") {
											color = k.Danger
										}
										mgo.Text(c, last).FontSize(caption).TextColor(color).
											Font(mtheme.MonoFont).MaxLines(6)
									})
							}
						})
					}
				})
			})
		})
	})
}

// autoTaskEditor is the create/edit page for one task.
func (cw *ChatWindow) autoTaskEditor(c *mgo.Context) {
	f := &cw.autoForm
	u := mcore.Density(c).Unit()
	title := "新建任务"
	if f.editingID != "" {
		title = "编辑任务"
	}
	mgo.Column(c).Fill().Padding(u * 4).Gap(u * 3).Children(func() {
		k := mcore.Tokens(c)
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u * 1.5).
			Padding(0, 0, u*2, 0).BorderWidth(0, 0, mtheme.BorderWidth, 0).BorderColor(k.Border).Children(func() {
			if kit.Button(c, "返回", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("chevron-left")}).Clicked() {
				cw.autoTaskEditorOpen = false
			}
			icons.DrawKubaiBadge(c, "clock", 30, 17, k.Accent, true, false)
			mgo.Text(c, title).
				FontSize(mcore.FontSize(c, mtheme.H2Size)).FontWeight(600).Grow(1)
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save")}).Clicked() {
				if cw.saveAutoTask() {
					cw.autoTaskEditorOpen = false
				}
			}
		})
		mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			mgo.Column(c).FillWidth().AlignItems(mgo.Center).Padding(0, 0, u*4, 0).Children(func() {
				mgo.Column(c).FillWidth().MaxWidth(760).Gap(u * 3).Children(func() {
					autoFormGroup(c, "基本信息", func() {
						formField(c, "名称", func() {
							kit.TextInput(c, &f.name, kit.TextInputOptions{Label: "名称", Placeholder: "任务名称"})
						})
						formField(c, "Agent", func() {
							agentOpts := []kit.SelectOption[string]{{Value: "", Label: chatAgentName}}
							for _, a := range cw.cfg.Agents {
								agentOpts = append(agentOpts, kit.SelectOption[string]{Value: "agent:" + a.Name, Label: a.Name})
							}
							for _, a := range cw.cfg.A2AAgents {
								if a.Disabled {
									continue
								}
								agentOpts = append(agentOpts, kit.SelectOption[string]{Value: "a2a:" + a.Name, Label: "A2A · " + a.Name})
							}
							kit.Select(c, &f.agent, agentOpts, kit.SelectOptions{Label: "Agent"})
						})
						formField(c, "提示词", func() {
							kit.TextArea(c, &f.prompt, kit.TextAreaOptions{Label: "提示词", Placeholder: "每次运行发送给 Agent 的内容", MinHeight: 120})
						})
						formField(c, "工作目录", func() {
							mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.End).Children(func() {
								in := kit.TextInput(c, &f.workspace, kit.TextInputOptions{Label: "工作目录", Placeholder: "留空使用 Agent 工作目录 / 当前目录"})
								in.Element.Grow(1)
								if kit.Button(c, "选择", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("folder")}).Clicked() {
									cw.pickDirectory("选择工作目录", func(path string) { f.workspace = path })
								}
							})
						})
					})
					mgo.Divider(c)
					autoFormGroup(c, "调度", func() {
						cw.autoScheduleForm(c, f)
					})
					mgo.Divider(c)
					autoFormGroup(c, "运行选项", func() {
						switchRow(c, &f.reuse, "复用会话", "在同一会话中继续，否则每次运行新建会话")
						switchRow(c, &f.enabled, "启用任务", "关闭后不再按计划自动运行")
					})
					mgo.Divider(c)
					autoFormGroup(c, "完成通知", func() { cw.taskNotificationForm(c, f) })
				})
			})
		})
	})
}

// autoScheduleForm edits the schedule fields on one row, each under its own
// label so the row reads without guessing which field is the kind and which
// the time.
func (cw *ChatWindow) autoScheduleForm(c *mgo.Context, f *autoForm) {
	u := mcore.Density(c).Unit()
	kinds := []kit.SelectOption[string]{{Value: "daily", Label: "每天"}, {Value: "weekly", Label: "每周"}, {Value: "monthly", Label: "每月"}, {Value: "manual", Label: "手动运行"}}
	for _, tr := range cw.pluginTriggerList() {
		kinds = append(kinds, kit.SelectOption[string]{
			Value: pluginTriggerValue(tr), Label: tr.Spec.Label + "（" + tr.PluginID + "）",
		})
	}
	mgo.Row(c).FillWidth().Gap(u * 2).AlignItems(mgo.Start).Wrap().Children(func() {
		formField(c, "频率", func() {
			kit.Select(c, &f.kind, kinds, kit.SelectOptions{Label: "频率"}).Element.Width(140)
		})
		if _, _, pluginTrigger := splitTriggerType(f.kind); pluginTrigger {
			cw.pluginTriggerFields(c, f)
			return
		}
		switch f.kind {
		case "manual":
			return
		case "weekly":
			opts := []kit.SelectOption[int]{
				{Value: 1, Label: "周一"}, {Value: 2, Label: "周二"}, {Value: 3, Label: "周三"}, {Value: 4, Label: "周四"},
				{Value: 5, Label: "周五"}, {Value: 6, Label: "周六"}, {Value: 0, Label: "周日"},
			}
			formField(c, "星期", func() {
				kit.Select(c, &f.weekday, opts, kit.SelectOptions{Label: "星期"}).Element.Width(140)
			})
		case "monthly":
			opts := make([]kit.SelectOption[int], 0, 31)
			for d := 1; d <= 31; d++ {
				opts = append(opts, kit.SelectOption[int]{Value: d, Label: fmt.Sprintf("%d 日", d)})
			}
			formField(c, "日期", func() {
				kit.Select(c, &f.day, opts, kit.SelectOptions{Label: "日期"}).Element.Width(140)
			})
		}
		formField(c, "时间", func() {
			kit.TimePicker(c, &f.tod, kit.TimePickerOptions{Label: "时间"}).Element.Width(190)
		})
	})
}

// formField stacks a field's label just above its control, so each control
// reads as its own field while the group stays compact.
func formField(c *mgo.Context, label string, control func()) {
	u := mcore.Density(c).Unit()
	mgo.Column(c).Gap(u).Children(func() {
		fieldLabel(c, label)
		control()
	})
}

// fieldLabel shows a field's name above its control; the controls themselves
// carry only an accessibility label, so this is what the eye reads.
func fieldLabel(c *mgo.Context, text string) {
	mgo.Text(c, text).
		FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
		TextColor(mcore.Tokens(c).TextMuted)
}

// switchRow shows a labeled switch, its name and hint at the start and the
// switch at the end, and reports a change.
func switchRow(c *mgo.Context, on *bool, label, hint string) bool {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	changed := false
	mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u * 2).Children(func() {
		mgo.Column(c).Grow(1).Gap(u / 2).Children(func() {
			mgo.Text(c, label)
			if hint != "" {
				mgo.Text(c, hint).FontSize(small).TextColor(k.TextMuted)
			}
		})
		changed = mgo.Switch(c, on).Label(label).Changed()
	})
	return changed
}

// autoFormGroup stacks a titled block of fields, separating the editor into
// readable sections.
func autoFormGroup(c *mgo.Context, title string, fields func()) {
	u := mcore.Density(c).Unit()
	mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
		mgo.Text(c, title).FontWeight(600)
		fields()
	})
}

func (cw *ChatWindow) clearAutoForm() {
	cw.autoForm = autoForm{
		kind: "daily", tod: kit.TimeOfDay{Hour: 9}, day: 1, enabled: true,
		triggerValues: map[string]string{},
	}
}

func (cw *ChatWindow) loadAutoForm(i int) {
	t := cw.cfg.AutoTasks[i]
	d := t.Schedule.Day
	if d < 1 {
		d = 1
	}
	kind := t.Schedule.Kind
	if kind == "" {
		kind = "daily"
	}
	values := map[string]string{}
	if _, _, pluginTrigger := splitTriggerType(t.Trigger.Type); pluginTrigger {
		kind = t.Trigger.Type
		for k, v := range t.Trigger.Values {
			values[k] = v
		}
	}
	cw.autoForm = autoForm{
		editingID: t.ID, name: t.Name, agent: t.Agent, prompt: t.Prompt, workspace: t.Workspace,
		kind: kind, triggerValues: values,
		tod:     kit.TimeOfDay{Hour: t.Schedule.Hour, Minute: t.Schedule.Minute},
		weekday: t.Schedule.Weekday, day: d, reuse: t.Reuse, enabled: t.Enabled,
		notifyChannel: t.NotifyChannel, notifyTarget: t.NotifyTarget,
	}
}

func (cw *ChatWindow) saveAutoTask() bool {
	f := &cw.autoForm
	if strings.TrimSpace(f.name) == "" {
		cw.fail("任务名称不能为空")
		return false
	}
	if f.notifyChannel != "" {
		if msg := cw.taskNotificationError(f.notifyChannel, f.notifyTarget); msg != "" {
			cw.fail(msg)
			return false
		}
	}
	kind := f.kind
	if kind == "" {
		kind = "daily"
	}
	d := f.day
	if d < 1 {
		d = 1
	}
	sched := config.Schedule{
		Kind: kind, Hour: f.tod.Hour, Minute: f.tod.Minute, Weekday: f.weekday, Day: d,
	}
	var trigger config.Trigger
	if _, _, pluginTrigger := splitTriggerType(f.kind); pluginTrigger {
		values := make(map[string]string, len(f.triggerValues))
		for k, v := range f.triggerValues {
			values[k] = v
		}
		trigger = config.Trigger{Type: f.kind, Values: values}
		sched = config.Schedule{}
	}
	def := config.AutoTask{
		Name: f.name, Agent: f.agent, Prompt: f.prompt, Workspace: f.workspace,
		Schedule: sched, Trigger: trigger, Reuse: f.reuse, Enabled: f.enabled,
	}
	if f.notifyChannel != "" {
		def.NotifyChannel, def.NotifyTarget = f.notifyChannel, strings.TrimSpace(f.notifyTarget)
	}
	oldTasks := cw.cfg.AutoTasks
	if f.editingID != "" {
		i := slices.IndexFunc(oldTasks, func(t config.AutoTask) bool { return t.ID == f.editingID })
		if i < 0 {
			cw.fail("任务已删除，请返回任务列表")
			return false
		}
		old := oldTasks[i]
		def.ID, def.ConvID = old.ID, old.ConvID
		def.LastRun, def.LastNote = old.LastRun, old.LastNote
		cw.cfg.AutoTasks = slices.Clone(oldTasks)
		cw.cfg.AutoTasks[i] = def
	} else {
		def.ID = cw.newID()
		cw.cfg.AutoTasks = append(cw.cfg.AutoTasks, def)
	}
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.cfg.AutoTasks = oldTasks
		cw.fail("保存任务失败：" + err.Error())
		return false
	}
	if f.editingID == "" {
		cw.autoFilter = taskFilter{}
	}
	cw.toast("已保存任务 "+def.Name, mcore.SeveritySuccess)
	return true
}

func (cw *ChatWindow) setAutoTaskEnabled(i int, enabled bool) {
	previous := cw.cfg.AutoTasks[i].Enabled
	cw.cfg.AutoTasks[i].Enabled = enabled
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.cfg.AutoTasks[i].Enabled = previous
		cw.toastErrorDetail("无法更改任务状态", err.Error())
	}
}

func (cw *ChatWindow) deleteAutoTask(i int) {
	if i < 0 || i >= len(cw.cfg.AutoTasks) {
		return
	}
	task := cw.cfg.AutoTasks[i]
	cw.askConfirm("删除任务", "确定删除「"+task.Name+"」？", func() {
		old := cw.cfg.AutoTasks
		idx := slices.IndexFunc(old, func(t config.AutoTask) bool { return t.ID == task.ID })
		if idx < 0 {
			return
		}
		if cw.autoRunning[task.ID] {
			cw.toast("请先停止正在运行的任务", mcore.SeverityWarning)
			return
		}
		cw.cfg.AutoTasks = slices.Delete(slices.Clone(old), idx, idx+1)
		if err := config.SaveConfig(cw.cfg); err != nil {
			cw.cfg.AutoTasks = old
			cw.toastErrorDetail("删除任务失败", err.Error())
			return
		}
		cw.toast("任务已删除", mcore.SeveritySuccess)
	})
}

// openConversation opens any conversation, including task ones, in chat.
func (cw *ChatWindow) openConversationByID(id string) {
	cw.selectConversation(id)
	cw.section = sectionChat
}

// scheduleText renders a schedule for display.
func scheduleText(s config.Schedule) string {
	hm := fmt.Sprintf("%02d:%02d", s.Hour, s.Minute)
	switch s.Kind {
	case "manual":
		return "手动运行"
	case "weekly":
		days := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
		d := ""
		if s.Weekday >= 0 && s.Weekday < len(days) {
			d = days[s.Weekday]
		}
		return "每周" + d + " " + hm
	case "monthly":
		return fmt.Sprintf("每月%d日 %s", s.Day, hm)
	default:
		return "每天 " + hm
	}
}

func agentLabel(agent string) string {
	if name, ok := strings.CutPrefix(agent, "agent:"); ok {
		return name
	}
	if name, ok := strings.CutPrefix(agent, "acp:"); ok {
		return "ACP · " + name
	}
	if name, ok := strings.CutPrefix(agent, "a2a:"); ok {
		return "A2A · " + name
	}
	if name, ok := strings.CutPrefix(agent, "agui:"); ok {
		return "AG-UI · " + name
	}
	return chatAgentName
}

func reuseLabel(reuse bool) string {
	if reuse {
		return "复用会话"
	}
	return "每次新建"
}

func taskNameOf(cw *ChatWindow, id string) string {
	for _, t := range cw.cfg.AutoTasks {
		if t.ID == id {
			return t.Name
		}
	}
	return ""
}

// nextRun is the first scheduled time strictly after from.
func nextRun(s config.Schedule, from time.Time) time.Time {
	h, m := s.Hour, s.Minute
	switch s.Kind {
	case "manual":
		return time.Time{}
	case "weekly":
		if s.Weekday < 0 || s.Weekday > 6 {
			return time.Time{}
		}
		t := time.Date(from.Year(), from.Month(), from.Day(), h, m, 0, 0, from.Location())
		for int(t.Weekday()) != s.Weekday || !t.After(from) {
			t = t.AddDate(0, 0, 1)
		}
		return t
	case "monthly":
		day := s.Day
		if day < 1 {
			day = 1
		}
		t := time.Date(from.Year(), from.Month(), day, h, m, 0, 0, from.Location())
		if !t.After(from) {
			t = time.Date(from.Year(), from.Month()+1, day, h, m, 0, 0, from.Location())
		}
		return t
	default:
		t := time.Date(from.Year(), from.Month(), from.Day(), h, m, 0, 0, from.Location())
		if !t.After(from) {
			t = t.AddDate(0, 0, 1)
		}
		return t
	}
}

// autoTaskLoop checks due tasks every 30 seconds.
func (cw *ChatWindow) autoTaskLoop() {
	previous := time.Now()
	ticker := time.NewTicker(30 * time.Second)
	for now := range ticker.C {
		cw.autoTaskTick(previous, now)
		previous = now
	}
}

func (cw *ChatWindow) autoTaskTick(previous, now time.Time) {
	// Evaluate potentially slow plugin triggers off the UI thread. Take the
	// snapshot and reserve each run on the same thread as manual starts.
	tasks := onMain(cw, func() []config.AutoTask {
		var tasks []config.AutoTask
		for _, t := range cw.cfg.AutoTasks {
			if t.Enabled && !cw.autoRunning[t.ID] {
				tasks = append(tasks, t)
			}
		}
		return tasks
	})
	for _, t := range tasks {
		from := t.LastRun
		if from.IsZero() {
			// nextRun is strictly after its argument. Starting at now would
			// skip the first scheduled run on every tick.
			from = previous
		}
		next, ok := cw.nextRunFor(t, from)
		if !ok || next.IsZero() || next.After(now) {
			continue
		}
		cw.postMain(func() {
			for i, current := range cw.cfg.AutoTasks {
				if current.ID == t.ID && current.Enabled && current.LastRun.Equal(t.LastRun) &&
					current.Schedule == t.Schedule && current.Trigger.Type == t.Trigger.Type &&
					maps.Equal(current.Trigger.Values, t.Trigger.Values) {
					cw.startAutoTask(i)
					return
				}
			}
		})
	}
}

// startAutoTask builds the client and runs one task off the main thread.
func (cw *ChatWindow) startAutoTask(i int) {
	if i < 0 || i >= len(cw.cfg.AutoTasks) {
		return
	}
	t := cw.cfg.AutoTasks[i]
	if cw.autoRunning[t.ID] {
		return
	}
	if cw.autoRunning == nil {
		cw.autoRunning = map[string]bool{}
	}
	if strings.HasPrefix(t.Agent, "a2a:") {
		cw.startAutoA2ATask(i)
		return
	}
	client, react, groupClient, groupReact, err := cw.taskClientWithEnvModel(t.Agent, t.Workspace, "", &builtinToolEnv{unattended: true}, nil)
	if err != nil {
		cw.failAutoTaskStart(t.ID, err.Error())
		return
	}
	conv, err := cw.ensureTaskConv(&cw.cfg.AutoTasks[i])
	if err != nil {
		cw.failAutoTaskStart(t.ID, err.Error())
		return
	}
	if !cw.retainLocalRun(conv.ID) {
		cw.failAutoTaskStart(t.ID, "会话正在运行")
		return
	}
	user := conv.NewHumanMessage(cw.newID(), t.Prompt, time.Now())
	user.Source = &models.MessageSource{
		Kind:   models.SourceAutoTask,
		Label:  "定时任务",
		Detail: strings.TrimSpace(t.Name),
	}
	conv.Messages = append(conv.Messages, user)
	cw.syncLocalRun(conv)
	msgs := buildMessages(conv, len(conv.Messages))
	if sys := cw.taskSystemPrompt(t.Agent); sys != "" {
		msgs = append([]llm.ChatMessage{{Role: "system", Content: sys}}, msgs...)
	}
	cw.markAutoRunning(t.ID, conv.ID)
	runCtx, cancelRun := context.WithCancel(context.Background())
	cw.setLocalRunStop(conv.ID, cancelRun)
	cw.emit("task.started", map[string]any{"taskId": t.ID, "name": t.Name, "agent": t.Agent})
	go func() {
		reply := ""
		reasoning := ""
		ctx := llm.WithToolResultHook(runCtx, cw.toolResultHook())
		resp, err := chatLocal(ctx, client, react, groupClient, groupReact, msgs, nil, nil)
		if resp != nil {
			reply = resp.Content
			reasoning = resp.Reasoning
		}
		if runCtx.Err() != nil {
			err = runCtx.Err()
		}
		cw.postMain(func() {
			cw.finishAutoTask(t, conv, reply, reasoning, err)
		})
	}()
}

// startAutoA2ATask runs a scheduled task against a remote A2A agent.
func (cw *ChatWindow) startAutoA2ATask(i int) {
	t := cw.cfg.AutoTasks[i]
	conn, ok := cw.findA2AConn(strings.TrimPrefix(t.Agent, "a2a:"))
	if !ok {
		cw.failAutoTaskStart(t.ID, "未找到 A2A 连接")
		return
	}
	conv, err := cw.ensureTaskConv(&cw.cfg.AutoTasks[i])
	if err != nil {
		cw.failAutoTaskStart(t.ID, err.Error())
		return
	}
	if !cw.retainLocalRun(conv.ID) {
		cw.failAutoTaskStart(t.ID, "会话正在运行")
		return
	}
	user := conv.NewHumanMessage(cw.newID(), t.Prompt, time.Now())
	user.Source = &models.MessageSource{
		Kind:   models.SourceAutoTask,
		Label:  "定时任务",
		Detail: strings.TrimSpace(t.Name),
	}
	conv.Messages = append(conv.Messages, user)
	setA2AConversationAgent(conv, t.Agent)
	cw.syncLocalRun(conv)
	cw.markAutoRunning(t.ID, conv.ID)
	runCtx, cancelRun := context.WithCancel(context.Background())
	cw.setLocalRunStop(conv.ID, cancelRun)
	cw.emit("task.started", map[string]any{"taskId": t.ID, "name": t.Name, "agent": t.Agent})
	go func() {
		var (
			res    *a2a.Result
			runErr error
		)
		cli, err := a2a.New(runCtx, conn)
		if err != nil {
			runErr = err
		} else {
			r, err := cli.Chat(runCtx, a2a.ChatRequest{
				Text:      t.Prompt,
				TaskID:    sdk.TaskID(conv.A2ATaskID),
				ContextID: conv.A2AContextID,
			}, nil)
			res, runErr = &r, err
		}
		if runCtx.Err() != nil {
			runErr = runCtx.Err()
		}
		cw.postMain(func() {
			reply := ""
			if res != nil {
				reply = res.Text
				applyA2AResult(conv, res)
			}
			if runErr == nil && strings.TrimSpace(reply) == "" {
				reply = "（Agent 没有文本输出）"
			}
			cw.finishAutoTask(t, conv, reply, "", runErr)
		})
	}()
}

func (cw *ChatWindow) markAutoRunning(taskID, convID string) {
	if cw.autoSessions == nil {
		cw.autoSessions = make(map[string]string)
	}
	cw.autoSessions[taskID] = convID
	cw.autoRunning[taskID] = true
	cw.invalidate()
}

func (cw *ChatWindow) failAutoTaskStart(id, reason string) {
	cw.toast("任务失败: "+reason, mcore.SeverityError)
	cw.recordTaskResult(id, false, "失败: "+reason)
}

func (cw *ChatWindow) finishAutoTask(t config.AutoTask, conv *models.Conversation, reply, reasoning string, runErr error) {
	note := "成功"
	conv.TaskStatus = "success"
	if runErr != nil {
		conv.TaskStatus = "failed"
		note = "失败: " + runErr.Error()
		detail := "⚠️ " + runErr.Error()
		if errors.Is(runErr, context.Canceled) {
			note, detail = "已停止", "（已停止）"
		}
		if strings.TrimSpace(reply) == "" {
			reply = detail
		} else {
			reply += "\n\n" + detail
		}
	}
	m := conv.NewAgentMessage(cw.newID(), t.Agent, authorNameOf(t.Agent), time.Now())
	m.Content, m.Reasoning = reply, reasoning
	conv.Messages = append(conv.Messages, m)
	_ = cw.convManager.SaveConversation(conv)
	cw.syncLocalRun(conv)
	cw.clearLocalRunStop(conv.ID)
	cw.releaseLocalRun(conv.ID)
	cw.reloadConvs()
	// Keep a channel delivery warning visible if the desktop notice uses
	// the same in-app toast slot.
	if cw.window != nil {
		cw.notifySessionComplete(conv, reply)
	}
	cw.recordTaskResult(t.ID, runErr == nil, note)
	cw.relayNotify(relay.Notification{Kind: "task_done", SessionID: conv.ID, Title: t.Name})
	payload := map[string]any{"taskId": t.ID, "name": t.Name, "ok": runErr == nil, "note": note}
	if runErr != nil {
		payload["error"] = runErr.Error()
	}
	cw.emit("task.finished", payload)
}

// ensureTaskConv returns the task's conversation, creating one when needed.
func (cw *ChatWindow) ensureTaskConv(task *config.AutoTask) (*models.Conversation, error) {
	if task.Reuse && task.ConvID != "" {
		if conv, err := cw.convManager.LoadConversation(task.ConvID); err == nil {
			conv.TaskID = task.ID
			return conv, nil
		}
	}
	provName, model, _, ws, _ := cw.taskAgentSpec(task.Agent)
	if task.Workspace != "" {
		ws = task.Workspace
	}
	if p, ok := cw.findProvider(provName); ok && model == "" {
		if ms := p.ModelsList(); len(ms) > 0 {
			model = ms[0]
		}
	}
	conv, err := cw.convManager.CreateConversation(task.Name, provName, model)
	if err != nil {
		return nil, err
	}
	conv.TaskID = task.ID
	conv.Agent = task.Agent
	conv.Workspace = ws
	if task.Reuse {
		task.ConvID = conv.ID
	}
	_ = cw.convManager.SaveConversation(conv)
	return conv, nil
}

// taskClient builds a client for an agent without touching the active state.
func (cw *ChatWindow) taskClient(agent, workspace string, conv ...*models.Conversation) (*llm.Client, *llm.ReactClient, *llm.GroupClient, *llm.GroupReactClient, error) {
	var c *models.Conversation
	if len(conv) > 0 {
		c = conv[0]
	}
	return cw.taskClientWithChannel(agent, workspace, nil, nil, c)
}

// taskClientFor builds a client with an optional model reference ("Provider::model"),
// so the quick panel's model selector can override the agent's first model.
func (cw *ChatWindow) taskClientFor(agent, workspace, modelRef string, conv ...*models.Conversation) (*llm.Client, *llm.ReactClient, *llm.GroupClient, *llm.GroupReactClient, error) {
	var c *models.Conversation
	if len(conv) > 0 {
		c = conv[0]
	}
	return cw.taskClientWithChannelModel(agent, workspace, modelRef, nil, nil, c)
}

func (cw *ChatWindow) taskClientWithChannel(agent, workspace string, ch *config.Channel, msgCtx *channelMsgContext, conv *models.Conversation, extra ...tool.BaseTool) (*llm.Client, *llm.ReactClient, *llm.GroupClient, *llm.GroupReactClient, error) {
	return cw.taskClientWithChannelModel(agent, workspace, "", ch, msgCtx, conv, extra...)
}

func (cw *ChatWindow) taskClientWithChannelModel(agent, workspace, modelRef string, ch *config.Channel, msgCtx *channelMsgContext, conv *models.Conversation, extra ...tool.BaseTool) (*llm.Client, *llm.ReactClient, *llm.GroupClient, *llm.GroupReactClient, error) {
	var env *builtinToolEnv
	if ch != nil {
		env = &builtinToolEnv{channel: ch, msgCtx: msgCtx}
	}
	return cw.taskClientWithEnvModel(agent, workspace, modelRef, env, conv, extra...)
}

// taskClientWithEnvModel builds the client a headless turn runs with. env
// carries the channel a message arrived on, the browser's ask callback, or a
// per-session tool override; nil means the plain agent/global configuration.
func (cw *ChatWindow) taskClientWithEnvModel(agent, workspace, modelRef string, env *builtinToolEnv, conv *models.Conversation, extra ...tool.BaseTool) (*llm.Client, *llm.ReactClient, *llm.GroupClient, *llm.GroupReactClient, error) {
	if models.OwnRuntime(agent) {
		return nil, nil, nil, nil, fmt.Errorf("不能用本地模型执行 %s", agent)
	}
	provName, model, sys, ws, toolIDs := cw.taskAgentSpec(agent)
	if env != nil && env.tools != nil {
		toolIDs = env.tools
	}
	if ref := strings.TrimSpace(modelRef); ref != "" {
		if p, m := splitModelRef(ref); p != "" {
			provName, model = p, m
		} else if m != "" {
			model = m
		}
	}
	root := workspace
	// Interactive sessions keep an empty project selection, even while the
	// desktop is displaying a different conversation.
	if root == "" && (conv == nil || conv.TaskID != "" || conv.RoomID != "" || (env != nil && env.channel != nil)) {
		root = ws
		if root == "" {
			root = cw.fileRoot()
		}
	}
	if g, ok := cw.cfg.FindProviderGroup(provName); ok {
		if model == "" {
			if ms := g.ModelsList(); len(ms) > 0 {
				model = ms[0]
			}
		}
		einoTools := cw.buildEinoToolsEnv(toolIDs, root, conv, env)
		if env != nil && env.channel != nil {
			einoTools = combineTools(einoTools, cw.buildChannelTools(env.channel, env.msgCtx))
		}
		einoTools = combineTools(einoTools, extra)
		if len(einoTools) > 0 {
			rc, err := llm.NewGroupReactClient(g, cw.cfg.Providers, einoTools, &llm.ReactAgentConfig{MaxStep: cw.cfg.EffectiveReactAgentMaxStep(), SystemPrompt: sys}, cw.middlewares()...)
			if err == nil {
				return nil, nil, nil, rc, nil
			}
			log.Printf("[channel-agent] NewGroupReactClient failed: %v", err)
		}
		gc, err := llm.NewGroupClient(g, cw.cfg.Providers, cw.middlewares()...)
		return nil, nil, gc, nil, err
	}
	p, ok := cw.findProvider(provName)
	if !ok {
		p, ok = cw.firstEnabled()
	}
	if !ok {
		if g, ok := cw.firstGroup(); ok {
			gc, err := llm.NewGroupClient(g, cw.cfg.Providers, cw.middlewares()...)
			return nil, nil, gc, nil, err
		}
		return nil, nil, nil, nil, fmt.Errorf("尚未配置模型")
	}
	if model == "" {
		if ms := p.ModelsList(); len(ms) > 0 {
			model = ms[0]
		}
	}
	p.Model = model
	einoTools := cw.buildEinoToolsEnv(toolIDs, root, conv, env)
	if env != nil && env.channel != nil {
		einoTools = combineTools(einoTools, cw.buildChannelTools(env.channel, env.msgCtx))
	}
	einoTools = combineTools(einoTools, extra)
	if len(einoTools) > 0 {
		rc, err := llm.NewReactClientWithEinoTools(p, einoTools, &llm.ReactAgentConfig{MaxStep: cw.cfg.EffectiveReactAgentMaxStep(), SystemPrompt: sys}, cw.middlewares()...)
		if err != nil {
			log.Printf("[channel-agent] NewReactClientWithEinoTools failed: %v (tools=%d)", err, len(einoTools))
		} else {
			return nil, rc, nil, nil, nil
		}
	}
	c, err := llm.NewClient(p, cw.middlewares()...)
	return c, nil, nil, nil, err
}

// taskSystemPrompt returns the system prompt an agent runs with, including
// the Skill bodies it may use. Interactive chats add the same bodies through
// chatMessages; background tasks had been missing them.
func (cw *ChatWindow) taskSystemPrompt(agent string) string {
	_, _, sys, _, _ := cw.taskAgentSpec(agent)
	if skills := cw.agentSkillPrompt(agent); skills != "" {
		if sys != "" {
			sys += "\n\n"
		}
		sys += skills
	}
	return sys
}

// taskAgentSpec resolves an agent's provider, model, prompt, workspace and tools.
func (cw *ChatWindow) taskAgentSpec(agent string) (provider, model, systemPrompt, workspace string, toolIDs []string) {
	if strings.HasPrefix(agent, "a2a:") {
		return
	}
	if name, ok := strings.CutPrefix(agent, "agent:"); ok {
		for _, a := range cw.cfg.Agents {
			if a.Name != name {
				continue
			}
			if len(a.Models) > 0 {
				provider, model = splitModelRef(a.Models[0])
			}
			systemPrompt = a.SystemPrompt
			workspace = a.Workspace
			for _, t := range a.BuiltinTools {
				if builtinEnabled(cw.cfg, t) {
					toolIDs = append(toolIDs, "builtin:"+t)
				}
			}
			for _, s := range a.MCPServers {
				if mcpEnabled(cw.cfg, s) {
					toolIDs = append(toolIDs, "mcp:"+s)
				}
			}
			return
		}
	}
	provider = cw.cfg.Chat.Provider
	model = cw.cfg.Chat.Model
	for _, t := range cw.cfg.BuiltinTools {
		if t.Enabled {
			toolIDs = append(toolIDs, "builtin:"+t.Name)
		}
	}
	for _, s := range cw.cfg.MCPServers {
		if s.Enabled {
			toolIDs = append(toolIDs, "mcp:"+s.Name)
		}
	}
	return
}

func builtinEnabled(cfg *config.Config, name string) bool {
	for _, t := range cfg.BuiltinTools {
		if t.Name == name {
			return t.Enabled
		}
	}
	return false
}

func mcpEnabled(cfg *config.Config, name string) bool {
	for _, s := range cfg.MCPServers {
		if s.Name == name {
			return s.Enabled
		}
	}
	return false
}

// pluginTriggerList lists the trigger types plugins contribute.
func (cw *ChatWindow) pluginTriggerList() []plugin.TriggerContribution {
	if cw.plugins == nil {
		return nil
	}
	return cw.plugins.Triggers()
}

// pluginTriggerValue is the select value of one plugin trigger.
func pluginTriggerValue(tr plugin.TriggerContribution) string {
	return "plugin:" + tr.ID
}

// splitTriggerType splits "plugin:<id>:<type>" into its parts.
func splitTriggerType(v string) (pluginID, typ string, ok bool) {
	rest, ok := strings.CutPrefix(v, "plugin:")
	if !ok {
		return "", "", false
	}
	i := strings.Index(rest, ":")
	if i <= 0 || i == len(rest)-1 {
		return "", "", false
	}
	return rest[:i], rest[i+1:], true
}

// scheduleTextFor renders either a built-in schedule or a plugin trigger.
func (cw *ChatWindow) scheduleTextFor(t config.AutoTask) string {
	pid, typ, ok := splitTriggerType(t.Trigger.Type)
	if !ok {
		return scheduleText(t.Schedule)
	}
	for _, tr := range cw.pluginTriggerList() {
		if tr.PluginID == pid && tr.Spec.Type == typ {
			return tr.Spec.Label + "（插件）"
		}
	}
	return "插件触发器 " + typ
}

// nextRunFor asks a plugin trigger, or the built-in schedule, when the task
// should run next. A plugin error pauses the task instead of running it.
func (cw *ChatWindow) nextRunFor(t config.AutoTask, from time.Time) (time.Time, bool) {
	pid, typ, ok := splitTriggerType(t.Trigger.Type)
	if !ok {
		return nextRun(t.Schedule, from), true
	}
	if cw.plugins == nil {
		return time.Time{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	next, err := cw.plugins.EvaluateTrigger(ctx, pid, typ, t.Trigger.Values, t.LastRun, from)
	if err != nil {
		return time.Time{}, false
	}
	return next, true
}

// pluginTriggerFields renders the fields a plugin trigger declares.
func (cw *ChatWindow) pluginTriggerFields(c *mgo.Context, f *autoForm) {
	pid, typ, ok := splitTriggerType(f.kind)
	if !ok {
		return
	}
	var spec plugin.TriggerContribution
	found := false
	for _, tr := range cw.pluginTriggerList() {
		if tr.PluginID == pid && tr.Spec.Type == typ {
			spec, found = tr, true
			break
		}
	}
	if !found {
		mgo.Text(c, "该触发器已不可用（插件未启用）").TextColor(mcore.Tokens(c).Warning)
		return
	}
	if f.triggerValues == nil {
		f.triggerValues = map[string]string{}
	}
	u := mcore.Density(c).Unit()
	mgo.Row(c).FillWidth().Gap(u * 2).AlignItems(mgo.Start).Wrap().Children(func() {
		for _, field := range spec.Spec.Fields {
			field := field
			key := field.Key
			formField(c, field.Label, func() {
				v := f.triggerValues[key]
				if v == "" {
					v = field.Default
				}
				switch field.Type {
				case "bool":
					on := strings.EqualFold(v, "true")
					switchRow(c, &on, field.Label, field.Placeholder)
					f.triggerValues[key] = strconv.FormatBool(on)
				case "select":
					if len(field.Options) == 0 {
						kit.TextInput(c, &v, kit.TextInputOptions{Label: field.Label, Placeholder: field.Placeholder})
						f.triggerValues[key] = v
						break
					}
					opts := make([]kit.SelectOption[string], 0, len(field.Options))
					for _, o := range field.Options {
						opts = append(opts, kit.SelectOption[string]{Value: o, Label: o})
					}
					kit.Select(c, &v, opts, kit.SelectOptions{Label: field.Label}).Element.Width(160)
					f.triggerValues[key] = v
				default:
					kit.TextInput(c, &v, kit.TextInputOptions{Label: field.Label, Placeholder: field.Placeholder})
					f.triggerValues[key] = v
				}
			})
		}
	})
}
