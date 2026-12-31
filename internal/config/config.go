package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"chatgo/internal/netx"

	"gopkg.in/yaml.v3"
)

const (
	QuickChatContinue = "continue"
	QuickChatNew      = "new"
)

// DefaultReactAgentMaxStep is the default maximum number of Eino ReAct graph
// steps per turn (~59 tool-call rounds, since each round uses 2 steps).
const DefaultReactAgentMaxStep = 120

// EffectiveReactAgentMaxStep returns the configured ReAct step limit, falling
// back to DefaultReactAgentMaxStep when unset or non-positive.
func (c *Config) EffectiveReactAgentMaxStep() int {
	if c == nil || c.ReactAgentMaxStep <= 0 {
		return DefaultReactAgentMaxStep
	}
	return c.ReactAgentMaxStep
}

// Config represents the application configuration
type Config struct {
	Providers         []Provider      `yaml:"providers"`
	ProviderGroups    []ProviderGroup `yaml:"provider_groups,omitempty"`
	MCPServers        []MCPServer     `yaml:"mcp_servers"`
	BuiltinTools      []BuiltinTool   `yaml:"builtin_tools"`
	CurrentProvider   string          `yaml:"current_provider"`
	UseReactAgent     bool            `yaml:"use_react_agent"`
	ReactAgentMaxStep int             `yaml:"react_agent_max_step"`
	ThemeMode         string          `yaml:"theme_mode,omitempty"`
	ColorTheme        string          `yaml:"color_theme,omitempty"`
	Density           string          `yaml:"density,omitempty"`
	Locale            string          `yaml:"locale,omitempty"`
	// UISound enables lightweight synthesized UI feedback cues (CrychicUI/sound).
	// Default true.
	UISound *bool `yaml:"ui_sound,omitempty"`
	// KubaiIcons enables layered hover-animated Kubai icons across the UI.
	// Default true; false falls back to classic monochrome Lucide icons.
	KubaiIcons *bool `yaml:"kubai_icons,omitempty"`
	// SessionBackdrop selects the animated CrychicUI background effect for
	// the Home and New Session screens (see ui.sessionBackdrops; "none" disables).
	// Empty defaults to "aurora".
	SessionBackdrop string `yaml:"session_backdrop,omitempty"`
	QuickChatShortcut string          `yaml:"quick_chat_shortcut,omitempty"`
	// QuickChatAction is what the compact chat shortcut does when it opens:
	// "continue" (default) resumes the last conversation, "new" starts one.
	QuickChatAction string `yaml:"quick_chat_action,omitempty"`
	ShowTrayIcon    bool   `yaml:"show_tray_icon"`
	RunInBackground bool   `yaml:"run_in_background"`
	// WebEnabled starts the local browser UI with the app. Off by default:
	// enabling it is an explicit opt-in.
	WebEnabled bool `yaml:"web_enabled,omitempty"`
	// WebToken protects the Web UI and the MCP / AG-UI / A2A endpoints. The
	// server always requires a token: an empty value generates a fresh random
	// token on every start, while a saved value stays valid across restarts.
	WebToken string `yaml:"web_token,omitempty"`
	// Relay connects this desktop to a self-hosted ChatGo relay so paired
	// phones can use the same /api. Off by default.
	Relay      RelayConfig      `yaml:"relay,omitempty"`
	Agents     []AgentDef       `yaml:"agents,omitempty"`
	ACPAgents  []ACPConnection  `yaml:"acp_agents,omitempty"`
	A2AAgents  []A2AConnection  `yaml:"a2a_agents,omitempty"`
	AGUIAgents []AGUIConnection `yaml:"agui_agents,omitempty"`
	// AgentCheckpoint auto-commits an agent's file changes as checkpoints:
	// "off" (default) disables it, "turn" commits once per completed reply,
	// "batch" once per finished tool-call batch. Experimental.
	AgentCheckpoint string `yaml:"agent_checkpoint,omitempty"`
	// RTKEnabled routes command output through the rtk CLI to shrink what
	// the model reads. Off by default; turning it on needs rtk on PATH.
	RTKEnabled    bool     `yaml:"rtk_enabled,omitempty"`
	Workspaces    []string `yaml:"workspaces,omitempty"`
	SkillsEnabled []string `yaml:"skills_enabled,omitempty"`
	// SkillsKnown records skills ChatGo has already auto-enabled, so a skill
	// the user turned off stays off after a rescan.
	SkillsKnown     []string   `yaml:"skills_known,omitempty"`
	Chat            Selection  `yaml:"chat,omitempty"`
	ChatInitialized bool       `yaml:"chat_initialized,omitempty"`
	AutoTasks       []AutoTask `yaml:"auto_tasks,omitempty"`
	Channels        []Channel  `yaml:"channels,omitempty"`
	Rooms           []Room     `yaml:"rooms,omitempty"`
	// QuickPanel is the system-wide quick task panel: selected text or a
	// chosen directory becomes a prompt for an agent without opening the
	// main window first.
	QuickPanel QuickPanelConfig `yaml:"quick_panel,omitempty"`
	// Plugins holds each installed plugin's enable flag, granted permissions,
	// settings and install source. Plugin contributions themselves are rebuilt
	// from the plugin directory on every start, never persisted here.
	Plugins []PluginRef `yaml:"plugins,omitempty"`
	// Proxy routes the app's outbound HTTP through a proxy server: model
	// requests, model lists, plugin downloads, channels, remote MCP and the
	// version checks. Off by default; when off, the environment's proxy
	// variables keep their usual effect.
	Proxy ProxyConfig `yaml:"proxy,omitempty"`
	// Context controls conversation compaction and old tool-output clearing.
	Context ContextConfig `yaml:"context,omitempty"`
	// SkillAutoSelect lists Skill names/descriptions and loads only relevant
	// Skill bodies each turn instead of injecting every enabled Skill body.
	// Default true; set false for the old inject-all behaviour.
	SkillAutoSelect *bool `yaml:"skill_auto_select,omitempty"`
	// ToolApproval controls asking the user before dangerous tools run:
	// "off", "dangerous" (default: commandline, filesystem writes, plugin and
	// MCP tools) or "all".
	ToolApproval string `yaml:"tool_approval,omitempty"`
	// ApprovedTools are tool names the user chose to always allow.
	ApprovedTools []string `yaml:"approved_tools,omitempty"`
	// MemoryEnabled turns on local long-term memory extraction and retrieval.
	// Default true.
	MemoryEnabled *bool `yaml:"memory_enabled,omitempty"`
	// Memory configures optional semantic retrieval / LLM memory helpers.
	Memory MemoryConfig `yaml:"memory,omitempty"`
	// ToolModel is the cheap model used for auxiliary calls (session titles,
	// context summaries, memory extraction). Format: provider::model or
	// ::model. Empty falls back to the conversation's model.
	ToolModel string `yaml:"tool_model,omitempty"`
	// ModelCaps overrides context window and pricing for specific models.
	ModelCaps []ModelCapability `yaml:"model_caps,omitempty"`
	// Folders are user-defined sidebar folder names conversations can move to.
	Folders []string `yaml:"folders,omitempty"`
	// Prompts are saved prompt snippets insertable from the composer slash menu.
	Prompts []PromptTemplate `yaml:"prompts,omitempty"`
	// PromptApps are reusable fill-in-the-blank prompt templates.
	PromptApps []PromptApp `yaml:"prompt_apps,omitempty"`
	// ApprovalRules match tool calls by tool name and optional argument regex
	// to allow, deny or ask before falling back to tool_approval.
	ApprovalRules []ApprovalRule `yaml:"approval_rules,omitempty"`
	// BrowserRelay enables the local bridge the browser extension connects to.
	BrowserRelay BrowserRelayConfig `yaml:"browser_relay,omitempty"`
	// Voice configures text-to-speech and speech-to-text backends.
	Voice VoiceConfig `yaml:"voice,omitempty"`
	// ComputerUse holds desktop automation preferences.
	ComputerUse ComputerUseConfig `yaml:"computeruse,omitempty"`
	// AutoBackup periodically exports config/conversations to a directory.
	AutoBackup AutoBackupConfig `yaml:"auto_backup,omitempty"`
}

// ComputerUseConfig configures desktop automation safety options.
const (
	// DefaultComputerUseMaxBatchSteps is the default cap on actions in a single
	// computeruse batch call.
	DefaultComputerUseMaxBatchSteps = 32
	// DefaultComputerUseMaxPerMinute is the default cap on computeruse actions
	// per rolling minute.
	DefaultComputerUseMaxPerMinute = 60
)

type ComputerUseConfig struct {
	// StopShortcut is the global hotkey that engages the emergency stop.
	StopShortcut string `yaml:"stop_shortcut,omitempty"`
	// MaxBatchSteps caps the number of actions in a single computeruse batch
	// call (default 32).
	MaxBatchSteps int `yaml:"max_batch_steps,omitempty"`
	// MaxPerMinute caps computeruse actions per rolling minute (default 60).
	MaxPerMinute int `yaml:"max_per_minute,omitempty"`
}

// EffectiveMaxBatchSteps returns the configured batch step limit, falling back
// to DefaultComputerUseMaxBatchSteps when unset or non-positive.
func (c ComputerUseConfig) EffectiveMaxBatchSteps() int {
	if c.MaxBatchSteps <= 0 {
		return DefaultComputerUseMaxBatchSteps
	}
	return c.MaxBatchSteps
}

// EffectiveMaxPerMinute returns the configured per-minute rate limit, falling
// back to DefaultComputerUseMaxPerMinute when unset or non-positive.
func (c ComputerUseConfig) EffectiveMaxPerMinute() int {
	if c.MaxPerMinute <= 0 {
		return DefaultComputerUseMaxPerMinute
	}
	return c.MaxPerMinute
}

// AutoBackupConfig configures periodic backup exports.
type AutoBackupConfig struct {
	Enabled       bool   `yaml:"enabled,omitempty"`
	Dir           string `yaml:"dir,omitempty"`
	IntervalHours int    `yaml:"interval_hours,omitempty"`
	Keep          int    `yaml:"keep,omitempty"`
}

// MemoryConfig configures optional semantic memory intelligence.
type MemoryConfig struct {
	EmbeddingProvider string  `yaml:"embedding_provider,omitempty"` // provider name; empty disables vectors
	EmbeddingModel    string  `yaml:"embedding_model,omitempty"`
	LLMExtract        *bool   `yaml:"llm_extract,omitempty"`   // use tool model for extraction
	QueryRewrite      *bool   `yaml:"query_rewrite,omitempty"` // use tool model to rewrite search queries
	ConsolidateLLM    *bool   `yaml:"consolidate_llm,omitempty"`
	MinSimilarity     float64 `yaml:"min_similarity,omitempty"` // vector cosine threshold (default 0.25)
}

// LLMExtractOn reports whether LLM memory extraction is enabled.
func (c *Config) LLMExtractOn() bool { return c != nil && boolValue(c.Memory.LLMExtract, false) }

// QueryRewriteOn reports whether LLM query rewrite is enabled.
func (c *Config) QueryRewriteOn() bool { return c != nil && boolValue(c.Memory.QueryRewrite, false) }

// ConsolidateLLMOn reports whether LLM memory consolidation is enabled.
func (c *Config) ConsolidateLLMOn() bool {
	return c != nil && boolValue(c.Memory.ConsolidateLLM, false)
}

// VoiceConfig configures TTS/STT. Provider fields may name "system"/"whisper"
// or a configured provider (OpenAI-compatible /audio/speech and
// /audio/transcriptions).
type VoiceConfig struct {
	TTSProvider    string `yaml:"tts_provider,omitempty"`
	TTSModel       string `yaml:"tts_model,omitempty"`
	TTSVoice       string `yaml:"tts_voice,omitempty"`
	STTProvider    string `yaml:"stt_provider,omitempty"`
	STTModel       string `yaml:"stt_model,omitempty"`
	WhisperCommand string `yaml:"whisper_command,omitempty"`
}

// PromptTemplate is a named prompt snippet.
type PromptTemplate struct {
	Name    string `yaml:"name"`
	Content string `yaml:"content"`
}

// PromptApp is a prompt template with form fields, rendered with {{name}}.
type PromptApp struct {
	ID          string           `yaml:"id,omitempty"`
	Name        string           `yaml:"name"`
	Description string           `yaml:"description,omitempty"`
	Template    string           `yaml:"template"`
	Fields      []PromptAppField `yaml:"fields,omitempty"`
}

// PromptAppField is one input of a PromptApp.
type PromptAppField struct {
	Name     string   `yaml:"name"`
	Label    string   `yaml:"label,omitempty"`
	Type     string   `yaml:"type,omitempty"` // text | textarea | select | checkbox | number
	Options  []string `yaml:"options,omitempty"`
	Default  string   `yaml:"default,omitempty"`
	Required bool     `yaml:"required,omitempty"`
}

// ApprovalRule matches a tool call before the default approval policy.
type ApprovalRule struct {
	Tool        string `yaml:"tool"`                   // tool name or "*"
	ArgsPattern string `yaml:"args_pattern,omitempty"` // regexp matched against JSON args
	Decision    string `yaml:"decision"`               // allow | deny | ask
}

// BrowserRelayConfig configures the browser extension bridge.
type BrowserRelayConfig struct {
	Enabled bool   `yaml:"enabled,omitempty"`
	Listen  string `yaml:"listen,omitempty"` // default 127.0.0.1:8423
	Token   string `yaml:"token,omitempty"`  // empty generates one per run
}

// ModelCapability describes one model's context window and prices (USD per
// 1M tokens). Zero fields fall back to the built-in table.
type ModelCapability struct {
	Model                string  `yaml:"model"` // provider::model or model name
	ContextWindow        int     `yaml:"context_window,omitempty"`
	InputPricePerM       float64 `yaml:"input_price_per_m,omitempty"`
	OutputPricePerM      float64 `yaml:"output_price_per_m,omitempty"`
	CachedInputPricePerM float64 `yaml:"cached_input_price_per_m,omitempty"`
	// Vision overrides whether the model accepts image input (screenshots).
	// Unset keeps the built-in/default assumption (true).
	Vision *bool `yaml:"vision,omitempty"`
}

// MemoryOn reports whether long-term memory is enabled.
func (c *Config) MemoryOn() bool { return boolValue(c.MemoryEnabled, true) }

// UISoundEnabled reports whether UI interaction sound cues are enabled.
func (c *Config) UISoundEnabled() bool {
	if c == nil {
		return true
	}
	return boolValue(c.UISound, true)
}

// KubaiIconsEnabled reports whether layered Kubai icons are enabled.
func (c *Config) KubaiIconsEnabled() bool {
	if c == nil {
		return true
	}
	return boolValue(c.KubaiIcons, true)
}

// SessionBackdropID returns the configured backdrop preset ID for the Home
// and New Session views, defaulting to "aurora".
func (c *Config) SessionBackdropID() string {
	if c == nil || strings.TrimSpace(c.SessionBackdrop) == "" {
		return "aurora"
	}
	return strings.TrimSpace(c.SessionBackdrop)
}

// ToolApprovalMode returns the normalized approval policy.
func (c *Config) ToolApprovalMode() string {
	if c == nil {
		return "dangerous"
	}
	switch strings.ToLower(strings.TrimSpace(c.ToolApproval)) {
	case "off", "none", "false":
		return "off"
	case "all":
		return "all"
	case "dangerous", "":
		return "dangerous"
	default:
		return "dangerous"
	}
}

// AutoSelectSkills reports whether Skills use catalog + on-demand loading.
func (c *Config) AutoSelectSkills() bool {
	if c == nil || c.SkillAutoSelect == nil {
		return true
	}
	return *c.SkillAutoSelect
}

// ContextConfig configures model context management.
type ContextConfig struct {
	// AutoCompact compacts a conversation before a turn when the estimated
	// context reaches Threshold percent of the context window. Default true.
	AutoCompact *bool `yaml:"auto_compact,omitempty"`
	// Threshold is the percent of the context window that triggers auto
	// compaction. Default 80.
	Threshold int `yaml:"compact_threshold,omitempty"`
	// KeepRecentTurns is the number of newest human turns kept verbatim when
	// compacting. Default 4.
	KeepRecentTurns int `yaml:"keep_recent_turns,omitempty"`
	// MaxContextTokens is the fallback context window for providers that do
	// not define context_window. Default 128000.
	MaxContextTokens int `yaml:"max_context_tokens,omitempty"`
}

// Ensure fills zero values with the shipped defaults.
func (c *ContextConfig) Ensure() {
	if c.AutoCompact == nil {
		v := true
		c.AutoCompact = &v
	}
	if c.Threshold <= 0 || c.Threshold > 100 {
		c.Threshold = 80
	}
	if c.KeepRecentTurns <= 0 {
		c.KeepRecentTurns = 4
	}
	if c.MaxContextTokens <= 0 {
		c.MaxContextTokens = 128000
	}
}

// AutoCompactEnabled reports whether automatic compaction is enabled.
func (c ContextConfig) AutoCompactEnabled() bool { return boolValue(c.AutoCompact, true) }

// RelayConfig connects this desktop to a self-hosted ChatGo relay. The relay
// is a transport: it knows the desktop id, the desktop secret and the paired
// devices, but never the conversation contents.
type RelayConfig struct {
	Enabled bool   `yaml:"enabled,omitempty"`
	URL     string `yaml:"url,omitempty"`
	// DesktopID is a 128-bit random identifier, not a secret.
	DesktopID string `yaml:"desktop_id,omitempty"`
	// DesktopSecret authenticates the outbound tunnel. It should move to the
	// system keychain; the field remains for configs created before that.
	DesktopSecret string        `yaml:"desktop_secret,omitempty"`
	AllowPairing  bool          `yaml:"allow_pairing,omitempty"`
	Devices       []RelayDevice `yaml:"devices,omitempty"`
}

// RelayDevice is one phone paired with this desktop.
type RelayDevice struct {
	ID        string    `yaml:"id"`
	Name      string    `yaml:"name"`
	Platform  string    `yaml:"platform,omitempty"`
	CreatedAt time.Time `yaml:"created_at,omitempty"`
	// Disabled keeps the pairing but refuses the phone's token until it is
	// enabled again.
	Disabled bool `yaml:"disabled,omitempty"`
	// E2EKey is the base64 per-device ChaCha20-Poly1305. It should move
	// to the system keychain with the desktop secret.
	E2EKey string `yaml:"e2e_key,omitempty"`
}

// ProxyConfig is the network proxy setting. URL carries the scheme:
// http://, https://, socks5:// or socks5h://.
type ProxyConfig struct {
	// Enabled turns the proxy on. Off means direct connections.
	Enabled bool `yaml:"enabled,omitempty"`
	// URL is the proxy address, for example http://127.0.0.1:7890.
	URL string `yaml:"url,omitempty"`
}

// EffectiveProxyURL returns the proxy address when the proxy is on, ""
// otherwise — the form netx.SetProxy takes.
func (p ProxyConfig) EffectiveProxyURL() string {
	if !p.Enabled {
		return ""
	}
	return strings.TrimSpace(p.URL)
}

// QuickPanelConfig configures the system-wide quick task panel.
//
// The three settings that default to true are pointers so that an explicit
// false in a hand-written file survives a reload, while an older config that
// never heard of them gets the default.
type QuickPanelConfig struct {
	// Enabled shows the panel on its shortcut instead of leaving it off.
	Enabled *bool `yaml:"enabled,omitempty"`
	// Shortcut opens the quick task panel. It is independent of the compact
	// window's shortcut. Defaults to CmdOrCtrl+Shift+K.
	Shortcut string `yaml:"shortcut,omitempty"`
	// AutoPopup opens the panel when the user finishes selecting text in
	// another app. Off by default: it needs the Accessibility permission
	// and changes how every selection feels.
	AutoPopup bool `yaml:"auto_popup,omitempty"`
	// MinChars is the shortest selection AutoPopup reacts to.
	MinChars int `yaml:"min_chars,omitempty"`
	// ExcludeApps lists bundle identifiers AutoPopup ignores.
	ExcludeApps []string `yaml:"exclude_apps,omitempty"`
	// Favorites lists the agent references shown as chips in the panel, in
	// order. Empty shows every configured agent; the default agent is always
	// shown and comes first.
	Favorites []string `yaml:"favorites,omitempty"`
	// DefaultAgent is the agent a new task starts with; the panel's chips
	// switch it, and its models become the model picker's choices.
	DefaultAgent string `yaml:"default_agent,omitempty"`
	// Background runs the task without switching the main window to the new
	// conversation.
	Background *bool `yaml:"background,omitempty"`
	// DefaultWorktree is kept for older configs. The panel no longer offers
	// a worktree option, so it is ignored.
	DefaultWorktree bool `yaml:"default_worktree,omitempty"`
	// ClipboardFallback lets the panel take the selected text, or the
	// picked directory, from the clipboard when Accessibility is not
	// granted.
	ClipboardFallback *bool `yaml:"clipboard_fallback,omitempty"`
	// ExplorerMenu adds "用 ChatGo 快捷任务打开" to the folder context menu
	// (Windows only). Turning it on writes HKCU registry keys.
	ExplorerMenu bool `yaml:"explorer_menu,omitempty"`
	// AutoCopySelection sends Ctrl+C when the panel opens, so a platform
	// without a readable selection API still gets the text (Windows only).
	// Off by default: it briefly uses the clipboard.
	AutoCopySelection bool `yaml:"auto_copy_selection,omitempty"`
}

func boolValue(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

// IsEnabled reports whether the quick panel is turned on. The panel has its
// own shortcut; the compact window keeps the old one.
func (q QuickPanelConfig) IsEnabled() bool { return boolValue(q.Enabled, true) }

// IsBackground reports whether quick tasks run without switching the main
// window to the new conversation.
func (q QuickPanelConfig) IsBackground() bool { return boolValue(q.Background, true) }

// IsClipboardFallback reports whether the panel may read the clipboard when
// Accessibility is unavailable.
func (q QuickPanelConfig) IsClipboardFallback() bool {
	return boolValue(q.ClipboardFallback, true)
}

// MinSelection is the shortest selection the panel reacts to.
func (q QuickPanelConfig) MinSelection() int {
	if q.MinChars <= 0 {
		return 2
	}
	return q.MinChars
}

// Ensure fills the defaults of a config written before the panel existed,
// and repairs values a hand-edited file may have left at zero.
func (q *QuickPanelConfig) Ensure() {
	on := true
	if q.Enabled == nil {
		q.Enabled = &on
	}
	if q.Background == nil {
		q.Background = &on
	}
	if q.ClipboardFallback == nil {
		q.ClipboardFallback = &on
	}
	if q.MinChars <= 0 {
		q.MinChars = 2
	}
}

// PluginRef is the persisted state of one installed plugin.
type PluginRef struct {
	ID          string            `yaml:"id"`
	Enabled     bool              `yaml:"enabled"`
	Permissions []string          `yaml:"permissions,omitempty"`
	Settings    map[string]string `yaml:"settings,omitempty"`
	Source      PluginSource      `yaml:"source,omitempty"`
}

// PluginSource records where a plugin came from, so the UI can show it and an
// update can be checked.
type PluginSource struct {
	Kind        string    `yaml:"kind,omitempty"` // dir | zip | git | npm
	URL         string    `yaml:"url,omitempty"`
	Ref         string    `yaml:"ref,omitempty"`
	Commit      string    `yaml:"commit,omitempty"`
	Path        string    `yaml:"path,omitempty"`
	Integrity   string    `yaml:"integrity,omitempty"`
	InstalledAt time.Time `yaml:"installed_at,omitempty"`
}

// FindPlugin returns the persisted state of the named plugin.
func (c *Config) FindPlugin(id string) (PluginRef, bool) {
	for _, p := range c.Plugins {
		if p.ID == id {
			return p, true
		}
	}
	return PluginRef{}, false
}

// PermissionGranted reports whether a plugin was granted the exact permission.
func (p PluginRef) PermissionGranted(perm string) bool {
	for _, x := range p.Permissions {
		if x == perm {
			return true
		}
	}
	return false
}

// Room is a group conversation several agents share with the user. It is not
// a ProviderGroup: that routes one request across providers and only ever
// yields one answer, while a room has many members who each answer in their
// own voice.
type Room struct {
	ID   string `yaml:"id"`
	Name string `yaml:"name"`
	// Workspace is the directory every member's file and command tools run
	// in, so a room is bound to one project.
	Workspace string       `yaml:"workspace,omitempty"`
	Members   []RoomMember `yaml:"members,omitempty"`
	// ConvID is the room's conversation, created on first use and reused,
	// because a room is a standing place rather than a one-off session.
	ConvID string `yaml:"conversation_id,omitempty"`
	// Activation decides which members speak on a turn; see RoomActivation.
	Activation string `yaml:"activation,omitempty"`
	// AllowSelfResponses lets the member who spoke last speak again on the
	// next turn. Off by default, which is what keeps one talkative agent
	// from answering itself in a loop.
	AllowSelfResponses bool `yaml:"allow_self_responses,omitempty"`
	// Master is the model reference ("provider::model", or "group::" for a
	// provider group) that moderates under ActivationMaster; empty uses the
	// window's current model.
	Master string `yaml:"master,omitempty"`
	// KBID is the room's knowledge base, created on first use. Every spoken
	// message is archived there, so members and the moderator can recall
	// history beyond the context window.
	KBID string `yaml:"kb_id,omitempty"`
}

// RoomMember is one agent in a room.
type RoomMember struct {
	// Agent is the agent reference, in the same form a conversation stores:
	// "agent:Name" for a custom agent, "acp:Name" for a coding CLI.
	Agent string `yaml:"agent"`
	// Name overrides the display name inside this room; empty uses the
	// agent's own name.
	Name string `yaml:"name,omitempty"`
	// Muted keeps a member in the room without ever waking it.
	Muted bool `yaml:"muted,omitempty"`
	// Talkativeness is the percent chance (1-100) the member speaks on a
	// turn under ActivationNatural. Zero means the default of 50, so rooms
	// saved before the field existed keep behaving the same.
	Talkativeness int `yaml:"talkativeness,omitempty"`
}

// RoomActivation values decide which members speak on a turn.
const (
	// ActivationAll has every member speak, in roster order. The default:
	// a room is usually assembled to hear each member's own view.
	ActivationAll = "all"
	// ActivationNatural has the members named in the message speak, plus
	// each other member by a talkativeness dice roll. SillyTavern's NATURAL.
	ActivationNatural = "natural"
	// ActivationPooled has one member speak per turn, preferring those who
	// have not spoken since the user's last message. SillyTavern's POOLED.
	ActivationPooled = "pooled"
	// ActivationMention has only the members named in the message speak.
	ActivationMention = "mention"
	// ActivationMaster asks the current model, as a moderator, to pick the
	// members and their order for each turn. AutoGen's selector route.
	ActivationMaster = "master"
)

// RoomActivations lists the selectable strategies.
func RoomActivations() []string {
	return []string{ActivationAll, ActivationNatural, ActivationPooled, ActivationMention, ActivationMaster}
}

// ActivationName is the human label of an activation strategy.
func ActivationName(a string) string {
	switch a {
	case ActivationNatural:
		return "自然发言（提及+话痨度）"
	case ActivationPooled:
		return "轮流发言（每轮一人）"
	case ActivationMention:
		return "仅被提及的成员"
	case ActivationMaster:
		return "Master 路由（模型主持）"
	default:
		return "全部成员"
	}
}

// EffectiveActivation is the room's strategy, defaulting to ActivationAll.
func (r Room) EffectiveActivation() string {
	switch r.Activation {
	case ActivationNatural, ActivationPooled, ActivationMention, ActivationMaster:
		return r.Activation
	}
	return ActivationAll
}

// EffectiveTalkativeness is the member's speak chance in percent, with the
// zero value meaning the 50% default rather than never speaking.
func (m RoomMember) EffectiveTalkativeness() int {
	if m.Talkativeness < 1 || m.Talkativeness > 100 {
		return 50
	}
	return m.Talkativeness
}

// ActiveMembers are the members a turn may wake: those not muted.
func (r Room) ActiveMembers() []RoomMember {
	out := make([]RoomMember, 0, len(r.Members))
	for _, m := range r.Members {
		if !m.Muted && strings.TrimSpace(m.Agent) != "" {
			out = append(out, m)
		}
	}
	return out
}

// FindRoom returns the room with the given id.
func (c *Config) FindRoom(id string) (Room, bool) {
	for _, r := range c.Rooms {
		if r.ID == id {
			return r, true
		}
	}
	return Room{}, false
}

// Channel is an IM channel configuration that can trigger Agent execution.
type Channel struct {
	ID         string        `yaml:"id"`
	Type       string        `yaml:"type"` // "feishu" or "wechat"
	Name       string        `yaml:"name"`
	Enabled    bool          `yaml:"enabled"`
	Agent      string        `yaml:"agent,omitempty"`      // "agent:Name" / "acp:Name" / "" = built-in Chat
	AppID      string        `yaml:"app_id,omitempty"`     // feishu: App ID; wechat: iLink Bot ID
	AppSecret  string        `yaml:"app_secret,omitempty"` // feishu: App Secret; wechat: iLink Bot Token
	BaseURL    string        `yaml:"base_url,omitempty"`   // wechat: iLink base URL (default https://ilinkai.weixin.qq.com)
	Workspace  string        `yaml:"workspace,omitempty"`
	ConvID     string        `yaml:"conversation_id,omitempty"`
	ConvIDs    []string      `yaml:"conversation_ids,omitempty"`
	ActiveConv int           `yaml:"active_conv,omitempty"`
	Tools      []ChannelTool `yaml:"tools,omitempty"`
	// Options carries a platform's extra credential fields, which differ per
	// channel type: Slack's app-level token, Discord's guild allow-list.
	Options map[string]string `yaml:"options,omitempty"`
}

// ChannelTool is a tool available only to messages from a specific channel.
type ChannelTool struct {
	Type   string            `yaml:"type"`
	Enable bool              `yaml:"enable"`
	Config map[string]string `yaml:"config,omitempty"`
}

// Schedule is when an AutoTask runs: daily at Hour:Minute, weekly on Weekday,
// or monthly on Day.
type Schedule struct {
	Kind    string `yaml:"kind"`    // daily | weekly | monthly
	Hour    int    `yaml:"hour"`    // 0-23
	Minute  int    `yaml:"minute"`  // 0-59
	Weekday int    `yaml:"weekday"` // 0=Sunday .. 6=Saturday (weekly)
	Day     int    `yaml:"day"`     // 1-31 (monthly)
}

// Trigger is a task trigger, either a built-in schedule or a plugin-provided
// type. Values holds the plugin trigger's own fields.
type Trigger struct {
	Type   string            `yaml:"type,omitempty"`
	Values map[string]string `yaml:"values,omitempty"`
}

// AutoTask runs an agent on a prompt on a schedule, in its own conversations.
type AutoTask struct {
	ID        string   `yaml:"id"`
	Name      string   `yaml:"name"`
	Agent     string   `yaml:"agent,omitempty"` // "" = built-in Chat, "agent:<name>"
	Prompt    string   `yaml:"prompt"`
	Workspace string   `yaml:"workspace,omitempty"`
	Schedule  Schedule `yaml:"schedule"`
	// Empty NotifyChannel disables delivery. NotifyTarget is a platform ID,
	// never the ChatGo conversation ID or the most recent inbound sender.
	NotifyChannel string `yaml:"notify_channel,omitempty"`
	NotifyTarget  string `yaml:"notify_target,omitempty"`
	// Trigger overrides Schedule when a plugin trigger type is selected.
	Trigger  Trigger   `yaml:"trigger,omitempty"`
	Reuse    bool      `yaml:"reuse"`                     // reuse one conversation
	ConvID   string    `yaml:"conversation_id,omitempty"` // reused conversation id
	Enabled  bool      `yaml:"enabled"`
	LastRun  time.Time `yaml:"last_run,omitempty"`
	LastNote string    `yaml:"last_note,omitempty"`
}

// Selection is the models and tools an agent may use. For the built-in Chat it
// is the persisted choice; for a custom Agent it is the configured whitelist,
// all enabled unless the user turns one off while chatting.
type Selection struct {
	Providers    []string `yaml:"providers,omitempty"`
	Provider     string   `yaml:"provider,omitempty"`
	Model        string   `yaml:"model,omitempty"`
	Workspace    string   `yaml:"workspace,omitempty"`
	BuiltinTools []string `yaml:"builtin_tools,omitempty"`
	MCPServers   []string `yaml:"mcp_servers,omitempty"`
	Skills       []string `yaml:"skills,omitempty"`
}

// AgentDef is a named assistant preset usable in a conversation.
type AgentDef struct {
	Name         string   `yaml:"name"`
	Description  string   `yaml:"description,omitempty"`
	Icon         string   `yaml:"icon,omitempty"`
	SystemPrompt string   `yaml:"system_prompt,omitempty"`
	Provider     string   `yaml:"provider,omitempty"`  // deprecated: use Models
	Providers    []string `yaml:"providers,omitempty"` // deprecated: use Models
	Models       []string `yaml:"models,omitempty"`    // "provider::model" or "::model"
	Mode         string   `yaml:"mode,omitempty"`      // chat or agent
	Workspace    string   `yaml:"workspace,omitempty"`
	AvatarSeed   string   `yaml:"avatar_seed,omitempty"`
	BuiltinTools []string `yaml:"builtin_tools,omitempty"`
	MCPServers   []string `yaml:"mcp_servers,omitempty"`
	Skills       []string `yaml:"skills,omitempty"`
	// Source names the plugin that contributed this agent; empty for a user agent.
	Source string `yaml:"-"`
}

// ACPConnection is a local coding CLI spoken to over the Agent Client Protocol.
type ACPConnection struct {
	Name       string            `yaml:"name"`
	Command    string            `yaml:"command"`
	Args       []string          `yaml:"args,omitempty"`
	Env        map[string]string `yaml:"env,omitempty"`
	Cwd        string            `yaml:"cwd,omitempty"`
	Icon       string            `yaml:"icon,omitempty"`
	AvatarSeed string            `yaml:"avatar_seed,omitempty"`
	Disabled   bool              `yaml:"disabled,omitempty"`
	// RegistryID links a connection to the official ACP Registry entry it
	// was added from, so the entry can be recognised as installed and its
	// release feed resolved from the registry. Empty for a hand-added
	// connection or one of the shipped presets.
	RegistryID string `yaml:"registry_id,omitempty"`
	// Source names the plugin that contributed this connection.
	Source string `yaml:"-"`
}

// A2AConnection is a remote agent spoken to over the Agent2Agent protocol.
// URL is either the agent's base URL (the card is fetched from
// /.well-known/agent-card.json) or the full agent-card URL.
type A2AConnection struct {
	Name        string `yaml:"name"`
	URL         string `yaml:"url"`
	Description string `yaml:"description,omitempty"`
	// APIKey is sent as "Authorization: Bearer <key>" when Headers does not
	// already set Authorization.
	APIKey     string            `yaml:"api_key,omitempty"`
	Headers    map[string]string `yaml:"headers,omitempty"`
	Icon       string            `yaml:"icon,omitempty"`
	AvatarSeed string            `yaml:"avatar_seed,omitempty"`
	Disabled   bool              `yaml:"disabled,omitempty"`
	// Source names the plugin that contributed this connection.
	Source string `yaml:"-"`
}

// AGUIConnection is a remote agent spoken to over the AG-UI protocol. URL is
// the run endpoint itself, such as https://agent.example.com/agui.
type AGUIConnection struct {
	Name        string `yaml:"name"`
	URL         string `yaml:"url"`
	Description string `yaml:"description,omitempty"`
	// APIKey is sent as "Authorization: Bearer <key>" when Headers does not
	// already set Authorization.
	APIKey     string            `yaml:"api_key,omitempty"`
	Headers    map[string]string `yaml:"headers,omitempty"`
	Icon       string            `yaml:"icon,omitempty"`
	AvatarSeed string            `yaml:"avatar_seed,omitempty"`
	Disabled   bool              `yaml:"disabled,omitempty"`
	// Source names the plugin that contributed this connection.
	Source string `yaml:"-"`
}

// Provider represents an LLM provider configuration
type Provider struct {
	Name    string   `yaml:"name"`
	Type    string   `yaml:"type"` // openai, anthropic, ollama, etc.
	APIKey  string   `yaml:"api_key"`
	BaseURL string   `yaml:"base_url,omitempty"`
	Model   string   `yaml:"model"`
	Models  []string `yaml:"models,omitempty"`
	Enabled bool     `yaml:"enabled"`
	// APIType selects the upstream protocol of a custom provider: openai,
	// openai_responses, claude or gemini. Requests are written with the OpenAI
	// Chat format and converted to APIType, and the response is converted back.
	APIType string `yaml:"api_type,omitempty"`
	// ModelsURL overrides the endpoint the model list is fetched from, for a
	// gateway whose list lives somewhere other than the protocol's own
	// {base}/models — a plugin-contributed provider names its own. Empty
	// uses the protocol's address.
	ModelsURL string `yaml:"models_url,omitempty"`
	// Preset marks a shipped example whose name and type are fixed.
	Preset bool `yaml:"preset,omitempty"`
	// Headers are static request headers, used by plugin-contributed providers
	// that need a version or tenant header. Empty for user providers.
	Headers map[string]string `yaml:"headers,omitempty"`
	// ContextWindow overrides the model's context window (tokens) for
	// compaction thresholds. Zero falls back to context.max_context_tokens.
	ContextWindow int `yaml:"context_window,omitempty"`
	// OAuth enables a generic OAuth 2.0 device-code login for subscription /
	// token-based providers (e.g. GitHub Copilot device flow). Run
	// `chatgo auth login <provider>` once; tokens are refreshed automatically.
	OAuth *ProviderOAuthConfig `yaml:"oauth,omitempty"`
	// MonthlyBudgetUSD is an optional monthly spend budget shown by
	// `chatgo quota` and the stats/quota view.
	MonthlyBudgetUSD float64 `yaml:"monthly_budget_usd,omitempty"`
	// Source names the plugin that contributed this provider; empty for a user
	// provider. Plugin providers are rebuilt at startup, never persisted.
	Source string `yaml:"-"`
}

// The provider types ChatGo can talk to. A provider's type names the protocol
// its endpoint speaks, which is also what llm.NewClient switches on, so these
// strings are written into config.yaml and must stay stable.
const (
	ProviderTypeOpenAI    = "openai"
	ProviderTypeAnthropic = "anthropic"
	ProviderTypeClaude    = "claude"
	ProviderTypeOllama    = "ollama"
	ProviderTypeQwen      = "qwen"
	ProviderTypeDeepSeek  = "deepseek"
	ProviderTypeGemini    = "gemini"
	// ProviderTypeMagpie is the local magpie gateway (https://usemagpie.ai),
	// which re-exports the models configured in magpie over an
	// OpenAI-compatible API, so it takes no credential of its own.
	ProviderTypeMagpie = "magpie"
	ProviderTypeCustom = "custom"
)

// APITypeOpenAIResponses is the OpenAI Responses protocol. It is reachable
// only as a custom provider's api_type, never as a provider type of its own.
const APITypeOpenAIResponses = "openai_responses"

// MagpieBaseURL is the address the magpie gateway listens on by default.
const MagpieBaseURL = "http://127.0.0.1:3425/v1"

// ProviderTypes lists the selectable provider types, in the order the
// settings dropdown shows them. It is derived from ProviderPresets so a type
// cannot be offered without a shipped example to configure it from.
func ProviderTypes() []string {
	presets := ProviderPresets()
	out := make([]string, 0, len(presets))
	for _, p := range presets {
		if !containsString(out, p.Type) {
			out = append(out, p.Type)
		}
	}
	return out
}

// APITypes lists the upstream protocols a custom provider can speak.
func APITypes() []string {
	return []string{ProviderTypeOpenAI, APITypeOpenAIResponses, ProviderTypeClaude, ProviderTypeGemini}
}

// GetAPITypeDisplayName returns the human-readable name of a custom API type.
func GetAPITypeDisplayName(apiType string) string {
	names := map[string]string{
		ProviderTypeOpenAI:     "OpenAI Chat Completions",
		APITypeOpenAIResponses: "OpenAI Responses",
		ProviderTypeClaude:     "Claude Messages",
		ProviderTypeGemini:     "Gemini generateContent",
	}
	if name, ok := names[apiType]; ok {
		return name
	}
	return apiType
}

// EffectiveAPIType returns the downstream protocol of the provider: a custom
// provider uses its configured APIType, everything else its own type. An empty
// custom APIType falls back to OpenAI Chat Completions.
func (p Provider) EffectiveAPIType() string {
	if p.Type != ProviderTypeCustom {
		return p.Type
	}
	if p.APIType != "" {
		return p.APIType
	}
	return ProviderTypeOpenAI
}

// ProviderOAuthConfig is the OAuth device-flow configuration and stored
// tokens for a provider.
type ProviderOAuthConfig struct {
	DeviceCodeURL string    `yaml:"device_code_url,omitempty"`
	TokenURL      string    `yaml:"token_url,omitempty"`
	ClientID      string    `yaml:"client_id,omitempty"`
	ClientSecret  string    `yaml:"client_secret,omitempty"`
	Scope         string    `yaml:"scope,omitempty"`
	AccessToken   string    `yaml:"access_token,omitempty"`
	RefreshToken  string    `yaml:"refresh_token,omitempty"`
	TokenType     string    `yaml:"token_type,omitempty"`
	ExpiresAt     time.Time `yaml:"expires_at,omitempty"`
}

// ProviderGroup routes one logical model name over several provider endpoints.
// Every member must name a custom provider; the members are tried in the order
// the routing strategy picks.
type ProviderGroup struct {
	Name     string        `yaml:"name"`
	Strategy string        `yaml:"strategy,omitempty"`
	Members  []GroupMember `yaml:"members,omitempty"`
	Enabled  bool          `yaml:"enabled"`
}

// GroupMember is one provider of a group together with the upstream models
// selected for it. Every provider in a group speaks a custom API type.
type GroupMember struct {
	Provider string   `yaml:"provider"`
	Models   []string `yaml:"models,omitempty"`
}

// Routing strategies of a provider group.
const (
	StrategyFallback   = "fallback"
	StrategyRoundRobin = "round_robin"
	StrategyRandom     = "random"
)

// GroupStrategies lists the routing strategies a provider group can use.
func GroupStrategies() []string {
	return []string{StrategyFallback, StrategyRoundRobin, StrategyRandom}
}

// GetStrategyDisplayName returns the human-readable name of a routing
// strategy. The names are self-explanatory, so the same one fits both the
// settings dropdown and the model selector.
func GetStrategyDisplayName(strategy string) string {
	names := map[string]string{
		StrategyFallback:   "故障迁移",
		StrategyRoundRobin: "依次轮询",
		StrategyRandom:     "随机访问",
	}
	if name, ok := names[strategy]; ok {
		return name
	}
	return strategy
}

// EffectiveStrategy returns the group's strategy, defaulting to fallback.
func (g ProviderGroup) EffectiveStrategy() string {
	if g.Strategy == "" {
		return StrategyFallback
	}
	return g.Strategy
}

// ModelsList returns the group's model names, one per distinct selected model.
func (g ProviderGroup) ModelsList() []string {
	out := make([]string, 0, len(g.Members))
	for _, m := range g.Members {
		for _, model := range m.Models {
			if model != "" && !containsString(out, model) {
				out = append(out, model)
			}
		}
	}
	return out
}

// MemberCount counts the members that selected at least one model.
func (g ProviderGroup) MemberCount() int {
	n := 0
	for _, m := range g.Members {
		if len(m.Models) > 0 {
			n++
		}
	}
	return n
}

// MatchModels reports whether the group can serve the given model name.
func (g ProviderGroup) MatchModels(model string) bool {
	return containsString(g.ModelsList(), model)
}

// Routes returns the endpoints to try for a model, ordered the way the
// strategy picks them: every selected model of every member, starting at the
// member the strategy chose. A member without the requested model falls back
// to its other selected models.
func (g ProviderGroup) Routes(model string, pick func(n int) int) []GroupMember {
	usable := make([]GroupMember, 0, len(g.Members))
	for _, m := range g.Members {
		if len(m.Models) > 0 {
			usable = append(usable, m)
		}
	}
	n := len(usable)
	if n == 0 {
		return nil
	}
	start := 0
	if pick != nil && n > 1 {
		start = pick(n)
	}
	out := make([]GroupMember, 0, n)
	for i := 0; i < n; i++ {
		member := usable[(start+i)%n]
		ordered := append([]string(nil), member.Models...)
		if model != "" {
			ordered = append([]string{model}, removeString(ordered, model)...)
		}
		out = append(out, GroupMember{Provider: member.Provider, Models: ordered})
	}
	return out
}

// ProviderGroups returns the enabled, non-empty groups of a config.
func (c *Config) EnabledGroups() []ProviderGroup {
	out := make([]ProviderGroup, 0, len(c.ProviderGroups))
	for _, g := range c.ProviderGroups {
		if g.Enabled && g.Name != "" && len(g.Members) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// FindProviderGroup looks a group up by name.
func (c *Config) FindProviderGroup(name string) (ProviderGroup, bool) {
	for _, g := range c.ProviderGroups {
		if g.Name == name {
			return g, true
		}
	}
	return ProviderGroup{}, false
}

func removeString(list []string, v string) []string {
	out := make([]string, 0, len(list))
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// NeedsAPIKey reports whether a provider type cannot work without an API key.
// Ollama and magpie are local endpoints, and a custom provider may point at an
// unauthenticated one, so none of them requires a key.
func (p Provider) NeedsAPIKey() bool {
	switch p.Type {
	case ProviderTypeOllama, ProviderTypeMagpie, ProviderTypeCustom:
		return false
	}
	return true
}

// Validate reports why a provider cannot be used yet, in a message meant for
// the user rather than the upstream SDK's wording.
func (p Provider) Validate() error {
	if p.Model == "" {
		return fmt.Errorf("模型「%s」尚未选择具体模型，请在设置中添加模型名", p.Name)
	}
	if p.NeedsAPIKey() && strings.TrimSpace(p.APIKey) == "" {
		return fmt.Errorf("模型「%s」尚未填写 API Key，请在设置 → 模型中填写", p.Name)
	}
	return nil
}

// ModelsList returns the provider's models, falling back to the single Model.
func (p Provider) ModelsList() []string {
	if len(p.Models) > 0 {
		return p.Models
	}
	if p.Model != "" {
		return []string{p.Model}
	}
	return nil
}

// MCPServerType represents the type of MCP server connection
type MCPServerType string

const (
	MCPServerTypeStdIO          MCPServerType = "stdio"
	MCPServerTypeSSE            MCPServerType = "sse"
	MCPServerTypeStreamableHTTP MCPServerType = "streamable_http"
)

// MCPServer represents an MCP server configuration
type MCPServer struct {
	Name           string            `yaml:"name"`
	Type           MCPServerType     `yaml:"type"`
	Enabled        bool              `yaml:"enabled"`
	Command        string            `yaml:"command,omitempty"`
	Args           []string          `yaml:"args,omitempty"`
	Env            map[string]string `yaml:"env,omitempty"`
	URL            string            `yaml:"url,omitempty"`             // For SSE and StreamableHTTP
	Headers        map[string]string `yaml:"headers,omitempty"`         // For SSE and StreamableHTTP
	TimeoutSeconds int               `yaml:"timeout_seconds,omitempty"` // For SSE and StreamableHTTP
	// OAuth enables an OAuth 2.1 authorization-code flow (with dynamic client
	// registration and PKCE) for a remote MCP server. Tokens are stored under
	// ~/.chatgo/mcp-oauth/<server>.json; run `chatgo mcp login <name>` once.
	OAuth *MCPOAuthConfig `yaml:"oauth,omitempty"`
	// Source names the plugin that contributed this server.
	Source string `yaml:"-"`
}

// MCPOAuthConfig configures OAuth for one remote MCP server.
type MCPOAuthConfig struct {
	Enabled                 bool     `yaml:"enabled,omitempty"`
	ClientID                string   `yaml:"client_id,omitempty"`
	ClientSecret            string   `yaml:"client_secret,omitempty"`
	TokenEndpointAuthMethod string   `yaml:"token_endpoint_auth_method,omitempty"`
	RedirectURI             string   `yaml:"redirect_uri,omitempty"`
	Scopes                  []string `yaml:"scopes,omitempty"`
	AuthServerMetadataURL   string   `yaml:"auth_server_metadata_url,omitempty"`
	PKCE                    bool     `yaml:"pkce,omitempty"`
}

// BuiltinTool represents a built-in tool configuration from Eino framework
type BuiltinTool struct {
	Name    string            `yaml:"name"`
	Type    string            `yaml:"type"` // bingsearch, googlesearch, wikipedia, duckduckgosearch, httprequest, browseruse, commandline, sequentialthinking
	Enabled bool              `yaml:"enabled"`
	Config  map[string]string `yaml:"config,omitempty"` // Tool-specific configuration
	// Source names the plugin that contributed this tool; empty for a builtin.
	// Plugin contributions are rebuilt at startup and never written to disk.
	Source string `yaml:"-"`
}

// GetAvailableBuiltinTools returns a list of all available built-in tool types
func GetAvailableBuiltinTools() []string {
	return []string{
		"bingsearch",
		"googlesearch",
		"wikipedia",
		"duckduckgosearch",
		"httprequest",
		"browseruse",
		"commandline",
		"filesystem",
		"sequentialthinking",
		"jssandbox",
		"webview",
		"knowledge_search",
		"memory",
		"browser",
		"voice",
		"computeruse",
		"subagent",
		"update_plan",
		"ask_question",
		"a2ui",
	}
}

// GetBuiltinToolDisplayName returns a human-readable display name for the tool type.
func GetBuiltinToolDisplayName(toolType string) string {
	names := map[string]string{
		"bingsearch":         "Bing 搜索",
		"googlesearch":       "Google 搜索",
		"wikipedia":          "Wikipedia",
		"duckduckgosearch":   "DuckDuckGo 搜索",
		"httprequest":        "HTTP 请求",
		"browseruse":         "浏览器自动化",
		"commandline":        "命令行",
		"filesystem":         "文件系统",
		"sequentialthinking": "链式思考",
		"jssandbox":          "JS 沙箱",
		"webview":            "WebView 浏览器",
		"knowledge_search":   "知识库检索",
		"memory":             "长期记忆",
		"browser":            "浏览器扩展",
		"voice":              "语音",
		"computeruse":        "桌面自动化",
		"subagent":           "子代理",
		"update_plan":        "执行计划",
		"ask_question":       "向用户提问",
		"a2ui":               "A2UI 界面",
	}
	if name, ok := names[toolType]; ok {
		return name
	}
	return toolType
}

// GetBuiltinToolDescription returns a description for the given tool type
func GetBuiltinToolDescription(toolType string) string {
	descriptions := map[string]string{
		"bingsearch":         "Bing Search - Search the web using Bing search engine",
		"googlesearch":       "Google Search - Search the web using Google search engine",
		"wikipedia":          "Wikipedia - Search and retrieve information from Wikipedia",
		"duckduckgosearch":   "DuckDuckGo Search - Private search using DuckDuckGo",
		"httprequest":        "HTTP Request - Make HTTP requests to web services",
		"browseruse":         "Browser Use - Automate browser interactions",
		"commandline":        "Command Line - Execute shell commands (use with caution)",
		"filesystem":         "Filesystem - Read, write or list files under the working directory",
		"sequentialthinking": "Sequential Thinking - Chain of thought reasoning tool",
		"jssandbox":          "JS Sandbox - Run JavaScript/TypeScript code in a secure sandbox (powered by moejs)",
		"webview":            "WebView - Open a URL or local HTML in the app's web view, read the page, click and type in it",
		"knowledge_search":   "Knowledge Search - Search the local knowledge bases built from indexed text documents, returning the matching passages with their source",
		"memory":             "Memory - Save, search, list or forget long-term memories (preferences, project facts, decisions) scoped to the workspace and agent",
		"browser":            "Browser Relay - Drive the user's Chrome/Edge through the ChatGo browser extension (open, snapshot, click, type, screenshot)",
		"voice":              "Voice - Speak text with system TTS or an OpenAI-compatible audio endpoint, and transcribe audio files to text",
		"computeruse":        "Computer Use - Screenshot the screen and simulate mouse clicks/moves, text input and key presses (requires Accessibility permission on macOS)",
		"subagent":           "Subagent - Delegate a self-contained task to a child conversation with its own context window and tools, and get its final answer",
		"update_plan":        "Update Plan - Record or update the task list for a multi-step job, so progress stays visible above the composer",
		"ask_question":       "Ask Question - Ask the user a question and wait for the answer, when a decision or missing detail blocks progress",
		"a2ui":               "A2UI - Render a declarative interactive interface (cards, forms, charts) in the conversation. Provide a flat component list with a root component; the app draws it with its own widgets",
	}
	if desc, ok := descriptions[toolType]; ok {
		return desc
	}
	return "Unknown tool type"
}

// GetBuiltinToolConfigFields returns configurable fields for the given tool type
func GetBuiltinToolConfigFields(toolType string) []string {
	switch toolType {
	case "bingsearch":
		return []string{"api_key"}
	case "googlesearch":
		return []string{"api_key", "search_engine_id"}
	case "wikipedia":
		return []string{"language"}
	case "duckduckgosearch":
		return []string{}
	case "httprequest":
		return []string{"timeout", "max_redirects"}
	case "browseruse":
		return []string{"headless", "timeout"}
	case "commandline":
		return []string{"allowed_commands"}
	case "sequentialthinking":
		return []string{"max_iterations"}
	case "jssandbox":
		return []string{"memory_limit_mb", "timeout_seconds", "typescript"}
	case "webview":
		return []string{"allow_remote"}
	case "knowledge_search":
		return []string{"knowledge_base", "top_k"}
	case "memory":
		return []string{"top_k"}
	case "browser":
		return []string{}
	case "voice":
		return []string{}
	case "computeruse":
		return []string{}
	case "subagent":
		return []string{}
	case "update_plan":
		return []string{}
	case "ask_question":
		return []string{}
	case "a2ui":
		return []string{}
	default:
		return []string{}
	}
}

// GetRequiredConfigFields returns required (non-optional) fields for the given tool type
func GetRequiredConfigFields(toolType string) []string {
	switch toolType {
	case "bingsearch":
		return []string{"api_key"}
	case "googlesearch":
		return []string{"api_key", "search_engine_id"}
	case "wikipedia":
		return []string{} // language is optional
	case "duckduckgosearch":
		return []string{}
	case "httprequest":
		return []string{} // timeout and max_redirects have defaults
	case "browseruse":
		return []string{} // headless and timeout have defaults
	case "commandline":
		return []string{"allowed_commands"} // security requirement
	case "sequentialthinking":
		return []string{} // max_iterations has default
	case "jssandbox":
		return []string{} // all fields have defaults
	case "webview":
		return []string{} // allow_remote has a default
	case "knowledge_search":
		return []string{} // searches every knowledge base by default
	case "update_plan":
		return []string{} // the plan is the tool's only input
	case "ask_question":
		return []string{} // the question is the tool's only input
	default:
		return []string{}
	}
}

// ValidateBuiltinToolConfig checks if all required fields are configured for a tool
func ValidateBuiltinToolConfig(tool BuiltinTool) error {
	requiredFields := GetRequiredConfigFields(tool.Type)

	for _, field := range requiredFields {
		value, exists := tool.Config[field]
		if !exists || strings.TrimSpace(value) == "" {
			return fmt.Errorf("required field '%s' is missing for tool '%s'", field, tool.Name)
		}
	}

	return nil
}

// configFile returns the configuration path under the user's ~/.chatgo.
func configFile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo", "config.yaml"), nil
}

// ensureProviderPresets adds a disabled example for every type not yet present.
func ensureProviderPresets(existing []Provider) []Provider {
	have := make(map[string]bool, len(existing))
	for _, p := range existing {
		have[p.Type] = true
	}
	out := existing
	for _, p := range ProviderPresets() {
		if !have[p.Type] {
			out = append(out, p)
			have[p.Type] = true
		}
	}
	return out
}

// ProviderPresets returns one disabled example provider for every supported
// type, so a fresh configuration shows a template of each.
func ProviderPresets() []Provider {
	return []Provider{
		{Name: "OpenAI", Type: ProviderTypeOpenAI, BaseURL: "https://api.openai.com/v1", Model: "gpt-4o", Models: []string{"gpt-4o"}, Enabled: false, Preset: true},
		{Name: "Anthropic", Type: ProviderTypeAnthropic, BaseURL: "https://api.anthropic.com", Model: "claude-3-5-sonnet-20241022", Models: []string{"claude-3-5-sonnet-20241022"}, Enabled: false, Preset: true},
		{Name: "Claude", Type: ProviderTypeClaude, Model: "claude-3-5-sonnet-20241022", Models: []string{"claude-3-5-sonnet-20241022"}, Enabled: false, Preset: true},
		{Name: "Ollama", Type: ProviderTypeOllama, BaseURL: "http://localhost:11434", Model: "llama3.2", Models: []string{"llama3.2"}, Enabled: false, Preset: true},
		{Name: "Qwen", Type: ProviderTypeQwen, BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Model: "qwen-max", Models: []string{"qwen-max"}, Enabled: false, Preset: true},
		{Name: "DeepSeek", Type: ProviderTypeDeepSeek, BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat", Models: []string{"deepseek-chat"}, Enabled: false, Preset: true},
		{Name: "Gemini", Type: ProviderTypeGemini, Model: "gemini-2.0-flash", Models: []string{"gemini-2.0-flash"}, Enabled: false, Preset: true},
		{Name: "magpie", Type: ProviderTypeMagpie, BaseURL: MagpieBaseURL, Enabled: false, Preset: true},
		{Name: "Custom", Type: ProviderTypeCustom, BaseURL: "https://api.example.com/v1", Model: "gpt-4o", Models: []string{"gpt-4o"}, APIType: ProviderTypeOpenAI, Enabled: false, Preset: true},
	}
}

// LoadConfig loads the configuration from the default location
func LoadConfig() (*Config, error) {
	ReloadModelCatalog()
	configPath, err := configFile()
	if err != nil {
		return nil, err
	}

	// Create default config if it doesn't exist
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
			return nil, err
		}

		// Create default built-in tools
		builtinTools := createDefaultBuiltinTools()

		defaultConfig := &Config{
			Providers: ProviderPresets(),
			MCPServers: []MCPServer{
				{
					Name:    "filesystem",
					Type:    MCPServerTypeStdIO,
					Enabled: true,
					Command: "npx",
					Args:    []string{"-y", "@modelcontextprotocol/server-filesystem", fmt.Sprintf("%s", os.Getenv("HOME"))},
					Env:     map[string]string{},
				},
			},
			BuiltinTools:      builtinTools,
			ACPAgents:         defaultACPAgents(),
			Channels:          defaultChannels(),
			CurrentProvider:   "",
			UseReactAgent:     false,
			ReactAgentMaxStep: DefaultReactAgentMaxStep,
			AgentCheckpoint:   "off",
			ThemeMode:         "system",
			Density:           "compact",
			Locale:            "zh-CN",
		}
		defaultConfig.QuickPanel.Ensure()
		defaultConfig.Context.Ensure()

		data, err := yaml.Marshal(defaultConfig)
		if err != nil {
			return nil, err
		}

		if err := os.WriteFile(configPath, data, 0644); err != nil {
			return nil, err
		}

		applyProxy(defaultConfig)
		return defaultConfig, nil
	}

	return loadFile(configPath)
}

// applyProxy publishes the config's proxy setting to the HTTP clients the
// app builds, so loading or saving a config is enough for the setting to
// take effect.
func applyProxy(c *Config) {
	netx.SetProxy(c.Proxy.EffectiveProxyURL())
}

// loadFile reads and normalizes a configuration file.
func loadFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, err
	}
	config.Context.Ensure()
	if config.ReactAgentMaxStep <= 0 {
		config.ReactAgentMaxStep = DefaultReactAgentMaxStep
	}

	// Ensure all built-in tools exist (for backwards compatibility)
	if config.BuiltinTools == nil {
		config.BuiltinTools = createDefaultBuiltinTools()
	} else {
		config.BuiltinTools = ensureAllBuiltinTools(config.BuiltinTools)
	}
	config.ACPAgents = ensureDefaultACPAgents(config.ACPAgents)
	config.A2AAgents = ensureA2AAgents(config.A2AAgents)
	config.Providers = ensureProviderPresets(config.Providers)
	config.Channels = ensureDefaultChannels(config.Channels)

	for i := range config.Providers {
		p := &config.Providers[i]
		if len(p.Models) == 0 && p.Model != "" {
			p.Models = []string{p.Model}
		}
		if p.Enabled && p.APIKey == "" && p.NeedsAPIKey() {
			p.Enabled = false
		}
		if p.Type == ProviderTypeCustom && p.APIType == "" {
			p.APIType = ProviderTypeOpenAI
		}
	}
	for i := range config.Agents {
		a := &config.Agents[i]
		if len(a.Providers) == 0 && a.Provider != "" {
			a.Providers = []string{a.Provider}
		}
		if len(a.Models) == 0 {
			for _, pn := range a.Providers {
				model := firstModel(config.Providers, pn)
				a.Models = append(a.Models, pn+"::"+model)
			}
		}
	}

	config.QuickPanel.Ensure()
	config.Context.Ensure()

	applyProxy(&config)

	return &config, nil
}

// firstModel returns the first model of the named provider.
func firstModel(providers []Provider, name string) string {
	for _, p := range providers {
		if p.Name == name {
			if ms := p.ModelsList(); len(ms) > 0 {
				return ms[0]
			}
			return ""
		}
	}
	return ""
}

// defaultACPAgents returns the ACP connections shipped by default, shown in
// the ACP settings page and disabled until the matching CLI is installed.
func defaultACPAgents() []ACPConnection {
	return []ACPConnection{
		{Name: "ClaudeCode", Command: "npx", Args: []string{"-y", "@zed-industries/claude-code-acp"}, Disabled: true},
		{Name: "CodexCLI", Command: "npx", Args: []string{"-y", "@agentclientprotocol/codex-acp"}, Disabled: true},
		{Name: "OpenCode", Command: "opencode", Args: []string{"acp"}, Disabled: true},
		{Name: "PiAgent", Command: "npx", Args: []string{"-y", "pi-acp"}, Disabled: true},
		{Name: "GeminiCLI", Command: "npx", Args: []string{"-y", "@google/gemini-cli", "--acp"}, Disabled: true},
	}
}

// ensureDefaultACPAgents adds the shipped ACP connections that are missing,
// migrating the legacy spaced name "Claude Code" to "ClaudeCode".
func ensureDefaultACPAgents(existing []ACPConnection) []ACPConnection {
	have := make(map[string]bool, len(existing))
	out := make([]ACPConnection, 0, len(existing))
	for _, a := range existing {
		key := a.Name
		if key == "Claude Code" {
			a.Name = "ClaudeCode"
			key = "ClaudeCode"
		}
		if have[key] {
			continue
		}
		have[key] = true
		out = append(out, a)
	}
	for _, d := range defaultACPAgents() {
		if !have[d.Name] {
			have[d.Name] = true
			out = append(out, d)
		}
	}
	return out
}

// ensureA2AAgents drops entries that cannot address an agent and keeps the
// first connection for each name, so a hand-edited config cannot produce two
// rows that resolve to the same "a2a:Name" reference.
func ensureA2AAgents(existing []A2AConnection) []A2AConnection {
	have := make(map[string]bool, len(existing))
	out := make([]A2AConnection, 0, len(existing))
	for _, a := range existing {
		a.Name = strings.TrimSpace(a.Name)
		a.URL = strings.TrimSpace(a.URL)
		if a.Name == "" || a.URL == "" || have[a.Name] {
			continue
		}
		have[a.Name] = true
		out = append(out, a)
	}
	return out
}

// DefaultChannelsForTest exposes the shipped presets to tests that check every
// platform has a driver.
func DefaultChannelsForTest() []Channel { return defaultChannels() }

// defaultChannels returns the shipped channel presets, all disabled until the
// user configures credentials. Each preset names the platform it speaks so the
// settings card can show the fields that platform needs.
func defaultChannels() []Channel {
	return []Channel{
		{ID: "feishu-default", Type: "feishu", Name: "飞书", Enabled: false},
		{ID: "wechat-default", Type: "wechat", Name: "微信", Enabled: false},
		{ID: "telegram-default", Type: "telegram", Name: "Telegram", Enabled: false},
		{ID: "dingtalk-default", Type: "dingtalk", Name: "钉钉", Enabled: false},
		{ID: "slack-default", Type: "slack", Name: "Slack", Enabled: false},
		{ID: "discord-default", Type: "discord", Name: "Discord", Enabled: false},
		{ID: "wecom-default", Type: "wecom", Name: "企业微信", Enabled: false},
	}
}

// ensureDefaultChannels adds the shipped channel presets that are missing.
func ensureDefaultChannels(existing []Channel) []Channel {
	have := make(map[string]bool, len(existing))
	for _, ch := range existing {
		have[ch.Type] = true
	}
	out := append([]Channel(nil), existing...)
	for _, d := range defaultChannels() {
		if !have[d.Type] {
			out = append(out, d)
		}
	}
	for i := range out {
		EnsureChannelTools(&out[i])
	}
	return out
}

func EnsureChannelTools(ch *Channel) {
	for _, t := range GetChannelToolTypes(ch.Type) {
		found := false
		for _, existing := range ch.Tools {
			if existing.Type == t {
				found = true
				break
			}
		}
		if !found {
			ch.Tools = append(ch.Tools, ChannelTool{Type: t, Config: map[string]string{}})
		}
	}
}

func GetChannelToolTypes(channelType string) []string {
	if strings.HasPrefix(channelType, "plugin:") {
		return []string{"plugin_send_message"}
	}
	switch channelType {
	case "feishu":
		return []string{"feishu_send_message", "feishu_send_card"}
	case "wechat":
		return []string{"wechat_send_message"}
	case "telegram":
		return []string{"telegram_send_message"}
	case "dingtalk":
		return []string{"dingtalk_send_message"}
	case "slack":
		return []string{"slack_send_message"}
	case "discord":
		return []string{"discord_send_message"}
	case "wecom":
		return []string{"wecom_send_message"}
	}
	return nil
}

func GetChannelToolDisplayName(toolType string) string {
	switch toolType {
	case "feishu_send_message":
		return "飞书发消息"
	case "feishu_send_card":
		return "飞书发卡片"
	case "wechat_send_message":
		return "微信发消息"
	case "telegram_send_message":
		return "Telegram 发消息"
	case "dingtalk_send_message":
		return "钉钉发消息"
	case "slack_send_message":
		return "Slack 发消息"
	case "discord_send_message":
		return "Discord 发消息"
	case "wecom_send_message":
		return "企业微信发消息"
	case "plugin_send_message":
		return "插件渠道发消息"
	}
	return toolType
}

func GetChannelToolDescription(toolType string) string {
	switch toolType {
	case "feishu_send_message":
		return "向当前飞书会话发送文本消息（自动使用消息来源会话）。需要渠道配置的飞书应用具有 im:message:send_as_bot 权限。"
	case "feishu_send_card":
		return "向当前飞书会话发送交互卡片（JSON 格式，自动使用消息来源会话）。需要渠道配置的飞书应用具有 im:message:send_as_bot 权限。"
	case "wechat_send_message":
		return "向当前微信用户发送文本消息（自动使用消息来源用户）。使用渠道配置的 iLink Bot 凭证。"
	case "telegram_send_message":
		return "向当前 Telegram 会话发送文本消息（自动使用消息来源会话）。使用渠道配置的 Bot Token。"
	case "dingtalk_send_message":
		return "向当前钉钉会话发送 Markdown 消息（自动使用消息来源会话的 sessionWebhook）。"
	case "slack_send_message":
		return "向当前 Slack 频道发送消息（自动使用消息来源频道）。需要 chat:write 权限。"
	case "discord_send_message":
		return "向当前 Discord 频道发送消息（自动使用消息来源频道）。"
	case "wecom_send_message":
		return "向当前企业微信会话发送 Markdown 消息（自动使用消息来源会话）。"
	case "plugin_send_message":
		return "向当前插件渠道会话发送文本消息（自动使用消息来源会话）。"
	}
	return toolType
}

func GetChannelToolConfigFields(toolType string) []string {
	switch toolType {
	case "feishu_send_message", "feishu_send_card":
		return []string{"default_chat_id"}
	case "wechat_send_message":
		return []string{"default_to_user"}
	case "telegram_send_message":
		return []string{"default_chat_id"}
	case "dingtalk_send_message":
		return []string{"default_chat_id"}
	case "slack_send_message":
		return []string{"default_chat_id"}
	case "discord_send_message":
		return []string{"default_chat_id"}
	case "wecom_send_message":
		return []string{"default_chat_id"}
	case "plugin_send_message":
		return []string{"default_chat_id"}
	}
	return nil
}

// Shipped commandline allow lists. The Unix list is the original default; the
// Windows list adds cmd.exe built-ins so the tool does more than report "not
// found" when no Git Bash/MSYS sh is installed.
const (
	defaultAllowedCommands        = "ls, pwd, cat, echo, grep, find, head, tail, wc"
	defaultAllowedCommandsWindows = "ls, pwd, cat, echo, grep, find, head, tail, wc, dir, type, more, findstr, where, tree, sort, whoami, hostname, ipconfig, tasklist, ver"
)

// defaultCommandlineAllowed is the allow list a new install starts with.
func defaultCommandlineAllowed() string {
	if runtime.GOOS == "windows" {
		return defaultAllowedCommandsWindows
	}
	return defaultAllowedCommands
}

// defaultBuiltinTool is the shipped state of one built-in tool: httprequest and
// commandline start enabled with sensible defaults, the rest disabled.
func defaultBuiltinTool(toolType string) BuiltinTool {
	t := BuiltinTool{Name: toolType, Type: toolType, Enabled: false, Config: map[string]string{}}
	switch toolType {
	case "httprequest":
		t.Enabled = true
		t.Config = map[string]string{"timeout": "30", "max_redirects": "5"}
	case "commandline":
		t.Enabled = true
		t.Config = map[string]string{"allowed_commands": defaultCommandlineAllowed()}
	case "filesystem":
		t.Enabled = true
	case "webview":
		t.Enabled = true
		t.Config = map[string]string{"allow_remote": "true"}
	case "knowledge_search":
		t.Enabled = true
		t.Config = map[string]string{"top_k": "5"}
	case "memory":
		t.Enabled = true
		t.Config = map[string]string{"top_k": "5"}
	case "subagent":
		t.Enabled = true
	case "update_plan":
		// On by default: a plan the agent cannot record is a plan it never
		// shows the user.
		t.Enabled = true
	case "ask_question":
		t.Enabled = true
	case "a2ui":
		// On by default: it lets an ordinary built-in agent answer with a
		// form or card instead of a wall of text, and executes no code.
		t.Enabled = true
	}
	return t
}

// createDefaultBuiltinTools creates the default list of built-in tools
func createDefaultBuiltinTools() []BuiltinTool {
	tools := GetAvailableBuiltinTools()
	builtinTools := make([]BuiltinTool, len(tools))
	for i, toolType := range tools {
		builtinTools[i] = defaultBuiltinTool(toolType)
	}
	return builtinTools
}

// ensureAllBuiltinTools ensures all available tools are in the list
func ensureAllBuiltinTools(existing []BuiltinTool) []BuiltinTool {
	availableTools := GetAvailableBuiltinTools()
	existingMap := make(map[string]BuiltinTool)

	// Create map of existing tools
	for _, tool := range existing {
		existingMap[tool.Type] = tool
	}

	// Build new list ensuring all tools are present
	result := make([]BuiltinTool, 0, len(availableTools))
	for _, toolType := range availableTools {
		if tool, exists := existingMap[toolType]; exists {
			result = append(result, migrateBuiltinTool(tool))
		} else {
			result = append(result, defaultBuiltinTool(toolType))
		}
	}

	return result
}

// migrateBuiltinTool upgrades a persisted tool to the current platform's
// shipped defaults. Only the untouched shipped value is rewritten, so a user's
// own allow list is never replaced.
func migrateBuiltinTool(tool BuiltinTool) BuiltinTool {
	if tool.Type != "commandline" || runtime.GOOS != "windows" {
		return tool
	}
	if strings.TrimSpace(tool.Config["allowed_commands"]) != defaultAllowedCommands {
		return tool
	}
	cfg := make(map[string]string, len(tool.Config))
	for k, v := range tool.Config {
		cfg[k] = v
	}
	cfg["allowed_commands"] = defaultAllowedCommandsWindows
	tool.Config = cfg
	return tool
}

// SaveConfig saves the configuration to the default location
func SaveConfig(config *Config) error {
	configPath, err := configFile()
	if err != nil {
		return err
	}
	return writeConfig(configPath, config)
}

// writeConfig marshals and writes a configuration to path, creating its dir.
// Plugin-contributed entries are stripped first: they are rebuilt from the
// plugin directory on every start and must never be persisted.
func writeConfig(path string, config *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	clean := *config
	clean.Providers = dropPluginEntries(config.Providers, func(p Provider) string { return p.Source })
	clean.MCPServers = dropPluginEntries(config.MCPServers, func(s MCPServer) string { return s.Source })
	clean.BuiltinTools = dropPluginEntries(config.BuiltinTools, func(t BuiltinTool) string { return t.Source })
	clean.Agents = dropPluginEntries(config.Agents, func(a AgentDef) string { return a.Source })
	clean.ACPAgents = dropPluginEntries(config.ACPAgents, func(a ACPConnection) string { return a.Source })
	clean.A2AAgents = dropPluginEntries(config.A2AAgents, func(a A2AConnection) string { return a.Source })
	applyProxy(&clean)
	data, err := yaml.Marshal(&clean)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// dropPluginEntries removes the entries a plugin contributed.
func dropPluginEntries[T any](items []T, source func(T) string) []T {
	out := make([]T, 0, len(items))
	for _, it := range items {
		if source(it) == "" {
			out = append(out, it)
		}
	}
	return out
}
