package ui

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	mygo "github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mcore "chatgo/internal/ui/uikit"
	acp "github.com/coder/acp-go-sdk"
)

func (cw *ChatWindow) chatMenus(c *mgo.Context, in kit.InputResult) {
	switch {
	case cw.isACP():
		if _, ok := kit.SlashCommandMenu(c, in, &cw.draft, cw.acpCommands()).Chosen(); ok {
			in.Input.Focus()
			cw.invalidate()
		}
	case cw.isExternalAgent():
		// A remote agent brings its own commands and tools.
	default:
		cmds, tokens := cw.slashSkills()
		cmds = append(cmds, kit.SlashCommand{Name: "compact", Description: "压缩当前会话的历史上下文"})
		cmds = append(cmds, cw.promptSlashCommands()...)
		cmds = append(cmds, cw.promptAppSlashCommands()...)
		cmds = append(cmds, cw.pluginSlashCommands()...)
		if cmd, ok := kit.SlashCommandMenu(c, in, &cw.draft, cmds).Chosen(); ok {
			if cmd.Name == "compact" {
				cw.draft = ""
				cw.compactConversationNow()
				in.Input.Focus()
				return
			}
			if p, ok := findPromptBySlash(cw.cfg, cmd.Name); ok {
				cw.draft = p.Content
				in.Input.Focus()
				cw.invalidate()
				return
			}
			if idx, app, ok := findPromptAppBySlash(cw.cfg, cmd.Name); ok {
				cw.draft = ""
				cw.openPromptApp(idx, app)
				in.Input.Focus()
				return
			}
			if id, ok := tokens[cmd.Name]; ok {
				cw.selectSkill(id)
			} else if pc, ok := cw.findPluginCommand(cmd.Name); ok {
				args := strings.TrimSpace(strings.TrimPrefix(cw.draft, "/"+cmd.Name))
				cw.draft = ""
				cw.runPluginCommand(pc, args)
			}
			in.Input.Focus()
			return
		}
	}
	items, loading := cw.contextItems()
	if it, ok := kit.ContextMentionMenu(c, in, &cw.draft, items, kit.ContextMentionOptions{Loading: loading}).Chosen(); ok {
		cw.insertContextMention(it)
		cw.resolvePluginToken(it.Label)
		in.Input.Focus()
	}
}

func (cw *ChatWindow) acpCommands() []kit.SlashCommand {
	if cw.cur == nil {
		return nil
	}
	cw.acp.mu.Lock()
	rt := cw.acp.convs[cw.cur.ID]
	var cmds []acp.AvailableCommand
	if rt != nil {
		cmds = rt.commands
	}
	cw.acp.mu.Unlock()
	out := make([]kit.SlashCommand, 0, len(cmds))
	for _, c := range cmds {
		if c.Name == "" || strings.ContainsAny(c.Name, " \t\n") {
			continue
		}
		if strings.HasPrefix(strings.ToLower(c.Name), "skill:") {
			continue
		}
		out = append(out, kit.SlashCommand{Name: c.Name, Description: c.Description})
	}
	return out
}

func (cw *ChatWindow) slashSkills() ([]kit.SlashCommand, map[string]string) {
	if cw.cur == nil {
		return nil, nil
	}
	ids := cw.slashSkillIDs()
	cmds := make([]kit.SlashCommand, 0, len(ids))
	tokens := make(map[string]string, len(ids))
	for _, id := range ids {
		s := cw.skillByID(id)
		if s == nil {
			continue
		}
		token := skillToken(s.Name)
		if token == "" {
			continue
		}
		if _, dup := tokens[token]; dup {
			continue
		}
		tokens[token] = id
		cmds = append(cmds, kit.SlashCommand{Name: token, Description: s.Description})
	}
	return cmds, tokens
}

func (cw *ChatWindow) slashSkillIDs() []string {
	if !cw.skills.loaded {
		cw.loadSkills()
	}
	a, ok := cw.currentAgentDef()
	if !ok {
		out := make([]string, 0, len(cw.skills.list))
		for _, s := range cw.skills.list {
			out = append(out, s.ID)
		}
		return out
	}
	var out []string
	for _, id := range cw.skillIDsByName(a.Skills) {
		if cw.skillByID(id) != nil {
			out = append(out, id)
		}
	}
	return out
}

func skillToken(name string) string {
	t := strings.TrimSpace(name)
	return strings.NewReplacer(" ", "-", "\t", "-", "\n", "-").Replace(t)
}

func (cw *ChatWindow) selectSkill(id string) {
	cw.draft = ""
	if id == "" {
		return
	}
	s := cw.skillByID(id)
	name := id
	if s != nil {
		name = s.Name
	}
	if cw.skillOn == nil {
		cw.skillOn = map[string]bool{}
	}
	if cw.skillPinned == nil {
		cw.skillPinned = map[string]bool{}
	}
	cw.skillOn[id] = true
	cw.skillPinned[id] = true
	if !cw.skillEnabled(id) {
		cw.setSkillEnabled(id, true)
	}
	if cw.currentAgent == "" {
		cw.saveChatSelection()
	}
	cw.clientDirty.Store(true)
	cw.toast("已启用 Skill："+name, mcore.SeveritySuccess)
	cw.invalidate()
}

// contextButton opens the system file picker from the composer's leading +.
func (cw *ChatWindow) contextButton(c *mgo.Context) {
	b := kit.IconButton(c, icons.Must("plus"), "添加引用", kit.IconButtonOptions{
		Variant: kit.Ghost,
	})
	if b.Clicked() {
		cw.pickExternalFiles()
	}
}

// openFilesDialog opens the native file picker. Tests replace it to inspect
// the request without showing a dialog.
var openFilesDialog = mygo.Dialog.Open

// pickExternalFiles opens the system file browser and adds every chosen file.
func (cw *ChatWindow) pickExternalFiles() {
	cw.winMu.Lock()
	w := cw.window
	cw.winMu.Unlock()
	go func() {
		paths, err := openFilesDialog(mygo.OpenDialogOptions{
			Parent: w, Title: "选择外部文件", Multiple: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		cw.postMain(func() {
			for _, path := range paths {
				cw.addExternalContext(path)
			}
		})
	}()
}

func (cw *ChatWindow) addExternalContext(path string) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return
	}
	label := cw.workspaceRel(path)
	kind := contextKindOf(filepath.Base(path))
	cw.insertContextMention(kit.ContextItem{ID: label, Label: label, Kind: kind})
}

func (cw *ChatWindow) contextItems() ([]kit.ContextItem, bool) {
	query := mentionQuery(cw.draft)
	items := cw.contextItemsMatching(query)
	web := cw.webContextItems(query)
	pluginItems, loading := cw.pluginContextItems(query)
	out := make([]kit.ContextItem, 0, len(items)+len(web)+len(pluginItems))
	out = append(out, items...)
	out = append(out, web...)
	return append(out, pluginItems...), loading
}

// webContextItems keeps open pages reachable in the @ picker without a
// separate popover on the attachment button.
func (cw *ChatWindow) webContextItems(query string) []kit.ContextItem {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []kit.ContextItem
	for _, tab := range cw.userWebTabs() {
		web := tab.Web
		label := "webview:" + web.ID
		if q != "" && !strings.Contains(strings.ToLower(label+" "+web.Title+" "+web.URL), q) {
			continue
		}
		out = append(out, kit.ContextItem{ID: label, Label: label, Kind: kit.ContextWeb})
	}
	return out
}

func (cw *ChatWindow) contextItemsMatching(query string) []kit.ContextItem {
	root := cw.workspace
	if tab := cw.center.activeTab(); cw.mode == modeHome || (tab != nil && tab.Kind == centerCreate) {
		root = cw.create.ws
		if root != "" && cw.create.wt != "" && cw.create.wt != createNewWorktree {
			root = cw.create.wt
		}
	}
	if root == "" {
		return nil
	}
	if cw.mentionRoot != root {
		cw.mentionRoot = root
		cw.mentionFiles = listWorkspaceFiles(root)
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return cw.mentionFiles
	}
	out := make([]kit.ContextItem, 0, len(cw.mentionFiles))
	for _, it := range cw.mentionFiles {
		if strings.Contains(strings.ToLower(it.Label), q) {
			out = append(out, it)
		}
	}
	return out
}

func (cw *ChatWindow) insertContextMention(it kit.ContextItem) {
	if cw.draft != "" && !strings.HasSuffix(cw.draft, " ") {
		cw.draft += " "
	}
	cw.draft += "@" + it.Label + " "
	cw.invalidate()
}

func mentionQuery(s string) string {
	at := strings.LastIndexByte(s, '@')
	if at < 0 {
		return ""
	}
	q := s[at+1:]
	if strings.ContainsAny(q, " \t\n") {
		return ""
	}
	if at > 0 && !strings.ContainsRune(" \t\n", rune(s[at-1])) {
		return ""
	}
	return q
}

func listWorkspaceFiles(root string) []kit.ContextItem {
	var out []kit.ContextItem
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (name == ".git" || name == "node_modules" || name == "vendor" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			if path == root {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			out = append(out, kit.ContextItem{ID: rel, Label: rel, Kind: kit.ContextDirectory})
			if len(out) >= 300 {
				return filepath.SkipAll
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		out = append(out, kit.ContextItem{
			ID: rel, Label: rel, Kind: contextKindOf(name),
		})
		if len(out) >= 300 {
			return filepath.SkipAll
		}
		return nil
	})
	return out
}

func contextKindOf(name string) kit.ContextKind {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		return kit.ContextImage
	case ".md", ".markdown", ".txt", ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".csv", ".json", ".yaml", ".yml", ".html", ".htm":
		return kit.ContextDoc
	default:
		return kit.ContextFile
	}
}
