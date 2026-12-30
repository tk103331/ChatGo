package ui

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"chatgo/internal/agentimport"
	"chatgo/internal/config"
	"chatgo/pkg/models"

	cmotion "github.com/ELY-Open-Source/CrychicUI/motion"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"

	"gopkg.in/yaml.v3"
)

// skill is one discovered SKILL.md on disk.
type skill struct {
	ID          string
	Name        string
	Description string
	Path        string
	Source      string
	Body        string
}

type skillFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// skillDirs are the directories scanned for skills: ~/.chatgo/skills, which
// ChatGo owns and imports into, then the shared ~/.agents/skills. Skills of
// other agents are brought in explicitly through the import dialog instead of
// being read in place, so ChatGo's own copy is the one that runs.
func skillDirs() []string { return agentimport.SearchDirs() }

func skillSourceLabel(source string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(source, home) {
		return "~" + source[len(home):]
	}
	return source
}

// loadSkills scans the skill directories, deduplicating by name.
func (cw *ChatWindow) loadSkills() {
	seenPath := map[string]bool{}
	seenName := map[string]bool{}
	var out []skill
	for _, dir := range skillDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			path := filepath.Join(dir, e.Name(), "SKILL.md")
			data, err := os.ReadFile(path)
			if err != nil || seenPath[path] {
				continue
			}
			seenPath[path] = true
			s := parseSkill(path, dir, data)
			key := strings.ToLower(s.Name)
			if seenName[key] {
				continue
			}
			seenName[key] = true
			out = append(out, s)
		}
	}
	if cw.plugins != nil {
		for _, ps := range cw.plugins.Skills() {
			key := strings.ToLower(ps.Name)
			if seenName[key] {
				continue
			}
			seenName[key] = true
			out = append(out, skill{
				ID: ps.ID, Name: ps.Name, Description: ps.Description,
				Path: ps.Path, Source: ps.Source, Body: ps.Body,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	cw.skills.mu.Lock()
	defer cw.skills.mu.Unlock()
	cw.skills.list = out
	cw.skills.filesFor, cw.skills.fileBodyOf = "", ""
	cw.skills.loaded = true
	// A skill seen for the first time starts enabled; after that the user's
	// toggle wins, which is what SkillsKnown remembers.
	changed := false
	for _, s := range out {
		if containsStr(cw.cfg.SkillsKnown, s.ID) {
			continue
		}
		cw.cfg.SkillsKnown = append(cw.cfg.SkillsKnown, s.ID)
		changed = true
		if !containsStr(cw.cfg.SkillsEnabled, s.ID) {
			cw.cfg.SkillsEnabled = append(cw.cfg.SkillsEnabled, s.ID)
		}
	}
	if changed {
		if err := config.SaveConfig(cw.cfg); err != nil {
			cw.toastErrorDetail("新 Skill 的启用状态仅本次有效", err.Error())
		}
	}
}

func parseSkill(path, source string, data []byte) skill {
	s := skill{ID: path, Path: path, Source: source, Name: filepath.Base(filepath.Dir(path))}
	body := strings.TrimSpace(string(data))
	if strings.HasPrefix(body, "---") {
		rest := body[3:]
		if i := strings.Index(rest, "\n---"); i >= 0 {
			var f skillFrontmatter
			if err := yaml.Unmarshal([]byte(rest[:i]), &f); err == nil {
				if f.Name != "" {
					s.Name = f.Name
				}
				s.Description = f.Description
			}
			body = strings.TrimSpace(rest[i+4:])
		}
	}
	s.Body = body
	return s
}

func (cw *ChatWindow) skillsPage(c *mgo.Context) {
	if !cw.skills.loaded {
		cw.loadSkills()
	}
	if len(cw.skills.list) == 0 {
		pageShell(c, "Skill", "为 Agent 扩展可复用的专业工作流与提示指令。", func() {
			if kit.Button(c, "导入", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("arrow-down")}).Clicked() {
				cw.openImportDialog(importSkills)
			}
			if kit.Button(c, "重新扫描", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw")}).Clicked() {
				cw.loadSkills()
			}
		}, func() {
			cw.skillsEmptyState(c)
		})
		cw.importDialog(c)
		return
	}
	mgo.Row(c).Fill().MinWidth(0).MinHeight(0).AlignItems(mgo.Stretch).Children(func() {
		cw.skillsList(c)
		cw.skillViewer(c)
	})
	cw.importDialog(c)
}

func (cw *ChatWindow) skillsEmptyState(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Column(c).Grow(1).AlignItems(mgo.Center).Justify(mgo.Center).Gap(u * 2).Children(func() {
		icons.DrawKubaiBadge(c, "brain", 72, 38, k.Accent, true, false)
		mgo.Text(c, "未发现 Skill").
			FontSize(mcore.FontSize(c, mtheme.H3Size)).TextColor(k.TextMuted)
		mgo.Text(c, "将 SKILL.md 放入以下任意目录后重新扫描").TextColor(k.TextMuted).
			FontSize(mcore.FontSize(c, mtheme.CaptionSize))
		mgo.Column(c).Gap(u).AlignItems(mgo.Start).Children(func() {
			for _, dir := range skillDirs() {
				mgo.Text(c, dir).Font(mtheme.MonoFont).
					FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
			}
		})
		mgo.Row(c).Gap(u * 2).AlignItems(mgo.Center).Children(func() {
			if kit.Button(c, "从其他 Agent 导入", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("arrow-down")}).Clicked() {
				cw.openImportDialog(importSkills)
			}
			if kit.Button(c, "重新扫描", kit.ButtonOptions{Variant: kit.Outline, Icon: icons.Must("refresh-cw")}).Clicked() {
				cw.loadSkills()
			}
		})
	})
}

func (cw *ChatWindow) skillsList(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	width := float32(304)
	if managementColumns(c) == 1 {
		width = 216
	}
	border := k.Border
	nav := mgo.Column(c).Width(width).Shrink(0).FillHeight().Background(k.Surface).
		Padding(u*4, u*3, u*3, u*3).Gap(u * 2)
	nav.Draw(func(p *mgo.Painter, r mgo.Rect) {
		p.Fill(mgo.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, border, 0)
	})
	nav.Children(func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
			mgo.Text(c, "Skill").FontSize(mcore.FontSize(c, mtheme.H2Size)).FontWeight(600).Grow(1)
			mgo.Text(c, "共 "+strconv.Itoa(len(cw.skills.list))+" 个").TextColor(k.TextMuted).
				FontSize(mcore.FontSize(c, mtheme.CaptionSize))
		})
		mgo.Row(c).FillWidth().Gap(u).Children(func() {
			if kit.Button(c, "导入", kit.ButtonOptions{Variant: kit.Primary, Icon: icons.Must("arrow-down")}).Grow(1).Clicked() {
				cw.openImportDialog(importSkills)
			}
			if kit.Button(c, "重新扫描", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw")}).Clicked() {
				cw.loadSkills()
			}
		})
		st := &cw.skills
		old, filter := st.query, st.filter
		in := kit.SearchInput(c, &st.query, kit.SearchInputOptions{Label: "搜索 Skill", Placeholder: "名称、描述、来源"})
		in.Element.FillWidth()
		if c.Shortcut(mgo.Cmd, mgo.KeyF) {
			in.Input.Focus()
		}
		kit.SegmentedControl(c, &st.filter, []kit.Segment{{Label: "全部"}, {Label: "启用"}, {Label: "禁用"}}, kit.SegmentedControlOptions{Label: "Skill 状态", Equal: true}).FillWidth()
		items := cw.filteredSkills()
		if old != st.query || filter != st.filter {
			st.listState = mgo.ListState{}
		}
		if st.query != "" || st.filter != 0 {
			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Children(func() {
				mgo.Text(c, taskCount(len(items), len(st.list))).Grow(1).
					FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
				if kit.Button(c, "重置", kit.ButtonOptions{Variant: kit.Ghost}).Clicked() {
					st.query, st.filter, st.listState = "", 0, mgo.ListState{}
				}
			})
		}
		if len(items) == 0 {
			st.sel = ""
			emptyFilterHint(c, "没有匹配的 Skill")
			return
		}
		idx := slices.IndexFunc(items, func(s skill) bool { return s.ID == st.sel })
		switch {
		case in.Input.Shortcut(0, mgo.KeyDown):
			idx = min(idx+1, len(items)-1)
		case in.Input.Shortcut(0, mgo.KeyUp):
			idx = max(0, idx-1)
		case in.Submitted(), idx < 0:
			idx = 0
		}
		if st.sel != items[idx].ID {
			st.sel = items[idx].ID
			st.listState.ScrollTo(idx, mgo.Start)
		}
		mgo.List(c, &cw.skills.listState, len(items), func(i int) {
			s := items[i]
			selected := cw.skills.sel == s.ID
			enabled := cw.skillEnabled(s.ID)
			b := mgo.ButtonBase(c).Key(s.ID).FillWidth().MinHeight(mcore.Density(c).ControlHeight()).
				Padding(u*1.75, u*3).Gap(u * 1.5).AlignItems(mgo.Center).Justify(mgo.Start).
				Radius(mtheme.ControlRadius).TextColor(k.Text).
				FocusRing(false).Cursor(mgo.CursorPointer).Transition(mcore.ColorFade)
			if selected {
				b.Background(k.Selection)
			} else if b.Hovered() {
				b.Background(k.SurfaceHover)
			}
			accent, focus := k.Accent, k.Focus
			ringVisible := b.FocusVisible()
			b.DrawOver(func(p *mgo.Painter, r mgo.Rect) {
				if selected {
					barW, inset := float32(3), u*1.5
					if r.H > inset*2 {
						p.Fill(mgo.Rect{X: r.X + 3, Y: r.Y + inset, W: barW, H: r.H - 2*inset}, accent, barW/2)
					}
				}
				if ringVisible {
					mcore.FocusRing(p, r, mtheme.ControlRadius, focus)
				}
			})
			b.Children(func() {
				icon, iconColor := "brain", k.TextMuted
				if enabled {
					icon, iconColor = "circle-check", k.Success
				}
				icons.DrawKubai(c, icon, 16, iconColor, enabled, b.Hovered()).Shrink(0)
				mgo.Column(c).Gap(u / 2).MinWidth(0).Grow(1).Children(func() {
					name := mgo.Text(c, s.Name).FontWeight(600).TextColor(k.Text).SingleLine().MinWidth(0).Ellipsis("…")
					if !enabled {
						name.TextColor(k.TextMuted)
					}
					if s.Description != "" {
						mgo.Text(c, s.Description).TextColor(k.TextMuted).
							FontSize(mcore.FontSize(c, mtheme.CaptionSize)).MaxLines(1).Ellipsis("…")
					}
				})
			})
			if b.Clicked() {
				if cw.skills.sel != s.ID {
					sound.Play(sound.Select)
				}
				cw.skills.sel = s.ID
			}
		}).Grow(1).MinHeight(0)
	})
}

func (cw *ChatWindow) filteredSkills() []skill {
	q := strings.Fields(strings.ToLower(cw.skills.query))
	if len(q) == 0 && cw.skills.filter == 0 {
		return cw.skills.list
	}
	var out []skill
	for _, s := range cw.skills.list {
		if cw.skills.filter != 0 && cw.skillEnabled(s.ID) != (cw.skills.filter == 1) {
			continue
		}
		if matchesAllWords(q, s.Name, s.Description, s.Source, skillSourceLabel(s.Source), s.Path) {
			out = append(out, s)
		}
	}
	return out
}

func (cw *ChatWindow) skillViewer(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Column(c).Grow(1).MinWidth(0).MinHeight(0).Padding(u * 6).Children(func() {
		mgo.Column(c).Fill().MinWidth(0).MaxWidth(settingsMaxWidth).AlignSelf(mgo.Center).Gap(u * 3).Children(func() {
			var s *skill
			for i := range cw.skills.list {
				if cw.skills.list[i].ID == cw.skills.sel {
					s = &cw.skills.list[i]
				}
			}
			if s == nil {
				mgo.Column(c).Grow(1).AlignItems(mgo.Center).Justify(mgo.Center).Gap(u * 2).Children(func() {
					icons.DrawKubaiBadge(c, "brain", 60, 32, k.Accent, true, false)
					mgo.Text(c, "从左侧选择一个 Skill 查看详情").TextColor(k.TextMuted)
				})
				return
			}
			cardShell(c, "skill-head:"+s.ID, func() {
				mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u * 1.5).Children(func() {
					mgo.Text(c, s.Name).
						FontSize(mcore.FontSize(c, mtheme.H2Size)).FontWeight(600).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					on := cw.skillEnabled(s.ID)
					mgo.Text(c, "启用").FontSize(caption).TextColor(k.TextMuted).Shrink(0)
					if mgo.Switch(c, &on).Label("启用").Changed() {
						cw.setSkillEnabled(s.ID, on)
					}
				})
				if s.Description != "" {
					mgo.Text(c, s.Description).FontSize(caption).TextColor(k.TextMuted).MaxLines(3)
				}
				mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Wrap().Children(func() {
					uiTag(c, skillSourceLabel(s.Source))
					mgo.Text(c, filepath.Base(s.Path)).Font(mtheme.MonoFont).FontSize(caption).
						TextColor(k.TextMuted).SingleLine().Ellipsis("…").Tooltip(s.Path)
				})
			})
			if s.Path == "" {
				mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() { kit.MarkdownView(c, s.Body) })
				return
			}
			dir := filepath.Dir(s.Path)
			if cw.skills.filesFor != s.ID {
				cw.skills.files = listSkillFiles(dir)
				cw.skills.filesFor = s.ID
				cw.skills.fileSel = "SKILL.md"
				cw.skills.fileBodyOf = ""
			}
			if cw.skills.fileSel == "" {
				cw.skills.fileSel = "SKILL.md"
			}
			if len(cw.skills.files) > 1 {
				mgo.Column(c).FillWidth().Gap(u).Children(func() {
					mgo.Text(c, "附带文件").FontSize(caption).FontWeight(600).TextColor(k.TextMuted)
					mgo.Column(c).FillWidth().
						Radius(mtheme.CardRadius).Background(k.Surface).Border(mtheme.BorderWidth, k.Border).
						Padding(u, u*2).Children(func() {
						mgo.Scroll(c).MaxHeight(u * 36).Children(func() {
							cw.skillFileTree(c, dir)
						})
					})
				})
			}
			if cw.skills.fileBodyOf != cw.skills.fileSel {
				data, err := skillPreview(dir, cw.skills.fileSel)
				if err != nil {
					cw.skills.fileBody = "读取失败：" + err.Error()
				} else {
					cw.skills.fileBody = data
				}
				cw.skills.fileBodyOf = cw.skills.fileSel
			}
			scrollSt := mgo.Local(c.Root(), "skill-doc-scroll:"+s.ID+":"+cw.skills.fileSel, func() mgo.ScrollState { return mgo.ScrollState{} })
			if scrollSt.MaxY > 0 {
				cmotion.ScrollProgress(c, "阅读进度", scrollSt).Height(2.5)
			}
			mgo.Scroll(c).Grow(1).MinHeight(0).TrackScroll(scrollSt).Children(func() {
				if strings.HasSuffix(strings.ToLower(cw.skills.fileSel), ".md") {
					kit.MarkdownView(c, cw.skills.fileBody)
				} else {
					mgo.Text(c, cw.skills.fileBody).Font(mtheme.MonoFont).FontSize(caption)
				}
			})
		})
	})
}

func skillPreview(dir, name string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Stat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "仅支持预览普通文件", nil
	}
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	const limit = 128 << 10
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return "", err
	}
	if slices.Contains(b, byte(0)) {
		return "二进制文件，无法预览", nil
	}
	if len(b) > limit {
		return strings.ToValidUTF8(string(b[:limit]), "�") + "\n\n仅预览前 128 KiB", nil
	}
	return string(b), nil
}

func (cw *ChatWindow) skillFileTree(c *mgo.Context, dir string) {
	select_ := func(f string) {
		cw.skills.fileSel = f
		cw.skills.fileBodyOf = ""
	}
	skillTreeInto(c, dir, "", cw.skills.files, cw.skills.fileSel, select_)
}

// skillTreeInto renders files of a directory as a tree of folders and files.
func skillTreeInto(c *mgo.Context, dir, prefix string, files []string, sel string, onSelect func(string)) {
	u := mcore.Density(c).Unit()
	var root []string
	sub := map[string][]string{}
	for _, f := range files {
		if i := strings.IndexByte(f, '/'); i >= 0 {
			sub[f[:i]] = append(sub[f[:i]], f[i+1:])
		} else {
			root = append(root, f)
		}
	}
	sort.Strings(root)
	for _, f := range root {
		skillFileButton(c, prefix+f, sel, onSelect)
	}
	names := make([]string, 0, len(sub))
	for n := range sub {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		n := name
		open := mgo.Local(c.Root(), "skilldir:"+dir+"/"+prefix+n, func() bool { return false })
		kit.Collapsible(c, open, kit.CollapsibleOptions{Title: n}, func() {
			mgo.Column(c).Margin(0, 0, 0, u*3).Children(func() {
				skillTreeInto(c, dir, prefix+n+"/", sub[n], sel, onSelect)
			})
		})
	}
}

func skillFileButton(c *mgo.Context, rel, sel string, onSelect func(string)) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	b := mgo.ButtonBase(c).Row().FillWidth().MinHeight(mtheme.MinHitSize).
		Padding(u*0.5, u*1.5).Gap(u).AlignItems(mgo.Center).Justify(mgo.Start).
		Radius(mtheme.ControlRadius).Label(rel)
	switch {
	case sel == rel:
		b.Background(k.Selection).TextColor(k.Accent)
	case b.Hovered():
		b.Background(k.SurfaceHover)
	}
	b.Children(func() {
		mgo.Icon(c, icons.Must("file-text")).Size(14, 14).TextColor(k.TextMuted).Shrink(0)
		mgo.Text(c, filepath.Base(rel)).SingleLine().MinWidth(0).Ellipsis("…")
	})
	if b.Clicked() {
		onSelect(rel)
	}
}

// listSkillFiles lists a skill directory's files, relative and sorted.
func listSkillFiles(dir string) []string {
	var files []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != dir && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		if rel, err := filepath.Rel(dir, path); err == nil {
			files = append(files, rel)
		}
		if len(files) >= 300 {
			return filepath.SkipAll
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func (cw *ChatWindow) skillIDsByName(names []string) []string {
	if !cw.skills.loaded {
		cw.loadSkills()
	}
	var out []string
	for _, n := range names {
		for i := range cw.skills.list {
			// Agents may name a skill by its display name or its stable id.
			if cw.skills.list[i].Name == n || cw.skills.list[i].ID == n {
				out = append(out, cw.skills.list[i].ID)
			}
		}
	}
	return out
}

func (cw *ChatWindow) skillEnabled(id string) bool {
	return containsStr(cw.cfg.SkillsEnabled, id)
}

// skillRuntime reports whether a skill is switched on for the active agent;
// unknown skills default on.
func (cw *ChatWindow) skillRuntime(id string) bool {
	if v, ok := cw.skillOn[id]; ok {
		return v
	}
	return true
}

func (cw *ChatWindow) setSkillEnabled(id string, on bool) {
	cw.skills.mu.Lock()
	defer cw.skills.mu.Unlock()
	before, known := cw.cfg.SkillsEnabled, cw.cfg.SkillsKnown
	cw.cfg.SkillsEnabled = setTool(slices.Clone(before), id, on)
	if !containsStr(cw.cfg.SkillsKnown, id) {
		cw.cfg.SkillsKnown = append(cw.cfg.SkillsKnown, id)
	}
	if err := config.SaveConfig(cw.cfg); err != nil {
		cw.cfg.SkillsEnabled, cw.cfg.SkillsKnown = before, known
		cw.toastErrorDetail("保存 Skill 状态失败", err.Error())
		return
	}
	cw.clientDirty.Store(true)
}

// skillPrompt returns the Skill context for the conversation on screen.
// With auto selection (the default) it lists every available Skill's name and
// description and loads only the explicitly pinned or query-matched bodies;
// turning auto selection off restores injecting every enabled Skill body.
func (cw *ChatWindow) skillPrompt() string {
	if cw.cur == nil {
		return ""
	}
	return cw.skillPromptFor(cw.cur, lastHumanText(cw.cur))
}

// setSkillRuntime records an explicit per-session Skill toggle from the tool
// menu. Turning a Skill on pins its body for this session.
func (cw *ChatWindow) setSkillRuntime(id string, on bool) {
	if cw.skillOn == nil {
		cw.skillOn = map[string]bool{}
	}
	cw.skillOn[id] = on
	if cw.skillPinned == nil {
		cw.skillPinned = map[string]bool{}
	}
	if on {
		cw.skillPinned[id] = true
	} else {
		delete(cw.skillPinned, id)
	}
}

// lastHumanText returns the content of the newest human message.
func lastHumanText(conv *models.Conversation) string {
	if conv == nil {
		return ""
	}
	for i := len(conv.Messages) - 1; i >= 0; i-- {
		if conv.Messages[i].IsHuman() && strings.TrimSpace(conv.Messages[i].Content) != "" {
			return conv.Messages[i].Content
		}
	}
	return ""
}

// agentSkillPrompt returns the skill bodies a background task runs with: the
// globally enabled skills, narrowed to a custom agent's whitelist. The
// per-chat toggles belong to the window's current conversation, so they do
// not apply here. ACP agents manage their own skills.
func (cw *ChatWindow) agentSkillPrompt(agent string) string {
	if strings.HasPrefix(agent, "acp:") {
		return ""
	}
	cw.skills.mu.RLock()
	loaded := cw.skills.loaded
	list := cw.skills.list
	enabled := cw.cfg.SkillsEnabled
	cw.skills.mu.RUnlock()
	if !loaded {
		return ""
	}
	var allow map[string]bool
	if name, ok := strings.CutPrefix(agent, "agent:"); ok {
		def, found := cw.agentByName(name)
		if !found {
			return ""
		}
		allow = make(map[string]bool, len(def.Skills))
		for _, n := range def.Skills {
			allow[n] = true
		}
	}
	var parts []string
	for _, s := range list {
		if s.Body == "" || !containsStr(enabled, s.ID) {
			continue
		}
		if allow != nil && !allow[s.Name] {
			continue
		}
		parts = append(parts, "## Skill: "+s.Name+"\n\n"+s.Body)
	}
	return strings.Join(parts, "\n\n")
}

// skillByID returns the loaded skill with the given ID.
func (cw *ChatWindow) skillByID(id string) *skill {
	if !cw.skills.loaded {
		cw.loadSkills()
	}
	for i := range cw.skills.list {
		if cw.skills.list[i].ID == id {
			return &cw.skills.list[i]
		}
	}
	return nil
}

type skillsState struct {
	// mu guards list and loaded against the background tasks that build a
	// system prompt while the Skill page reloads the list.
	mu        sync.RWMutex
	list      []skill
	loaded    bool
	sel       string
	query     string
	filter    int
	listState mgo.ListState

	files      []string
	filesFor   string
	fileSel    string
	fileBody   string
	fileBodyOf string
	menuQuery  string
}

func newSkillsState() skillsState { return skillsState{} }
