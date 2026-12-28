package ui

import (
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/kit"
)

// remoteAccessTab groups the two ways another device can reach this desktop:
// the local Web UI and the phone relay.
func (cw *ChatWindow) remoteAccessTab(c *mgo.Context) {
	settingsColumn(c, func() {
		kit.SegmentedControl(c, &cw.settings.remoteTab, []kit.Segment{
			{Label: "Web 服务"},
			{Label: "手机连接"},
		}, kit.SegmentedControlOptions{Label: "远程访问方式", Equal: true}).Width(320)
		mgo.Column(c).Grow(1).MinHeight(0).Children(func() {
			if cw.settings.remoteTab == 1 {
				cw.mobileTab(c)
			} else {
				cw.webTab(c)
			}
		})
	})
}
