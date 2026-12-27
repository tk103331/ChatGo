package ui

import (
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/browserrelay"
	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// browserSettingsTab configures the local browser-extension relay.
func (cw *ChatWindow) browserSettingsTab(c *mgo.Context) {
	if cw.cfg == nil {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	br := &cw.cfg.BrowserRelay
	if strings.TrimSpace(br.Listen) == "" {
		br.Listen = "127.0.0.1:8423"
	}
	save := func() {
		_ = config.SaveConfig(cw.cfg)
	}
	restart := func() {
		cw.stopBrowserRelay()
		if br.Enabled {
			cw.startBrowserRelay()
		} else {
			cw.settings.browserMsg = ""
		}
		cw.invalidate()
	}
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).Gap(u * 3).MaxWidth(720).Children(func() {
			mgo.Column(c).Gap(u * 2).Children(func() {
				mgo.Text(c, "浏览器扩展中继").FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
				mgo.Text(c, "让 ChatGo 通过浏览器扩展操作你已登录的 Chrome/Edge/Brave，只在自己的标签页组里工作。").
					FontSize(small).TextColor(k.TextMuted)
				if kit.SwitchRow(c, &br.Enabled, "启用浏览器中继", kit.SwitchRowOptions{
					Hint: "只监听本机地址；关闭后 browser 工具和 chatgo browser 命令不可用。",
				}).Changed() {
					save()
					restart()
				}
				kit.TextInput(c, &br.Listen, kit.TextInputOptions{Label: "监听地址", Placeholder: "监听地址，例如 127.0.0.1:8423"})
				if kit.Button(c, "保存监听地址", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
					br.Listen = strings.TrimSpace(br.Listen)
					if br.Listen == "" {
						br.Listen = "127.0.0.1:8423"
					}
					save()
					restart()
					cw.toast("浏览器中继地址已保存", mcore.SeveritySuccess)
				}
				mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.End).Children(func() {
					in := kit.PasswordInput(c, &br.Token, kit.PasswordInputOptions{
						Label: "访问 Token", Placeholder: "访问 Token（留空则启动时随机生成）",
					})
					in.Element.Grow(1)
					if kit.Button(c, "生成新 Token", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw")}).Clicked() {
						br.Token = newWebToken()
						save()
						restart()
						cw.toast("已生成新的浏览器中继 Token", mcore.SeveritySuccess)
					}
					if kit.Button(c, "保存 Token", kit.ButtonOptions{Variant: kit.Secondary}).Clicked() {
						br.Token = strings.TrimSpace(br.Token)
						save()
						restart()
						cw.toast("浏览器中继 Token 已保存", mcore.SeveritySuccess)
					}
				})
				status := "未启用"
				if br.Enabled {
					if cw.browserHub != nil {
						status = "运行中"
						if cw.browserHub.Connected() {
							name := cw.browserHub.Name()
							if name == "" {
								name = "浏览器扩展"
							}
							status += " · 已连接：" + name
						} else {
							status += " · 等待扩展连接"
						}
					} else {
						status = "已启用，但中继未运行（请检查监听地址是否被占用）"
					}
				}
				mgo.Text(c, "状态："+status).FontSize(small).TextColor(k.TextMuted)
				if cw.settings.browserMsg != "" {
					mgo.Text(c, cw.settings.browserMsg).FontSize(small).TextColor(k.TextMuted)
				}
				wsURL := "ws://" + strings.TrimSpace(br.Listen) + "/browser/ws"
				mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
					mgo.Text(c, "扩展连接地址："+wsURL).Font(mtheme.MonoFont).FontSize(small).
						TextColor(k.TextMuted).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					if kit.Button(c, "复制地址", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("copy")}).Clicked() {
						c.WriteClipboard(wsURL)
						cw.toast("已复制连接地址", mcore.SeveritySuccess)
					}
					if kit.Button(c, "复制连接信息", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
						c.WriteClipboard(wsURL + "\nToken: " + br.Token)
						cw.toast("已复制连接地址与 Token", mcore.SeveritySuccess)
					}
				})
				if path, err := browserrelay.InfoPath(); err == nil {
					mgo.Text(c, "运行信息文件："+path).FontSize(small).TextColor(k.TextMuted).SingleLine().Ellipsis("…")
				}
			})

			mgo.Box(c).FillWidth().Height(1).Background(k.Border)

			mgo.Column(c).Gap(u).Children(func() {
				mgo.Text(c, "安装扩展").FontWeight(600)
				for _, step := range []string{
					"1. 在 Chrome/Edge 打开扩展程序页面，开启「开发者模式」。",
					"2. 点击「加载已解压的扩展程序」，选择 ChatGo 的 browser-extension 目录。",
					"3. 打开扩展的「选项」，填入上面的连接地址和 Token，保存。",
					"4. 回到 ChatGo，启用内置工具「浏览器扩展（browser）」，即可让 Agent 使用你自己的浏览器。",
				} {
					mgo.Text(c, step).FontSize(small).TextColor(k.TextMuted)
				}
				mgo.Text(c, "命令行：chatgo browser status | open <url> | snapshot | click <ref> | type <ref> <text>").
					Font(mtheme.MonoFont).FontSize(small).TextColor(k.TextMuted).MaxLines(2)
			})
		})
	})
}
