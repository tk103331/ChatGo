package ui

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

type approvalRuleEditorState struct {
	open        bool
	editing     int // -1 for creating a new rule
	tool        string
	argsPattern string
	decisionIdx int // 0=allow, 1=ask, 2=deny
	sampleArgs  string
}

var approvalRuleDecisions = []string{"allow", "ask", "deny"}

func approvalDecisionIndex(d string) int {
	switch strings.ToLower(strings.TrimSpace(d)) {
	case "allow":
		return 0
	case "deny":
		return 2
	default:
		return 1
	}
}

func approvalDecisionLabel(d string) string {
	switch strings.ToLower(strings.TrimSpace(d)) {
	case "allow":
		return "允许"
	case "deny":
		return "拒绝"
	default:
		return "询问"
	}
}

// toolApprovalSection configures when tool calls ask for approval, manages
// always-allowed tools, and provides a full visual editor for parameter rules.
func (cw *ChatWindow) toolApprovalSection(c *mgo.Context) {
	if cw.cfg == nil {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	ed := mgo.Local(c.Root(), "tools:approval:rule-editor", func() approvalRuleEditorState {
		return approvalRuleEditorState{editing: -1, decisionIdx: 1}
	})

	settingsGroup(c, "tools:approval", "工具审批",
		"决定哪些工具调用需要你确认。关闭后所有工具直接执行；危险工具模式覆盖命令行、文件写入、插件与 MCP 工具。",
		func() {
			modes := []string{"off", "dangerous", "all"}
			idx := 1
			switch cw.cfg.ToolApprovalMode() {
			case "off":
				idx = 0
			case "all":
				idx = 2
			}
			if kit.SegmentedControl(c, &idx, []kit.Segment{
				{Label: "关闭"}, {Label: "危险工具"}, {Label: "全部询问"},
			}, kit.SegmentedControlOptions{Label: "工具审批模式", Equal: true}).Changed() {
				cw.cfg.ToolApproval = modes[idx]
				sound.Play(sound.Select)
				_ = config.SaveConfig(cw.cfg)
				cw.toast("工具审批模式已保存", mcore.SeveritySuccess)
			}

			if len(cw.cfg.ApprovedTools) > 0 {
				mgo.Column(c).FillWidth().Gap(u).Children(func() {
					mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
						mgo.Text(c, fmt.Sprintf("始终允许（%d）", len(cw.cfg.ApprovedTools))).
							FontWeight(600).FontSize(small).Grow(1)
						if kit.Button(c, "清除授权", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("trash")}).Clicked() {
							cw.askConfirm("清除工具授权", "确定清除所有「始终允许」的工具？之后这些工具会重新询问。", func() {
								cw.cfg.ApprovedTools = nil
								_ = config.SaveConfig(cw.cfg)
								cw.toast("已清除工具授权", mcore.SeveritySuccess)
								cw.invalidate()
							})
						}
					})
					mgo.Row(c).FillWidth().Gap(u).Wrap().AlignItems(mgo.Center).Children(func() {
						for i, name := range append([]string(nil), cw.cfg.ApprovedTools...) {
							i, name := i, name
							chip := mgo.Row(c).Key("approved-tool:"+name).AlignItems(mgo.Center).Gap(u / 2).
								Padding(u/2, u*1.5).Radius(999).
								Background(k.Background).Border(mtheme.BorderWidth, k.Border)
							chip.Children(func() {
								icons.DrawKubai(c, "circle-check", 12, k.Success, true, false).Shrink(0)
								mgo.Text(c, name).Font(mtheme.MonoFont).FontSize(small).SingleLine()
								rm := mgo.ButtonBase(c).Size(16, 16).Center().Radius(8).
									Label("移除授权 " + name).Tooltip("移除「" + name + "」的始终允许授权").
									Cursor(mgo.CursorPointer)
								if rm.Hovered() {
									rm.Background(k.SurfaceHover)
								}
								rm.Children(func() {
									mgo.Icon(c, icons.Must("x")).Size(11, 11).TextColor(k.TextMuted)
								})
								if rm.Clicked() {
									cw.cfg.ApprovedTools = append(cw.cfg.ApprovedTools[:i], cw.cfg.ApprovedTools[i+1:]...)
									_ = config.SaveConfig(cw.cfg)
									cw.toast("已移除 "+name+" 授权", mcore.SeveritySuccess)
									cw.invalidate()
								}
							})
						}
					})
				})
			}

			mgo.Box(c).FillWidth().Height(1).Background(k.Border.Alpha(0.75))

			mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
				mgo.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					title := "参数审批规则"
					if n := len(cw.cfg.ApprovalRules); n > 0 {
						title = fmt.Sprintf("参数审批规则（%d）", n)
					}
					mgo.Text(c, title).FontWeight(600).FontSize(small)
					mgo.Text(c, "按从上到下顺序匹配工具与参数正则，命中后优先于默认审批模式生效。").
						FontSize(small).TextColor(k.TextMuted)
				})
				if kit.Button(c, "新增规则", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() {
					*ed = approvalRuleEditorState{
						open:        true,
						editing:     -1,
						tool:        "commandline",
						decisionIdx: 0,
					}
					sound.Play(sound.Open)
				}
			})

			if len(cw.cfg.ApprovalRules) == 0 {
				mgo.Row(c).FillWidth().Padding(u*2, u*2.5).Gap(u * 1.5).AlignItems(mgo.Center).
					Radius(mtheme.ControlRadius).Background(k.Background).
					Border(mtheme.BorderWidth, k.Border).Children(func() {
					icons.DrawKubai(c, "shield", 16, k.TextMuted, false, false).Shrink(0)
					mgo.Text(c, "暂无参数审批规则，点击「新增规则」可放行常用命令或拦截危险参数。").
						FontSize(small).TextColor(k.TextMuted).Grow(1).MinWidth(0)
				})
			} else {
				mgo.Column(c).FillWidth().Gap(u).Children(func() {
					for i, rule := range append([]config.ApprovalRule(nil), cw.cfg.ApprovalRules...) {
						i, rule := i, rule
						cw.approvalRuleRow(c, i, len(cw.cfg.ApprovalRules), rule, ed)
					}
				})
			}
		})

	cw.approvalRuleDialog(c, ed)
}

func (cw *ChatWindow) approvalRuleRow(c *mgo.Context, i, total int, rule config.ApprovalRule, ed *approvalRuleEditorState) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)

	tone := k.Warning
	switch strings.ToLower(strings.TrimSpace(rule.Decision)) {
	case "allow":
		tone = k.Success
	case "deny":
		tone = k.Danger
	}
	toolLabel := strings.TrimSpace(rule.Tool)
	if toolLabel == "" || toolLabel == "*" {
		toolLabel = "* 全部工具"
	}

	mgo.Row(c).Key(fmt.Sprintf("approval-rule:%d:%s:%s", i, rule.Tool, rule.Decision)).
		FillWidth().Padding(u*1.5, u*2).Gap(u * 1.5).AlignItems(mgo.Center).
		Radius(mtheme.ControlRadius).Background(k.Background).
		Border(mtheme.BorderWidth, k.Border).Children(func() {
		mgo.Text(c, fmt.Sprintf("#%d", i+1)).FontSize(small).TextColor(k.TextMuted).FontFeatures("tnum").Shrink(0)
		uiToneTag(c, approvalDecisionLabel(rule.Decision), tone)
		mgo.Text(c, toolLabel).Font(mtheme.MonoFont).FontSize(small).FontWeight(500).Shrink(0)
		if pat := strings.TrimSpace(rule.ArgsPattern); pat != "" {
			mgo.Text(c, "/"+pat+"/").Font(mtheme.MonoFont).FontSize(small).TextColor(k.TextMuted).
				Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip("参数正则：" + pat)
		} else {
			mgo.Text(c, "全部参数").FontSize(small).TextColor(k.TextMuted).Grow(1).MinWidth(0).SingleLine()
		}
		if mcore.IconAction(c, icons.Must("arrow-up"), "上移规则").Tooltip("上移优先级").Disabled(i == 0).Clicked() {
			cw.cfg.ApprovalRules[i-1], cw.cfg.ApprovalRules[i] = cw.cfg.ApprovalRules[i], cw.cfg.ApprovalRules[i-1]
			_ = config.SaveConfig(cw.cfg)
			cw.invalidate()
		}
		if mcore.IconAction(c, icons.Must("arrow-down"), "下移规则").Tooltip("下移优先级").Disabled(i >= total-1).Clicked() {
			cw.cfg.ApprovalRules[i+1], cw.cfg.ApprovalRules[i] = cw.cfg.ApprovalRules[i], cw.cfg.ApprovalRules[i+1]
			_ = config.SaveConfig(cw.cfg)
			cw.invalidate()
		}
		if mcore.IconAction(c, icons.Must("pencil"), "编辑规则").Tooltip("编辑规则").Clicked() {
			*ed = approvalRuleEditorState{
				open:        true,
				editing:     i,
				tool:        rule.Tool,
				argsPattern: rule.ArgsPattern,
				decisionIdx: approvalDecisionIndex(rule.Decision),
			}
			sound.Play(sound.Open)
		}
		if mcore.IconAction(c, icons.Must("trash"), "删除规则").Tooltip("删除规则").Clicked() {
			cw.cfg.ApprovalRules = append(cw.cfg.ApprovalRules[:i], cw.cfg.ApprovalRules[i+1:]...)
			_ = config.SaveConfig(cw.cfg)
			cw.toast("已删除审批规则", mcore.SeveritySuccess)
			cw.invalidate()
		}
	})
}

func (cw *ChatWindow) approvalRuleDialog(c *mgo.Context, ed *approvalRuleEditorState) {
	if !ed.open {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)

	title := "新增审批规则"
	if ed.editing >= 0 {
		title = "编辑审批规则"
	}

	var re *regexp.Regexp
	var regexErr error
	if pat := strings.TrimSpace(ed.argsPattern); pat != "" {
		re, regexErr = regexp.Compile(pat)
	}
	canSave := regexErr == nil

	kit.Dialog(c, &ed.open, kit.DialogOptions{
		Title: title,
		Icon:  "shield",
		Width: 540,
		Actions: func() {
			if kit.Button(c, "取消", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				ed.open = false
			}
			if kit.Button(c, "保存规则", kit.ButtonOptions{
				Variant:  kit.Primary,
				Icon:     icons.Must("save"),
				Disabled: !canSave,
			}).Clicked() && canSave {
				toolName := strings.TrimSpace(ed.tool)
				if toolName == "" {
					toolName = "*"
				}
				rule := config.ApprovalRule{
					Tool:        toolName,
					ArgsPattern: strings.TrimSpace(ed.argsPattern),
					Decision:    approvalRuleDecisions[ed.decisionIdx],
				}
				if ed.editing >= 0 && ed.editing < len(cw.cfg.ApprovalRules) {
					cw.cfg.ApprovalRules[ed.editing] = rule
				} else {
					cw.cfg.ApprovalRules = append(cw.cfg.ApprovalRules, rule)
				}
				_ = config.SaveConfig(cw.cfg)
				sound.Play(sound.Select)
				ed.open = false
				cw.toast("审批规则已保存", mcore.SeveritySuccess)
				cw.invalidate()
			}
		},
	}, func() {
		mgo.Column(c).FillWidth().Gap(u * 2.5).Children(func() {
			if ed.editing < 0 {
				mgo.Column(c).FillWidth().Gap(u).Children(func() {
					mgo.Text(c, "常用模板").FontSize(small).TextColor(k.TextMuted)
					presets := []struct {
						label, tool, pat string
						dec              int
					}{
						{"放行 git 只读命令", "commandline", `git (status|diff|log|branch)`, 0},
						{"拦截 rm -rf", "commandline", `rm\s+-[a-zA-Z]*r[a-zA-Z]*f`, 2},
						{"写入文件必询问", "filesystem", `"action"\s*:\s*"write"`, 1},
					}
					mgo.Row(c).FillWidth().Wrap().Gap(u).Children(func() {
						for _, p := range presets {
							p := p
							if kit.Button(c, p.label, kit.ButtonOptions{Variant: kit.Outline}).Clicked() {
								ed.tool = p.tool
								ed.argsPattern = p.pat
								ed.decisionIdx = p.dec
								sound.Play(sound.Select)
							}
						}
					})
				})
			}

			mgo.Column(c).FillWidth().Gap(u).Children(func() {
				kit.TextInput(c, &ed.tool, kit.TextInputOptions{
					Label:       "工具名称",
					Placeholder: "*（匹配全部工具）或具体工具名，如 commandline",
				})
				mgo.Row(c).FillWidth().Wrap().Gap(u).AlignItems(mgo.Center).Children(func() {
					mgo.Text(c, "快捷填入：").FontSize(small).TextColor(k.TextMuted)
					for _, name := range cw.approvalToolSuggestions() {
						name := name
						lbl := name
						if name == "*" {
							lbl = "* 全部"
						}
						active := strings.EqualFold(strings.TrimSpace(ed.tool), name)
						chip := mgo.ButtonBase(c.Key("approval-tool-suggest:"+name)).
							Padding(u*0.4, u*1.5).Radius(999).Label(lbl).
							Cursor(mgo.CursorPointer)
						if active {
							chip.Background(k.Selection).Border(mtheme.BorderWidth, k.Accent)
						} else if chip.Hovered() {
							chip.Background(k.SurfaceHover).Border(mtheme.BorderWidth, k.Border.Mix(k.Accent, 0.4))
						} else {
							chip.Background(k.Surface).Border(mtheme.BorderWidth, k.Border)
						}
						chip.Children(func() {
							t := mgo.Text(c, lbl).Font(mtheme.MonoFont).FontSize(small - 0.5).SingleLine()
							if active {
								t.TextColor(k.Accent).FontWeight(600)
							} else {
								t.TextColor(k.TextMuted)
							}
						})
						if chip.Clicked() {
							ed.tool = name
							sound.Play(sound.Select)
						}
					}
				})
			})

			mgo.Column(c).FillWidth().Gap(u).Children(func() {
				kit.TextInput(c, &ed.argsPattern, kit.TextInputOptions{
					Label:       "参数正则（可选）",
					Placeholder: "留空匹配全部参数；对工具调用的 JSON 参数执行正则匹配",
				})
				if regexErr != nil {
					inlineBanner(c, mcore.SeverityError, "正则表达式无效："+regexErr.Error())
				}
			})

			mgo.Column(c).FillWidth().Gap(u).Children(func() {
				mgo.Text(c, "审批动作").FontSize(small).TextColor(k.TextMuted)
				kit.SegmentedControl(c, &ed.decisionIdx, []kit.Segment{
					{Label: "允许（allow）"},
					{Label: "询问（ask）"},
					{Label: "拒绝（deny）"},
				}, kit.SegmentedControlOptions{Label: "审批动作", Equal: true})
			})

			mgo.Column(c).FillWidth().Gap(u).Padding(u*1.5, u*2).
				Radius(mtheme.ControlRadius).Background(k.Surface).
				Border(mtheme.BorderWidth, k.Border).Children(func() {
				kit.TextInput(c, &ed.sampleArgs, kit.TextInputOptions{
					Label:       "测试参数匹配（可选）",
					Placeholder: `输入示例 JSON 参数，例如 {"command":"git status"}`,
				})
				if sample := strings.TrimSpace(ed.sampleArgs); sample != "" && regexErr == nil {
					matched := re == nil || re.MatchString(sample)
					if matched {
						dec := approvalDecisionLabel(approvalRuleDecisions[ed.decisionIdx])
						inlineBanner(c, mcore.SeveritySuccess, "匹配成功 → 命中此规则并将执行「"+dec+"」")
					} else {
						inlineBanner(c, mcore.SeverityInfo, "未匹配该示例参数，将继续尝试下一条规则")
					}
				}
			})
		})
	})
}

func (cw *ChatWindow) approvalToolSuggestions() []string {
	out := []string{"*", "commandline", "filesystem", "computeruse", "httprequest", "webview", "voice"}
	seen := map[string]bool{}
	for _, s := range out {
		seen[strings.ToLower(s)] = true
	}
	if cw.cfg != nil {
		for _, bt := range cw.cfg.BuiltinTools {
			name := strings.TrimSpace(bt.Name)
			if name == "" {
				name = strings.TrimSpace(bt.Type)
			}
			if name != "" && !seen[strings.ToLower(name)] {
				seen[strings.ToLower(name)] = true
				out = append(out, name)
			}
		}
		for _, name := range cw.cfg.ApprovedTools {
			if name != "" && !seen[strings.ToLower(name)] {
				seen[strings.ToLower(name)] = true
				out = append(out, name)
			}
		}
	}
	return out
}
