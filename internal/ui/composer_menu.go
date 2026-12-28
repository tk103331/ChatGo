package ui

import (
	"io/fs"
	"os"
	"os/exec"
	"path"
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
	if strings.HasPrefix(cw.draft, "/") {
		cw.chatCommands(c, in)
	}
	cw.mentionMenu(c, in, &cw.draft, false)
}

func (cw *ChatWindow) chatCommands(c *mgo.Context, in kit.InputResult) {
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
			if cw.usePromptCommand(cmd.Name, &cw.draft) {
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
}

// A first message can use templates and local files before a session exists.
// Commands that execute against a live chat stay in that chat.
func (cw *ChatWindow) startMenus(c *mgo.Context, in kit.InputResult) {
	draft := &cw.create.draft
	if strings.HasPrefix(*draft, "/") {
		cmds := append(cw.promptSlashCommands(), cw.promptAppSlashCommands()...)
		if len(cmds) > 0 {
			if cmd, ok := kit.SlashCommandMenu(c, in, draft, cmds).Chosen(); ok {
				cw.usePromptCommand(cmd.Name, draft)
				in.Input.Focus()
				return
			}
		}
	}
	if !cw.createIsExternalAgent() {
		cw.mentionMenu(c, in, draft, true)
	}
}

func (cw *ChatWindow) usePromptCommand(name string, draft *string) bool {
	if p, ok := findPromptBySlash(cw.cfg, name); ok {
		*draft = p.Content
		cw.invalidate()
		return true
	}
	if idx, app, ok := findPromptAppBySlash(cw.cfg, name); ok {
		*draft = ""
		cw.openPromptApp(idx, app, draft)
		return true
	}
	return false
}

func (cw *ChatWindow) mentionMenu(c *mgo.Context, in kit.InputResult, draft *string, start bool) {
	// Avoid scanning the project and building the plugin list on every keystroke.
	at := kit.ContextMentionAt(*draft)
	var items []kit.ContextItem
	var loading bool
	if at >= 0 {
		if start {
			query := (*draft)[at+1:]
			items = cw.filesMatching(cw.create.root(), query)
			items = append(items, cw.webContextItems(query)...)
		} else {
			items, loading = cw.contextItems()
		}
	}
	if it, ok := kit.ContextMentionMenu(c, in, draft, items, kit.ContextMentionOptions{Loading: loading}).Chosen(); ok {
		appendMention(draft, it.Label)
		if !start {
			cw.resolvePluginToken(it.Label)
		}
		in.Input.Focus()
		cw.invalidate()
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
func (cw *ChatWindow) contextButton(c *mgo.Context, draft *string, root string) {
	b := kit.IconButton(c, icons.Must("plus"), "添加引用", kit.IconButtonOptions{
		Variant: kit.Ghost,
	})
	if b.Clicked() {
		cw.pickExternalFiles(draft, root)
	}
}

// openFilesDialog opens the native file picker. Tests replace it to inspect
// the request without showing a dialog.
var openFilesDialog = mygo.Dialog.Open

// pickExternalFiles opens the system file browser and adds every chosen file.
func (cw *ChatWindow) pickExternalFiles(draft *string, root string) {
	owner := cw.draftOwner()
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
			add := func(target *string) {
				for _, path := range paths {
					addExternalContext(target, root, path)
				}
			}
			if draft == &cw.draft {
				cw.updateChatDraft(owner, add)
				return
			}
			add(draft)
			cw.invalidate()
		})
	}()
}

func addExternalContext(draft *string, root, path string) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return
	}
	appendMention(draft, relativeToRoot(root, path))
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
		root = cw.create.root()
	}
	return cw.filesMatching(root, query)
}

const (
	workspaceMentionIndexLimit  = 20000
	workspaceMentionResultLimit = 300
)

func (cw *ChatWindow) filesMatching(root, query string) []kit.ContextItem {
	if root == "" {
		return nil
	}
	if cw.mentionRoot != root {
		cw.mentionRoot = root
		cw.mentionFiles = listWorkspaceFiles(root)
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return cw.mentionFiles[:min(len(cw.mentionFiles), workspaceMentionResultLimit)]
	}
	// Scan the full index before truncating: a file name match deep in the
	// project must not lose to path-only matches earlier in traversal order.
	var namedFiles, namedDirs, other []kit.ContextItem
	for _, it := range cw.mentionFiles {
		if !strings.Contains(strings.ToLower(it.Label), q) {
			continue
		}
		switch {
		case strings.Contains(strings.ToLower(path.Base(it.Label)), q) && it.Kind != kit.ContextDirectory:
			if len(namedFiles) < workspaceMentionResultLimit {
				namedFiles = append(namedFiles, it)
			}
		case strings.Contains(strings.ToLower(path.Base(it.Label)), q):
			if len(namedDirs) < workspaceMentionResultLimit {
				namedDirs = append(namedDirs, it)
			}
		default:
			if len(other) < workspaceMentionResultLimit {
				other = append(other, it)
			}
		}
	}
	out := namedFiles
	for _, bucket := range [][]kit.ContextItem{namedDirs, other} {
		remaining := workspaceMentionResultLimit - len(out)
		if remaining <= 0 {
			break
		}
		out = append(out, bucket[:min(len(bucket), remaining)]...)
	}
	return out
}

func (cw *ChatWindow) invalidateMentionIndex() {
	cw.mentionRoot = ""
	cw.mentionFiles = nil
}

func (cw *ChatWindow) insertContextMention(it kit.ContextItem) {
	appendMention(&cw.draft, it.Label)
	cw.invalidate()
}

func appendMention(draft *string, label string) {
	if *draft != "" && !strings.HasSuffix(*draft, " ") {
		*draft += " "
	}
	*draft += "@" + label + " "
}

func mentionQuery(s string) string {
	if at := kit.ContextMentionAt(s); at >= 0 {
		return s[at+1:]
	}
	return ""
}

func workspaceRelPathSkipped(rel string) bool {
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." || part == ".." {
			continue
		}
		if part == "node_modules" || part == "vendor" || strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

// Git repositories list tracked and unignored files without walking the
// dependency trees. Other directories use a bounded walk in lexical order.
func gitWorkspaceFiles(root string) ([]string, bool) {
	cmd := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	raw, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	parts := strings.Split(string(raw), "\x00")
	out := make([]string, 0, len(parts))
	for _, rel := range parts {
		rel = filepath.ToSlash(rel)
		if rel == "" || workspaceRelPathSkipped(rel) {
			continue
		}
		out = append(out, rel)
		if len(out) >= workspaceMentionIndexLimit {
			break
		}
	}
	return out, true
}

func walkWorkspaceFiles(root string) []string {
	out := make([]string, 0, 512)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if p == root {
			return nil
		}
		if d.IsDir() {
			if name == "node_modules" || name == "vendor" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		if len(out) >= workspaceMentionIndexLimit {
			return filepath.SkipAll
		}
		return nil
	})
	return out
}

func listWorkspaceFiles(root string) []kit.ContextItem {
	files, ok := gitWorkspaceFiles(root)
	if !ok {
		files = walkWorkspaceFiles(root)
	}
	dirs := map[string]bool{}
	out := make([]kit.ContextItem, 0, len(files)+16)
	for _, rel := range files {
		if dir := path.Dir(rel); dir != "." {
			// Add ancestor directories in root-to-leaf order once.
			var chain []string
			for d := dir; d != "." && !dirs[d]; d = path.Dir(d) {
				chain = append(chain, d)
			}
			for i := len(chain) - 1; i >= 0; i-- {
				d := chain[i]
				dirs[d] = true
				out = append(out, kit.ContextItem{ID: d, Label: d, Kind: kit.ContextDirectory})
			}
		}
		out = append(out, kit.ContextItem{
			ID: rel, Label: rel, Kind: contextKindOf(path.Base(rel)),
		})
		if len(out) >= workspaceMentionIndexLimit {
			break
		}
	}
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
