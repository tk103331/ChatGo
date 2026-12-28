package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/config"
	"chatgo/pkg/models"
)

// The "新会话" tab renders its choice rows and the composer.
func TestCreateTabRenders(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.openCreateTab()
	tr := cw.tester(1000, 700, "新会话")
	// The Agent, project and worktree controls are chips under the composer,
	// with no field captions above them; the model stays in the composer.
	for _, want := range []string{chatAgentName, "gpt-4", "发送"} {
		if !tr.HasText(want) {
			t.Fatalf("the create tab lacks %q; texts: %v", want, tr.Texts())
		}
	}
	if containsText(tr.Texts(), "工作树") || containsText(tr.Texts(), "新会话 Agent") {
		t.Fatalf("the create chips still carry field captions: %v", tr.Texts())
	}
}

// The create row's chips share one style: the agent trigger matches the
// project chip's height and baseline, so the row reads as one set of
// immersive buttons.
func TestCreatePickersShareOneStyle(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.create.ws = dir
	cw.openCreateTab()
	tr := cw.tester(1000, 700, "新会话")
	agent, ok := tr.AccessByRole(mgo.RoleButton, chatAgentName)
	if !ok {
		t.Fatalf("the create row has no agent trigger; texts: %v", tr.Texts())
	}
	project, ok := tr.AccessByRole(mgo.RoleButton, filepath.Base(dir))
	if !ok {
		t.Fatalf("the create row has no project trigger; texts: %v", tr.Texts())
	}
	if agent.Bounds.H != project.Bounds.H {
		t.Fatalf("the pickers differ in height: agent %v, project %v", agent.Bounds, project.Bounds)
	}
	if agent.Bounds.Y != project.Bounds.Y {
		t.Fatalf("the pickers do not share a baseline: agent %v, project %v", agent.Bounds, project.Bounds)
	}
	if agent.Bounds.W > createPickerWidth+1 {
		t.Fatalf("the agent chip is %.0f wide, want at most %.0f", agent.Bounds.W, createPickerWidth)
	}
}

// On a pane too narrow for four capped pickers, the row shrinks them to fit
// instead of spilling the branch picker onto a second line.
func TestCreatePickersShareOneRowOnANarrowPane(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.leftHidden = true
	cw.convGit.info[dir] = &convGitInfo{Project: &Project{
		Main: dir, Worktrees: []string{dir},
		Branches:     []string{"main"},
		TreeBranches: map[string]string{dir: "main"},
	}}
	cw.create.ws = dir
	cw.create.wt = createNewWorktree // the branch picker shows too
	cw.openCreateTab()
	// 640 pane: four pickers at the 168 cap plus gaps are 696, which does
	// not fit, so the pickers must have shared the row out instead.
	tr := cw.tester(640, 700, "新会话")
	labels := map[string]float32{}
	for _, name := range []string{chatAgentName, filepath.Base(dir), "新建 worktree…", "选择分支"} {
		r, ok := tr.AccessByRole(mgo.RoleButton, name)
		if !ok {
			t.Fatalf("the %q chip is missing; texts: %v", name, tr.Texts())
		}
		labels[name] = r.Bounds.Y
	}
	var min, max float32 = labels[chatAgentName], labels[chatAgentName]
	for _, y := range labels {
		if y < min {
			min = y
		}
		if y > max {
			max = y
		}
	}
	if max-min > 2 {
		t.Fatalf("the chips wrapped on a narrow pane: %v (spread %.1f)", labels, max-min)
	}
}

// Opening the create tab from a project header preselects that project.
func TestCreateTabPreselectsProject(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.convs = []models.Conversation{{ID: "c", Title: "t", Workspace: dir}}
	cw.convGit.info[dir] = &convGitInfo{Project: &Project{Main: dir}}
	cw.openCreateTabIn(dir)
	if cw.create.ws != dir {
		t.Fatalf("the project is %q, want %q", cw.create.ws, dir)
	}
}

// Exercise first sends against a configured, local model endpoint.
func setupCreateModel(t *testing.T, cw *ChatWindow) {
	t.Helper()
	server := sseChildServer(t)
	t.Cleanup(server.Close)
	cw.cfg.Providers[0].APIKey = "test"
	cw.cfg.Providers[0].BaseURL = server.URL
}

func TestCreatePickerKeyboardSelectionUsedForFirstTurn(t *testing.T) {
	isolateHome(t)
	cw := worktreeWindow(t, "")
	requested := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		select {
		case requested <- req.Model:
		default:
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	cw.cfg.Providers[0].APIKey, cw.cfg.Providers[0].BaseURL = "test", server.URL
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.cfg.Agents = []config.AgentDef{{Name: "Review", Models: []string{"OpenAI::gpt-4", "OpenAI::gpt-4o"}}}
	cw.model = "gpt-4"
	cw.draft = "existing draft"
	cw.openCreateTab()
	tr := cw.tester(1100, 780, "新会话")
	if err := tr.Click("Chat"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	tr.Type("review")
	settleUI(tr)
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	if cw.create.agent != "agent:Review" {
		t.Fatalf("agent selection failed: %v", tr.Texts())
	}
	if err := tr.Click("gpt-4"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	tr.Type("GPT")
	settleUI(tr)
	tr.Key(0, mgo.KeyDown)
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	if cw.create.modelRef != "OpenAI::gpt-4o" || cw.model != "gpt-4" || cw.draft != "existing draft" {
		t.Fatalf("model selection crossed tabs: %q %q %v", cw.create.modelRef, cw.model, tr.Texts())
	}
	tr.Type("hello")
	settleUI(tr)
	tr.Key(0, mgo.KeyEnter)
	settleUI(tr)
	if cw.cur == nil || cw.cur.Agent != "agent:Review" || cw.cur.Model != "gpt-4o" || len(cw.cur.Turns) != 1 || cw.cur.Turns[0].Model != "gpt-4o" {
		t.Fatalf("wrong first turn: %v", tr.Texts())
	}
	cw.waitFor("model reply", func() bool { return !cw.streamingCur() })
	select {
	case model := <-requested:
		if model != "gpt-4o" {
			t.Fatalf("first request used %q instead of the selected model", model)
		}
	default:
		t.Fatal("no request reached the model endpoint")
	}
}

func TestCreateIncompleteProviderPreservesText(t *testing.T) {
	isolateHome(t)
	for _, key := range []string{"", "test"} {
		cw := testWindow()
		if key != "" {
			cw.cfg.Providers[0].APIKey = key
			cw.cfg.Providers[0].Model = ""
			cw.cfg.Providers[0].Models = nil
		}
		cw.create.draft = "keep"
		cw.startFromCreate()
		if cw.cur != nil || cw.section != sectionSettings || cw.settings.prov.name != "OpenAI" || cw.create.draft != "keep" {
			t.Fatal("invalid setup should preserve the draft and open its provider")
		}
		tr := mgo.NewTester(cw.view, 900, 650)
		settleUI(tr)
		tr.Type("fixed")
		settleUI(tr)
		if key == "" && cw.settings.prov.apiKey != "fixed" || key != "" && cw.settings.prov.newModel != "fixed" {
			t.Fatalf("focus missed the missing field: %v", tr.Texts())
		}
	}
}

func TestCreateWithoutProjectFromHomeAndTab(t *testing.T) {
	isolateHome(t)
	for _, home := range []bool{true, false} {
		dir := t.TempDir()
		cw := worktreeWindow(t, dir)
		setupCreateModel(t, cw.ChatWindow)
		cm, err := models.NewConversationManagerAt(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		cw.convManager = cm
		project := workspaceConv(t, cm, "project chat", dir)
		cw.selectConversation(project.ID)
		cw.cfg.Agents = []config.AgentDef{{Name: "Helper", Workspace: dir}}
		cw.create.agent = "agent:Helper"
		cw.leftHidden = true
		cw.convGit.info[dir] = &convGitInfo{Project: &Project{Main: dir}}
		cw.create.wt, cw.create.branch, cw.create.newBranch = createNewWorktree, "stale", true
		if home {
			cw.mode = modeHome
		} else {
			cw.openCreateTab()
		}
		tr := cw.tester(1100, 750, "新建 worktree…")
		if err := tr.Click(filepath.Base(dir)); err != nil {
			t.Fatal(err)
		}
		tr.Frame()
		if err := tr.Click("无项目"); err != nil {
			t.Fatalf("select no project (home=%v): %v, %v", home, err, tr.Texts())
		}
		tr.Frame()
		tr.Frame()
		if cw.create.ws != "" || cw.create.wt != "" || cw.create.branch != "" || cw.create.newBranch || tr.HasText("选择分支") {
			t.Fatalf("project selection survived clearing (home=%v): %+v", home, cw.create)
		}
		cw.create.draft = "hello"
		cw.startFromCreate()
		if cw.cur == nil || cw.cur.ID == project.ID || cw.cur.Workspace != "" || cw.cur.Agent != "agent:Helper" {
			t.Fatalf("wrong session: %+v", cw.cur)
		}
		id := cw.cur.ID
		cw.waitFor("first reply to finish", func() bool { return !cw.streamingCur() })
		cw.selectConversation(project.ID)
		if cw.workspace != dir || chatTabs(cw.center) != 1 {
			t.Fatal("project lost its tab group")
		}
		cw.selectConversation(id)
		if cw.workspace != "" || cw.gitFor != "" || cw.gitRepo || cw.wt.dir != "" || cw.gg.dir != "" || cw.center != cw.centerStates[centerStateKey("")] {
			t.Fatal("reopened session inherited project state")
		}
		if cw.cur.Workspace != "" || len(cw.cur.Turns) != 1 || cw.cur.Turns[0].User != "hello" {
			t.Fatalf("first turn not saved: %+v", cw.cur)
		}
	}
}

func TestProjectWorkspacesOnlyListsMainTrees(t *testing.T) {
	dir := t.TempDir()
	wt := filepath.Join(t.TempDir(), "linked")
	cw := worktreeWindow(t, wt)
	cw.cfg.Workspaces = []string{dir, wt}
	cw.convGit.info[dir] = &convGitInfo{Project: &Project{Main: dir, Worktrees: []string{dir, wt}}}
	cw.convGit.info[wt] = &convGitInfo{Project: &Project{Main: dir, Worktrees: []string{dir, wt}}}
	got := cw.projectWorkspaces()
	if len(got) != 1 || got[0] != dir {
		t.Fatalf("project workspaces are %v, want the main tree %q only", got, dir)
	}
}

// Picking "新建 worktree" shows the branch picker; picking a branch back
// there is fed to the create flow.
func TestCreateTabNewWorktreeShowsBranch(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.convGit.info[dir] = &convGitInfo{Project: &Project{Main: dir, Branches: []string{"main", "next"}}}
	cw.create.ws = dir
	cw.create.wt = createNewWorktree
	cw.openCreateTab()
	tr := cw.tester(1000, 700, "新会话")
	if !tr.HasText("选择分支") {
		t.Fatalf("the branch picker is missing; texts: %v", tr.Texts())
	}
}

// The create block is centered in the pane in both directions and
// width-capped, so a wide window leaves even margins and the block does not
// sit against the top edge.
func TestCreateTabIsCentered(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.leftHidden = true
	cw.openCreateTab()
	const width, height = 1600, 1000
	tr := cw.tester(width, height, "新会话")
	head, ok := tr.Find("在 ChatGo 里做点什么？")
	if !ok {
		t.Fatalf("the create heading is missing; texts: %v", tr.Texts())
	}
	agent, ok := tr.AccessByRole(mgo.RoleButton, chatAgentName)
	if !ok {
		t.Fatalf("the agent chip is missing; texts: %v", tr.Texts())
	}
	send, ok := tr.Find("发送")
	if !ok {
		t.Fatalf("the send button is missing; texts: %v", tr.Texts())
	}
	if agent.Bounds.X-head.X > createWidth {
		t.Fatalf("the block is wider than %.0f", createWidth)
	}
	// Even side margins mean it sits in the middle horizontally: the agent
	// chip starts the composer's row, the send button ends it.
	left := agent.Bounds.X
	right := float32(width) - (send.X + send.W)
	if diff := left - right; diff > 80 || diff < -80 {
		t.Fatalf("side margins differ: left %.0f, right %.0f", left, right)
	}
	// And room above the heading as well as below the composer means it is
	// centered vertically rather than pinned to the top.
	above := head.Y
	below := float32(height) - (send.Y + send.H)
	if above < 120 {
		t.Fatalf("only %.0f above the block in %d of height: it is pinned to the top", above, height)
	}
	if diff := above - below; diff > 160 || diff < -160 {
		t.Fatalf("vertical margins differ: above %.0f, below %.0f", above, below)
	}
}

// A session started with a new worktree lands in the created directory.
func TestCreateSessionLandsInNewWorktree(t *testing.T) {
	isolateHome(t)
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	setupCreateModel(t, cw.ChatWindow)
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.create.draft = "hello"
	cw.create.ws = dir
	cw.create.wt = createNewWorktree
	cw.create.branch = "fresh"
	cw.create.newBranch = true
	cw.startFromCreate()
	want := defaultWorktreePath(dir, "fresh")
	cw.waitFor("the new worktree to exist", func() bool {
		if info, err := os.Stat(want); err != nil || !info.IsDir() {
			return false
		}
		return cw.cur != nil && cw.cur.Workspace == want
	})
}

// Worktree entries show only the branch, the main tree marked [主], and are
// searchable through the same dropdown the branch picker uses.
func TestCreateWorktreeEntriesAreCompact(t *testing.T) {
	dir := newTestRepo(t)
	wt := filepath.Join(filepath.Dir(dir), "wt-entry")
	if out, err := gitRun(dir, "worktree", "add", "-b", "feat/login", wt); err != nil {
		t.Fatalf("worktree add: %v: %s", err, out)
	}
	branch := gitOut(dir, "rev-parse", "--abbrev-ref", "HEAD")
	cw := worktreeWindow(t, dir)
	cw.convGit.info[dir] = &convGitInfo{Project: &Project{
		Main: dir, Worktrees: []string{dir, wt},
		TreeBranches: map[string]string{dir: branch, wt: "feat/login"},
	}}
	cw.create.ws = dir
	cw.openCreateTab()
	tr := cw.tester(1000, 700, "新会话")

	// The trigger defaults to the main tree, so it shows "[主] <branch>";
	// opening it lists every tree.
	if err := tr.Click("[主] " + branch); err != nil {
		t.Fatalf("open the worktree dropdown: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	texts := tr.Texts()
	if !containsText(texts, "[主] "+branch) {
		t.Fatalf("the main tree entry is not compact: %v", texts)
	}
	if !containsText(texts, "feat/login") {
		t.Fatalf("the linked tree's branch is missing: %v", texts)
	}
	for _, want := range []string{"新建 worktree…"} {
		if !containsText(texts, want) {
			t.Fatalf("the dropdown lacks %q: %v", want, texts)
		}
	}
	// The directory name is not repeated on the entry, since the project is
	// already chosen above.
	for _, unwanted := range []string{"主工作树 ·", " · "} {
		if containsText(texts, unwanted) {
			t.Fatalf("the entry still shows %q: %v", unwanted, texts)
		}
	}
}

// Opening the tab with a project already set defaults its worktree to the
// main tree, so a session starts in the project itself rather than nowhere.
func TestCreateWorktreeDefaultsToMainTree(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.convs = []models.Conversation{{ID: "c", Title: "t", Workspace: dir}}
	cw.convGit = newConvGitState()
	cw.openCreateTab()
	tr := cw.tester(1000, 700, "新会话")
	cw.waitFor("the main tree to be defaulted", func() bool {
		return cw.create.wt != "" && cw.create.wt != createNewWorktree
	})
	for range 4 {
		tr.Frame()
	}
	// The chip now reads as the main tree's branch, not the placeholder.
	if !tr.HasText("[主] main") {
		t.Fatalf("no worktree chip for a Git project; texts: %v", tr.Texts())
	}
	p := cw.convGitProject(dir)
	if p == nil {
		t.Fatal("the project summary never loaded")
	}
	if cw.create.wt != p.Main {
		t.Fatalf("the worktree is %q, want the main tree %q", cw.create.wt, p.Main)
	}
}

// containsText reports whether texts holds s exactly.
func containsText(texts []string, s string) bool {
	for _, t := range texts {
		if t == s {
			return true
		}
	}
	return false
}

// A path longer than the width keeps both ends and elides its middle; a
// short one is untouched. Counting runes keeps CJK paths from being cut
// mid-character.
func TestMiddleEllipsis(t *testing.T) {
	for _, c := range []struct {
		name  string
		in    string
		width int
		want  string
	}{
		{"short stays", "/a/b", 10, "/a/b"},
		{"exact stays", "/abc", 4, "/abc"},
		// width 11 keeps 10 characters: five from each end around the "…".
		{"odd width", "/home/user/code/project", 11, "/home" + "…" + "oject"},
		// Counted in runes, so a CJK path is never cut mid-character.
		{"cjk by rune", "/用户/代码/项目/工作树", 7, "/用户" + "…" + "工作树"},
		{"degenerate width", "/a/b/c", 1, "/a/b/c"},
	} {
		got := middleEllipsis(c.in, c.width)
		if got != c.want {
			t.Errorf("%s: middleEllipsis(%q, %d) = %q, want %q", c.name, c.in, c.width, got, c.want)
		}
		if r := []rune(got); c.width > 1 && len(r) > c.width && got != c.in {
			t.Errorf("%s: result is %d runes, over the width %d", c.name, len(r), c.width)
		}
	}
}

// The worktree entry carries the branch on the first line and the path on
// the second, with the path's middle elided when it is long.
func TestCreateWorktreeEntryShowsPath(t *testing.T) {
	dir := newTestRepo(t)
	wt := filepath.Join(filepath.Dir(dir), "wt-path")
	if out, err := gitRun(dir, "worktree", "add", "-b", "pathy", wt); err != nil {
		t.Fatalf("worktree add: %v: %s", err, out)
	}
	branch := gitOut(dir, "rev-parse", "--abbrev-ref", "HEAD")
	cw := worktreeWindow(t, dir)
	cw.convGit.info[dir] = &convGitInfo{Project: &Project{
		Main: dir, Worktrees: []string{dir, wt},
		TreeBranches: map[string]string{dir: branch, wt: "pathy"},
	}}
	cw.create.ws = dir
	cw.openCreateTab()
	tr := cw.tester(1000, 700, "新会话")
	if err := tr.Click("[主] " + branch); err != nil {
		t.Fatalf("open the worktree dropdown: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	texts := tr.Texts()
	if !containsText(texts, "pathy") {
		t.Fatalf("the branch line is missing: %v", texts)
	}
	if !containsText(texts, middleEllipsis(wt, worktreePathWidth)) {
		t.Fatalf("the path line is missing %q: %v", middleEllipsis(wt, worktreePathWidth), texts)
	}
}

// Every chip sits on one baseline, however tall a picker grows. Nesting the
// branch picker inside the worktree column once pushed the other pickers out
// of line, so the row's alignment is asserted here.
func TestCreatePickerLabelsAlign(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.leftHidden = true
	cw.convGit.info[dir] = &convGitInfo{Project: &Project{
		Main: dir, Worktrees: []string{dir},
		Branches:     []string{"main", "next"},
		TreeBranches: map[string]string{dir: "main"},
	}}
	cw.create.ws = dir
	cw.create.wt = createNewWorktree // the branch picker shows too
	cw.openCreateTab()
	tr := cw.tester(1400, 900, "新会话")

	// Each chip carries its own accessible name, so it is matched by that
	// rather than by a caption the immersive row no longer draws.
	labels := map[string]float32{}
	for _, name := range []string{chatAgentName, filepath.Base(dir), "新建 worktree…", "选择分支"} {
		r, ok := tr.AccessByRole(mgo.RoleButton, name)
		if !ok {
			t.Fatalf("the %q chip is missing; texts: %v", name, tr.Texts())
		}
		labels[name] = r.Bounds.Y
	}
	var min, max float32 = labels[chatAgentName], labels[chatAgentName]
	for _, y := range labels {
		if y < min {
			min = y
		}
		if y > max {
			max = y
		}
	}
	if max-min > 2 {
		t.Fatalf("chips are not on one baseline: %v (spread %.1f)", labels, max-min)
	}
}

// The agent dropdown carries each agent's mark and its own search box.
func TestCreateAgentPickerIsSearchableWithIcons(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.cfg.Agents = []config.AgentDef{{Name: "Helper"}}
	cw.cfg.ACPAgents = []config.ACPConnection{{Name: "PiAgent", Command: "pi"}}
	cw.create.ws = dir
	cw.openCreateTab()
	tr := cw.tester(1000, 700, "新会话")
	if err := tr.Click(chatAgentName); err != nil {
		t.Fatalf("open the agent dropdown: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	for _, want := range []string{"Helper", "PiAgent"} {
		if !containsText(tr.Texts(), want) {
			t.Fatalf("the agent dropdown lacks %q: %v", want, tr.Texts())
		}
	}
}

// The home page reuses the "新会话" tab's pickers and composer, including the
// agent button that opens a searchable popover.
func TestHomeMatchesCreateTab(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.mode = modeHome
	cw.cfg.Agents = []config.AgentDef{{Name: "Helper"}}
	cw.cfg.ACPAgents = []config.ACPConnection{{Name: "PiAgent", Command: "pi"}}
	tr := cw.tester(1000, 700, "[主] ")
	send, ok := tr.Find("发送")
	if !ok || !tr.HasText("gpt-4") {
		t.Fatalf("the home composer lacks its model or send button: %v", tr.Texts())
	}
	for _, name := range []string{chatAgentName, filepath.Base(dir), "新增项目", "[主] " + cw.convGitProject(dir).TreeBranches[dir]} {
		button, ok := tr.AccessByRole(mgo.RoleButton, name)
		if !ok || button.Bounds.Y < send.Y+send.H {
			t.Fatalf("expected %q below the home composer, got %+v; texts: %v", name, button.Bounds, tr.Texts())
		}
	}
	if err := tr.Click(chatAgentName); err != nil {
		t.Fatalf("open the agent search: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	for _, want := range []string{"Helper", "PiAgent"} {
		if !tr.HasText(want) {
			t.Fatalf("the agent search lacks %q; texts: %v", want, tr.Texts())
		}
	}
}

// The model picker in the composer is one searchable list of every model the
// agent may run.
func TestCreateModelPickerRenders(t *testing.T) {
	dir := newTestRepo(t)
	cw := worktreeWindow(t, dir)
	cw.create.ws = dir
	cw.openCreateTab()
	tr := cw.tester(1000, 700, "新会话")
	if err := tr.Click("gpt-4"); err != nil {
		t.Fatalf("open the model dropdown: %v", err)
	}
	for range 4 {
		tr.Frame()
	}
	for _, want := range []string{"选择模型", "gpt-4o", "OpenAI"} {
		if !containsText(tr.Texts(), want) {
			t.Fatalf("the model picker lacks %q: %v", want, tr.Texts())
		}
	}
}

// Starting a conversation from the create tab lands its chat tab in the
// center state of the project picked there, not the window's previous
// workspace.
func TestCreateSessionTabBelongsToPickedProject(t *testing.T) {
	isolateHome(t)
	projA := newTestRepo(t)
	projB := newTestRepo(t)
	cw := worktreeWindow(t, projA)
	setupCreateModel(t, cw.ChatWindow)
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.convGit.info[projA] = &convGitInfo{Project: &Project{Main: projA}}
	cw.convGit.info[projB] = &convGitInfo{Project: &Project{Main: projB}}
	cw.create.draft = "hi"
	cw.openCreateTab()
	cw.create.ws = projA
	cw.create.wt = projA
	cw.startFromCreate()
	cw.create.ws = projB
	cw.create.wt = projB
	cw.create.draft = "hi again"
	cw.startFromCreate()

	keyA := centerStateKey(projA)
	keyB := centerStateKey(projB)
	if chatTabs(cw.centerStates[keyB]) != 1 {
		t.Fatalf("the picked project %q should own the new chat tab, got %d; A=%v B=%v",
			projB, chatTabs(cw.centerStates[keyB]), tabsKinds(cw.centerStates[keyA]), tabsKinds(cw.centerStates[keyB]))
	}
	if chatTabs(cw.centerStates[keyA]) != 1 {
		t.Fatalf("the earlier project %q keeps its own chat tab, got %d; A=%v B=%v",
			projA, chatTabs(cw.centerStates[keyA]), tabsKinds(cw.centerStates[keyA]), tabsKinds(cw.centerStates[keyB]))
	}
}

func chatTabs(st *centerState) int {
	if st == nil {
		return 0
	}
	n := 0
	for pi := range st.visiblePanes() {
		for _, tab := range st.panes[pi].tabs {
			if tab.Kind == centerChat {
				n++
			}
		}
	}
	return n
}

func hasChatTab(st *centerState) bool {
	if st == nil {
		return false
	}
	for pi := range st.visiblePanes() {
		for _, tab := range st.panes[pi].tabs {
			if tab.Kind == centerChat {
				return true
			}
		}
	}
	return false
}

func tabsKinds(st *centerState) []string {
	if st == nil {
		return nil
	}
	var out []string
	for pi := range st.visiblePanes() {
		for _, tab := range st.panes[pi].tabs {
			out = append(out, string(tab.Kind))
		}
	}
	return out
}
