package ui

import (
	"strings"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/internal/promptapps"
	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

type promptAppState struct {
	newChat bool
	open    bool
	draft   *string
	index   int
	values  map[string]string
	err     string
}

// promptSlashCommands returns slash commands for configured Prompt templates.
func (cw *ChatWindow) promptSlashCommands() []kit.SlashCommand {
	if cw.cfg == nil || len(cw.cfg.Prompts) == 0 {
		return nil
	}
	out := make([]kit.SlashCommand, 0, len(cw.cfg.Prompts))
	seen := map[string]bool{}
	for _, p := range cw.cfg.Prompts {
		if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Content) == "" {
			continue
		}
		token := "prompt-" + skillToken(strings.ToLower(p.Name))
		if seen[token] {
			continue
		}
		seen[token] = true
		out = append(out, kit.SlashCommand{Name: token, Description: p.Name})
	}
	return out
}

// promptAppSlashCommands returns slash commands for configured Prompt Apps.
func (cw *ChatWindow) promptAppSlashCommands() []kit.SlashCommand {
	if cw.cfg == nil || len(cw.cfg.PromptApps) == 0 {
		return nil
	}
	out := make([]kit.SlashCommand, 0, len(cw.cfg.PromptApps))
	seen := map[string]bool{}
	for i, app := range cw.cfg.PromptApps {
		if strings.TrimSpace(app.Name) == "" || strings.TrimSpace(app.Template) == "" {
			continue
		}
		token := "app-" + skillToken(strings.ToLower(app.Name))
		if seen[token] {
			token = token + "-" + itoa(i+1)
		}
		seen[token] = true
		desc := app.Description
		if desc == "" {
			desc = "提示词应用"
		}
		out = append(out, kit.SlashCommand{Name: token, Description: app.Name + " · " + desc})
	}
	return out
}

func findPromptBySlash(cfg *config.Config, token string) (config.PromptTemplate, bool) {
	if cfg == nil {
		return config.PromptTemplate{}, false
	}
	for _, p := range cfg.Prompts {
		if "prompt-"+skillToken(strings.ToLower(p.Name)) == token {
			return p, true
		}
	}
	return config.PromptTemplate{}, false
}

func findPromptAppBySlash(cfg *config.Config, token string) (int, config.PromptApp, bool) {
	if cfg == nil {
		return -1, config.PromptApp{}, false
	}
	seen := map[string]bool{}
	for i, app := range cfg.PromptApps {
		t := "app-" + skillToken(strings.ToLower(app.Name))
		if seen[t] {
			t = t + "-" + itoa(i+1)
		}
		seen[t] = true
		if t == token {
			return i, app, true
		}
	}
	return -1, config.PromptApp{}, false
}

// openPromptApp prepares the form dialog for app index.
func (cw *ChatWindow) openPromptApp(index int, app config.PromptApp, draft *string) {
	values := map[string]string{}
	for _, f := range app.Fields {
		values[f.Name] = f.Default
	}
	cw.promptApp = promptAppState{open: true, index: index, values: values, draft: draft}
	cw.invalidate()
}

// promptAppDialog renders the fill-in form of the active Prompt App.
func (cw *ChatWindow) promptAppDialog(c *mgo.Context) {
	if !cw.promptApp.open || cw.cfg == nil || cw.promptApp.index < 0 || cw.promptApp.index >= len(cw.cfg.PromptApps) {
		return
	}
	app := cw.cfg.PromptApps[cw.promptApp.index]
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	submit, cancel := false, false
	kit.Dialog(c, &cw.promptApp.open, kit.DialogOptions{
		Title: "运行提示词应用：" + app.Name,
		Icon:  "sparkles",
		Width: 560,
		Actions: func() {
			if kit.Button(c, "取消", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				cancel = true
			}
			if kit.Button(c, "生成提示词", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("star")}).Clicked() {
				submit = true
			}
		},
	}, func() {
		if strings.TrimSpace(app.Description) != "" {
			mgo.Box(c).FillWidth().Padding(u*1.5, u*2.5).Radius(mtheme.ControlRadius).
				Background(k.Surface).Border(mtheme.BorderWidth, k.Border).Children(func() {
				mgo.Text(c, app.Description).FontSize(caption).TextColor(k.TextMuted)
			})
		}
		for _, f := range app.Fields {
			label := f.Label
			if label == "" {
				label = f.Name
			}
			val := cw.promptApp.values[f.Name]
			switch strings.ToLower(f.Type) {
			case "textarea":
				in := kit.TextArea(c, &val, kit.TextAreaOptions{
					Label: label, Placeholder: label, MinHeight: u * 20, MaxHeight: u * 40,
				})
				if in.Changed() {
					cw.promptApp.values[f.Name] = val
				}
			case "select":
				mgo.Text(c, label).FontSize(caption).TextColor(k.TextMuted)
				mgo.Row(c).FillWidth().Gap(u).Wrap().AlignItems(mgo.Center).Children(func() {
					for _, opt := range f.Options {
						opt := opt
						selected := cw.promptApp.values[f.Name] == opt
						b := mgo.ButtonBase(c).Padding(u, u*2).Radius(mtheme.ControlRadius).
							Border(mtheme.BorderWidth, k.Border).Label(opt).Selected(selected).
							Shrink(0).Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
						mcore.Ring(b, k.Focus, mtheme.ControlRadius)
						if selected {
							b.Background(k.Selection).BorderColor(k.Accent).TextColor(k.Accent)
						} else if b.Hovered() {
							b.Background(k.SurfaceHover)
						}
						b.Children(func() { mgo.Text(c, opt).FontSize(caption) })
						if b.Clicked() {
							cw.promptApp.values[f.Name] = opt
						}
					}
				})
			case "checkbox":
				checked := strings.EqualFold(cw.promptApp.values[f.Name], "true")
				if mgo.Checkbox(c, &checked, label).Changed() {
					if checked {
						cw.promptApp.values[f.Name] = "true"
					} else {
						cw.promptApp.values[f.Name] = "false"
					}
				}
			default:
				in := kit.TextInput(c, &val, kit.TextInputOptions{
					Label: label, Placeholder: f.Default,
				})
				if in.Changed() {
					cw.promptApp.values[f.Name] = val
				}
			}
		}
		if cw.promptApp.err != "" {
			mgo.Text(c, cw.promptApp.err).FontSize(caption).TextColor(k.Danger)
		}
		mgo.Text(c, "生成后会填入输入框，可继续修改后再发送。").FontSize(caption).TextColor(k.TextMuted)
	})
	if cancel {
		cw.promptApp = promptAppState{}
		return
	}
	if !submit {
		return
	}
	fields := make([]promptapps.Field, 0, len(app.Fields))
	for _, f := range app.Fields {
		fields = append(fields, promptapps.Field{Name: f.Name, Required: f.Required, Default: f.Default})
	}
	values := map[string]string{}
	for k, v := range cw.promptApp.values {
		values[k] = v
	}
	if missing := promptapps.Validate(app.Template, fields, values); len(missing) > 0 {
		cw.promptApp.err = "请填写必填字段：" + strings.Join(missing, ", ")
		return
	}
	text := promptapps.Render(app.Template, values)
	if cw.promptApp.newChat {
		cw.insertNewPrompt(text)
	} else if cw.promptApp.draft != nil {
		*cw.promptApp.draft = text
		cw.flushDrafts()
	}
	cw.promptApp = promptAppState{}
	cw.toast("已填入提示词："+app.Name, mcore.SeveritySuccess)
	cw.invalidate()
}

func (cw *ChatWindow) insertNewPrompt(text string) {
	cw.startNewChat()
	if cw.create.draft != "" {
		cw.create.draft += "\n\n"
	}
	cw.create.draft += text
	cw.flushDrafts()
	cw.invalidate()
}
