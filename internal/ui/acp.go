package ui

import (
	_ "embed"
	"fmt"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/plugin"
	"chatgo/internal/shellenv"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// acpClientInfo names the app to the agent, the way paseo sends its own
// name and version: a CLI can show the connected client, and some adapt
// their behaviour to it.
var acpClientInfo = &acp.Implementation{Name: "ChatGo", Version: "1"}

// acpHandshakeTimeout bounds the initialize and new-session exchange.
const acpHandshakeTimeout = 60 * time.Second

type acpForm struct {
	editing    int
	name       string
	command    string
	args       string
	env        string
	cwd        string
	icon       string
	avatarSeed string
	disabled   bool
}

func (cw *ChatWindow) hasACPConn(name string) bool {
	for _, a := range cw.cfg.ACPAgents {
		if strings.EqualFold(a.Name, name) {
			return true
		}
	}
	return false
}

func (cw *ChatWindow) addNewACP() {
	cw.cfg.ACPAgents = append(cw.cfg.ACPAgents, config.ACPConnection{
		Name: "New Connection", Disabled: true,
	})
	_ = config.SaveConfig(cw.cfg)
	cw.loadACPForm(len(cw.cfg.ACPAgents) - 1)
}

func (cw *ChatWindow) acpCard(c *mgo.Context, i int) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	a := cw.cfg.ACPAgents[i]
	expanded := cw.acpForm.editing == i
	expandableCard(c, fmt.Sprintf("acp:%d", i), expanded, func() {
		mgo.Row(c).FillWidth().Justify(mgo.SpaceBetween).AlignItems(mgo.Center).Wrap().Gap(u).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Wrap().Children(func() {
				cw.acpLeading(c, a.Name, 18)
				mgo.Text(c, a.Name).FontWeight(600).Shrink(0)
				cw.acpUpdBadge(c, a.Name)
				if cw.acpModelError(a.Name) != "" {
					// A failed warm-up is visible right on the card, so a
					// CLI that cannot start never fails silently.
					uiToneTag(c, "预热失败", k.Danger)
				}
			})
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				en := !a.Disabled
				if mgo.Switch(c, &en).Changed() {
					cw.cfg.ACPAgents[i].Disabled = !en
					cw.acpForm.disabled = !en
					_ = config.SaveConfig(cw.cfg)
					if en {
						// Enabling warms the connection: its model list and
						// config options land in the cache for 新会话.
						cw.acpWarmConnection(a.Name)
					}
				}
				if expandToggle(c, expanded).Clicked() {
					if expanded {
						cw.clearACPForm()
					} else {
						cw.loadACPForm(i)
					}
				}
			})
		})
		if expanded {
			mgo.Box(c).FillWidth().Height(1).Background(k.Border)
			cw.acpFormFields(c)
		}
	})
}

func (cw *ChatWindow) acpFormFields(c *mgo.Context) {
	f := &cw.acpForm
	u := mcore.Density(c).Unit()
	mgo.Column(c).FillWidth().Gap(u * 2).Children(func() {
		kit.TextInput(c, &f.name, kit.TextInputOptions{Label: "名称", Placeholder: "连接名称"})
		cw.acpFormIconRow(c)
		cmd := kit.InputGroup(c, &f.command, kit.InputGroupOptions{
			Label:       "命令",
			Placeholder: "如 claude-code-acp 或 gemini",
			Buttons:     []kit.InputGroupButton{{Label: "查找", Icon: icons.Must("search")}},
		})
		if cmd.Clicked == 0 {
			cw.locateACPCommand()
		}
		kit.TextArea(c, &f.args, kit.TextAreaOptions{Label: "参数", Placeholder: "每行一个参数", MinHeight: 60})
		kit.TextArea(c, &f.env, kit.TextAreaOptions{Label: "环境变量", Placeholder: "KEY=VALUE，每行一个", MinHeight: 60})
		kit.TextInput(c, &f.cwd, kit.TextInputOptions{Label: "工作目录", Placeholder: "留空使用当前目录"})
		// The warm-up state of the connection: its runtime answers the model
		// list and config options the 新会话 page shows, so a failure is
		// named here with a retry at hand.
		cw.acpWarmRow(c, cw.acpFormConn(f))
		// The version row describes the saved connection with the command
		// fields as currently typed, so a located command can be checked
		// before saving.
		cw.acpVersionRow(c, f)
		mgo.Row(c).Grow(0).Gap(u).AlignItems(mgo.Center).Children(func() {
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save")}).Clicked() {
				cw.saveACP()
			}
			if kit.Button(c, "删除", kit.ButtonOptions{Variant: kit.Danger, Icon: icons.Must("trash")}).Clicked() {
				cw.deleteACP()
			}
		})
	})
}

// acpFormIconRow shows the connection icon preview with pick/generate actions.
func (cw *ChatWindow) acpFormIconRow(c *mgo.Context) {
	f := &cw.acpForm
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Row(c).FillWidth().Gap(u * 2).AlignItems(mgo.Center).Children(func() {
		cw.acpFormPreviewIcon(c, f, 48)
		mgo.Column(c).Grow(1).MinWidth(0).Gap(u).Children(func() {
			mgo.Row(c).Gap(u).AlignItems(mgo.Center).Children(func() {
				cw.kubaiIconPickerButton(c, "acp", f.icon, func(ref string) {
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
						base = "ACP"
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

// acpFormPreviewIcon draws the icon a form currently describes, before saving.
func (cw *ChatWindow) acpFormPreviewIcon(c *mgo.Context, f *acpForm, size float32) {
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
	if acpIcon(c, f.name, size, size) {
		return
	}
	icons.DrawKubai(c, chatAgentIcon, size, mcore.Tokens(c).Accent, true, false).Shrink(0)
}

// pickIconFile opens a native image chooser and hands the path to cb.
func (cw *ChatWindow) pickIconFile(cb func(string)) {
	cw.winMu.Lock()
	w := cw.window
	cw.winMu.Unlock()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: w, Title: "选择图标",
			Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "bmp", "svg"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		cw.postMain(func() {
			cb(paths[0])
			cw.invalidate()
		})
	}()
}

// locateACPCommand rewrites the form command to the absolute path of the
// executable found on PATH or in common install directories.
func (cw *ChatWindow) locateACPCommand() {
	f := &cw.acpForm
	name := strings.TrimSpace(f.command)
	if name == "" {
		cw.toast("请先填写命令", mcore.SeverityInfo)
		return
	}
	path, ok := shellenv.ResolveCommand(name)
	if !ok {
		cw.toast("未找到命令 "+name, mcore.SeverityError)
		return
	}
	f.command = path
	cw.invalidate()
	cw.toast("已定位到 "+path, mcore.SeveritySuccess)
}

func (cw *ChatWindow) loadACPForm(i int) {
	a := cw.cfg.ACPAgents[i]
	cw.acpForm = acpForm{
		editing: i, name: a.Name, command: a.Command,
		args: strings.Join(a.Args, "\n"), env: joinKV(a.Env), cwd: a.Cwd,
		icon: a.Icon, avatarSeed: a.AvatarSeed, disabled: a.Disabled,
	}
}

func (cw *ChatWindow) clearACPForm() {
	cw.acpForm = acpForm{editing: -1}
}

func (cw *ChatWindow) saveACP() {
	f := &cw.acpForm
	if strings.TrimSpace(f.name) == "" || strings.TrimSpace(f.command) == "" {
		cw.toast("名称与命令不能为空", mcore.SeverityError)
		return
	}
	conn := config.ACPConnection{
		Name: f.name, Command: f.command, Args: splitLines(f.args),
		Env: parseKV(f.env), Cwd: f.cwd, Icon: f.icon, AvatarSeed: f.avatarSeed, Disabled: f.disabled,
	}
	if f.editing >= 0 && f.editing < len(cw.cfg.ACPAgents) {
		cw.cfg.ACPAgents[f.editing] = conn
	} else {
		cw.cfg.ACPAgents = append(cw.cfg.ACPAgents, conn)
		f.editing = len(cw.cfg.ACPAgents) - 1
	}
	_ = config.SaveConfig(cw.cfg)
	cw.toast("已保存连接 "+conn.Name, mcore.SeveritySuccess)
}

func (cw *ChatWindow) deleteACP() {
	f := &cw.acpForm
	if f.editing < 0 || f.editing >= len(cw.cfg.ACPAgents) {
		return
	}
	idx := f.editing
	name := cw.cfg.ACPAgents[idx].Name
	cw.askConfirm("删除连接", "确定删除「"+name+"」？", func() {
		cw.acpCloseConn(name)
		cw.cfg.ACPAgents = append(cw.cfg.ACPAgents[:idx], cw.cfg.ACPAgents[idx+1:]...)
		_ = config.SaveConfig(cw.cfg)
		cw.clearACPForm()
		cw.toast("连接已删除", mcore.SeveritySuccess)
	})
}

// acpNameTaken reports whether a connection of that name exists.
func (cw *ChatWindow) acpNameTaken(name string) bool {
	for _, a := range cw.cfg.ACPAgents {
		if a.Name == name {
			return true
		}
	}
	return false
}

// acpPluginSuggestions lists the ACP connections offered by installed and
// enabled catalog plugins. A catalog plugin is data-only: before this list
// existed, installing one left the ACP page unchanged.
func (cw *ChatWindow) acpPluginSuggestions(c *mgo.Context) {
	if cw.plugins == nil {
		return
	}
	entries := cw.plugins.ACPCatalog()
	if len(entries) == 0 {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	shown := false
	for _, entry := range entries {
		if cw.acpNameTaken(entry.Name) {
			continue
		}
		if !shown {
			mgo.Text(c, "插件提供的 ACP").FontWeight(600)
			shown = true
		}
		mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Padding(u*2).
			Radius(mtheme.ControlRadius).Background(k.Surface).Border(mtheme.BorderWidth, k.Border).Children(func() {
			mgo.Column(c).Grow(1).MinWidth(0).Gap(u / 2).Children(func() {
				mgo.Text(c, entry.Name).FontWeight(600)
				mgo.Text(c, entry.Plugin+" · "+entry.Command).FontSize(caption).TextColor(k.TextMuted).
					SingleLine().Ellipsis("…")
			})
			if kit.Button(c, "添加", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("plus")}).Clicked() {
				if cw.addACPPreset(entry) {
					cw.toast("已添加 ACP："+entry.Name, mcore.SeveritySuccess)
					cw.invalidate()
				}
			}
		})
	}
}

// addACPPreset adds one catalog suggestion as a disabled connection, ready
// for its command and credentials to be reviewed.
func (cw *ChatWindow) addACPPreset(entry plugin.ACPPresetEntry) bool {
	if cw.acpNameTaken(entry.Name) {
		return false
	}
	cw.cfg.ACPAgents = append(cw.cfg.ACPAgents, config.ACPConnection{
		Name: entry.Name, Command: entry.Command, Args: entry.Args,
		Env: entry.Env, Disabled: true,
	})
	_ = config.SaveConfig(cw.cfg)
	return true
}

// addACPCatalogForPlugin adds every ACP suggestion a just-installed catalog
// plugin offers, so installing it has an immediate effect on the ACP page.
func (cw *ChatWindow) addACPCatalogForPlugin(pluginName string) {
	if cw.plugins == nil {
		return
	}
	for _, entry := range cw.plugins.ACPCatalog() {
		if entry.Plugin == pluginName {
			cw.addACPPreset(entry)
		}
	}
}
