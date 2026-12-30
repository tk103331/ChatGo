package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	"github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/pkg/models"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

// sidebar builds the brand row, new-chat action, search and conversation list.
func (cw *ChatWindow) sidebar(c *mgo.Context) {
	u := mcore.Density(c).Unit()
	mgo.Column(c).Fill().Children(func() {
		mgo.Row(c).Padding(u*2, u).Gap(u).AlignItems(mgo.Center).Children(func() {
			w := kit.Button(c, "新会话", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("message-square")})
			w.Grow(1)
			if w.Clicked() {
				cw.openCreateTab()
			}
			fb := kit.IconButton(c, icons.Must("folder"), "新建文件夹", kit.IconButtonOptions{Variant: kit.Secondary})
			if fb.Clicked() {
				cw.askInput("新建文件夹", "文件夹名称", "", func(name string) {
					name = strings.TrimSpace(name)
					if name == "" || containsStr(cw.cfg.Folders, name) {
						return
					}
					cw.cfg.Folders = append(cw.cfg.Folders, name)
					_ = config.SaveConfig(cw.cfg)
					cw.invalidate()
				})
			}
		})
		cw.sidebarSearch(c)
		cw.sidebarFolderBar(c)
		if cw.searchQuery == "" {
			cw.conversationList(c)
		}
	})
}

// sidebarFolderBar shows folder filters and the archived toggle when there is
// something to filter.
func (cw *ChatWindow) sidebarFolderBar(c *mgo.Context) {
	archived := 0
	for _, conv := range cw.convs {
		if conv.Archived {
			archived++
		}
	}
	if len(cw.cfg.Folders) == 0 && archived == 0 && cw.folderFilter == "" && !cw.showArchived {
		return
	}
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	chip := func(iconName, label string, active bool, fn func()) {
		b := mgo.ButtonBase(c).Padding(u*0.6, u*1.8).Gap(u).Radius(999).
			AlignItems(mgo.Center).Border(mtheme.BorderWidth, k.Border).
			Label(label).Selected(active).Shrink(0).Cursor(mgo.CursorPointer).
			Transition(mcore.ColorFade)
		if active {
			b.Background(k.Selection).BorderColor(k.Accent).TextColor(k.Accent)
		} else if b.Hovered() {
			b.Background(k.SurfaceHover).BorderColor(k.Border.Mix(k.Accent, 0.35))
		}
		b.Children(func() {
			icCol := k.TextMuted
			if active {
				icCol = k.Accent
			}
			icons.DrawKubai(c, iconName, 12, icCol, active, b.Hovered()).Shrink(0)
			t := mgo.Text(c, label).FontSize(caption).SingleLine()
			if active {
				t.FontWeight(600).TextColor(k.Accent)
			}
		})
		if b.Clicked() {
			sound.Play(sound.Select)
			fn()
			cw.invalidate()
		}
	}
	mgo.Row(c).FillWidth().Padding(u*0.5, u*2).Gap(u).Wrap().AlignItems(mgo.Center).Children(func() {
		chip("inbox", "全部", cw.folderFilter == "", func() { cw.folderFilter = "" })
		for _, folder := range cw.cfg.Folders {
			folder := folder
			chip("folder", folder, cw.folderFilter == folder, func() { cw.folderFilter = folder })
		}
		if archived > 0 || cw.showArchived {
			label := "显示归档"
			if cw.showArchived {
				label = "隐藏归档"
			}
			chip("archive", label, cw.showArchived, func() { cw.showArchived = !cw.showArchived })
		}
	})
}

func (cw *ChatWindow) cycleTheme() {
	switch cw.themeMode {
	case mcore.System:
		cw.themeMode = mcore.Dark
	case mcore.Dark:
		cw.themeMode = mcore.Light
	default:
		cw.themeMode = mcore.System
	}
	cw.saveAppearance()
}

// pickWorkspace opens a native directory chooser and adds the workspace.
func (cw *ChatWindow) pickWorkspace() {
	cw.winMu.Lock()
	w := cw.window
	cw.winMu.Unlock()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: w, Title: "选择工作区目录", Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		cw.postMain(func() {
			cw.addWorkspace(paths[0])
			// A directory picked here becomes the active project at once, and
			// with it the center tabs and git surfaces of that directory.
			cw.pointAtWorkspace(paths[0])
		})
	}()
}

// pickDirectory opens a native directory chooser and hands the path to cb.
func (cw *ChatWindow) pickDirectory(title string, cb func(string)) {
	cw.winMu.Lock()
	w := cw.window
	cw.winMu.Unlock()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w, Title: title, Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		cw.postMain(func() { cb(paths[0]) })
	}()
}

// sidebarSearch filters conversations and opens a hit.
func (cw *ChatWindow) sidebarSearch(c *mgo.Context) {
	u := mcore.Density(c).Unit()
	mgo.Column(c).Padding(u, u*2).Children(func() {
		v := kit.ConversationSearch(c, &cw.searchQuery, cw.searchHits(), kit.ConversationSearchOptions{
			Placeholder: "搜索会话",
			Label:       "搜索会话",
		})
		if cw.searchQuery == "" {
			v.Element.Shrink(0)
		} else {
			v.Element.Grow(1).MinHeight(0)
		}
		if v.Chosen != "" {
			query := ""
			if v.BodyMatch {
				query = strings.TrimSpace(cw.searchQuery)
			}
			cw.openSearchResult(v.Chosen, query)
			cw.searchQuery = ""
		}
	})
}

// searchHits matches the query against titles and message text.
func (cw *ChatWindow) searchHits() []kit.ConversationSearchHit {
	q := strings.ToLower(strings.TrimSpace(cw.searchQuery))
	if q == "" {
		return nil
	}
	if hits, ok := cw.indexedSearchHits(cw.searchQuery); ok {
		return hits
	}
	var hits []kit.ConversationSearchHit
	for _, conv := range cw.convs {
		if strings.Contains(strings.ToLower(conv.Title), q) {
			hits = append(hits, kit.ConversationSearchHit{ID: conv.ID, Title: conv.Title})
			continue
		}
		for _, m := range conv.Messages {
			if text := messageCopyText(m); strings.Contains(strings.ToLower(text), q) {
				hits = append(hits, kit.ConversationSearchHit{ID: conv.ID, Title: conv.Title, Snippet: snippet(text, q)})
				break
			}
		}
	}
	return hits
}

func snippet(text, q string) string {
	lower := strings.ToLower(text)
	// Byte offsets can change with case conversion and can split a rune.
	if i := strings.Index(lower, q); i > 0 {
		if skip := utf8.RuneCountInString(lower[:i]) - 10; skip > 0 {
			for pos := range text {
				if skip == 0 {
					text = "…" + text[pos:]
					break
				}
				skip--
			}
		}
	}
	return quotePreview(text)
}

type convRow struct {
	header bool
	// sub marks a working tree's own header under its project's, indented so
	// the project keeps one group while each tree stays apart; first then
	// says it is the project's main tree, drawn right under the project.
	sub   bool
	first bool
	ws    string
	// key names the header's collapse state, which differs from ws for the
	// first tree of a labelled project.
	key string
	// branchShown marks a session whose branch its group header already
	// names, so the row leaves it out.
	branchShown bool
	index       int
}

// conversationList shows saved conversations grouped by workspace: every
// project and each of its working trees is a Collapsible, a tree nested in its
// project's panel.
func (cw *ChatWindow) conversationList(c *mgo.Context) {
	// Each row carries its workspace's git summary, and every workspace in
	// the list groups under its project's main tree. A workspace with no
	// conversation yet — one set from the worktree panel — still needs its
	// summary loaded, or it would fall back to its own path and split off
	// from the project.
	for _, ws := range cw.workspaces() {
		cw.ensureConvGit(ws)
	}
	groups := splitConvRows(cw.buildConvRows(nil))
	if len(groups) == 0 {
		u := mcore.Density(c).Unit()
		k := mcore.Tokens(c)
		caption := mcore.FontSize(c, mtheme.CaptionSize)
		mgo.Column(c).Grow(1).FillWidth().MinHeight(0).Padding(u*4, u*2).Gap(u * 1.5).
			AlignItems(mgo.Center).Justify(mgo.Center).Children(func() {
			icons.DrawKubaiBadge(c, "message-square", 44, 24, k.Accent, true, false)
			if cw.folderFilter != "" {
				mgo.Text(c, "该文件夹下暂无会话").FontSize(caption).TextColor(k.TextMuted)
				if kit.Button(c, "查看全部会话", kit.ButtonOptions{Variant: kit.Ghost, Icon: icons.Must("refresh-cw")}).Clicked() {
					cw.folderFilter = ""
					cw.invalidate()
				}
			} else {
				mgo.Text(c, "还没有会话").FontSize(caption).TextColor(k.TextMuted)
				mgo.Text(c, "点击上方「新会话」开始对话").FontSize(caption - 1).TextColor(k.TextMuted)
			}
		})
		return
	}
	mgo.Scroll(c).Grow(1).MinHeight(0).Padding(0, 10, 0, 0).Children(func() {
		u := mcore.Density(c).Unit()
		k := mcore.Tokens(c)
		for _, g := range groups {
			open := !cw.wsCollapsed[g.key]
			was := open
			icon := "folder"
			if g.ws == "" {
				icon = "message-square"
			}
			cw.convDisclosure(c, convDisclosureOptions{
				key: g.key, title: workspaceTitle(g.ws), icon: icon,
				indent: u * 3, iconColor: k.Accent, textColor: k.Text, weight: 600,
				open: &open,
				content: func() {
					if len(g.trees) > 0 {
						for _, t := range g.trees {
							topen := !cw.wsCollapsed[t.key]
							twas := topen
							cw.convDisclosure(c, convDisclosureOptions{
								key: t.key, title: cw.worktreeHeaderLabel(t.ws), icon: "git-branch",
								indent: u * 2.5, iconColor: k.TextMuted, textColor: k.TextMuted, weight: 400,
								open:     &topen,
								trailing: func() { cw.worktreeDiffSummary(c, t.ws) },
								content: func() {
									for _, i := range t.rows {
										cw.convRow(c, i, true)
									}
								},
							})
							if topen != twas {
								cw.wsCollapsed[t.key] = !topen
							}
						}
						return
					}
					for _, i := range g.direct {
						cw.convRow(c, i, false)
					}
				},
			})
			if open != was {
				cw.wsCollapsed[g.key] = !open
			}
		}
	})
}

type convDisclosureOptions struct {
	key       string
	title     string
	icon      string
	indent    float32
	iconColor mgo.Color
	textColor mgo.Color
	weight    int
	open      *bool
	trailing  func()
	content   func()
}

func (cw *ChatWindow) convDisclosure(c *mgo.Context, opts convDisclosureOptions) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	mgo.Column(c).FillWidth().Shrink(0).Children(func() {
		p := mgo.CollapsibleBase(c.Key(opts.key), opts.open)
		tr := p.Trigger.FillWidth().MinHeight(mcore.Density(c).ControlHeight()).
			AlignItems(mgo.Center).Gap(u).Padding(u*0.5, u).Radius(mtheme.ControlRadius)
		if tr.Hovered() {
			tr.Background(k.SurfaceHover)
		}
		tr.Children(func() {
			icons.DrawKubai(c, opts.icon, 15, opts.iconColor, *opts.open, tr.Hovered()).Shrink(0)
			mgo.Text(c, opts.title).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").
				FontWeight(opts.weight).TextColor(opts.textColor).Tooltip(opts.title)
			if opts.trailing != nil {
				opts.trailing()
			}
			arrow := "chevron-right"
			if *opts.open {
				arrow = "chevron-down"
			}
			mgo.Icon(c, icons.Must(arrow)).Size(14, 14).TextColor(k.TextMuted).Shrink(0)
		})
		if panel := p.Panel(opts.content); panel.Valid() {
			panel.Padding(u*0.5, 0).PaddingStart(opts.indent).Gap(u)
		}
	})
}

// convTreeGroup is one working tree of a project block: the tree's collapse
// key and the conversations its section holds.
type convTreeGroup struct {
	key  string
	ws   string
	rows []int
}

// convProjectGroup is one project block: the project's collapse key and the
// trees or, for a single-tree project, the conversations directly under it.
type convProjectGroup struct {
	key    string
	ws     string
	trees  []convTreeGroup
	direct []int
}

// splitConvRows folds the flat row list into project blocks, each keeping the
// tree sections its rows carry.
func splitConvRows(rows []convRow) []convProjectGroup {
	var groups []convProjectGroup
	for _, r := range rows {
		switch {
		case r.header && !r.sub:
			groups = append(groups, convProjectGroup{key: r.key, ws: r.ws})
		case r.header:
			if len(groups) == 0 {
				continue
			}
			g := &groups[len(groups)-1]
			g.trees = append(g.trees, convTreeGroup{key: r.key, ws: r.ws})
		default:
			if len(groups) == 0 {
				continue
			}
			g := &groups[len(groups)-1]
			if n := len(g.trees); n > 0 {
				g.trees[n-1].rows = append(g.trees[n-1].rows, r.index)
			} else {
				g.direct = append(g.direct, r.index)
			}
		}
	}
	return groups
}

func (cw *ChatWindow) groupedConvRows() []convRow {
	return cw.buildConvRows(cw.wsCollapsed)
}

func (cw *ChatWindow) buildConvRows(collapsed map[string]bool) []convRow {
	// Conversations group under the main working tree of their workspace's
	// repository, so every linked tree's sessions sit together.
	groups := map[string][]int{}
	order := []string{}
	seen := map[string]bool{}
	for i, conv := range cw.convs {
		if conv.Archived && !cw.showArchived {
			continue
		}
		if cw.folderFilter != "" && conv.Folder != cw.folderFilter {
			continue
		}
		g := cw.convGitGroup(conv.Workspace)
		if !seen[g] {
			seen[g] = true
			order = append(order, g)
		}
		groups[g] = append(groups[g], i)
	}
	// Within each project, pinned conversations come first, then newest.
	for g, idxs := range groups {
		sort.SliceStable(idxs, func(a, b int) bool {
			ca, cb := cw.convs[idxs[a]], cw.convs[idxs[b]]
			if ca.Pinned != cb.Pinned {
				return ca.Pinned
			}
			return convLast(ca).After(convLast(cb))
		})
		groups[g] = idxs
	}
	// Projects keep the order they were added to the configuration, so the
	// sidebar stays where the user left it: neither switching projects nor
	// running a session moves a group up the list.
	var list []string
	taken := map[string]bool{}
	for _, ws := range cw.cfg.Workspaces {
		g := cw.convGitGroup(ws)
		if g != "" && !taken[g] {
			list = append(list, g)
			taken[g] = true
		}
	}
	// A project holding sessions but absent from the configuration — opened
	// once and never saved — follows, in the order its sessions are listed.
	for _, g := range order {
		if !taken[g] {
			list = append(list, g)
			taken[g] = true
		}
	}
	var rows []convRow
	for _, g := range list {
		// The project header's collapse state lives under the group key: the
		// header toggles cw.wsCollapsed[key], so the same key must be what the
		// row below checks, or clicking the chevron writes one key and the
		// list reads another and nothing folds.
		key := centerStateKey(g)
		rows = append(rows, convRow{header: true, ws: g, key: key})
		if collapsed[key] {
			continue
		}
		// A project's working trees are its own directories, so each tree
		// holding sessions gets a header of its own under the project; a
		// tree with none is not listed. Every tree is labelled, even the
		// project's only one, so the sidebar keeps the same shape whether a
		// project has one working tree or many.
		members := map[string][]int{}
		for _, i := range groups[g] {
			ws := cw.convs[i].Workspace
			members[ws] = append(members[ws], i)
		}
		trees := cw.groupTrees(g, members)
		// A tree header that would repeat the project's own title — the
		// project's only directory, a plain directory, the empty workspace —
		// is dropped, so those sessions sit directly under the project
		// instead of a duplicated layer. A git tree keeps its header: its
		// branch names it where the project is named by its directory.
		groupTitle := workspaceTitle(g)
		for ti, t := range trees {
			labelled := cw.worktreeHeaderLabel(t) != groupTitle
			if labelled {
				key := cw.treeCollapseKey(t, ti)
				rows = append(rows, convRow{header: true, ws: t, sub: true, first: ti == 0, key: key})
				if collapsed[key] {
					continue
				}
			}
			for _, i := range members[t] {
				rows = append(rows, convRow{index: i, branchShown: labelled})
			}
		}
	}
	return rows
}

// groupTrees lists the working trees that hold sessions of the project keyed
// by g, in the order git reports them — the main tree first, then the linked
// ones as they were created. The order is deliberately independent of when a
// session last ran, so a tree does not jump up the sidebar just because it
// was used; its place stays where the user learned to find it.
func (cw *ChatWindow) groupTrees(g string, members map[string][]int) []string {
	var trees []string
	seen := map[string]bool{}
	for _, t := range cw.projectWorktrees(g) {
		if len(members[t]) == 0 || seen[t] {
			continue
		}
		seen[t] = true
		trees = append(trees, t)
	}
	// A tree git no longer reports — one removed behind the app's back —
	// still has sessions to show, so it follows in path order.
	var rest []string
	for ws := range members {
		if ws == "" || seen[ws] {
			continue
		}
		rest = append(rest, ws)
	}
	sort.Strings(rest)
	return append(trees, rest...)
}

// projectWorktrees is the tree list git reported for the project, with its
// main tree first. It falls back to the group path alone before the summary
// has loaded.
func (cw *ChatWindow) projectWorktrees(g string) []string {
	if p := cw.convGitProject(g); p != nil && len(p.Worktrees) > 0 {
		return p.Worktrees
	}
	return []string{g}
}

// treeCollapseKey names a tree header's collapse state. The main tree's header
// sits right under the project's, which is keyed by the same path, so the
// first tree of a labelled project takes a key of its own.
func (cw *ChatWindow) treeCollapseKey(ws string, rank int) string {
	if rank == 0 {
		return "tree:" + ws
	}
	return ws
}

// worktreeDiffSummary shows a tree's uncommitted line counts, drawn only when
// the tree has changes.
func (cw *ChatWindow) worktreeDiffSummary(c *mgo.Context, ws string) {
	added, deleted := cw.convGitDiff(ws)
	if added == 0 && deleted == 0 {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Row(c).Gap(u / 2).AlignItems(mgo.Center).Children(func() {
		mgo.Text(c, "+"+shortLineCount(added)).Font(mtheme.MonoFont).
			FontSize(caption).TextColor(k.Success).Shrink(0)
		mgo.Text(c, "-"+shortLineCount(deleted)).Font(mtheme.MonoFont).
			FontSize(caption).TextColor(k.Danger).Shrink(0)
	})
}

// shortLineCount abbreviates a line count the way the conversation rows do,
// so the sidebar reads the same whichever row carries the counts.
func shortLineCount(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fm", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1_000)
	}
	return strconv.Itoa(n)
}

// worktreeHeaderLabel is the branch a tree has checked out, falling back to
// the directory when the summary has not loaded yet.
func (cw *ChatWindow) worktreeHeaderLabel(ws string) string {
	if branch := cw.convGitSubtitle(ws); branch != "" {
		return branch
	}
	return workspaceTitle(ws)
}

func workspaceTitle(ws string) string {
	if ws == "" {
		return "无项目"
	}
	if base := filepath.Base(ws); base != "" && base != "." && base != string(filepath.Separator) {
		return base
	}
	return ws
}

// workspaceMeaningful reports whether a workspace path tells the reader
// anything: the empty workspace and the root directory carry no place, so a
// recent row does better without the folder line at all.
func workspaceMeaningful(ws string) bool {
	return ws != "" && ws != string(filepath.Separator)
}

// convRow renders one conversation with open, rename, export and delete actions.
func (cw *ChatWindow) convRow(c *mgo.Context, i int, branchShown bool) {
	conv := cw.convs[i]
	branch := cw.convGitSubtitle(conv.Workspace)
	added, deleted := cw.convGitDiff(conv.Workspace)
	subtitle := branch
	// A tree header above the row already names the branch and summarises the
	// tree's changes, so the row drops both rather than saying them twice.
	if branchShown {
		subtitle, added, deleted = "", 0, 0
	}
	mc := kit.ChatConversation{
		ID: conv.ID, Title: conv.Title, Updated: convLast(conv),
		Subtitle: subtitle, DiffAdded: added, DiffDeleted: deleted,
		Workspace: conv.Workspace, Branch: branch,
		Pinned: conv.Pinned, Archived: conv.Archived, Folder: conv.Folder,
		Folders: cw.cfg.Folders,
	}
	selected := cw.cur != nil && cw.cur.ID == conv.ID
	var v kit.ConversationItemView
	mgo.Row(c).FillWidth().AlignItems(mgo.Center).Children(func() {
		cw.convLeading(c, conv, 16)
		if cw.hasDraft(conv.ID) {
			mgo.Text(c, "草稿").FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(mcore.Tokens(c).Accent).SingleLine().Shrink(0)
		}
		mgo.Box(c).Grow(1).MinWidth(0).Children(func() {
			v = kit.ConversationItem(c, &mc, kit.ConversationItemOptions{
				Selected: selected, Status: cw.convStatusOf(conv.ID),
			})
		})
		cw.convHoverCard(c, v.Element, conv)
	})
	switch {
	case v.Opened:
		cw.selectConversation(conv.ID)
	case v.CopyPath:
		c.WriteClipboard(conv.Workspace)
	case v.CopyBranch:
		if mc.Branch != "" {
			c.WriteClipboard(mc.Branch)
		}
	case v.Reveal:
		revealPath(conv.Workspace)
	case v.Renamed:
		cw.convs[i].Title = mc.Title
		_ = cw.convManager.SaveConversation(&cw.convs[i])
		cw.indexConversationAsync(&cw.convs[i])
	case v.PinToggled:
		cw.convs[i].Pinned = !cw.convs[i].Pinned
		_ = cw.convManager.SaveConversation(&cw.convs[i])
		cw.reloadConvs()
		cw.invalidate()
	case v.ArchiveToggled:
		cw.convs[i].Archived = !cw.convs[i].Archived
		_ = cw.convManager.SaveConversation(&cw.convs[i])
		cw.reloadConvs()
		cw.invalidate()
	case v.FolderMoveSet:
		cw.convs[i].Folder = v.FolderMove
		_ = cw.convManager.SaveConversation(&cw.convs[i])
		cw.reloadConvs()
		cw.invalidate()
	case v.Duplicated:
		cw.duplicateConversation(conv.ID)
	case v.Exported:
		cw.exportConversation(c, conv.ID)
	case v.Deleted:
		cw.askDeleteConversation(conv.ID, conv.Title)
	}
}

// convHoverCard is the card shown beside a conversation while the pointer
// rests on its row: the title, the branch and change count, the change
// breakdown, the directory and whether the workspace is the main working tree
// of its project.
func (cw *ChatWindow) convHoverCard(c *mgo.Context, item mgo.Element, conv models.Conversation) {
	if !item.Valid() {
		return
	}
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.TooltipBase(c, item, func(tip mgo.Element) {
		tip.AttachTo(item, mgo.AnchorEnd, mgo.AnchorStart).Margin(0, 0, 0, u*2)
		tip.MaxWidth(360).Padding(u*2, u*3).Gap(u).Background(k.Surface).
			Border(mtheme.BorderWidth, k.Border).Radius(mtheme.PopupRadius).
			Shadow(0, 6, 18, 0, mgo.RGBA(0, 0, 0, 0.16))
		tip.Children(func() {
			mgo.Text(c, conv.Title).FontWeight(600).SingleLine().Ellipsis("…")
			if sub := cw.convGitSubtitle(conv.Workspace); sub != "" {
				mgo.Text(c, sub).FontSize(caption).TextColor(k.Accent).SingleLine().Ellipsis("…")
			}
			if conv.Workspace == "" {
				return
			}
			mgo.Text(c, "分析："+cw.convGitAnalysis(conv.Workspace)).
				FontSize(caption).TextColor(k.TextMuted)
			mgo.Text(c, conv.Workspace).Font(mtheme.MonoFont).FontSize(caption).
				TextColor(k.TextMuted).SingleLine().Ellipsis("…")
			label := "工作树"
			if cw.convGitMain(conv.Workspace) {
				label = "主工作树"
			}
			mgo.Text(c, label).FontSize(caption).TextColor(k.Accent).Padding(0, u/2).
				Radius(mtheme.ControlRadius).Border(mtheme.BorderWidth, k.Border).
				AlignSelf(mgo.Start).SingleLine().Shrink(0)
		})
	})
}

// convStatusOf reports the conversation's runtime phase: a waiting permission
// outranks a running reply or task, and an idle conversation shows no light.
func (cw *ChatWindow) convStatusOf(convID string) kit.ConversationStatus {
	if convID == "" {
		return kit.ConvIdle
	}
	if cw.askQ != nil && cw.askQ.convID != "" && cw.askQ.convID == convID {
		return kit.ConvWaiting
	}
	if cw.channelAskWaiting(convID) {
		return kit.ConvWaiting
	}
	cw.acp.mu.Lock()
	waiting := false
	if cw.acp.permissionShow && cw.acp.permissionReq != nil {
		waiting = cw.acpConvIDOfLocked(cw.acp.permissionReq.SessionId) == convID
	}
	cw.acp.mu.Unlock()
	if waiting {
		return kit.ConvWaiting
	}
	if cw.streamingConv(convID) {
		return kit.ConvRunning
	}
	for _, t := range cw.cfg.AutoTasks {
		if t.ConvID == convID && cw.autoRunning[t.ID] {
			return kit.ConvRunning
		}
	}
	return kit.ConvIdle
}

// duplicateConversation copies a conversation into a new session.
func (cw *ChatWindow) duplicateConversation(id string) {
	if cw.convManager == nil {
		return
	}
	src, err := cw.loadChatConversation(id)
	if err != nil {
		cw.toast("复制失败："+err.Error(), mcore.SeverityWarning)
		return
	}
	title := src.Title + " 副本"
	if strings.TrimSpace(src.Title) == "" {
		title = "会话副本"
	}
	branch, err := cw.convManager.BranchConversation(src, len(src.Messages)-1, title)
	if err != nil || branch == nil {
		cw.toast("复制失败", mcore.SeverityWarning)
		return
	}
	cw.indexConversationAsync(branch)
	cw.reloadConvs()
	cw.selectConversation(branch.ID)
	cw.toast("已复制会话", mcore.SeveritySuccess)
	cw.invalidate()
}

// exportConversation copies the conversation as Markdown to the clipboard.
func (cw *ChatWindow) exportConversation(c *mgo.Context, id string) {
	conv, err := cw.loadChatConversation(id)
	if err != nil {
		cw.toast("导出失败："+err.Error(), mcore.SeverityError)
		return
	}
	msgs := make([]kit.SessionMessage, 0, len(conv.Messages))
	for _, m := range conv.Messages {
		role := kit.SessionUser
		switch m.Role {
		case "assistant":
			role = kit.SessionAssistant
		case "system":
			role = kit.SessionSystem
		}
		msgs = append(msgs, kit.SessionMessage{Role: role, Text: m.Content, Time: m.Timestamp})
	}
	c.WriteClipboard(kit.ExportConversation(conv.Title, msgs, kit.ExportMarkdown))
	cw.toast("已复制「"+conv.Title+"」的 Markdown", mcore.SeveritySuccess)
}

// menuItem is one row of a new-conversation menu, with an optional leading mark.
func menuItem(c *mgo.Context, leading func(), label string, action func()) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	b := mgo.ButtonBase(c).FillWidth().Justify(mgo.Start).Gap(u).AlignItems(mgo.Center).
		MinHeight(mcore.Density(c).ControlHeight()).Padding(0, u*2).Radius(mtheme.ControlRadius)
	if b.Hovered() {
		b.Background(k.SurfaceHover)
	}
	b.Children(func() {
		if leading != nil {
			leading()
		}
		mgo.Text(c, label).SingleLine().Grow(1).MinWidth(0).Ellipsis("…")
	})
	if b.Clicked() {
		action()
	}
}

func iconLeading(c *mgo.Context, name string) func() {
	return func() {
		icons.DrawKubai(c, name, 16, mcore.Tokens(c).Accent, true, false).Shrink(0)
	}
}

func logoLeading(c *mgo.Context, name string) func() {
	return func() {
		acpIcon(c, name, 16, 16)
	}
}

// convLeading shows the conversation agent's logo or generated avatar at size.
func (cw *ChatWindow) convLeading(c *mgo.Context, conv models.Conversation, size float32) {
	u := mcore.Density(c).Unit()
	switch {
	case strings.HasPrefix(conv.Agent, "acp:"):
		name := strings.TrimPrefix(conv.Agent, "acp:")
		mgo.Row(c).Margin(0, 0, 0, u).Children(func() { cw.acpLeading(c, name, size) })
	case strings.HasPrefix(conv.Agent, "a2a:"), strings.HasPrefix(conv.Agent, "agui:"):
		mgo.Row(c).Margin(0, 0, 0, u).Children(func() {
			cw.remoteLeadingByRef(c, conv.Agent, size)
		})
	case strings.HasPrefix(conv.Agent, "agent:"):
		name := strings.TrimPrefix(conv.Agent, "agent:")
		mgo.Row(c).Margin(0, 0, 0, u).Children(func() { cw.agentMarkByName(c, name, size) })
	default:
		icons.DrawKubai(c, chatAgentIcon, size, mcore.Tokens(c).Accent, true, false).Margin(0, 0, 0, u)
	}
}
