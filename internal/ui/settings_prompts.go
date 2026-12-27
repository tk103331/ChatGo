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

// promptEditState is the inline editor shared by Prompt templates and
// Prompt Apps.
type promptEditState struct {
	open        bool
	kind        string // prompt | app
	editing     int
	name        string
	description string
	content     string
}

func (cw *ChatWindow) promptsTab(c *mgo.Context) {
	if cw.cfg == nil {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mgo.Column(c).Gap(u * 3).MaxWidth(760).Children(func() {
			mgo.Column(c).Gap(u * 2).Children(func() {
				mgo.Row(c).FillWidth().AlignItems(mgo.Center).Children(func() {
					mgo.Column(c).Grow(1).MinWidth(0).Gap(u / 2).Children(func() {
						mgo.Text(c, "提示词").FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
						mgo.Text(c, "在输入框输入 / 从斜杠菜单插入，适合常用指令和固定格式要求。").
							FontSize(small).TextColor(k.TextMuted)
					})
					if kit.Button(c, "新增提示词", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus")}).Clicked() {
						cw.openPromptEditor("prompt", -1)
					}
				})
				if cw.settings.promptEdit.open && cw.settings.promptEdit.kind == "prompt" {
					cw.promptEditor(c)
				}
				if len(cw.cfg.Prompts) == 0 {
					mgo.Text(c, "还没有提示词。添加后可在输入框通过 /prompt-名称 插入。").
						FontSize(small).TextColor(k.TextMuted)
				}
				for i, p := range cw.cfg.Prompts {
					i, p := i, p
					cw.promptCard(c, p.Name, p.Content, func() { cw.openPromptEditor("prompt", i) }, func() {
						cw.cfg.Prompts = append(cw.cfg.Prompts[:i], cw.cfg.Prompts[i+1:]...)
						_ = config.SaveConfig(cw.cfg)
						if cw.settings.promptEdit.open && cw.settings.promptEdit.kind == "prompt" && cw.settings.promptEdit.editing == i {
							cw.settings.promptEdit = promptEditState{}
						}
						cw.toast("已删除提示词", mcore.SeveritySuccess)
					})
				}
			})

			mgo.Box(c).FillWidth().Height(1).Background(k.Border)

			mgo.Column(c).Gap(u * 2).Children(func() {
				mgo.Row(c).FillWidth().AlignItems(mgo.Center).Children(func() {
					mgo.Column(c).Grow(1).MinWidth(0).Gap(u / 2).Children(func() {
						mgo.Text(c, "提示词应用").FontWeight(600).FontSize(mcore.FontSize(c, mtheme.H3Size))
						mgo.Text(c, "带 {{变量}} 的表单模板；保存时会按模板里的变量自动生成输入字段（可在 config.yaml 中进一步调整类型/默认值）。").
							FontSize(small).TextColor(k.TextMuted)
					})
					if kit.Button(c, "新增应用", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("plus")}).Clicked() {
						cw.openPromptEditor("app", -1)
					}
				})
				if cw.settings.promptEdit.open && cw.settings.promptEdit.kind == "app" {
					cw.promptEditor(c)
				}
				if len(cw.cfg.PromptApps) == 0 {
					mgo.Text(c, "还没有提示词应用。添加后可在输入框通过 /app-名称 打开填报表单。").
						FontSize(small).TextColor(k.TextMuted)
				}
				for i, app := range cw.cfg.PromptApps {
					i, app := i, app
					desc := app.Description
					if desc == "" {
						desc = "提示词应用"
					}
					cw.promptCard(c, app.Name+" · "+desc, app.Template, func() { cw.openPromptEditor("app", i) }, func() {
						cw.cfg.PromptApps = append(cw.cfg.PromptApps[:i], cw.cfg.PromptApps[i+1:]...)
						_ = config.SaveConfig(cw.cfg)
						if cw.settings.promptEdit.open && cw.settings.promptEdit.kind == "app" && cw.settings.promptEdit.editing == i {
							cw.settings.promptEdit = promptEditState{}
						}
						cw.toast("已删除提示词应用", mcore.SeveritySuccess)
					})
				}
			})
		})
	})
}

func (cw *ChatWindow) promptCard(c *mgo.Context, title, body string, edit, remove func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	card := mgo.Column(c).FillWidth().Gap(u).Padding(u * 2).Radius(mtheme.ControlRadius).Background(k.Surface)
	card.Children(func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
			mgo.Text(c, title).FontWeight(600).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			if mcore.IconAction(c, icons.Must("pencil"), "编辑").Clicked() {
				edit()
			}
			if mcore.IconAction(c, icons.Must("x"), "删除").Clicked() {
				remove()
			}
		})
		preview := strings.TrimSpace(body)
		if preview != "" {
			mgo.Text(c, preview).FontSize(small).TextColor(k.TextMuted).MaxLines(2)
		}
	})
}

func (cw *ChatWindow) openPromptEditor(kind string, index int) {
	f := promptEditState{open: true, kind: kind, editing: index}
	if index >= 0 {
		if kind == "prompt" && index < len(cw.cfg.Prompts) {
			f.name = cw.cfg.Prompts[index].Name
			f.content = cw.cfg.Prompts[index].Content
		}
		if kind == "app" && index < len(cw.cfg.PromptApps) {
			app := cw.cfg.PromptApps[index]
			f.name = app.Name
			f.description = app.Description
			f.content = app.Template
		}
	}
	cw.settings.promptEdit = f
	cw.invalidate()
}

func (cw *ChatWindow) promptEditor(c *mgo.Context) {
	f := &cw.settings.promptEdit
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	title := "编辑提示词"
	if f.kind == "app" {
		title = "编辑提示词应用"
	}
	if f.editing < 0 {
		title = strings.Replace(title, "编辑", "新增", 1)
	}
	card := mgo.Column(c).FillWidth().Gap(u * 2).Padding(u * 2).Radius(mtheme.ControlRadius).
		Background(k.Selection)
	card.Children(func() {
		mgo.Text(c, title).FontWeight(600)
		kit.TextInput(c, &f.name, kit.TextInputOptions{Label: "名称", Placeholder: "名称，例如 code-review 或 translator"})
		if f.kind == "app" {
			kit.TextInput(c, &f.description, kit.TextInputOptions{Label: "说明（可选）", Placeholder: "说明（可选）：简短说明这个应用做什么"})
			kit.TextArea(c, &f.content, kit.TextAreaOptions{
				Label: "模板", Placeholder: "模板，例如：把以下内容翻译成 {{language}}：\n\n{{text}}",
				MinHeight: u * 24, MaxHeight: u * 60,
			})
		} else {
			kit.TextArea(c, &f.content, kit.TextAreaOptions{
				Label: "内容", Placeholder: "提示词内容：插入到输入框的文本",
				MinHeight: u * 20, MaxHeight: u * 50,
			})
		}
		if f.kind == "app" {
			if vars := promptapps.Placeholders(f.content); len(vars) > 0 {
				mgo.Text(c, "检测到变量："+strings.Join(vars, "、")).FontSize(small).TextColor(k.TextMuted)
			}
		}
		mgo.Row(c).Gap(u).Children(func() {
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary}).Clicked() {
				cw.savePromptEditor()
				return
			}
			if kit.Button(c, "取消", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
				cw.settings.promptEdit = promptEditState{}
				cw.invalidate()
			}
		})
	})
}

func (cw *ChatWindow) savePromptEditor() {
	f := &cw.settings.promptEdit
	name := strings.TrimSpace(f.name)
	content := strings.TrimSpace(f.content)
	if name == "" || content == "" {
		cw.toast("名称和内容不能为空", mcore.SeverityWarning)
		return
	}
	if f.kind == "app" {
		app := config.PromptApp{Name: name, Description: strings.TrimSpace(f.description), Template: content}
		if f.editing >= 0 && f.editing < len(cw.cfg.PromptApps) {
			app = cw.cfg.PromptApps[f.editing]
			app.Name, app.Description, app.Template = name, strings.TrimSpace(f.description), content
		} else {
			app.ID = "app-" + cw.newID()
		}
		if app.ID == "" {
			app.ID = "app-" + cw.newID()
		}
		oldFields := map[string]config.PromptAppField{}
		for _, field := range app.Fields {
			oldFields[field.Name] = field
		}
		app.Fields = nil
		for _, p := range promptapps.Placeholders(content) {
			field := config.PromptAppField{Name: p, Label: p, Type: "text", Required: true}
			if old, ok := oldFields[p]; ok {
				field = old
			}
			app.Fields = append(app.Fields, field)
		}
		if f.editing >= 0 && f.editing < len(cw.cfg.PromptApps) {
			cw.cfg.PromptApps[f.editing] = app
		} else {
			cw.cfg.PromptApps = append(cw.cfg.PromptApps, app)
		}
	} else {
		prompt := config.PromptTemplate{Name: name, Content: content}
		if f.editing >= 0 && f.editing < len(cw.cfg.Prompts) {
			cw.cfg.Prompts[f.editing] = prompt
		} else {
			cw.cfg.Prompts = append(cw.cfg.Prompts, prompt)
		}
	}
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.fail("保存失败：" + err.Error())
		return
	}
	cw.settings.promptEdit = promptEditState{}
	cw.toast("已保存提示词", mcore.SeveritySuccess)
	cw.invalidate()
}
