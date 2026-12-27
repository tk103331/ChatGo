package ui

import (
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// toolApprovalSection configures when tool calls ask for approval and shows
// tools that were always allowed or matched by parameter rules.
func (cw *ChatWindow) toolApprovalSection(c *mgo.Context) {
	if cw.cfg == nil {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	card := mgo.Column(c).FillWidth().Gap(u * 2).Padding(u * 2).Radius(mtheme.ControlRadius).
		Background(k.Surface)
	card.Children(func() {
		mgo.Text(c, "工具审批").FontWeight(600)
		mgo.Text(c, "决定哪些工具调用需要你确认。关闭后所有工具直接执行；危险工具模式覆盖命令行、文件写入、插件与 MCP 工具。").
			FontSize(small).TextColor(k.TextMuted)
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
			_ = config.SaveConfig(cw.cfg)
			cw.toast("工具审批模式已保存", mcore.SeveritySuccess)
		}
		if len(cw.cfg.ApprovedTools) > 0 {
			mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
				mgo.Text(c, "始终允许："+strings.Join(cw.cfg.ApprovedTools, "、")).
					FontSize(small).TextColor(k.TextMuted).Grow(1).MinWidth(0).MaxLines(2)
				if kit.Button(c, "清除授权", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
					cw.askConfirm("清除工具授权", "确定清除所有「始终允许」的工具？之后这些工具会重新询问。", func() {
						cw.cfg.ApprovedTools = nil
						_ = config.SaveConfig(cw.cfg)
						cw.toast("已清除工具授权", mcore.SeveritySuccess)
					})
				}
			})
		}
		if len(cw.cfg.ApprovalRules) > 0 {
			mgo.Text(c, "参数审批规则").FontWeight(600).FontSize(small)
			for i, rule := range cw.cfg.ApprovalRules {
				i, rule := i, rule
				desc := rule.Tool
				if rule.ArgsPattern != "" {
					desc += " / " + rule.ArgsPattern
				}
				desc += " → " + rule.Decision
				mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
					mgo.Text(c, desc).FontSize(small).TextColor(k.TextMuted).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					if mcore.IconAction(c, icons.Must("x"), "删除规则").Clicked() {
						cw.cfg.ApprovalRules = append(cw.cfg.ApprovalRules[:i], cw.cfg.ApprovalRules[i+1:]...)
						_ = config.SaveConfig(cw.cfg)
						cw.invalidate()
					}
				})
			}
		}
		mgo.Text(c, "参数级规则可在 config.yaml 的 approval_rules 中添加（tool / args_pattern / decision）。").
			FontSize(small).TextColor(k.TextMuted)
	})
}
