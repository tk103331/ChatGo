// Package ui renders ChatGo with MyGo's native UI toolkit. The window's state
// lives in ChatWindow; its view method builds the interface from that state on
// every frame. Cohesive state clusters (ACP runtime, skills browser, MCP page)
// live in their own structs embedded in ChatWindow and are defined alongside
// the code that drives them.
package ui

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"chatgo/internal/browserrelay"
	"chatgo/internal/capture"
	"chatgo/internal/computeruse"
	"chatgo/internal/config"
	"chatgo/internal/hooks"
	"chatgo/internal/llm"
	"chatgo/internal/mcp"
	memstore "chatgo/internal/memory"
	"chatgo/internal/msgindex"
	"chatgo/internal/plugin"
	"chatgo/internal/ui/assets"
	usagestore "chatgo/internal/usage"
	"chatgo/internal/voice"
	"chatgo/internal/webui"
	"chatgo/pkg/a2ui"
	"chatgo/pkg/a2ui/hybrid"
	"chatgo/pkg/a2ui/native"
	"chatgo/pkg/a2ui/web"
	"chatgo/pkg/models"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	"github.com/cloudwego/eino/components/tool"
	"github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
)

const defaultTitle = "新会话"

// pageMode is which of the two windows the app shows.

type pageMode int

const (
	modeHome pageMode = iota
	modeChat
)

// ChatWindow is the application state the window draws.

type ChatWindow struct {
	cfg         *config.Config
	convManager *models.ConversationManager
	mcpManager  *MCPManagerWrapper
	// mcpApps serves MCP Apps views over the chatgo-mcp custom scheme.
	mcpApps *mcp.AppManager
	// appModelContext holds the last context each conversation's MCP Apps
	// views asked the model to see, keyed by conversation ID.
	appModelContext map[string]string
	// inlineApps are the MCP Apps views rendered in the message stream,
	// keyed by conversation and tool call. The mutex guards the map and each
	// view's fields, which the bridge's goroutines also touch.
	inlineApps map[string]*inlineApp
	inlineMu   sync.Mutex
	// appResources caches fetched view HTML by server and ui:// URI.
	appResources map[string]*mcp.AppResource
	appResMu     sync.Mutex
	// expandedApps records which tool calls show their inline view, keyed by
	// conversation and tool call. Main thread only.
	expandedApps map[string]bool
	// a2ui renders A2UI 1.0 surfaces sent by remote agents. The manager
	// serves the web renderer's pages; the router picks native or web per
	// surface. fed counts the envelopes already applied per message.
	a2uiMgr    *web.Manager
	a2ui       *hybrid.Router
	a2uiNative *native.Renderer
	a2uiWeb    *web.Renderer
	a2uiMu     sync.Mutex
	a2uiFed    map[string]int
	a2uiData   map[string]map[string]any // local surface -> latest data model
	a2uiOwned  map[string][]string       // message -> surface IDs it created
	a2uiFwd    map[string]map[string]any // conversation -> next AG-UI forwardedProps
	a2uiParts  map[string][]any          // conversation -> next A2A DataPart values
	a2uiQueue  []a2ui.RendererMessage    // renderer messages waiting for a turn
	// plugins owns installed JavaScript plugins and their contributions.
	plugins  *plugin.Manager
	pluginUI pluginUIState
	// hooks loads ~/.chatgo/hooks.json for PreToolUse/PostToolUse command hooks.
	hooks *hooks.Manager
	// memStore is the local long-term memory database.
	memStore *memstore.Store
	// usageStore records auxiliary model calls (titles, summaries, ...).
	usageStore *usagestore.Store
	// browserHub is the local bridge the browser extension connects to.
	browserHub *browserrelay.Hub
	// computerUse backs the desktop automation tool.
	cuMu        sync.Mutex
	computerUse *computeruse.Service
	cuHUD       *computerUseHUD
	// subagents tracks running async child conversations.
	subagentsMu sync.Mutex
	subagents   map[string]*subagentRun
	// voice speaks messages via TTS; ttsCancel stops the current speech.
	voice     *voice.Service
	ttsCancel context.CancelFunc
	// msgIndex is the SQLite FTS5 message index for sidebar search.
	msgIndex      *msgindex.Index
	msgIndexReady atomic.Bool
	// showArchived and folderFilter control the sidebar list filters.
	showArchived  bool
	folderFilter  string
	ctxUsageCache map[string]ctxUsageMemo
	promptApp     promptAppState
	memPage       memoryPageState
	snapView      snapshotDialogState
	cuPageStatus  string
	// board is the lightweight task board's view state.
	board boardState

	winMu  sync.Mutex
	window *mygo.Window
	// mainDimmed records that the main window was made transparent for the
	// quick panel, so closing the panel restores it.
	mainDimmed bool
	// dispatch runs a main-thread callback when there is no window yet, which
	// is how tests drain the work postMain would otherwise drop.
	dispatch func(func())

	mode    pageMode
	section navSection
	jump    quickOpenState

	quickMode  bool
	quickSaved *mygo.Rectangle

	appActive  string
	appLeftW   float32
	appsLoaded bool
	appTabs    map[string][]string
	appTab     map[string]string
	appConv    map[string]string
	currentApp string

	appTermTabs  []*appTermTab
	appFiles     map[string]*appFile
	gitCommitMsg string
	preAppConvID string

	rightPanel bool
	rightTab   int
	// updateVer is a newer release found by the background checker, shown
	// in the title bar and tray menu; empty means no update is known.
	updateVer  string
	leftHidden bool
	leftW      float32

	// termSeq names the shells center tabs run.
	termSeq    int
	treeW      float32
	mainW      float32
	lastWinW   float32
	lastRightW float32

	center       *centerState
	centerStates map[string]*centerState
	webMu        sync.Mutex
	webSeq       int

	gitRepo        bool
	gitBranch      string
	gitBranches    []kit.Branch
	gitChanges     []kit.ChangedFile
	gitCommits     []kit.Commit
	gitChangesList kit.ChangesListState
	gitGraph       kit.CommitGraphState
	// gg is the GitGraph tab's own repository state, kept apart from the Git
	// panel's so neither disturbs the other.
	gg gitGraphState

	// wt is the Worktree tab's own repository state, kept apart from the Git
	// panel's for the same reason.
	wt worktreeState

	// convGit is the cached git summary each conversation row shows under its
	// title.
	convGit convGitState

	// rtk caches whether the rtk CLI is installed, probed in the background.
	rtk rtkState

	// create is the "新会话" tab: choose an agent, project, worktree and
	// branch, then type a message that creates the conversation.
	create createState

	// search is the Code Search tab's query and results.
	search codeSearchState

	gitCommit     kit.CommitMessage
	gitCommitBusy bool
	gitSplitH     float32
	gitStat       [2]int
	gitLoaded     bool
	gitFor        string

	currentAgent string
	systemPrompt string

	convs       []models.Conversation
	taskConvs   []models.Conversation
	cur         *models.Conversation
	workspace   string
	wsCollapsed map[string]bool

	homeList  mgo.ListState
	msgList   chatListState
	knowledge kbState
	imp       importState
	modelRef  modelRefreshState

	draft string
	// drafts holds each conversation's half-written message, so switching
	// tabs keeps every conversation's composer to itself.
	drafts       map[string]string
	draftQuotes  map[string]chatQuote
	draftPath    string
	draftMu      sync.Mutex
	draftTimer   *time.Timer
	draftSeq     uint64
	draftSaved   []byte
	draftFrame   draftFrame
	mentionRoot  string
	mentionFiles []kit.ContextItem
	provider     string
	model        string
	agentMode    bool

	searchQuery string

	llmClient   *llm.Client
	reactClient *llm.ReactClient
	groupClient *llm.GroupClient
	groupReact  *llm.GroupReactClient

	// streams holds the replies being written right now, keyed by the id of
	// the message each one fills in. A map rather than one slot because a
	// group conversation has several agents answering the same turn, and
	// each needs its own cancel. A reply stays here while another
	// conversation is shown, so switching away never stops it.
	streams map[string]*streamState
	// localRuns is the desktop's ref-counted reservation of the shared
	// RuntimeState per conversation, so Web and phone see local runs too.
	localRuns map[string]*localRunLease
	// localStops cancels desktop work that has no stream to cancel (scheduled
	// tasks); stopLocalRun invokes it when a listener cancels the session.
	localStops map[string]func()

	toolOn  map[string]bool
	skillOn map[string]bool
	// skillPinned holds Skills the user explicitly chose for this session
	// (slash command or tool menu); they are always loaded in addition to
	// the auto-selected ones.
	skillPinned map[string]bool

	// setupErr explains why no model client exists; it is shown in the
	// composer and on the model settings, not on every settings tab.
	setupErr      string
	toastText     string
	toastSeverity mcore.Severity
	toastAction   string
	toastActionFn func()
	// askQ is the pending question from an agent, blocking its tool call
	// until the user answers.
	askQ *askQuestion
	// askMu guards channelAsks, which channel goroutines read and main
	// writes.
	askMu sync.Mutex
	// channelAsks holds the questions waiting for an answer in a channel
	// conversation, keyed by conversation ID.
	channelAsks map[string]*askQuestion
	// errDetail is the full text behind a toast's "查看详情"; empty hides
	// the dialog.
	errDetail     string
	errDetailOpen bool

	themeMode  mcore.Mode
	colorTheme mtheme.Theme
	density    mtheme.Density
	locale     mcore.Locale

	settings settingsState
	confirm  confirmState
	input    inputState
	filePick filePickState

	agentForm       agentForm
	agentEditorOpen bool
	agentFilter     taskFilter
	agentSecModels  bool
	agentSecTools   bool
	agentSecMCP     bool
	agentSecSkills  bool

	autoTaskEditorOpen bool
	autoFilter         taskFilter
	autoSessions       map[string]string
	autoForm           autoForm
	autoRunning        map[string]bool

	autoConvsOpen   bool
	autoConvsTaskID string
	autoConvs       []models.Conversation

	room roomState

	avatarMu  sync.Mutex
	avatarPNG map[string]*mgo.Bitmap

	iconMu    sync.Mutex
	iconCache map[string]iconImage

	acpList mgo.ListState
	acpForm acpForm
	// acpReg is the Registry dialog's state, read on the main thread only.
	acpReg acpRegState
	// acpUpd holds each connection's version-check result under its name.
	// Entries appear on the first check and are read on the main thread only.
	acpUpd map[string]*acpUpdState

	mcp mcpState

	statsCache statsCache
	statsView  statsView

	toolQuery string
	mcpQuery  string

	skills skillsState

	acp acpState

	// clientDirty asks the next frame to rebuild the model client.
	clientDirty atomic.Bool

	// toolCache memoizes built tools per selection so a chat switch does not
	// re-list every MCP server, which blocks the UI thread.
	toolCache    []tool.BaseTool
	toolCacheKey string

	quickShortcut string
	// cuShortcut is the registered emergency-stop accelerator.
	cuShortcut string
	// panelShortcut is the registered accelerator of the quick task panel,
	// kept apart from the compact window's.
	panelShortcut string
	// quickRunning counts the quick tasks still streaming, and
	// quickReplyIDs remembers which replies belong to them.
	quickRunning  int
	quickReplyIDs map[string]bool

	// grabber reads selections and directories from the system, and quick is
	// the panel those reads feed. quickWatch stops the selection monitor when
	// AutoPopup is turned off.
	grabber    capture.Capture
	quick      *quickPanel
	quickWatch func()
	// pendingQuick holds a launch request that arrived before the window
	// existed, such as a chatgo:// URL on a cold start.
	pendingQuick *quickLaunch

	tray              *mygo.Tray
	trayMenuKeyCached string
	quitting          bool
	web               webServiceState
	relay             relayServiceState
	// webState is the live session state shared by the browser Web server
	// and the relay's loopback server, so one conversation has one run.
	webState *webui.RuntimeState

	// channels owns every IM connection; each configured channel gets its
	// own driver instance, so several of one platform can run at once.
	channels *channelManager

	idMu  sync.Mutex
	idSeq uint64
}

// defaultQuickShortcut triggers the focused interface when unset.
const defaultQuickShortcut = "CmdOrCtrl+Shift+Space"

// defaultComputerUseStopShortcut engages the Computer Use emergency stop.
const defaultComputerUseStopShortcut = "CmdOrCtrl+Alt+Shift+X"

// defaultQuickPanelShortcut opens the quick task panel when unset. It differs
// from the compact window's shortcut so both can be registered at once.
const defaultQuickPanelShortcut = "CmdOrCtrl+Shift+K"

// quickChatShortcut is the configured accelerator for the focused interface.

func (cw *ChatWindow) quickChatShortcut() string {
	if s := strings.TrimSpace(cw.cfg.QuickChatShortcut); s != "" {
		return s
	}
	return defaultQuickShortcut
}

func (cw *ChatWindow) quickChatStartsNew() bool {
	return cw.cfg.QuickChatAction == config.QuickChatNew
}

// quickPanelShortcut is the configured accelerator for the quick task panel.
func (cw *ChatWindow) quickPanelShortcut() string {
	if s := strings.TrimSpace(cw.cfg.QuickPanel.Shortcut); s != "" {
		return s
	}
	return defaultQuickPanelShortcut
}

// NewChatWindow loads configuration and prepares the LLM and MCP clients.

func NewChatWindow(cfg *config.Config) (*ChatWindow, error) {
	cm, err := models.NewConversationManager()
	if err != nil {
		return nil, fmt.Errorf("failed to create conversation manager: %w", err)
	}
	if err := cm.RecoverInterrupted(); err != nil {
		log.Printf("recover interrupted conversations: %v", err)
	}
	cw := &ChatWindow{
		cfg:             cfg,
		convManager:     cm,
		mcpManager:      NewMCPManagerWrapper(),
		mcpApps:         mcp.NewAppManager(),
		appModelContext: map[string]string{},
		inlineApps:      map[string]*inlineApp{},
		expandedApps:    map[string]bool{},
		a2uiMgr:         web.NewManager(nil),
		a2uiFed:         map[string]int{},
		a2uiData:        map[string]map[string]any{},
		a2uiOwned:       map[string][]string{},
		a2uiFwd:         map[string]map[string]any{},
		a2uiParts:       map[string][]any{},
		provider:        cfg.CurrentProvider,
		agentMode:       cfg.UseReactAgent,
		toolOn:          map[string]bool{},
		skillOn:         map[string]bool{},
		acp:             newACPState(),
		skills:          newSkillsState(),
		mcp:             mcpState{},
		center:          newCenterState(),
		rightPanel:      false,
		wsCollapsed:     map[string]bool{},
		themeMode:       mcore.ParseMode(cfg.ThemeMode),
		colorTheme:      mtheme.ByName(cfg.ColorTheme),
		density:         mtheme.Compact,
		locale:          mcore.ParseLocale(cfg.Locale),
		agentSecModels:  true,
		agentSecTools:   true,
		agentSecMCP:     true,
		agentSecSkills:  true,
		avatarPNG:       map[string]*mgo.Bitmap{},
		iconCache:       map[string]iconImage{},
		autoRunning:     map[string]bool{},
		streams:         map[string]*streamState{},
		localRuns:       map[string]*localRunLease{},
		localStops:      map[string]func(){},
		convGit:         newConvGitState(),
		channels:        newChannelManager(),
		grabber:         capture.New(),
		quickReplyIDs:   map[string]bool{},
		acpUpd:          map[string]*acpUpdState{},
	}
	if !testing.Testing() {
		sound.SetEnabled(cfg.UISoundEnabled())
	}
	icons.SetKubaiEnabled(cfg.KubaiIconsEnabled())
	cw.settings.prov.editing = -1
	cw.settings.mcp.editing = -1
	cw.settings.builtin.editing = -1
	cw.settings.channel.editing = -1
	cw.settings.channel.typ = "feishu"
	cw.settings.shortcut.value = cw.quickChatShortcut()
	cw.settings.shortcut.panelValue = cw.quickPanelShortcut()
	cw.agentForm.editing = -1
	cw.acpForm.editing = -1
	// Plugins must load before MCP starts: their MCP servers, providers, tools,
	// agents and themes are merged into the live config here.
	cw.plugins = plugin.NewManager(cfg)
	cw.plugins.LoadAll()
	if st, err := memstore.OpenDefault(); err == nil {
		cw.memStore = st
		go func() {
			if _, _, err := cw.consolidateMemories(context.Background()); err != nil {
				log.Printf("consolidate memories: %v", err)
			}
			cw.backfillMemoryEmbeddings(context.Background())
		}()
	} else {
		log.Printf("open memory store: %v", err)
	}
	if st, err := usagestore.OpenDefault(); err == nil {
		cw.usageStore = st
	} else {
		log.Printf("open usage store: %v", err)
	}
	// Releases before the catalog materialised every shipped plugin under
	// plugins/.builtin; those copies are gone from the app, so remove them
	// and leave the enabled flags for the install-on-demand catalog.
	cw.plugins.RemoveLegacyBuiltin()
	cw.syncPluginChannelTypes()
	cw.reloadConvs()
	cw.startBrowserRelay()
	cw.startAutoBackup()
	go cw.startMessageIndex()
	// Load the skill bodies once on the main thread: background tasks read
	// them to build their system prompt.
	cw.loadSkills()
	cw.currentAgent = ""
	cw.applyAgent("")
	cw.draftPath = defaultDraftPath()
	cw.loadDrafts()
	go cw.startMCP()
	go cw.autoTaskLoop()
	go cw.startChannels()
	// Warm every enabled ACP connection one at a time: the 新会话 page reads
	// their model lists and config options from this cache.
	go cw.acpStartupInit()
	return cw, nil
}

// Show creates the MyGo window; call it from mygo.App.WhenReady.

func (cw *ChatWindow) Show() {
	// Register before the main window so a service request that launched the
	// app finds its provider as soon as the app is ready.
	installServiceProvider(cw)
	// MCP Apps views load from a custom scheme; it has to exist before any
	// window or web view is created.
	if cw.mcpApps != nil && !mygo.Protocol.IsHandled(mcpAppScheme) {
		if err := mygo.Protocol.Handle(mcpAppScheme, cw.mcpApps); err != nil {
			log.Printf("mcp apps scheme: %v", err)
		}
	}
	if cw.a2uiMgr != nil && !mygo.Protocol.IsHandled(web.Scheme) {
		if err := mygo.Protocol.Handle(web.Scheme, cw.a2uiMgr); err != nil {
			log.Printf("a2ui web scheme: %v", err)
		}
	}
	cw.newMainWindow()
	_ = mygo.App.Dock.SetIcon(assets.LogoPNG())
	cw.applyQuickShortcut()
	cw.syncTray()
	if cw.cfg.QuickPanel.IsEnabled() {
		cw.quick = newQuickPanel(cw)
		cw.quick.create()
		cw.startQuickWatch()
	}
	// Keep the Explorer entry pointing at this executable; the user may have
	// moved or updated the app since it was turned on.
	if explorerMenuSupported() && cw.cfg.QuickPanel.ExplorerMenu {
		_ = setExplorerMenu(true)
	}
	if pending := cw.pendingQuick; pending != nil {
		cw.pendingQuick = nil
		if cw.quick == nil {
			cw.quick = newQuickPanel(cw)
			cw.quick.create()
		}
		if cw.quick != nil {
			if pending.Text != "" {
				cw.quick.openSelection(capture.Selection{
					Text:     pending.Text,
					App:      pending.App,
					BundleID: pending.BundleID,
					Source:   capture.SourceService,
				})
			} else {
				cw.quick.openAtWithOrigin(pending.Dir, pending.Prompt, pending.Origin)
			}
		}
	}
	if cw.cfg.WebEnabled {
		cw.startWebService()
	}
	if cw.cfg.Relay.Enabled {
		cw.startRelayService()
	}
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		cw.flushDrafts()
		if cw.settings.channel.cancelScan != nil {
			cw.settings.channel.cancelScan()
			cw.settings.channel.cancelScan = nil
		}
		cw.quitting = true
		// Kill the coding CLIs here: a child that ignores the parent's death
		// would otherwise linger after the window is gone.
		cw.acpShutdown()
		cw.stopWebService()
		cw.stopRelayService()
		cw.stopQuickWatch()
		if cw.cuShortcut != "" {
			mygo.GlobalShortcut.Unregister(cw.cuShortcut)
			cw.cuShortcut = ""
		}
		if cw.quick != nil {
			cw.quick.destroy()
		}
		cw.cuMu.Lock()
		hud := cw.cuHUD
		cw.cuHUD = nil
		cuSvc := cw.computerUse
		cw.cuMu.Unlock()
		if hud != nil {
			hud.destroy()
		}
		if cuSvc != nil {
			cuSvc.StopTakeoverMonitor()
			_ = cuSvc.ReleaseAll()
		}
		if cw.mcpApps != nil {
			cw.mcpApps.CloseAll()
		}
		if cw.a2ui != nil {
			cw.a2ui.Close()
		}
	})
	mygo.App.OnWillQuit(func(e *mygo.QuitEvent) { cw.quitting = false })
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		// The quick panel is an overlay for other apps; activating the app to
		// show it must not reopen the main window behind it.
		if cw.quickPanelShowing() {
			return
		}
		if !hasVisibleWindows {
			cw.openNormal()
		}
	})
}

// newMainWindow creates the main window and binds its close behavior. It is
// also called when a destroyed window is brought back from the taskbar or
// tray while the app is still running.
func (cw *ChatWindow) newMainWindow() *mygo.Window {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:                "ChatGo",
		Width:                1000,
		Height:               700,
		MinWidth:             720,
		MinHeight:            520,
		TitleBarStyle:        mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 13},
		TitleBarHeight:       int(titleBarHeight),
		Content:              mgo.View(cw.view),
	})
	cw.winMu.Lock()
	cw.window = w
	cw.winMu.Unlock()
	cw.initA2UI(w)
	_ = w.SetIcon(assets.LogoPNG())
	w.OnClose(func(e *mygo.CloseEvent) { cw.handleMainWindowClose(w, e) })
	return w
}

// quitApp asks the application to quit; tests replace it.
var quitApp = mygo.App.Quit

// handleMainWindowClose keeps the main window hidden in background mode, or
// quits the whole app when the window closes. Closing a visible main window
// must not leave a hidden quick panel keeping a dead process alive.
func (cw *ChatWindow) handleMainWindowClose(w *mygo.Window, e *mygo.CloseEvent) {
	cw.flushDrafts()
	if cw.quitting {
		cw.quitting = false
		return
	}
	e.PreventDefault()
	if cw.cfg.RunInBackground {
		if w != nil {
			w.Hide()
		}
		return
	}
	quitApp()
}

// applyQuickShortcut registers the configured accelerator, replacing any
// previous one, and reports a failure as a toast.

func (cw *ChatWindow) applyQuickShortcut() {
	cw.applyChatShortcut()
	cw.applyPanelShortcut()
	cw.applyComputerUseShortcut()
}

// computerUseStopShortcut returns the configured emergency-stop accelerator.
func (cw *ChatWindow) computerUseStopShortcut() string {
	if cw.cfg != nil {
		if s := strings.TrimSpace(cw.cfg.ComputerUse.StopShortcut); s != "" {
			return s
		}
	}
	return defaultComputerUseStopShortcut
}

// applyComputerUseShortcut registers the Computer Use emergency-stop hotkey.
func (cw *ChatWindow) applyComputerUseShortcut() {
	acc := cw.computerUseStopShortcut()
	if acc == cw.cuShortcut {
		return
	}
	if err := mygo.GlobalShortcut.Register(acc, cw.emergencyStopComputerUse); err != nil {
		cw.settings.shortcut.err = "桌面自动化停止快捷键注册失败：" + err.Error()
		return
	}
	if cw.cuShortcut != "" {
		mygo.GlobalShortcut.Unregister(cw.cuShortcut)
	}
	cw.cuShortcut = acc
}

// emergencyStopComputerUse flips the cross-process stop flag. Safe to call
// from any goroutine (global shortcut, double-Esc takeover callback, or HUD).
func (cw *ChatWindow) emergencyStopComputerUse() {
	err := cw.computerUseService().Stop()
	cw.postMain(func() {
		if err != nil {
			cw.toast("紧急停止失败："+err.Error(), mcore.SeverityError)
			cw.invalidate()
			return
		}
		cw.cuMu.Lock()
		hud := cw.cuHUD
		cw.cuMu.Unlock()
		if hud != nil {
			hud.hide()
		}
		cw.toast("已紧急停止 Computer Use", mcore.SeverityWarning)
		cw.invalidate()
	})
}

// applyChatShortcut registers the compact window's accelerator.
func (cw *ChatWindow) applyChatShortcut() {
	acc := cw.quickChatShortcut()
	if acc == cw.quickShortcut {
		return
	}
	if err := mygo.GlobalShortcut.Register(acc, cw.openQuick); err != nil {
		cw.settings.shortcut.err = "快捷键注册失败：" + err.Error()
		return
	}
	if cw.quickShortcut != "" {
		mygo.GlobalShortcut.Unregister(cw.quickShortcut)
	}
	cw.quickShortcut = acc
	cw.settings.shortcut.err = ""
}

// applyPanelShortcut registers the quick task panel's accelerator, which is
// separate from the compact window's. It is only bound while the panel is
// enabled.
func (cw *ChatWindow) applyPanelShortcut() {
	acc := cw.quickPanelShortcut()
	if !cw.cfg.QuickPanel.IsEnabled() {
		if cw.panelShortcut != "" {
			mygo.GlobalShortcut.Unregister(cw.panelShortcut)
			cw.panelShortcut = ""
		}
		cw.settings.shortcut.panelErr = ""
		return
	}
	if acc == cw.panelShortcut {
		return
	}
	if acc == cw.quickChatShortcut() {
		cw.settings.shortcut.panelErr = "与「快捷对话」快捷键相同"
		return
	}
	if err := mygo.GlobalShortcut.Register(acc, cw.openQuickPanel); err != nil {
		cw.settings.shortcut.panelErr = "快捷键注册失败：" + err.Error()
		return
	}
	if cw.panelShortcut != "" {
		mygo.GlobalShortcut.Unregister(cw.panelShortcut)
	}
	cw.panelShortcut = acc
	cw.settings.shortcut.panelErr = ""
}

// saveQuickShortcut persists the compact window's accelerator and
// re-registers it.

func (cw *ChatWindow) saveQuickShortcut() {
	_ = config.SaveConfig(cw.cfg)
	cw.applyQuickShortcut()
	cw.invalidate()
}

// savePanelShortcut persists the panel's accelerator and re-registers it.
func (cw *ChatWindow) savePanelShortcut() {
	cw.cfg.QuickPanel.Shortcut = strings.TrimSpace(cw.settings.shortcut.panelValue)
	_ = config.SaveConfig(cw.cfg)
	cw.applyPanelShortcut()
	cw.updateTrayMenu()
	cw.invalidate()
}

// view builds the whole interface for the frame.

func (cw *ChatWindow) view(c *mgo.Context) {
	mcore.Use(c, mcore.Settings{Mode: cw.themeMode, Density: cw.density, Locale: cw.locale, Theme: cw.colorTheme})
	if cw.clientDirty.Swap(false) {
		cw.setupProvider(cw.provider)
	}
	if cw.quickMode {
		cw.quickView(c)
	} else {
		mgo.Column(c).Fill().AlignItems(mgo.Stretch).Children(func() {
			cw.titleBar(c)
			mgo.Row(c).Grow(1).MinHeight(0).AlignItems(mgo.Stretch).Children(func() {
				cw.navRail(c)
				mgo.Box(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
					cw.sectionView(c)
				})
			})
		})
	}
	openLink := func(url string) {
		lower := strings.ToLower(url)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
			cw.openWebPreview(url)
			return
		}
		c.OpenURL(url)
	}
	kit.SetLinkOpener(c, openLink)
	kit.SetPreviewLinkOpener(c, openLink)
	cw.confirmDialog(c)
	cw.inputDialog(c)
	cw.promptAppDialog(c)
	cw.snapshotDialog(c)
	cw.filePickDialog(c)
	cw.flushToast(c)
	kit.Toaster(c)
	cw.errorDetailDialog(c)
	if !cw.quickMode {
		cw.quickOpenDialog(c)
	}
	cw.scheduleDraftSave()
}

// quickView is the focused chat: only the message area and composer, with a
// slim title bar carrying the button back to the full interface.

func (cw *ChatWindow) quickView(c *mgo.Context) {
	if cw.mode != modeChat || cw.cur == nil {
		if cw.quickChatStartsNew() {
			cw.newQuickConversation()
		} else {
			cw.resumeQuickConversation()
		}
	}
	mgo.Column(c).Fill().AlignItems(mgo.Stretch).Children(func() {
		cw.quickBar(c)
		mgo.Box(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			cw.messageArea(c, &cw.msgList)
		})
	})
}

// quickBar is the quick interface's title bar: draggable, with the button
// that returns to the full interface at its right.

func (cw *ChatWindow) quickBar(c *mgo.Context) {
	bar := c.TitleBar()
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	h, leftPad, rightPad := titleBarMetrics(bar, u)
	mgo.Row(c).FillWidth().Height(h).Shrink(0).
		Padding(0, rightPad, 0, leftPad).DragWindow().
		AlignItems(mgo.Center).Gap(u * 1.5).Background(k.Background).
		BorderWidth(0, 0, mtheme.BorderWidth, 0).BorderColor(k.Border).Children(func() {
		cw.titleBarBrand(c)
		if mcore.IconAction(c, icons.Must("plus"), "新建会话").Tooltip("新建会话").Clicked() {
			cw.newQuickConversation()
		}
		cw.msgList.findButton(c)
		if mcore.IconAction(c, icons.Must("maximize"), "切换到常规界面").Clicked() {
			cw.toggleQuickMode()
		}
	})
}

// toggleQuickMode switches between the focused and the full interface,
// narrowing the window for the focused one and restoring its width after.

func (cw *ChatWindow) toggleQuickMode() {
	cw.quickMode = !cw.quickMode
	if cw.quickMode {
		cw.jump = quickOpenState{}
		cw.section = sectionChat
		cw.shrinkForQuick()
	} else {
		cw.restoreFromQuick()
	}
	cw.invalidate()
}

// openQuick shows the window in the focused quick interface, either
// continuing the last conversation or starting a new one as configured.
func (cw *ChatWindow) openQuick() {
	if !cw.quickMode {
		cw.toggleQuickMode()
	}
	if cw.quickChatStartsNew() {
		cw.newQuickConversation()
	} else {
		cw.resumeQuickConversation()
	}
	cw.showMainWindow()
}

// newQuickConversation starts a fresh chat in the focused interface. The
// outgoing conversation keeps its draft, and the new composer is focused.
func (cw *ChatWindow) newQuickConversation() {
	if !cw.newConversationIn(cw.workspace, "") {
		return
	}
	cw.msgList = chatListState{convID: cw.cur.ID, focusComposer: true}
}

// resumeQuickConversation shows the current chat, or the most recent saved
// one when no chat is active yet.
func (cw *ChatWindow) resumeQuickConversation() {
	if cw.mode == modeChat && cw.cur != nil {
		return
	}
	if cw.cur != nil {
		cw.mode = modeChat
		cw.focusConvTab(cw.cur)
		return
	}
	// Keep a prompt typed on the welcome page by starting a chat with it.
	if cw.mode == modeHome && strings.TrimSpace(cw.create.draft) != "" {
		cw.newQuickConversation()
		if cw.cur != nil {
			cw.draft, cw.create.draft = cw.create.draft, ""
			cw.flushDrafts()
		}
		return
	}
	if len(cw.convs) > 0 {
		cw.selectConversation(cw.convs[0].ID)
		return
	}
	cw.newQuickConversation()
}

// openNormal shows the window in the full interface.
func (cw *ChatWindow) openNormal() {
	if cw.quickMode {
		cw.toggleQuickMode()
	}
	cw.showMainWindow()
}

// quickMinWidth is the least width the focused interface allows.

const quickMinWidth = 360

// shrinkForQuick remembers the window's size and narrows it for the focused
// interface.

func (cw *ChatWindow) shrinkForQuick() {
	cw.winMu.Lock()
	w := cw.window
	cw.winMu.Unlock()
	if w == nil {
		return
	}
	b := w.Bounds()
	cw.quickSaved = &b
	target := min(b.Width, 720)
	w.SetMinimumSize(quickMinWidth, 0)
	w.SetSize(target, b.Height)
}

// restoreFromQuick returns the window to the size it had before the focused
// interface.

func (cw *ChatWindow) restoreFromQuick() {
	cw.winMu.Lock()
	w := cw.window
	cw.winMu.Unlock()
	if w == nil || cw.quickSaved == nil {
		return
	}
	w.SetMinimumSize(720, 520)
	w.SetBounds(*cw.quickSaved)
	cw.quickSaved = nil
}

// toast queues a toast for the next frame, from any goroutine.

// titleBarHeight is the compact chrome height for the window title bar.
// On macOS, TrafficLightPosition Y=13 produces a matching 38–40px band so the
// traffic lights, brand badge, title and action buttons share one crisp center line.
const titleBarHeight float32 = 40

// titleBarMetrics computes the title bar height and horizontal padding so the
// brand and controls center vertically with macOS traffic lights (bar.Height)
// and leave comfortable breathing room past the window buttons.
func titleBarMetrics(bar mgo.TitleBar, u float32) (height, leftPad, rightPad float32) {
	height = max(bar.Height, titleBarHeight)
	leftPad = u * 3
	if bar.Left > 0 {
		leftPad = bar.Left + u*4
	}
	rightPad = u * 3
	if bar.Right > 0 {
		rightPad = bar.Right + u*3
	}
	return height, leftPad, rightPad
}

// titleBarBrand renders the ChatGo squircle badge and two-tier breadcrumb title
// ("ChatGo" + subtle active conversation/context subtitle).
func (cw *ChatWindow) titleBarBrand(c *mgo.Context) {
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	body := mcore.FontSize(c, mtheme.BodySize)
	sub := cw.windowSubtitle()

	mgo.Row(c).Grow(1).MinWidth(0).AlignItems(mgo.Center).Gap(u * 2).Children(func() {
		mgo.Box(c).Size(22, 22).Shrink(0).Radius(6).
			Background(k.Accent.Alpha(0.12)).Border(1, k.Accent.Alpha(0.24)).
			Center().Children(func() {
			mgo.Icon(c, assets.BrandMark()).Size(13, 13).TextColor(k.Accent)
		})
		mgo.Text(c, "ChatGo").FontSize(body).FontWeight(600).TextColor(k.Text).
			SingleLine().Shrink(0)
		if sub != "" {
			mgo.Text(c, "· "+sub).FontSize(body - 0.5).FontWeight(500).TextColor(k.TextMuted).
				Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		}
	})
}

func (cw *ChatWindow) titleBar(c *mgo.Context) {
	bar := c.TitleBar()
	k := mcore.Tokens(c)
	u := mcore.Density(c).Unit()
	h, leftPad, rightPad := titleBarMetrics(bar, u)
	mgo.Row(c).FillWidth().Height(h).Shrink(0).
		Padding(0, rightPad, 0, leftPad).DragWindow().
		AlignItems(mgo.Center).Gap(u * 1.5).Background(k.Background).
		BorderWidth(0, 0, mtheme.BorderWidth, 0).BorderColor(k.Border).Children(func() {
		cw.titleBarBrand(c)
		cw.quickOpenButton(c)
		if cw.updateVer != "" {
			b := kit.Button(c, "新版本 v"+cw.updateVer, kit.ButtonOptions{
				Variant: kit.Outline, Icon: icons.Must("arrow-down"),
			})
			b.Height(26).Shrink(0).Padding(0, u).Radius(mtheme.ControlRadius)
			if b.Clicked() {
				cw.openUpdateWindow()
			}
		}
		if cw.section == sectionChat {
			if cw.panelToggleAction(c, "panel-left", icons.Must("panel-left"), "会话列表", !cw.leftHidden).Clicked() {
				sound.Play(sound.Toggle)
				cw.leftHidden = !cw.leftHidden
			}
			if cw.panelToggleAction(c, "panel-right", assets.PanelRight(), "文件树", cw.rightPanel).Clicked() {
				sound.Play(sound.Toggle)
				cw.rightPanel = !cw.rightPanel
			}
		}
	})
}

func (cw *ChatWindow) panelToggleAction(c *mgo.Context, kubaiName string, fallback *mgo.SVG, label string, open bool) mgo.Element {
	k := mcore.Tokens(c)
	b := mgo.ButtonBase(c).Size(mtheme.MinHitSize, mtheme.MinHitSize).
		Radius(mtheme.ControlRadius).Label(label).Tooltip(label).
		Cursor(mgo.CursorPointer).TextColor(k.TextMuted).Transition(mcore.ColorFade)
	mcore.Ring(b, k.Focus, mtheme.ControlRadius)
	fg := k.TextMuted
	hovered, pressed := b.Hovered(), b.Pressed()
	switch {
	case pressed:
		b.Background(k.Selection).TextColor(k.Text)
		fg = k.Accent
	case hovered:
		b.Background(k.SurfaceHover).TextColor(k.Text)
		fg = k.Text
		if open {
			fg = k.Accent
		}
	case open:
		b.Background(k.Accent.Alpha(0.10)).TextColor(k.Accent)
		fg = k.Accent
	}
	b.Children(func() {
		if icons.KubaiEnabled() {
			icons.DrawKubai(c, kubaiName, 16, fg, open || pressed, hovered)
		} else {
			mgo.Icon(c, fallback).Size(16, 16).TextColor(fg)
		}
	})
	return b
}

func (cw *ChatWindow) windowSubtitle() string {
	if cw.section == sectionChat && cw.mode == modeChat && cw.cur != nil && cw.cur.Title != "" {
		return cw.cur.Title
	}
	return ""
}

func (cw *ChatWindow) windowTitle() string {
	if sub := cw.windowSubtitle(); sub != "" {
		return "ChatGo · " + sub
	}
	return "ChatGo"
}

func (cw *ChatWindow) invalidate() {
	if cw.window != nil {
		cw.window.Invalidate()
	}
	// The quick panel is a second window drawing the same state (a task's
	// streaming reply), so it repaints with the main one.
	if cw.quick != nil {
		cw.quick.invalidate()
	}
}

func (cw *ChatWindow) newID() string {
	cw.idMu.Lock()
	cw.idSeq++
	n := cw.idSeq
	cw.idMu.Unlock()
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), n)
}

// reloadConvs lists saved conversations, newest activity first, split into
// normal and task conversations.

func (cw *ChatWindow) reloadConvs() {
	all, err := cw.convManager.ListConversations()
	if err != nil {
		return
	}
	sort.SliceStable(all, func(i, j int) bool {
		return convLast(all[i]).After(convLast(all[j]))
	})
	var normal, tasks []models.Conversation
	for _, conv := range all {
		switch {
		case conv.IsRoom():
			// A room conversation belongs to its room's page, not the
			// session list.
		case conv.TaskID == "":
			normal = append(normal, conv)
		default:
			tasks = append(tasks, conv)
		}
	}
	cw.convs = normal
	cw.statsCache.built = false
	if cw.jump.history {
		cw.jump.resetHistory()
	}
	cw.taskConvs = tasks
	cw.updateTrayMenu()
}

func convLast(conv models.Conversation) time.Time {
	if len(conv.Messages) == 0 {
		return conv.CreatedAt
	}
	return conv.Messages[len(conv.Messages)-1].Timestamp
}

const defaultSystemPrompt = "You are a helpful AI assistant with access to various tools. Use tools when appropriate. When you use a tool, provide accurate parameters. For a multi-step job, call update_plan first with the whole task list, then keep it current: mark an entry in_progress when you start it and completed when it is done, sending the complete list each time."

// buildEinoTools builds the Eino tools for the given builtin/MCP ids, running
// file tools under root. The result is memoized per selection so switching
// conversations does not re-list MCP tools on the UI thread.

// hasUI reports whether postMain has somewhere to run: a live window or the
// test dispatcher. Without one, postMain silently drops its callback.
func (cw *ChatWindow) hasUI() bool {
	cw.winMu.Lock()
	defer cw.winMu.Unlock()
	return cw.window != nil || cw.dispatch != nil
}

func (cw *ChatWindow) postMain(fn func()) {
	cw.winMu.Lock()
	w := cw.window
	dispatch := cw.dispatch
	cw.winMu.Unlock()
	switch {
	case w != nil:
		w.Update(fn)
	case dispatch != nil:
		dispatch(fn)
	}
}

// builtinToolWrapper adapts a builtin tool definition to Eino's tool interface.

const titleSystemPrompt = "你是会话标题生成助手。根据用户与助手的对话，输出一个不超过 16 个字的中文简短标题，只输出标题本身，不要引号、标点或解释。"

// generateTitle asks the model for a short title after the first exchange.

func (cw *ChatWindow) switchProvider(name string) {
	cw.provider = name
	cw.cfg.CurrentProvider = name
	_ = config.SaveConfig(cw.cfg)
	cw.setupProvider(name)
}
