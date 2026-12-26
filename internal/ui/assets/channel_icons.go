package assets

import (
	"embed"
	"strings"
	"sync"

	mgo "github.com/egoist/mygo/ui"
)

// Official App Store artwork, 96x96. Listing IDs for future updates:
// CN: Feishu 1401729613, WeChat 414478124, DingTalk 930368978, WeCom 1087897068.
// US: Telegram 686449807, Slack 618783545, Discord 985746746.
//
//go:embed channels/*.png
var channelFS embed.FS

var channelLogos = sync.OnceValue(func() map[string]*mgo.Bitmap {
	logos := make(map[string]*mgo.Bitmap)
	entries, _ := channelFS.ReadDir("channels")
	for _, entry := range entries {
		data, err := channelFS.ReadFile("channels/" + entry.Name())
		if err != nil {
			continue
		}
		if bmp, err := mgo.DecodeBitmap(data); err == nil {
			logos[strings.TrimSuffix(entry.Name(), ".png")] = bmp
		}
	}
	return logos
})

// ChannelLogo returns the bundled app icon for a platform, or nil for plugins.
func ChannelLogo(typ string) *mgo.Bitmap {
	return channelLogos()[typ]
}
