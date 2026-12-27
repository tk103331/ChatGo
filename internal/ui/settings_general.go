package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/llm"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// generalTab holds model helpers and conversation context settings that are
// shared by every chat.
func (cw *ChatWindow) generalTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	if cw.cfg == nil {
		return
	}
	cw.cfg.Context.Ensure()
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).Gap(u * 3).MaxWidth(720).Children(func() {
			mgo.Column(c).Gap(u * 2).Children(func() {
				mgo.Text(c, "工具模型").FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
				mgo.Text(c, "用于会话标题、上下文摘要、记忆抽取与整理等辅助调用。留空则沿用当前对话的模型。").
					FontSize(small).TextColor(k.TextMuted)
				value := strings.TrimSpace(cw.cfg.ToolModel)
				opts := cw.toolModelOptions(value)
				if r := kit.Select(c, &value, opts, kit.SelectOptions{
					Label: "工具模型", Placeholder: "跟随当前对话模型",
				}); r.Changed() {
					cw.cfg.ToolModel = value
					_ = config.SaveConfig(cw.cfg)
					cw.toast("工具模型已保存", mcore.SeveritySuccess)
				}
				mgo.Row(c).Gap(u).AlignItems(mgo.Center).Wrap().Children(func() {
					if kit.Button(c, "测试工具模型", kit.ButtonOptions{
						Variant: kit.Secondary, Icon: icons.Must("play"),
						Loading: cw.settings.generalTesting, Disabled: cw.settings.generalTesting,
					}).Clicked() {
						cw.testToolModel()
					}
					if cw.settings.generalTest != "" {
						mgo.Text(c, cw.settings.generalTest).FontSize(small).TextColor(k.TextMuted)
					}
				})
			})

			mgo.Box(c).FillWidth().Height(1).Background(k.Border)

			mgo.Column(c).Gap(u * 2).Children(func() {
				mgo.Text(c, "上下文压缩").FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
				mgo.Text(c, "长对话接近模型上下文上限时，自动把较早的消息总结成摘要并保留最近消息。").
					FontSize(small).TextColor(k.TextMuted)
				on := cw.cfg.Context.AutoCompactEnabled()
				if kit.SwitchRow(c, &on, "启用自动压缩", kit.SwitchRowOptions{
					Hint: "关闭后仍可在对话中手动执行 /compact。",
				}).Changed() {
					cw.cfg.Context.AutoCompact = &on
					_ = config.SaveConfig(cw.cfg)
					cw.toast("上下文压缩设置已保存", mcore.SeveritySuccess)
				}
				threshold := cw.cfg.Context.Threshold
				if threshold <= 0 || threshold > 100 {
					threshold = 80
				}
				thresholdOpts := []kit.SelectOption[int]{
					{Value: 60, Label: "60%（更早压缩）"},
					{Value: 70, Label: "70%"},
					{Value: 80, Label: "80%（默认）"},
					{Value: 90, Label: "90%（更晚压缩）"},
				}
				if !hasIntOption(thresholdOpts, threshold) {
					thresholdOpts = append(thresholdOpts, kit.SelectOption[int]{Value: threshold, Label: fmt.Sprintf("%d%%（当前）", threshold)})
				}
				mgo.Text(c, "自动压缩触发阈值").FontSize(small).TextColor(k.TextMuted)
				if r := kit.Select(c, &threshold, thresholdOpts, kit.SelectOptions{
					Label: "自动压缩阈值", Placeholder: "选择触发阈值",
				}); r.Changed() {
					cw.cfg.Context.Threshold = threshold
					_ = config.SaveConfig(cw.cfg)
				}
				keep := cw.cfg.Context.KeepRecentTurns
				if keep <= 0 {
					keep = 4
				}
				keepOpts := []kit.SelectOption[int]{
					{Value: 2, Label: "2 轮"},
					{Value: 4, Label: "4 轮（默认）"},
					{Value: 6, Label: "6 轮"},
					{Value: 8, Label: "8 轮"},
					{Value: 12, Label: "12 轮"},
				}
				if !hasIntOption(keepOpts, keep) {
					keepOpts = append(keepOpts, kit.SelectOption[int]{Value: keep, Label: fmt.Sprintf("%d 轮（当前）", keep)})
				}
				mgo.Text(c, "压缩时保留最近消息").FontSize(small).TextColor(k.TextMuted)
				if r := kit.Select(c, &keep, keepOpts, kit.SelectOptions{
					Label: "保留最近消息", Placeholder: "选择保留轮数",
				}); r.Changed() {
					cw.cfg.Context.KeepRecentTurns = keep
					_ = config.SaveConfig(cw.cfg)
				}
				maxTokens := cw.cfg.Context.MaxContextTokens
				if maxTokens <= 0 {
					maxTokens = 128000
				}
				tokenOpts := []kit.SelectOption[int]{
					{Value: 32000, Label: "32K"},
					{Value: 64000, Label: "64K"},
					{Value: 128000, Label: "128K（默认）"},
					{Value: 200000, Label: "200K"},
					{Value: 256000, Label: "256K"},
				}
				if !hasIntOption(tokenOpts, maxTokens) {
					tokenOpts = append(tokenOpts, kit.SelectOption[int]{Value: maxTokens, Label: fmt.Sprintf("%d（当前）", maxTokens)})
				}
				mgo.Text(c, "默认上下文上限（模型未单独设置时）").FontSize(small).TextColor(k.TextMuted)
				if r := kit.Select(c, &maxTokens, tokenOpts, kit.SelectOptions{
					Label: "默认上下文上限", Placeholder: "未单独设置能力时使用的回退值",
				}); r.Changed() {
					cw.cfg.Context.MaxContextTokens = maxTokens
					_ = config.SaveConfig(cw.cfg)
				}
				mgo.Text(c, "以上设置会立即生效，并保存在 ~/.chatgo/config.yaml。").
					FontSize(small).TextColor(k.TextMuted)
			})

			mgo.Box(c).FillWidth().Height(1).Background(k.Border)

			mgo.Column(c).Gap(u * 2).Children(func() {
				mgo.Text(c, "技能").FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
				autoSkills := cw.cfg.AutoSelectSkills()
				if kit.SwitchRow(c, &autoSkills, "自动选择相关 Skill", kit.SwitchRowOptions{
					Hint: "默认只向模型注入 Skill 目录，按当前任务只加载相关 Skill 正文；关闭后会把所有启用的 Skill 全文注入上下文。",
				}).Changed() {
					cw.cfg.SkillAutoSelect = &autoSkills
					_ = config.SaveConfig(cw.cfg)
					cw.toast("Skill 设置已保存", mcore.SeveritySuccess)
				}
			})
		})
	})
}

func hasIntOption(opts []kit.SelectOption[int], value int) bool {
	for _, o := range opts {
		if o.Value == value {
			return true
		}
	}
	return false
}

// toolModelOptions lists configured provider models followed by the saved
// value when it no longer belongs to an enabled model.
func (cw *ChatWindow) toolModelOptions(current string) []kit.SelectOption[string] {
	opts := []kit.SelectOption[string]{{Value: "", Label: "跟随当前对话模型"}}
	seen := map[string]bool{"": true}
	add := func(value, label string) {
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		opts = append(opts, kit.SelectOption[string]{Value: value, Label: label})
	}
	for _, p := range cw.cfg.Providers {
		for _, m := range p.ModelsList() {
			add(p.Name+"::"+m, p.Name+" / "+m)
		}
	}
	for _, g := range cw.cfg.ProviderGroups {
		for _, member := range g.Members {
			for _, m := range member.Models {
				add(g.Name+"::"+m, g.Name+" / "+m)
			}
		}
	}
	if current != "" && !seen[current] {
		opts = append(opts, kit.SelectOption[string]{Value: current, Label: current + "（当前）"})
	}
	return opts
}

// testToolModel sends one tiny auxiliary request and reports the resolved
// provider/model and latency.
func (cw *ChatWindow) testToolModel() {
	if cw.settings.generalTesting {
		return
	}
	cw.settings.generalTesting = true
	cw.settings.generalTest = "正在测试工具模型…"
	cw.invalidate()
	chat, providerName, modelName, ok := cw.toolChatTarget(nil)
	if !ok || chat == nil {
		cw.settings.generalTesting = false
		cw.settings.generalTest = "没有可用的工具模型：请先启用一个 Provider 并添加模型"
		cw.invalidate()
		return
	}
	go func() {
		started := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		resp, err := chat(ctx, []llm.ChatMessage{{Role: "user", Content: "请只回复 OK"}})
		elapsed := time.Since(started)
		cw.postMain(func() {
			cw.settings.generalTesting = false
			if err != nil {
				cw.settings.generalTest = "测试失败：" + err.Error()
			} else {
				reply := ""
				if resp != nil {
					reply = strings.TrimSpace(resp.Content)
				}
				if len([]rune(reply)) > 30 {
					reply = string([]rune(reply)[:30]) + "…"
				}
				cw.settings.generalTest = fmt.Sprintf("测试通过：%s / %s · %d ms · 回复：%s",
					providerName, modelName, elapsed.Milliseconds(), reply)
			}
			cw.invalidate()
		})
	}()
}
