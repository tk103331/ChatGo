package models

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ToolCall represents a tool invocation
type ToolCall struct {
	ID         string                 `json:"id"`               // Unique identifier for this tool call
	Name       string                 `json:"name"`             // Tool name
	Arguments  string                 `json:"arguments"`        // Tool arguments as JSON string
	Result     string                 `json:"result"`           // Tool execution result
	Error      string                 `json:"error,omitempty"`  // Error message if tool call failed
	Status     string                 `json:"status,omitempty"` // Runner status: in_progress, completed, failed
	DurationMs int64                  `json:"duration_ms,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"` // Additional metadata
}

// Segment is one ordered piece of an assistant turn: a thinking block, a text
// block or a tool call. Rendering them in order keeps a multi-step ReAct run as
// thinking, tool, text, thinking, tool, ... instead of merging every block.
type Segment struct {
	Kind     string    `json:"kind"` // "reasoning", "text" or "tool"
	Text     string    `json:"text,omitempty"`
	ToolCall *ToolCall `json:"tool_call,omitempty"`
	// At is when this segment began, which dates a thinking block and times
	// it against the segment that follows. Zero on segments written before
	// the field existed.
	At time.Time `json:"at,omitempty"`
}

// Author kinds. A message's AuthorKind says what produced it, which a group
// conversation needs in order to tell a human apart from an assistant when
// several assistants share one conversation.
const (
	AuthorKindHuman  = "human"
	AuthorKindAgent  = "agent"
	AuthorKindSystem = "system"
)

// AuthorHuman is the AuthorID of the person using the app. Agents are
// identified by the conversation's own agent reference ("agent:Name",
// "acp:Name", "app:Name"), so the two namespaces never collide.
const AuthorHuman = "human"

// Message source kinds. Nil/empty means ordinary desktop UI input and renders
// without a special indicator.
const (
	SourceSelection = "selection" // System text selection / service / clipboard capture
	SourceQuick     = "quick"     // Quick panel / CLI / chatgo:// URL
	SourceChannel   = "channel"   // IM channel (Feishu, DingTalk, WeCom, WeChat, Telegram, Discord, Slack)
	SourceWeb       = "web"       // Local WebUI browser
	SourceMobile    = "mobile"    // Mobile companion app
	SourceMCP       = "mcp"       // External MCP server endpoint
	SourceA2A       = "a2a"       // External A2A server endpoint
	SourceAGUI      = "agui"      // External AG-UI server endpoint
	SourceAutoTask  = "autotask"  // Scheduled / plugin-triggered / manual auto task
	SourceBoard     = "board"     // Task board card start
	SourceSubagent  = "subagent"  // Parent-dispatched subagent task
)

// MessageSource records where a user message originated when it did not come
// from the desktop chat composer.
type MessageSource struct {
	Kind   string `json:"kind,omitempty"`
	Label  string `json:"label,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Message represents a single message in a conversation
type Message struct {
	ID        string     `json:"id"`
	Role      string     `json:"role"` // user, assistant, system
	Content   string     `json:"content"`
	Reasoning string     `json:"reasoning,omitempty"` // Model thinking process, rendered separately
	Segments  []Segment  `json:"segments,omitempty"`  // Ordered blocks for multi-step replies
	Timestamp time.Time  `json:"timestamp"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"` // Tool calls made by this message
	// Keep interruption details separate from a partial answer so copying,
	// quoting and continuing the conversation use the original text.
	Stopped    bool   `json:"stopped,omitempty"`
	ReplyError string `json:"reply_error,omitempty"`
	// Streaming marks a reply that is still being generated. It is persisted
	// with partial content so a crash can be recovered on startup.
	Streaming bool `json:"streaming,omitempty"`
	// SnapshotID is the workspace snapshot taken before this reply ran, used
	// to roll files back even outside git repositories.
	SnapshotID string `json:"snapshot_id,omitempty"`

	// A2UI holds the A2UI 1.0 envelopes a remote agent sent for this reply.
	// The UI replays them into its renderer and keeps updating the surface
	// while the turn streams, so a stored reply redraws the same form.
	A2UI []json.RawMessage `json:"a2ui,omitempty"`

	// AuthorID identifies who wrote this message: AuthorHuman for the person,
	// or an agent reference ("agent:Name", "acp:Name", "app:Name") for an
	// assistant. Role alone cannot carry this, because a group conversation
	// has several assistants and they all write with Role "assistant".
	//
	// Empty on messages written before authorship existed. Read it through
	// Author(), which falls back to Role so an old conversation keeps
	// rendering and keeps replaying exactly as it did.
	AuthorID string `json:"author_id,omitempty"`
	// AuthorName is the display name, shown on the bubble and prefixed onto
	// the content when a group conversation is sent to a model.
	AuthorName string `json:"author_name,omitempty"`
	// AuthorKind is one of the AuthorKind constants.
	AuthorKind string `json:"author_kind,omitempty"`

	// Seq orders messages within a conversation, monotonically and without
	// reuse. A group conversation needs a stable "which message is newer"
	// that survives edits and regeneration, which an index into Messages
	// cannot give: regenerating truncates the slice and reuses indices.
	//
	// Zero on messages written before sequencing existed. Conversation.NextSeq
	// is likewise zero there, so AssignSeq starts numbering from 1 on the
	// first new message and old messages simply sort before every new one.
	Seq int `json:"seq,omitempty"`

	// QuoteID is the message this one replies to, empty for a message that
	// quotes nothing. A group conversation interleaves several threads, so
	// a reply needs to name what it answers rather than rely on adjacency.
	QuoteID string `json:"quote_id,omitempty"`

	// ParentID links a message to the message before it on its branch.
	// VersionGroup groups alternate versions of the same logical message
	// (edit / regenerate) so the user can switch between them.
	ParentID     string `json:"parent_id,omitempty"`
	VersionGroup string `json:"version_group,omitempty"`
	// OptimisticID is the client-side send identity; it survives the swap
	// from the optimistic bubble to the persisted row.
	OptimisticID string `json:"optimistic_id,omitempty"`

	// Source identifies where a user message originated (system text selection
	// app, IM channel, Web/Mobile client, protocol endpoint, etc.). Nil for
	// ordinary desktop UI input, which renders without a badge.
	Source *MessageSource `json:"source,omitempty"`
}

// SourceLabel returns the user-facing source label, or empty when no special
// indicator should be shown.
func (m Message) SourceLabel() string {
	if m.Source == nil {
		return ""
	}
	return strings.TrimSpace(m.Source.Label)
}

// SendKey is the stable UI identity of a message: the optimistic send ID
// when present, otherwise the message ID.
func (m Message) SendKey() string {
	if m.OptimisticID != "" {
		return m.OptimisticID
	}
	return m.ID
}

// Author reports who wrote the message, falling back to Role for a message
// stored before authorship was recorded. A legacy assistant message returns
// an empty id: which agent wrote it was never recorded per-message, because
// the conversation held exactly one agent at the time.
func (m Message) Author() (id, kind string) {
	if m.AuthorID != "" {
		kind = m.AuthorKind
		if kind == "" {
			kind = legacyKindOf(m.Role)
		}
		return m.AuthorID, kind
	}
	return legacyAuthorOf(m.Role)
}

// IsHuman reports a message written by the person, by authorship when it is
// recorded and by Role otherwise.
func (m Message) IsHuman() bool {
	_, kind := m.Author()
	return kind == AuthorKindHuman
}

func legacyAuthorOf(role string) (id, kind string) {
	switch role {
	case "user":
		return AuthorHuman, AuthorKindHuman
	case "system":
		return "", AuthorKindSystem
	default:
		return "", AuthorKindAgent
	}
}

func legacyKindOf(role string) string {
	_, kind := legacyAuthorOf(role)
	return kind
}

// Turn is one request/reply round of a conversation: the user's input and the
// assistant's reply, plus the model and token usage that produced it. A Turn
// is the unit that owns model choice and usage, so a session may switch models
// between turns without losing how earlier turns were generated.
type Turn struct {
	ID         string    `json:"id"`
	UserMsgID  string    `json:"user_message_id"`
	ReplyMsgID string    `json:"reply_message_id"`
	User       string    `json:"user,omitempty"`
	Assistant  string    `json:"assistant,omitempty"`
	Provider   string    `json:"provider,omitempty"`
	Model      string    `json:"model,omitempty"`
	Input      int       `json:"input_tokens,omitempty"`
	Output     int       `json:"output_tokens,omitempty"`
	Total      int       `json:"total_tokens,omitempty"`
	Cached     int       `json:"cached_input_tokens,omitempty"`
	Reasoning  int       `json:"reasoning_tokens,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	EndedAt    time.Time `json:"ended_at,omitempty"`
}

// Conversation represents a chat conversation
type Conversation struct {
	ID        string            `json:"id"`
	Title     string            `json:"title"`
	Messages  []Message         `json:"messages"`
	Turns     []Turn            `json:"turns,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	Provider  string            `json:"provider"`
	Model     string            `json:"model"`
	Workspace string            `json:"workspace,omitempty"`
	Agent     string            `json:"agent,omitempty"`
	ACPMode   string            `json:"acp_mode,omitempty"`
	ACPConfig map[string]string `json:"acp_config,omitempty"`
	// A2ATaskID and A2AContextID continue a remote Agent2Agent task across
	// turns. The task is cleared when it reaches a terminal state; the
	// context stays so a new task still shares the agent's conversation.
	A2ATaskID    string `json:"a2a_task_id,omitempty"`
	A2AContextID string `json:"a2a_context_id,omitempty"`
	// A2ASessions keeps one continuation per remote agent, for conversations
	// where several A2A agents speak in turn, such as a room. A one-to-one
	// conversation uses A2ATaskID/A2AContextID above.
	A2ASessions map[string]A2ASession `json:"a2a_sessions,omitempty"`
	// AGUIThreadID continues an AG-UI thread across turns.
	AGUIThreadID string `json:"agui_thread_id,omitempty"`
	// Plan is the agent's current execution plan. An ACP agent replaces it
	// whole on every update; a conversation that never planned leaves it nil.
	Plan   []PlanEntry `json:"plan,omitempty"`
	Skills []string    `json:"skills,omitempty"`
	// Tools overrides the tools a session runs with ("builtin:name" or
	// "mcp:name"). ToolsSet distinguishes "use the agent's or global list"
	// from "run with no tools at all"; the browser lets a session choose.
	Tools    []string `json:"tools,omitempty"`
	ToolsSet bool     `json:"tools_set,omitempty"`
	TaskID   string   `json:"task_id,omitempty"`
	// TaskStatus is the last auto-task run's outcome on this conversation:
	// "success" or "failed", empty for a conversation without a run.
	TaskStatus string `json:"task_status,omitempty"`

	// NextSeq is the sequence number AssignSeq hands to the next message.
	// Zero on a conversation stored before sequencing existed, which makes
	// numbering start at 1 and sorts every legacy message before every new
	// one.
	NextSeq int `json:"next_seq,omitempty"`

	// ContextSummary is a compacted summary of messages up to
	// ContextSummaryThrough (the message's Seq). Projection replaces those
	// messages with this summary when ContextSummaryLastID still exists.
	ContextSummary          string `json:"context_summary,omitempty"`
	ContextSummaryThrough   int    `json:"context_summary_through,omitempty"`
	ContextSummaryLastID    string `json:"context_summary_last_id,omitempty"`
	ContextSummaryUpdatedAt int64  `json:"context_summary_updated_at,omitempty"`
	// ContextSummaryArchive keeps the previous summaries replaced by later
	// compactions, newest last (bounded).
	ContextSummaryArchive []SummaryArchiveEntry `json:"context_summary_archive,omitempty"`
	// ActiveWork is the persisted "what am I doing now / next step" block
	// that must survive every compaction.
	ActiveWork string `json:"active_work,omitempty"`

	// RoomID names the group room this conversation belongs to, empty for a
	// one-to-one conversation. A room conversation is listed on the room's
	// own page, never in the chat session list, the same way a scheduled
	// task's conversation is kept out of it by TaskID.
	RoomID string `json:"room_id,omitempty"`
	// ParentID links a subagent's child conversation to the conversation
	// that spawned it. Empty for top-level conversations.
	ParentID string `json:"parent_id,omitempty"`
	// SubagentStatus tracks an async subagent child's lifecycle:
	// starting | working | needs_you | done | error | stopped.
	SubagentStatus string `json:"subagent_status,omitempty"`
	// SubagentReply keeps the child's latest clipped final answer for
	// status/wait responses.
	SubagentReply string `json:"subagent_reply,omitempty"`
	// CardID links a conversation started from the task board to its card.
	CardID string `json:"card_id,omitempty"`
	// Pinned keeps the conversation at the top of its workspace group;
	// Archived hides it from the main list until archived chats are shown;
	// Folder optionally groups it under a user-defined folder name.
	Pinned   bool   `json:"pinned,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	Folder   string `json:"folder,omitempty"`
	// StashedMessages and StashedTurns hold the inactive versions/branches of
	// a conversation. Messages stays the active path so every existing reader
	// keeps working unchanged.
	StashedMessages []Message `json:"stashed_messages,omitempty"`
	StashedTurns    []Turn    `json:"stashed_turns,omitempty"`
}

// A2ASession is one remote agent's continuation state in a shared
// conversation.
type A2ASession struct {
	TaskID    string `json:"task_id,omitempty"`
	ContextID string `json:"context_id,omitempty"`
}

// A2ASessionFor returns an agent's stored continuation, if any.
func (c *Conversation) A2ASessionFor(agent string) A2ASession {
	if c == nil || c.A2ASessions == nil {
		return A2ASession{}
	}
	return c.A2ASessions[agent]
}

// SetA2ASession stores or clears an agent's continuation. An empty session is
// removed so the map only holds agents with a task or context.
func (c *Conversation) SetA2ASession(agent string, s A2ASession) {
	if c == nil {
		return
	}
	if s.TaskID == "" && s.ContextID == "" {
		delete(c.A2ASessions, agent)
		if len(c.A2ASessions) == 0 {
			c.A2ASessions = nil
		}
		return
	}
	if c.A2ASessions == nil {
		c.A2ASessions = map[string]A2ASession{}
	}
	c.A2ASessions[agent] = s
}

// IsRoom reports a conversation that belongs to a group room.
func (c *Conversation) IsRoom() bool { return c.RoomID != "" }

// AssignSeq stamps a message with the conversation's next sequence number.
// Numbers are never reused, so truncating Messages for a regeneration cannot
// make a new message compare as older than one it replaced.
func (c *Conversation) AssignSeq(m *Message) {
	if c.NextSeq < 1 {
		c.NextSeq = 1
	}
	m.Seq = c.NextSeq
	c.NextSeq++
}

// NewHumanMessage builds a sequenced message authored by the person.
func (c *Conversation) NewHumanMessage(id, content string, at time.Time) Message {
	m := Message{
		ID: id, Role: "user", Content: content, Timestamp: at,
		AuthorID: AuthorHuman, AuthorKind: AuthorKindHuman,
	}
	c.AssignSeq(&m)
	return m
}

// NewAgentMessage builds a sequenced, empty reply attributed to agentID, the
// conversation-agent reference ("agent:Name", "acp:Name", "app:Name", or ""
// for the built-in chat). name is the display name shown on the bubble.
func (c *Conversation) NewAgentMessage(id, agentID, name string, at time.Time) Message {
	m := Message{
		ID: id, Role: "assistant", Timestamp: at,
		AuthorID: agentID, AuthorName: name, AuthorKind: AuthorKindAgent,
	}
	c.AssignSeq(&m)
	return m
}

// SummaryArchiveEntry is one archived compaction summary.
type SummaryArchiveEntry struct {
	Summary   string `json:"summary"`
	Through   int    `json:"through,omitempty"`
	LastID    string `json:"last_id,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

// PlanEntry is one task in an agent's execution plan, as ACP defines it.
// The agent sends the whole list on every update, so the client replaces the
// plan rather than merging into it.
type PlanEntry struct {
	Content  string `json:"content"`
	Priority string `json:"priority,omitempty"`
	Status   string `json:"status"`
}

// Plan entry statuses.
const (
	PlanPending    = "pending"
	PlanInProgress = "in_progress"
	PlanCompleted  = "completed"
)

// ConversationManager manages conversation storage
type ConversationManager struct {
	dataDir string
}

// NewConversationManager creates a new conversation manager
func NewConversationManager() (*ConversationManager, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	chatgoDir := filepath.Join(homeDir, ".chatgo", "conversations")
	if err := os.MkdirAll(chatgoDir, 0755); err != nil {
		return nil, err
	}

	return &ConversationManager{dataDir: chatgoDir}, nil
}

// NewConversationManagerAt creates a conversation manager rooted at dir, for
// callers that supply their own storage location (tests, alternate profiles).
func NewConversationManagerAt(dir string) (*ConversationManager, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	return &ConversationManager{dataDir: dir}, nil
}

// ListConversations returns all conversations
func (cm *ConversationManager) ListConversations() ([]Conversation, error) {
	entries, err := os.ReadDir(cm.dataDir)
	if err != nil {
		return nil, err
	}

	var conversations []Conversation
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		data, err := os.ReadFile(filepath.Join(cm.dataDir, entry.Name()))
		if err != nil {
			continue
		}

		var conv Conversation
		if err := json.Unmarshal(data, &conv); err != nil {
			continue
		}

		conversations = append(conversations, conv)
	}

	return conversations, nil
}

// LoadConversation loads a conversation by ID
func (cm *ConversationManager) LoadConversation(id string) (*Conversation, error) {
	data, err := os.ReadFile(filepath.Join(cm.dataDir, id+".json"))
	if err != nil {
		return nil, err
	}

	var conv Conversation
	if err := json.Unmarshal(data, &conv); err != nil {
		return nil, err
	}

	return &conv, nil
}

// SaveConversation saves a conversation atomically: the JSON is written to a
// temp file in the same directory and renamed over the target, so a crash
// mid-write cannot leave a truncated conversation file.
func (cm *ConversationManager) SaveConversation(conv *Conversation) error {
	conv.UpdatedAt = time.Now()

	data, err := json.MarshalIndent(conv, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(cm.dataDir, conv.ID+".json")
	tmp, err := os.CreateTemp(cm.dataDir, "."+conv.ID+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		return err
	}
	return os.Rename(tmpName, target)
}

// RecoverInterrupted fixes conversations left mid-stream by a crash or quit:
// every reply marked Streaming is marked stopped (partial content is kept,
// and an empty reply gets a clear error so the user can retry), and its turn
// gets an end time. It is safe to call on every startup.
func (cm *ConversationManager) RecoverInterrupted() error {
	all, err := cm.ListConversations()
	if err != nil {
		return err
	}
	for i := range all {
		conv := &all[i]
		changed := false
		var interruptedIDs = map[string]bool{}
		for j := range conv.Messages {
			m := &conv.Messages[j]
			if !m.Streaming {
				continue
			}
			m.Streaming = false
			m.Stopped = true
			if strings.TrimSpace(m.Content) == "" && strings.TrimSpace(m.ReplyError) == "" {
				m.ReplyError = "应用在生成过程中退出，本次回复已中断，可点击重试"
			}
			interruptedIDs[m.ID] = true
			changed = true
		}
		for j := range conv.Turns {
			t := &conv.Turns[j]
			if interruptedIDs[t.ReplyMsgID] && t.EndedAt.IsZero() {
				t.EndedAt = time.Now()
				if t.Assistant == "" {
					for k := range conv.Messages {
						if conv.Messages[k].ID == t.ReplyMsgID {
							t.Assistant = conv.Messages[k].Content
							break
						}
					}
				}
			}
		}
		if changed {
			if err := cm.SaveConversation(conv); err != nil {
				return err
			}
		}
	}
	return nil
}

// DeleteConversation deletes a conversation
func (cm *ConversationManager) DeleteConversation(id string) error {
	return os.Remove(filepath.Join(cm.dataDir, id+".json"))
}

// CreateConversation creates a new conversation
func (cm *ConversationManager) CreateConversation(title, provider, model string) (*Conversation, error) {
	conv := &Conversation{
		ID:        generateID(),
		Title:     title,
		Messages:  []Message{},
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Provider:  provider,
		Model:     model,
	}

	if err := cm.SaveConversation(conv); err != nil {
		return nil, err
	}

	return conv, nil
}

func generateID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return time.Now().Format("20060102150405.000000000")
	}
	return time.Now().Format("20060102150405") + "-" + hex.EncodeToString(b[:])
}
