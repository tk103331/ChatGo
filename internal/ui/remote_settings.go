package ui

import (
	"fmt"
	"strings"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// remoteForm is the shared working copy of an A2A or AG-UI connection.
type remoteForm struct {
	editing     int
	name        string
	url         string
	description string
	apiKey      string
	headers     string
	icon        string
	avatarSeed  string
	disabled    bool
	testing     bool
	testNote    string
}

// remoteAgentRow is one saved remote connection, independent of whether it
// came from config.A2AConnection or config.AGUIConnection.
type remoteAgentRow struct {
	Name        string
	URL         string
	Description string
	APIKey      string
	Headers     map[string]string
	Icon        string
	AvatarSeed  string
	Disabled    bool
	Source      string
}

func remoteRowFromForm(f *remoteForm) remoteAgentRow {
	return remoteAgentRow{
		Name:        strings.TrimSpace(f.name),
		URL:         strings.TrimSpace(f.url),
		Description: strings.TrimSpace(f.description),
		APIKey:      strings.TrimSpace(f.apiKey),
		Headers:     parseKV(f.headers),
		Icon:        f.icon,
		AvatarSeed:  f.avatarSeed,
		Disabled:    f.disabled,
	}
}

// remoteAgentKind supplies the protocol-specific labels, config store and
// connection test; the card and form rendering stays shared.
type remoteAgentKind struct {
	key            string // "a2a" or "agui", also the card key prefix
	title          string // "A2A" or "AG-UI"
	intro          string
	emptyHint      string
	urlLabel       string
	urlPlaceholder string
	missingURL     string
	emptyFields    string
	deleteTitle    string
	avatarFallback string
	form           func(*ChatWindow) *remoteForm
	count          func(*ChatWindow) int
	row            func(*ChatWindow, int) remoteAgentRow
	setDisabled    func(*ChatWindow, int, bool)
	appendDisabled func(*ChatWindow)
	replaceRow     func(*ChatWindow, int, remoteAgentRow)
	appendRow      func(*ChatWindow, remoteAgentRow)
	removeRow      func(*ChatWindow, int)
	onTest         func(*ChatWindow)
}

func (cw *ChatWindow) remoteAgentTab(c *mgo.Context, kind remoteAgentKind) {
	k := mcore.Tokens(c)
	settingsScroll(c, func() {
		settingsHeader(c, kind.title, kind.intro, func() {
			if kit.Button(c, "新增", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() {
				cw.remoteAddNew(kind)
			}
		})
		if kind.count(cw) == 0 {
			mgo.Text(c, kind.emptyHint).TextColor(k.TextMuted).
				FontSize(mcore.FontSize(c, mtheme.CaptionSize))
		}
		for i := 0; i < kind.count(cw); i++ {
			cw.remoteAgentCard(c, kind, i)
		}
	})
}

func (cw *ChatWindow) remoteAgentCard(c *mgo.Context, kind remoteAgentKind, i int) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	a := kind.row(cw, i)
	f := kind.form(cw)
	expanded := f.editing == i
	expandableCard(c, fmt.Sprintf("%s:%d", kind.key, i), expanded, func() {
		mgo.Row(c).FillWidth().Justify(mgo.SpaceBetween).AlignItems(mgo.Center).Wrap().Gap(u).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				cw.remoteLeading(c, a, 18)
				mgo.Column(c).Gap(u / 2).Children(func() {
					mgo.Row(c).Gap(u / 2).AlignItems(mgo.Center).Children(func() {
						mgo.Text(c, a.Name).FontWeight(600).Shrink(0)
						if a.Disabled {
							uiTag(c, "已禁用")
						}
					})
					mgo.Text(c, a.URL).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
						TextColor(k.TextMuted).SingleLine().Ellipsis("…")
				})
			})
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				en := !a.Disabled
				if mgo.Switch(c, &en).Changed() {
					if en && strings.TrimSpace(a.URL) == "" {
						cw.fail(kind.missingURL)
						return
					}
					kind.setDisabled(cw, i, !en)
					f.disabled = !en
					_ = config.SaveConfig(cw.cfg)
				}
				if expandToggle(c, expanded).Clicked() {
					if expanded {
						cw.remoteClearForm(kind)
					} else {
						cw.remoteLoadForm(kind, i)
					}
				}
			})
		})
		if expanded {
			mgo.Box(c).FillWidth().Height(1).Background(k.Border)
			cw.remoteFormFields(c, kind)
		}
	})
}

func (cw *ChatWindow) remoteFormFields(c *mgo.Context, kind remoteAgentKind) {
	f := kind.form(cw)
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
		kit.TextInput(c, &f.name, kit.TextInputOptions{Label: "名称", Placeholder: "连接名称，例如 Research Agent"})
		kit.TextInput(c, &f.url, kit.TextInputOptions{
			Label: kind.urlLabel, Placeholder: kind.urlPlaceholder,
		})
		kit.TextInput(c, &f.description, kit.TextInputOptions{Label: "描述", Placeholder: "可选，显示在 Agent 选择器里"})
		kit.PasswordInput(c, &f.apiKey, kit.PasswordInputOptions{
			Label: "API Key", Placeholder: "以 Authorization: Bearer <key> 发送，可留空",
		})
		kit.TextArea(c, &f.headers, kit.TextAreaOptions{
			Label: "自定义 Headers", Placeholder: "KEY=VALUE，每行一个", MinHeight: 60,
		})
		cw.remoteFormIconRow(c, kind)
		mgo.Row(c).FillWidth().Gap(u * 2).AlignItems(mgo.Center).Children(func() {
			if kit.Button(c, "测试连接", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("globe"), Disabled: f.testing}).Clicked() {
				kind.onTest(cw)
			}
			if f.testing {
				mcore.Spinner(c, mcore.SpinnerOptions{Size: 12})
			}
			if f.testNote != "" {
				col := k.TextMuted
				if strings.HasPrefix(f.testNote, "连接失败") {
					col = k.Danger
				} else if strings.HasPrefix(f.testNote, "已连接") {
					col = k.Success
				}
				mgo.Text(c, f.testNote).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
					TextColor(col).SingleLine().Ellipsis("…").Tooltip(f.testNote)
			}
		})
		mgo.Row(c).Grow(0).Gap(u).AlignItems(mgo.Center).Children(func() {
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save")}).Clicked() {
				cw.remoteSave(kind)
			}
			if kit.Button(c, "删除", kit.ButtonOptions{Variant: kit.Danger, Icon: icons.Must("trash")}).Clicked() {
				cw.remoteDelete(kind)
			}
		})
	})
}

func (cw *ChatWindow) remoteFormIconRow(c *mgo.Context, kind remoteAgentKind) {
	f := kind.form(cw)
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Row(c).FillWidth().Gap(u * 2).AlignItems(mgo.Center).Children(func() {
		cw.remoteFormPreviewIcon(c, f, 48)
		mgo.Column(c).Grow(1).MinWidth(0).Gap(u).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				cw.kubaiIconPickerButton(c, "remote:"+kind.key, f.icon, func(ref string) {
					f.icon = ref
					f.avatarSeed = ""
				})
				if mcore.IconAction(c, icons.Must("image"), "选择图标").Tooltip("选择图标").Clicked() {
					cw.pickIconFile(func(path string) {
						f.icon = path
						f.avatarSeed = ""
					})
				}
				if mcore.IconAction(c, icons.Must("refresh-cw"), "生成图标").Tooltip("生成图标").Clicked() {
					base := strings.TrimSpace(f.name)
					if base == "" {
						base = kind.avatarFallback
					}
					f.avatarSeed = fmt.Sprintf("%s#%d", base, time.Now().UnixNano())
					f.icon = ""
					cw.invalidate()
				}
				if f.icon != "" || f.avatarSeed != "" {
					if mcore.IconAction(c, icons.Must("x"), "清除图标").Tooltip("清除图标").Clicked() {
						f.icon = ""
						f.avatarSeed = ""
					}
				}
				if f.icon != "" {
					mgo.Text(c, agentIconDisplayLabel(f.icon)).FontSize(caption).TextColor(k.TextMuted).
						SingleLine().Ellipsis("…").Tooltip(f.icon)
				}
			})
		})
	})
}

func (cw *ChatWindow) remoteFormPreviewIcon(c *mgo.Context, f *remoteForm, size float32) {
	if f.icon != "" {
		if icons.DrawKubaiAgentIcon(c, f.icon, size, mcore.Tokens(c).Accent, false) {
			return
		}
		if drawIconImage(c, cw.loadIconImage(f.icon), size) {
			return
		}
	}
	if f.avatarSeed != "" {
		if bmp := cw.agentBitmap(f.avatarSeed); bmp != nil {
			mgo.Image(c, bmp).Size(size, size).Shrink(0)
		}
		return
	}
	icons.DrawKubai(c, "globe", size, mcore.Tokens(c).Accent, true, false).Shrink(0)
}

// remoteLeading draws a saved connection's mark on its card.
func (cw *ChatWindow) remoteLeading(c *mgo.Context, a remoteAgentRow, size float32) {
	if a.Icon != "" {
		if icons.DrawKubaiAgentIcon(c, a.Icon, size, mcore.Tokens(c).Accent, false) {
			return
		}
		if drawIconImage(c, cw.loadIconImage(a.Icon), size) {
			return
		}
	}
	if a.AvatarSeed != "" {
		if bmp := cw.agentBitmap(a.AvatarSeed); bmp != nil {
			mgo.Image(c, bmp).Size(size, size).Shrink(0)
			return
		}
	}
	icons.DrawKubai(c, "globe", size, mcore.Tokens(c).Accent, true, false).Shrink(0)
}

// remoteLeadingByRef draws the configured mark for an "a2a:<name>" or "agui:<name>"
// remote agent reference, falling back to the Kubai globe icon.
func (cw *ChatWindow) remoteLeadingByRef(c *mgo.Context, ref string, size float32) {
	if cw.cfg != nil {
		if name, ok := strings.CutPrefix(ref, "a2a:"); ok {
			for _, a := range cw.cfg.A2AAgents {
				if a.Name == name {
					cw.remoteLeading(c, a2aRowOf(a), size)
					return
				}
			}
		} else if name, ok := strings.CutPrefix(ref, "agui:"); ok {
			for _, a := range cw.cfg.AGUIAgents {
				if a.Name == name {
					cw.remoteLeading(c, aguiRowOf(a), size)
					return
				}
			}
		}
	}
	icons.DrawKubai(c, "globe", size, mcore.Tokens(c).Accent, true, false).Shrink(0)
}

func (cw *ChatWindow) remoteAddNew(kind remoteAgentKind) {
	kind.appendDisabled(cw)
	_ = config.SaveConfig(cw.cfg)
	cw.remoteLoadForm(kind, kind.count(cw)-1)
}

func (cw *ChatWindow) remoteLoadForm(kind remoteAgentKind, i int) {
	r := kind.row(cw, i)
	*kind.form(cw) = remoteForm{
		editing: i, name: r.Name, url: r.URL, description: r.Description,
		apiKey: r.APIKey, headers: joinKV(r.Headers), icon: r.Icon,
		avatarSeed: r.AvatarSeed, disabled: r.Disabled,
	}
}

func (cw *ChatWindow) remoteClearForm(kind remoteAgentKind) {
	*kind.form(cw) = remoteForm{editing: -1}
}

func (cw *ChatWindow) remoteSave(kind remoteAgentKind) {
	f := kind.form(cw)
	name, url := strings.TrimSpace(f.name), strings.TrimSpace(f.url)
	if name == "" || url == "" {
		cw.fail(kind.emptyFields)
		return
	}
	n := kind.count(cw)
	for i := 0; i < n; i++ {
		if i != f.editing && kind.row(cw, i).Name == name {
			cw.fail("名称已存在：" + name)
			return
		}
	}
	row := remoteRowFromForm(f)
	if f.editing >= 0 && f.editing < n {
		row.Source = kind.row(cw, f.editing).Source
		kind.replaceRow(cw, f.editing, row)
	} else {
		kind.appendRow(cw, row)
		f.editing = n
	}
	f.name, f.url = row.Name, row.URL
	f.description, f.apiKey = row.Description, row.APIKey
	_ = config.SaveConfig(cw.cfg)
	cw.toast("已保存 "+kind.title+" 连接 "+row.Name, mcore.SeveritySuccess)
}

func (cw *ChatWindow) remoteDelete(kind remoteAgentKind) {
	f := kind.form(cw)
	n := kind.count(cw)
	if f.editing < 0 || f.editing >= n {
		return
	}
	idx := f.editing
	name := kind.row(cw, idx).Name
	cw.askConfirm(kind.deleteTitle, "确定删除「"+name+"」？依赖它的会话、群聊和自动任务会失效。", func() {
		kind.removeRow(cw, idx)
		_ = config.SaveConfig(cw.cfg)
		cw.remoteClearForm(kind)
		cw.toast("连接已删除", mcore.SeveritySuccess)
	})
}
