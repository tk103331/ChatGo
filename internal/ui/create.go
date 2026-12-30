// The "新会话" tab: one place to choose an agent, a project, a worktree (or
// create one) and a branch, then type a message that creates the
// conversation. The sidebar's new-workspace, new-worktree and new-conversation
// entries all open this tab, so starting a session follows the same shape
// wherever it is asked for.
package ui

import (
	"maps"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/fx"
	acp "github.com/coder/acp-go-sdk"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// createNewWorktree is the worktree option value that asks for a new tree,
// after which the branch picker appears. It is not a path, so it can never
// collide with one.
const createNewWorktree = "\x00new"

// createState is the "新会话" tab's choices: the agent, the project, and how
// the conversation's directory is chosen — an existing worktree of the
// project, or a new one whose branch is also chosen here.
type createState struct {
	// Home and the new-session tab share a draft, independent of the open chat.
	draft    string
	focus    bool
	agent    string
	modelRef string
	ws       string
	// An explicit empty choice must survive the home page's next frame.
	workspacePicked bool
	// wt is the chosen worktree path; ws itself when the main tree is
	// picked, and createNewWorktree when "新建 worktree…" is.
	wt string
	// branch names the tree to create when wt is createNewWorktree.
	branch string
	// newBranch creates the branch instead of checking out an existing one.
	newBranch bool
	// acpConfig holds the ACP session's option choices made here: a config id
	// to the value picked for it. They ride the new conversation, so its
	// session starts with them.
	acpConfig map[string]string
}

// openCreateTab opens the "新会话" tab in the focused pane, at most one at a
// time.
func (cw *ChatWindow) openCreateTab() {
	cw.create.focus = true
	if cw.focusCenterTab("create") != nil {
		return
	}
	cw.defaultCreateWorkspace()
	cw.openCenterTab(cw.center.focus, &centerTab{
		ID: "create", Kind: centerCreate, Title: "新会话",
	})
}

// openCreateTabIn is openCreateTab with the project preselected, as the
// sidebar's project header asks for it.
func (cw *ChatWindow) openCreateTabIn(ws string) {
	cw.pointAtWorkspace(ws)
	cw.pickCreateWorkspace(ws)
	cw.openCreateTab()
}

func (cw *ChatWindow) defaultCreateWorkspace() {
	if !cw.create.workspacePicked && cw.create.ws == "" {
		cw.create.ws = cw.workspace
	}
}

// createIsACP reports whether the chosen agent is an ACP coding CLI, whose
// footer shows the connection's static config instead of the model and tool
// pickers.
func (cw *ChatWindow) createIsACP() bool {
	return strings.HasPrefix(cw.create.agent, "acp:")
}

// createIsExternalAgent reports whether the chosen agent is a remote A2A or
// AG-UI agent, whose own runtime owns the model and tools.
func (cw *ChatWindow) createIsExternalAgent() bool {
	return strings.HasPrefix(cw.create.agent, "a2a:") || strings.HasPrefix(cw.create.agent, "agui:")
}

// viewportCenter is a Scroll that centers its content when the viewport is
// taller than it and scrolls when it is shorter. A scroll hands its content
// the content's own height, so the column's minimum height follows the
// scroll's measured viewport height from the previous frame: that gives the
// Justify(Center) a measure to distribute in, and the content still grows
// past it on a short window.
func viewportCenter(c *mgo.Context, key string, children func()) {
	scroll := mgo.Scroll(c).Fill()
	h := mgo.Local(scroll, "chatgo:viewport-center:"+key, func() float32 { return 0 })
	scroll.Children(func() {
		mgo.Column(c).MinHeight(*h).FillWidth().Justify(mgo.Center).
			AlignItems(mgo.Center).Children(children)
	})
	if b := scroll.Bounds(); b.H > 0 {
		*h = b.H
	}
}

// createBody is the "新会话" tab: a large greeting and the same composer as
// a conversation, with Agent and project/worktree controls underneath.
// The block is centered in both directions and width-capped, and it scrolls
// on a window too short to hold it.
func (cw *ChatWindow) createBody(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Box(c).Fill().Children(func() {
		cw.drawSessionBackdrop(c)
		viewportCenter(c, "create", func() {
			mgo.Column(c).FillWidth().MaxWidth(createWidth).AlignSelf(mgo.Center).
				AlignItems(mgo.Start).Justify(mgo.Center).
				Padding(u*6, u*3).Gap(u * 2).Children(func() {
				fx.GradientText(c, "在 ChatGo 里做点什么？")
				mgo.Text(c, "或直接开始，不选项目").FontSize(caption).
					TextColor(k.TextMuted).Shrink(0)
				cw.createComposer(c)
				cw.createChipRow(c)
			})
		})
		cw.sessionBackdropSwitcher(c, "create")
	})
}

func (s *createState) root() string {
	if s.ws != "" && s.wt != "" && s.wt != createNewWorktree {
		return s.wt
	}
	return s.ws
}

// createChipRow keeps the same choices under the home and new-tab composers.
func (cw *ChatWindow) createChipRow(c *mgo.Context) {
	u := mcore.Density(c).Unit()
	mgo.Row(c).FillWidth().Shrink(0).Gap(u / 2).AlignItems(mgo.Center).Wrap().Children(func() {
		cw.createAgentChip(c)
		cw.createWorkspaceChip(c)
		cw.createWorktreeChip(c)
		if cw.create.wt == createNewWorktree {
			cw.createBranchChip(c)
		}
		if cw.mode != modeHome {
			mgo.Spacer(c)
			mgo.Text(c, "桌面 Agent · 本地执行").FontSize(mcore.FontSize(c, mtheme.CaptionSize)).
				TextColor(mcore.Tokens(c).TextMuted).Shrink(0)
		}
	})
}

// pickCreateAgent records an agent choice: another agent's options are not
// this one's, so the ACP choices made for the previous agent are dropped.
func (cw *ChatWindow) pickCreateAgent(ref string) {
	if ref == cw.create.agent {
		return
	}
	cw.create.agent = ref
	cw.create.modelRef = ""
	cw.create.acpConfig = nil
	cw.invalidate()
}

// createAgentChip is the immersive Agent chip of the new-session row.
func (cw *ChatWindow) createAgentChip(c *mgo.Context) {
	cw.agentPickerChip(c, &cw.create.agent, cw.pickCreateAgent)
}

// createWidth caps the create block, so the composer keeps a readable
// measure on a wide pane.
const createWidth float32 = 820

// Limit long names so the other choices remain within reach.
const createPickerWidth float32 = 269

// createPickerHeight keeps the four pickers level with one another.
const createPickerHeight float32 = 32

func (cw *ChatWindow) projectWorkspaces() []string {
	seen := map[string]bool{}
	var out []string
	for _, ws := range cw.workspaces() {
		cw.ensureConvGit(ws)
		main := cw.convGitGroup(ws)
		if main == "" || seen[main] {
			continue
		}
		seen[main] = true
		out = append(out, main)
	}
	return out
}

// projectAddSentinel is the synthetic option value inside the project dropdown
// that opens the native directory chooser to add a new project.
const projectAddSentinel = "\x00project:add"

func projectActionLeading(c *mgo.Context, kind string) func() {
	return func() {
		k := mcore.Tokens(c)
		switch kind {
		case "add":
			mgo.Icon(c, icons.Must("plus")).Size(14, 14).TextColor(k.Accent).Shrink(0)
		case "clear":
			icons.DrawKubai(c, "circle-x", 15, k.Danger, true, false).Shrink(0)
		case "none":
			icons.DrawKubai(c, "circle", 14, k.TextMuted, false, false).Shrink(0)
		case "git":
			icons.DrawKubai(c, "folder-git-2", 15, k.Accent, true, false).Shrink(0)
		default:
			icons.DrawKubai(c, "folder", 15, k.TextMuted, false, false).Shrink(0)
		}
	}
}

// projectChoices lists the projects the new-session page offers: add/clear
// actions with distinct icons, one entry per main git tree, plus directories
// outside any repository as themselves.
func (cw *ChatWindow) projectChoices(c *mgo.Context) []kit.SearchSelectOption[string] {
	projects := cw.projectWorkspaces()
	if p := cw.convGitProject(cw.create.ws); p != nil && p.Main != "" {
		cw.create.ws = p.Main
	}
	opts := []kit.SearchSelectOption[string]{
		{Value: projectAddSentinel, Label: "新增项目", Tooltip: "浏览并添加本地目录", Leading: projectActionLeading(c, "add")},
	}
	if cw.create.ws != "" {
		opts = append(opts, kit.SearchSelectOption[string]{
			Value: "", Label: "清除项目", Tooltip: "不使用项目目录", Leading: projectActionLeading(c, "clear"),
		})
	} else {
		opts = append(opts, kit.SearchSelectOption[string]{
			Value: "", Label: "无项目", Leading: projectActionLeading(c, "none"),
		})
	}
	seen := map[string]bool{}
	for _, ws := range projects {
		seen[ws] = true
		name := filepath.Base(ws)
		if name == "" || name == "." || name == string(filepath.Separator) {
			name = ws
		}
		opts = append(opts, kit.SearchSelectOption[string]{
			Value: ws, Label: name, SearchText: ws, Tooltip: ws,
			Leading: projectActionLeading(c, "git"),
		})
	}
	// A directory outside any repository is its own entry, so choosing one
	// keeps the conversation in it instead of an endless "loading" and a
	// repeat probe every frame.
	for _, ws := range cw.workspaces() {
		if seen[ws] {
			continue
		}
		cw.ensureConvGit(ws)
		if !cw.convGitLoaded(ws) || cw.convGitProject(ws) != nil {
			continue
		}
		seen[ws] = true
		name := filepath.Base(ws)
		if name == "" || name == "." || name == string(filepath.Separator) {
			name = ws
		}
		opts = append(opts, kit.SearchSelectOption[string]{
			Value: ws, Label: name, SearchText: ws, Tooltip: ws,
			Leading: projectActionLeading(c, "dir"),
		})
	}
	return opts
}

// pickCreateWorkspace makes ws the project and resets the worktree choice to
// the new project's main tree, so the pickers never disagree.
func (cw *ChatWindow) pickCreateWorkspace(ws string) {
	cw.create.ws, cw.create.workspacePicked = ws, true
	cw.create.wt, cw.create.branch, cw.create.newBranch = "", "", false
	cw.ensureConvGit(ws)
	if p := cw.convGitProject(ws); p != nil {
		cw.create.wt = p.Main
	}
}

// pickCreateProject asks for a directory and makes it the chosen project,
// exactly like picking it from the dropdown.
func (cw *ChatWindow) pickCreateProject() {
	cw.pickDirectory("选择项目", func(path string) {
		cw.addWorkspace(path)
		cw.pickCreateWorkspace(path)
	})
}

// createWorkspaceChip is the immersive project chip of the new-session row:
// the project's name, with add/clear actions nested cleanly inside its menu.
func (cw *ChatWindow) createWorkspaceChip(c *mgo.Context) {
	opts := cw.projectChoices(c)
	cur := cw.create.ws
	sel := kit.SearchSelect(c, &cur, opts, kit.SearchSelectOptions[string]{
		Label: "项目", Placeholder: "选择项目",
		SearchPlaceholder: "搜索项目或路径", Empty: "没有匹配的项目",
		MinHeight: createPickerHeight, Ghost: true, Up: true,
		Icon: icons.Must("folder"), Foreground: mcore.Tokens(c).Text, Chevron: true,
	})
	sel.Element.MaxWidth(createPickerWidth).Justify(mgo.Start)
	if cw.create.ws != "" {
		sel.Element.Tooltip(cw.create.ws)
	}
	if sel.Changed() {
		if cur == projectAddSentinel {
			cw.pickCreateProject()
		} else {
			cw.pickCreateWorkspace(cur)
		}
	}
}

// worktreeChoices lists the project's trees, the main one first and marked,
// with the "new worktree" entry that reveals the branch picker.
func worktreeChoices(p *Project) []kit.SearchSelectOption[string] {
	opts := make([]kit.SearchSelectOption[string], 0, len(p.Worktrees)+1)
	opts = append(opts, kit.SearchSelectOption[string]{Value: createNewWorktree, Label: "新建 worktree…"})
	for _, path := range p.Worktrees {
		label := p.TreeBranches[path]
		if label == "" {
			continue
		}
		if path == p.Main {
			label = "[主] " + label
		}
		opts = append(opts, kit.SearchSelectOption[string]{
			Value: path, Label: label, Note: middleEllipsis(path, worktreePathWidth),
		})
	}
	return opts
}

// A plain directory is already named by the project button. Only Git
// repositories need another choice for their working tree.
func (cw *ChatWindow) createWorktreeChip(c *mgo.Context) {
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	k := mcore.Tokens(c)
	p := cw.convGitProject(cw.create.ws)
	if p == nil {
		if cw.create.ws == "" {
			return
		}
		cw.ensureConvGit(cw.create.ws)
		if !cw.convGitLoaded(cw.create.ws) {
			mgo.Text(c, "正在读取项目工作树…").FontSize(caption).TextColor(k.TextMuted)
		}
		return
	}
	if cw.create.wt == "" {
		cw.create.wt = p.Main
	}
	sel := kit.SearchSelect(c, &cw.create.wt, worktreeChoices(p), kit.SearchSelectOptions[string]{
		Label: "工作树", Placeholder: "选择工作树",
		SearchPlaceholder: "搜索工作树", Empty: "此项目没有工作树",
		MinHeight: createPickerHeight, Ghost: true, Up: true,
		Icon: icons.Must("git-branch"), Foreground: mcore.Tokens(c).Text, Chevron: true,
	})
	sel.Element.MaxWidth(createPickerWidth).Justify(mgo.Start).Tooltip("选择工作树")
}

// createBranchChip is the immersive branch chip of the new-session row, shown
// when the worktree choice asks for a new tree.
func (cw *ChatWindow) createBranchChip(c *mgo.Context) {
	p := cw.convGitProject(cw.create.ws)
	var branches []kit.Branch
	if p != nil {
		branches = branchList(p.Branches)
	}
	sel := kit.BranchSelector(c, &cw.create.branch, branches, kit.BranchSelectorOptions{
		AllowCreate: true, Key: "create", MinHeight: createPickerHeight, Ghost: true,
		Foreground: mcore.Tokens(c).Text, Chevron: true,
	})
	sel.Element.MaxWidth(createPickerWidth).Justify(mgo.Start)
	if sel.Changed() {
		cw.create.newBranch = false
	}
	if name, ok := sel.Created(); ok {
		cw.create.branch = name
		cw.create.newBranch = true
	}
}

// createComposer is the central input; its footer holds the agent-specific
// controls, and Enter starts the conversation.
func (cw *ChatWindow) createComposer(c *mgo.Context) {
	hint := "输入消息，按 Enter 开始对话"
	if !cw.createIsExternalAgent() && cw.create.root() != "" {
		hint += "，@ 引用文件"
	}
	if len(cw.cfg.Prompts)+len(cw.cfg.PromptApps) > 0 {
		hint += "，/ 使用提示词"
	}
	cw.startComposer(c, hint, cw.startFromCreate)
}

// The new conversation has no live client. Keep its choice off the active
// chat until the first message, including when switching between tabs.
func (cw *ChatWindow) createModelRef(refs []string) string {
	if len(refs) == 0 {
		return ""
	}
	if ref := cw.create.modelRef; ref != "" && containsStr(refs, ref) {
		return ref
	}
	if cw.create.agent == "" {
		if ref := modelRef(cw.cfg.Chat.Provider, cw.cfg.Chat.Model); containsStr(refs, ref) {
			return ref
		}
	}
	return refs[0]
}

// startComposer is the composer shared by the "新会话" tab and the home page:
// the agent's model and tool controls sit in its footer and Enter runs start.
func (cw *ChatWindow) startComposer(c *mgo.Context, placeholder string, start func()) {
	in := composer(c, &cw.create.draft, composerOptions{
		Placeholder: placeholder,
		Start:       true,
		MaxHeight:   180,
		Tools: func() {
			if cw.createIsACP() {
				cw.contextButton(c, &cw.create.draft, cw.create.root())
				cw.createACPControls(c)
				return
			}
			if cw.createIsExternalAgent() {
				return
			}
			cw.contextButton(c, &cw.create.draft, cw.create.root())
			refs := cw.modelRefsFor(cw.create.agent)
			if len(refs) == 0 {
				cw.configureModelButton(c)
			} else {
				cw.modelPicker(c, refs, cw.createModelRef(refs), func(ref string) {
					cw.create.modelRef = ref
					cw.create.focus = true
				})
			}
			cw.toolApprovalMenu(c)
			cw.toolsMenu(c)
		},
		Actions: func() {
			r := kit.SendButton(c, kit.SendButtonOptions{Disabled: strings.TrimSpace(cw.create.draft) == ""})
			if r.Sent() {
				start()
			}
		},
	})
	// Keep the new-session/home composer centered and readable on wide panes.
	in.Element.FillWidth().MaxWidth(createWidth).AlignSelf(mgo.Center).Shrink(0)
	if cw.create.focus {
		in.Input.Focus()
		cw.create.focus = false
	}
	if !cw.createIsExternalAgent() {
		cw.composerDrop(c, in.Element, &cw.create.draft, cw.create.root())
	}
	cw.startMenus(c, in)
	if in.Submitted() {
		start()
	}
	if cw.needsFirstModel() {
		mgo.Text(c, "请先配置并启用模型。返回对话后，可以继续编辑这条消息。").
			FillWidth().FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).TextMuted)
	}
}

func (cw *ChatWindow) needsFirstModel() bool {
	if isRemoteAgentRef(cw.create.agent) {
		return false
	}
	_, provider := cw.firstEnabled()
	_, group := cw.firstGroup()
	return !provider && !group
}

// createACPControls shows the ACP agent's model and the options its runtime
// offers in the composer's row, through the same shared row a conversation
// uses. The choices wait in the page's state until the session starts.
func (cw *ChatWindow) createACPControls(c *mgo.Context) {
	name := strings.TrimPrefix(cw.create.agent, "acp:")
	if name == cw.create.agent || name == "" {
		return
	}
	opts := cw.acpConfigs(name)
	if len(opts) == 0 {
		// Keep the composer clean while the runtime is unavailable. Failed ACP
		// agents are marked in the Agent picker instead of rendering an error
		// inside the message input.
		return
	}
	items := cw.createACPItems(opts)
	kitItems := make([]kit.ConfigItem, len(items))
	for i, it := range items {
		kitItems[i] = kit.ConfigItem{Name: it.label, Kind: acpOptionKind(it), Rank: it.rank}
	}
	scope := "create:" + name
	kit.ConfigRow(c, kitItems, scope, func(i int, allowButtons bool) {
		cw.acpOptionControl(c, items[i], scope, allowButtons, acpChoiceSink{
			selectValue: func(id acp.SessionConfigId, value, _ acp.SessionConfigValueId) {
				cw.createACPSet(string(id), string(value))
			},
			boolValue: func(id acp.SessionConfigId, value, _ bool) {
				cw.createACPSet(string(id), strconv.FormatBool(value))
			},
		})
	})
}

// createACPItems builds the create page's ACP controls from the warm-up
// cache: the runtime's own options, with the choices made here applied.
func (cw *ChatWindow) createACPItems(opts []acp.SessionConfigOption) []acpConfigItem {
	copies := make([]acp.SessionConfigOption, 0, len(opts))
	for _, opt := range opts {
		o := opt
		switch {
		case o.Select != nil:
			s := *o.Select
			o.Select = &s
			if v, ok := cw.create.acpConfig[string(s.Id)]; ok {
				s.CurrentValue = acp.SessionConfigValueId(v)
			}
		case o.Boolean != nil:
			b := *o.Boolean
			o.Boolean = &b
			if v, ok := cw.create.acpConfig[string(b.Id)]; ok {
				b.CurrentValue = v == "true"
			}
		}
		copies = append(copies, o)
	}
	return acpConfigItemsFromOptions(copies)
}

// createACPSet records an ACP option's choice for the new session.
func (cw *ChatWindow) createACPSet(id, value string) {
	if cw.create.acpConfig == nil {
		cw.create.acpConfig = map[string]string{}
	}
	cw.create.acpConfig[id] = value
}

// applyCreateACPConfig carries the ACP choices made on the 新会话 page into
// the new conversation, so its session starts with them.
func (cw *ChatWindow) applyCreateACPConfig(options map[string]string) {
	if len(options) == 0 || cw.cur == nil {
		return
	}
	if cw.cur.ACPConfig == nil {
		cw.cur.ACPConfig = map[string]string{}
	}
	for id, value := range options {
		cw.cur.ACPConfig[id] = value
	}
	if cw.convManager != nil {
		_ = cw.convManager.SaveConversation(cw.cur)
	}
}

// acpConnectionOf looks up the ACP connection an agent id names.
func (cw *ChatWindow) acpConnectionOf(agent string) *config.ACPConnection {
	name := strings.TrimPrefix(agent, "acp:")
	for i := range cw.cfg.ACPAgents {
		if cw.cfg.ACPAgents[i].Name == name {
			return &cw.cfg.ACPAgents[i]
		}
	}
	return nil
}

// startFromCreate creates the conversation the tab has set up and sends the
// draft as its first message. A new worktree is created first, then the
// session runs in it.
func (cw *ChatWindow) startFromCreate() {
	if strings.TrimSpace(cw.create.draft) == "" {
		return
	}
	ref := cw.createModelRef(cw.modelRefsFor(cw.create.agent))
	if !isRemoteAgentRef(cw.create.agent) && !cw.checkCreateModel(ref) {
		return
	}
	choice := cw.create
	choice.acpConfig = maps.Clone(choice.acpConfig)
	finish := func(path string) { cw.finishCreate(path, choice, ref) }
	ws := cw.create.ws
	if ws == "" {
		finish("")
		return
	}
	if cw.create.wt == createNewWorktree {
		branch := strings.TrimSpace(cw.create.branch)
		if branch == "" {
			cw.toast("请填写分支名", mcore.SeverityError)
			return
		}
		cw.addWorktreeIn(ws, "", branch, cw.create.newBranch, finish)
		return
	}
	finish(cw.create.root())
}

// Validate before creating a worktree, saving a conversation or clearing text.
func (cw *ChatWindow) checkCreateModel(ref string) bool {
	name, model := splitModelRef(ref)
	if g, ok := cw.cfg.FindProviderGroup(name); ok {
		if g.Enabled && len(g.ModelsList()) > 0 {
			return true
		}
		cw.openSettingsTab("models")
		cw.toast("请启用模型组「"+name+"」并选择组内模型，消息已保留", mcore.SeverityWarning)
		return false
	}
	if name == "" {
		if p, ok := cw.findProvider(cw.provider); model != "" && ok && p.Enabled {
			name = p.Name
		} else if p, ok := cw.firstEnabled(); ok {
			name = p.Name
		}
	}
	for i, p := range cw.cfg.Providers {
		if p.Name != name || name == "" {
			continue
		}
		if err := validateProviderModel(p, model); err != nil {
			cw.openProviderSettings(i)
			cw.toast(err.Error(), mcore.SeverityWarning)
			return false
		}
		if p.Enabled {
			return true
		}
		cw.openProviderSettings(i)
		cw.toast("请启用模型服务「"+name+"」，消息已保留", mcore.SeverityInfo)
		return false
	}
	cw.openSettingsTab("models")
	cw.toast("请先配置并启用可用模型，消息已保留", mcore.SeverityInfo)
	return false
}

// finishCreate closes the tab and starts the conversation in ws.
func (cw *ChatWindow) finishCreate(ws string, choice createState, ref string) {
	previous := cw.center
	if !cw.newConversationWithModel(ws, choice.agent, ref) {
		return
	}
	for _, pi := range previous.visiblePanes() {
		p := &previous.panes[pi]
		for i, tab := range p.tabs {
			if tab.Kind == centerCreate {
				p.removeTabAt(i)
				break
			}
		}
	}
	cw.draft = choice.draft
	if cw.create.draft == choice.draft {
		cw.create.draft = ""
	}
	cw.flushDrafts()
	// The ACP choices made on this page ride the new conversation, so its
	// session starts with them.
	cw.applyCreateACPConfig(choice.acpConfig)
	cw.submitChatDraft()
}

// worktreePathWidth is how many characters a worktree's path line keeps
// before its middle is elided.
const worktreePathWidth = 48

// middleEllipsis shortens s to at most width characters by replacing its
// middle with "…", keeping both ends. A path's ends carry the meaning — the
// repository root and the tree's own directory — so cutting the middle reads
// better than cutting the tail.
func middleEllipsis(s string, width int) string {
	r := []rune(s)
	if width <= 1 || len(r) <= width {
		return s
	}
	keep := width - 1
	head := (keep + 1) / 2
	tail := keep - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}
