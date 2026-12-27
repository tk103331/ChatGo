package ui

import (
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// quickAccessTab combines the compact quick-chat window and the global quick
// task panel: both are opened by shortcuts and share the same settings page.
func (cw *ChatWindow) quickAccessTab(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).Gap(u * 3).MaxWidth(720).Children(func() {
			cw.quickChatSection(c)
			mgo.Box(c).FillWidth().Height(1).Background(k.Border)
			cw.quickPanelSection(c)
		})
	})
}

// quickChatSection configures the compact window shortcut and its open mode.
func (cw *ChatWindow) quickChatSection(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	f := &cw.settings.shortcut
	mgo.Column(c).Gap(u * 2).Children(func() {
		mgo.Text(c, "快捷对话（紧凑窗口）").FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
		mgo.Text(c, "按全局快捷键打开紧凑对话窗口，快速开始或继续一次聊天。").
			FontSize(small).TextColor(k.TextMuted)
		if f.err != "" {
			mgo.Text(c, f.err).TextColor(k.Danger).FontSize(small)
		}
		kit.TextInput(c, &f.value, kit.TextInputOptions{
			Label: "快捷对话快捷键", Placeholder: defaultQuickShortcut,
		})
		mgo.Text(c, "示例：CmdOrCtrl+Shift+Space、Alt+Space、CmdOrCtrl+Shift+K").
			FontSize(small).TextColor(k.TextMuted)
		mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary}).Clicked() {
				cw.cfg.QuickChatShortcut = strings.TrimSpace(f.value)
				cw.saveQuickShortcut()
				cw.toast("快捷键已更新", mcore.SeveritySuccess)
			}
			if kit.Button(c, "恢复默认", kit.ButtonOptions{Variant: kit.Outline}).Clicked() {
				f.value = defaultQuickShortcut
				cw.cfg.QuickChatShortcut = defaultQuickShortcut
				cw.saveQuickShortcut()
				cw.toast("已恢复默认快捷键", mcore.SeveritySuccess)
			}
		})
		action := 0
		if cw.quickChatStartsNew() {
			action = 1
		}
		mgo.Text(c, "按快捷键打开时").FontSize(small).TextColor(k.TextMuted)
		kit.SegmentedControl(c, &action, []kit.Segment{
			{Label: "继续上次会话"}, {Label: "新建会话"},
		}, kit.SegmentedControlOptions{Label: "快捷对话打开时的默认行为", Equal: true})
		if (action == 1) != cw.quickChatStartsNew() {
			cw.cfg.QuickChatAction = config.QuickChatContinue
			if action == 1 {
				cw.cfg.QuickChatAction = config.QuickChatNew
			}
			_ = config.SaveConfig(cw.cfg)
			cw.toast("快捷对话默认行为已更新", mcore.SeveritySuccess)
		}
		mgo.Text(c, "「继续上次会话」会回到当前或最近的会话；「新建会话」每次按快捷键都会开始一个新对话。").
			FontSize(small).TextColor(k.TextMuted)
	})
}

// quickPanelShortcutRow edits the global shortcut that opens the quick task
// panel.
func (cw *ChatWindow) quickPanelShortcutRow(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	f := &cw.settings.shortcut
	if f.panelErr != "" {
		mgo.Text(c, f.panelErr).TextColor(k.Danger).FontSize(small)
	}
	kit.TextInput(c, &f.panelValue, kit.TextInputOptions{
		Label: "快捷任务快捷键", Placeholder: defaultQuickPanelShortcut,
	})
	mgo.Text(c, "示例：CmdOrCtrl+Shift+K、Alt+Space；与紧凑窗口快捷键相互独立").
		FontSize(small).TextColor(k.TextMuted)
	mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
		if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary}).Clicked() {
			cw.savePanelShortcut()
			cw.toast("快捷任务快捷键已更新", mcore.SeveritySuccess)
		}
		if kit.Button(c, "恢复默认", kit.ButtonOptions{Variant: kit.Outline}).Clicked() {
			f.panelValue = defaultQuickPanelShortcut
			cw.cfg.QuickPanel.Shortcut = defaultQuickPanelShortcut
			cw.savePanelShortcut()
			cw.toast("已恢复默认快捷键", mcore.SeveritySuccess)
		}
	})
}
