package ui

import (
	mgo "github.com/egoist/mygo/ui"

	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// settingsGroup renders one titled card of related settings, so a leaf page
// reads as a few meaningful groups instead of a flat list of controls.
func settingsGroup(c *mgo.Context, key, title, description string, body func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Column(c).Key(key).FillWidth().MinWidth(0).Gap(u*2).Padding(u*3).
		Background(k.Background).Border(mtheme.BorderWidth, k.Border).Radius(mtheme.CardRadius).
		Children(func() {
			mgo.Column(c).FillWidth().Gap(u / 2).Children(func() {
				mgo.Text(c, title).FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
				if description != "" {
					mgo.Text(c, description).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
						TextColor(k.TextMuted)
				}
			})
			if body != nil {
				body()
			}
		})
}

// settingsFormLabel is a compact divider label inside a form or list page.
func settingsFormLabel(c *mgo.Context, text string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
		mgo.Text(c, text).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
			FontWeight(600).TextColor(k.TextMuted).Shrink(0)
		mgo.Box(c).Grow(1).Height(1).Background(k.Border)
	})
}
