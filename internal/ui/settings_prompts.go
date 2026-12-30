package ui

import (
	"slices"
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
	fields      []config.PromptAppField
}

func (cw *ChatWindow) promptsTab(c *mgo.Context) {
	if cw.cfg == nil {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	if cw.settings.promptEdit.open {
		settingsScroll(c, func() { cw.promptEditor(c) })
		return
	}
	filter := &cw.settings.promptFilter
	settingsColumn(c, func() {
		settingsHeader(c, "提示词与提示词应用", "在输入框输入 / 插入常用提示词，或通过带变量的表单应用快速生成提示词。", nil)
		words := filter.settingsBar(c, "搜索名称、内容、说明或变量", "全部", "提示词", "应用")
		count := 0
		mgo.Scroll(c).Key("prompt-list").Grow(1).MinHeight(0).Children(func() {
			mgo.Column(c).FillWidth().Gap(u*3).Padding(0, 0, u*6, 0).Children(func() {
				if filter.status != 2 {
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
						if len(cw.cfg.Prompts) == 0 {
							mgo.Text(c, "还没有提示词。添加后可在输入框通过 /prompt-名称 插入。").
								FontSize(small).TextColor(k.TextMuted)
						}
						for i, p := range cw.cfg.Prompts {
							if !matchesAllWords(words, p.Name, p.Content, "/prompt-"+skillToken(p.Name)) {
								continue
							}
							count++
							cw.promptCard(c, "prompt", i, p.Name, "/prompt-"+skillToken(p.Name), p.Content)
						}
					})

				}
				if filter.status == 0 {
					mgo.Box(c).FillWidth().Height(1).Background(k.Border)
				}
				if filter.status != 1 {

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
						if len(cw.cfg.PromptApps) == 0 {
							mgo.Text(c, "还没有提示词应用。添加后可在输入框通过 /app-名称 打开填报表单。").
								FontSize(small).TextColor(k.TextMuted)
						}
						for i, app := range cw.cfg.PromptApps {
							fields := make([]string, 0, len(app.Fields)*2+4)
							fields = append(fields, app.Name, app.Description, app.Template, "/app-"+skillToken(app.Name))
							for _, fl := range app.Fields {
								fields = append(fields, fl.Name, fl.Label)
							}
							if !matchesAllWords(words, fields...) {
								continue
							}
							count++
							desc := app.Description
							if desc == "" {
								desc = "提示词应用"
							}
							cw.promptCard(c, "app", i, app.Name+" · "+desc, "/app-"+skillToken(app.Name), app.Template)
						}
					})
				}
				if count == 0 && len(words) > 0 {
					emptyFilterHint(c, "没有匹配的提示词或应用")
				}
			})
		})
	})
}

func (cw *ChatWindow) promptCard(c *mgo.Context, kind string, index int, title, slashCmd, body string) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	small := mcore.FontSize(c, mtheme.CaptionSize)
	iconName := "prompts"
	if kind == "app" {
		iconName = "sparkles"
	}
	cardShell(c, kind+":"+itoa(index)+":"+title, func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u * 1.5).Children(func() {
			icons.DrawKubaiBadge(c, iconName, 26, 15, k.Accent, true, false)
			mgo.Text(c, title).FontWeight(600).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			if slashCmd != "" {
				cmdBtn := mgo.ButtonBase(c).Padding(u/2, u*1.5).Radius(mtheme.ControlRadius).
					Background(k.Background).Border(mtheme.BorderWidth, k.Border).
					Label("复制 " + slashCmd).Tooltip("点击复制斜杠命令：" + slashCmd).
					Cursor(mgo.CursorPointer).Shrink(0)
				if cmdBtn.Hovered() {
					cmdBtn.Background(k.SurfaceHover).BorderColor(k.Border.Mix(k.Accent, 0.45))
				}
				cmdBtn.Children(func() {
					mgo.Text(c, slashCmd).Font(mtheme.MonoFont).FontSize(small - 0.5).TextColor(k.Accent).SingleLine()
				})
				if cmdBtn.Clicked() {
					c.WriteClipboard(slashCmd)
					cw.toast("已复制 "+slashCmd, mcore.SeveritySuccess)
				}
			}
			if mcore.IconAction(c, icons.Must("pencil"), "编辑").Clicked() {
				cw.openPromptEditor(kind, index)
			}
			if mcore.IconAction(c, icons.Must("trash"), "删除").Clicked() {
				cw.askConfirm("删除提示词或应用", "确定删除「"+title+"」？", func() { cw.removePrompt(kind, index) })
			}
		})
		preview := strings.TrimSpace(body)
		if preview != "" {
			mgo.Text(c, preview).FontSize(small).TextColor(k.TextMuted).MaxLines(2)
		}
		mgo.Row(c).Gap(u).Wrap().Children(func() {
			if kit.Button(c, "使用", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("play")}).Tooltip("追加到新会话草稿，不自动发送").Clicked() {
				if kind == "app" {
					cw.openPromptApp(index, cw.cfg.PromptApps[index], &cw.create.draft)
					cw.promptApp.newChat = true
				} else {
					cw.insertNewPrompt(body)
				}
			}
			if kit.Button(c, "创建副本", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("plus")}).Clicked() {
				cw.duplicatePrompt(kind, index)
			}
			if kit.Button(c, "复制全文", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("copy")}).Clicked() {
				c.WriteClipboard(body)
				cw.toast("已复制全文", mcore.SeveritySuccess)
			}
		})
	})
}

func (cw *ChatWindow) removePrompt(kind string, i int) {
	before, apps := cw.cfg.Prompts, cw.cfg.PromptApps
	if kind == "app" {
		if i < 0 || i >= len(apps) {
			return
		}
		cw.cfg.PromptApps = slices.Delete(slices.Clone(apps), i, i+1)
	} else {
		if i < 0 || i >= len(before) {
			return
		}
		cw.cfg.Prompts = slices.Delete(slices.Clone(before), i, i+1)
	}
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.cfg.Prompts, cw.cfg.PromptApps = before, apps
		cw.toastErrorDetail("删除失败", err.Error())
		return
	}
	cw.toast("已删除", mcore.SeveritySuccess)
}

func (cw *ChatWindow) promptNameTaken(kind, name string, except int) bool {
	token := skillToken(strings.ToLower(name))
	if kind == "app" {
		for i, a := range cw.cfg.PromptApps {
			if i != except && skillToken(strings.ToLower(a.Name)) == token {
				return true
			}
		}
	} else {
		for i, p := range cw.cfg.Prompts {
			if i != except && skillToken(strings.ToLower(p.Name)) == token {
				return true
			}
		}
	}
	return false
}

func (cw *ChatWindow) duplicatePrompt(kind string, i int) {
	if kind == "app" && (i < 0 || i >= len(cw.cfg.PromptApps)) || kind != "app" && (i < 0 || i >= len(cw.cfg.Prompts)) {
		return
	}
	cw.openPromptEditor(kind, i)
	f := &cw.settings.promptEdit
	f.editing = -1
	if kind == "app" {
		f.fields = slices.Clone(cw.cfg.PromptApps[i].Fields)
		for j := range f.fields {
			f.fields[j].Options = slices.Clone(f.fields[j].Options)
		}
	}
	base := f.name + " 副本"
	f.name = base
	for n := 2; cw.promptNameTaken(kind, f.name, -1); n++ {
		f.name = base + " " + itoa(n)
	}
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
	expandableCard(c, "prompt:editor", true, func() {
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
			if kit.Button(c, "保存", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("save")}).Clicked() {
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
	if cw.promptNameTaken(f.kind, name, f.editing) {
		cw.fail("斜杠命令已存在，请更换名称")
		return
	}
	before, apps := cw.cfg.Prompts, cw.cfg.PromptApps
	if f.kind == "app" {
		cw.cfg.PromptApps = slices.Clone(apps)
		app := config.PromptApp{Name: name, Description: strings.TrimSpace(f.description), Template: content, Fields: f.fields}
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
		cw.cfg.Prompts = slices.Clone(before)
		prompt := config.PromptTemplate{Name: name, Content: content}
		if f.editing >= 0 && f.editing < len(cw.cfg.Prompts) {
			cw.cfg.Prompts[f.editing] = prompt
		} else {
			cw.cfg.Prompts = append(cw.cfg.Prompts, prompt)
		}
	}
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.cfg.Prompts, cw.cfg.PromptApps = before, apps
		cw.fail("保存失败：" + err.Error())
		return
	}
	cw.settings.promptEdit = promptEditState{}
	cw.toast("已保存提示词", mcore.SeveritySuccess)
	cw.invalidate()
}
