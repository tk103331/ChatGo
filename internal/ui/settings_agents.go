package ui

import (
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/kit"
	mcore "chatgo/internal/ui/uikit"
)

// agentsSettingsTab groups the external Agent connections: ACP CLIs, A2A
// agents and AG-UI agents, each with its own list and editor.
func (cw *ChatWindow) agentsSettingsTab(c *mgo.Context) {
	u := mcore.Density(c).Unit()
	mgo.Column(c).Fill().Gap(u * 2).Children(func() {
		mgo.Row(c).FillWidth().Padding(0, u).Children(func() {
			kit.SegmentedControl(c, &cw.settings.agentsTab, []kit.Segment{
				{Label: "ACP"},
				{Label: "A2A"},
				{Label: "AG-UI"},
			}, kit.SegmentedControlOptions{Label: "Agent 接入类型", Equal: true}).Width(360)
		})
		mgo.Column(c).Grow(1).MinHeight(0).Children(func() {
			switch cw.settings.agentsTab {
			case 1:
				cw.a2aTab(c)
			case 2:
				cw.aguiTab(c)
			default:
				cw.acpTab(c)
			}
		})
	})
}
