package ui

import (
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/kit"
	mcore "chatgo/internal/ui/uikit"
)

// remoteAccessTab groups the two ways another device can reach this desktop:
// the local Web UI and the phone relay.
func (cw *ChatWindow) remoteAccessTab(c *mgo.Context) {
	u := mcore.Density(c).Unit()
	mgo.Column(c).Fill().Gap(u * 2).Children(func() {
		mgo.Row(c).FillWidth().Padding(0, u).Children(func() {
			kit.SegmentedControl(c, &cw.settings.remoteTab, []kit.Segment{
				{Label: "Web 服务"},
				{Label: "手机连接"},
			}, kit.SegmentedControlOptions{Label: "远程访问方式", Equal: true}).Width(320)
		})
		mgo.Column(c).Grow(1).MinHeight(0).Children(func() {
			if cw.settings.remoteTab == 1 {
				cw.mobileTab(c)
			} else {
				cw.webTab(c)
			}
		})
	})
}
