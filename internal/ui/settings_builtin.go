package ui

import (
	"fmt"

	"chatgo/internal/config"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

func (cw *ChatWindow) builtinTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	settingsScroll(c, func() {
		settingsHeader(c, "工具", "", nil)
		cw.toolApprovalSection(c)
		settingsGroup(c, "tools:skills", "技能", "控制 Skill 的上下文注入方式。", func() {
			autoSkills := cw.cfg.AutoSelectSkills()
			if kit.SwitchRow(c, &autoSkills, "自动选择相关 Skill", kit.SwitchRowOptions{
				Hint: "默认只向模型注入 Skill 目录，按当前任务只加载相关 Skill 正文；关闭后会把所有启用的 Skill 全文注入上下文。",
			}).Changed() {
				cw.cfg.SkillAutoSelect = &autoSkills
				_ = config.SaveConfig(cw.cfg)
				cw.toast("Skill 设置已保存", mcore.SeveritySuccess)
			}
		})
		settingsGroup(c, "tools:maxstep", "执行步数上限", "控制单轮对话中 Agent 连续调用工具的最大步数（每轮工具调用约消耗 2 步）；复杂任务若提示超出步数，可在此调高。", func() {
			maxStep := cw.cfg.EffectiveReactAgentMaxStep()
			stepOpts := []kit.SelectOption[int]{
				{Value: 40, Label: "40 步（约 19 轮工具调用）"},
				{Value: 80, Label: "80 步（约 39 轮工具调用）"},
				{Value: 120, Label: "120 步（约 59 轮工具调用，默认）"},
				{Value: 200, Label: "200 步（约 99 轮工具调用）"},
				{Value: 400, Label: "400 步（约 199 轮工具调用）"},
				{Value: 600, Label: "600 步（约 299 轮工具调用）"},
			}
			if !hasIntOption(stepOpts, maxStep) {
				stepOpts = append(stepOpts, kit.SelectOption[int]{
					Value: maxStep,
					Label: fmt.Sprintf("%d 步（当前配置）", maxStep),
				})
			}
			if r := kit.Select(c, &maxStep, stepOpts, kit.SelectOptions{Label: "单轮最大执行步数", Placeholder: "选择步数上限"}); r.Changed() {
				cw.cfg.ReactAgentMaxStep = maxStep
				_ = config.SaveConfig(cw.cfg)
				cw.clientDirty.Store(true)
				cw.toast(fmt.Sprintf("已将最大执行步数调整为 %d 步", maxStep), mcore.SeveritySuccess)
			}
		})
		settingsFormLabel(c, "内置工具")
		if len(cw.cfg.BuiltinTools) == 0 {
			mgo.Text(c, "暂无工具").TextColor(k.TextMuted).
				FontSize(mcore.FontSize(c, mtheme.CaptionSize))
		}
		for i := range cw.cfg.BuiltinTools {
			// Plugin tools are managed on the plugin page, not here.
			if cw.cfg.BuiltinTools[i].Type == "plugin" {
				continue
			}
			cw.builtinCard(c, i)
		}
	})
}

func (cw *ChatWindow) builtinCard(c *mgo.Context, i int) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	t := cw.cfg.BuiltinTools[i]
	expanded := cw.settings.builtin.editing == i
	expandableCard(c, fmt.Sprintf("builtin:%d", i), expanded, func() {
		mgo.Row(c).FillWidth().Justify(mgo.SpaceBetween).AlignItems(mgo.Center).Wrap().Gap(u).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				icons.DrawKubai(c, "tools", 19, k.Accent, t.Enabled, expanded).Shrink(0)
				mgo.Text(c, config.GetBuiltinToolDisplayName(t.Type)).FontWeight(600).Shrink(0)
				mgo.Text(c, t.Type).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
			})
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				en := t.Enabled
				if mgo.Switch(c, &en).Changed() {
					cw.cfg.BuiltinTools[i].Enabled = en
					cw.settings.builtin.enabled = en
					_ = config.SaveConfig(cw.cfg)
					cw.clientDirty.Store(true)
				}
				if expandToggle(c, expanded).Clicked() {
					if expanded {
						cw.settings.builtin = builtinForm{editing: -1}
					} else {
						cw.loadBuiltinForm(i)
					}
				}
			})
		})
		if expanded {
			mgo.Box(c).FillWidth().Height(1).Background(k.Border)
			cw.builtinFormFields(c)
		}
	})
}

func (cw *ChatWindow) builtinFormFields(c *mgo.Context) {
	f := &cw.settings.builtin
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	if f.editing < 0 || f.editing >= len(cw.cfg.BuiltinTools) {
		return
	}
	tool := cw.cfg.BuiltinTools[f.editing]
	mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
		mgo.Text(c, config.GetBuiltinToolDescription(tool.Type)).TextColor(k.TextMuted).
			FontSize(mcore.FontSize(c, mtheme.CaptionSize))
		required := config.GetRequiredConfigFields(tool.Type)
		for _, field := range config.GetBuiltinToolConfigFields(tool.Type) {
			label := field
			for _, r := range required {
				if r == field {
					label = field + " *"
				}
			}
			v := f.config[field]
			kit.TextInput(c, &v, kit.TextInputOptions{Label: label, Placeholder: field})
			f.config[field] = v
		}
		if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save")}).Clicked() {
			cw.saveBuiltin()
		}
	})
}

func (cw *ChatWindow) loadBuiltinForm(i int) {
	t := cw.cfg.BuiltinTools[i]
	cfgMap := map[string]string{}
	for k, v := range t.Config {
		cfgMap[k] = v
	}
	cw.settings.builtin = builtinForm{editing: i, enabled: t.Enabled, config: cfgMap}
}

func (cw *ChatWindow) saveBuiltin() {
	f := &cw.settings.builtin
	if f.editing < 0 || f.editing >= len(cw.cfg.BuiltinTools) {
		return
	}
	t := cw.cfg.BuiltinTools[f.editing]
	t.Enabled = f.enabled
	t.Config = f.config
	if t.Enabled {
		if err := config.ValidateBuiltinToolConfig(t); err != nil {
			cw.fail(err.Error())
			return
		}
	}
	cw.cfg.BuiltinTools[f.editing] = t
	_ = config.SaveConfig(cw.cfg)
	cw.toast("已保存工具配置", mcore.SeveritySuccess)
	cw.clientDirty.Store(true)
}

// shortcutTab edits the global shortcut that opens the focused interface.
