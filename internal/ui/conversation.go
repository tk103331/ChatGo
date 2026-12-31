package ui

import (
	"chatgo/internal/capture"
	"chatgo/internal/config"
	"chatgo/internal/llm"
	"chatgo/internal/snapshot"
	"chatgo/pkg/models"
	"context"
	"encoding/json"
	"strings"
	"time"
)

func (cw *ChatWindow) workspaces() []string {
	seen := map[string]bool{}
	var out []string
	add := func(w string) {
		if w != "" && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	add(cw.workspace)
	for _, w := range cw.cfg.Workspaces {
		add(w)
	}
	for _, conv := range cw.convs {
		add(conv.Workspace)
	}
	return out
}

// addWorkspace registers dir as a known workspace without switching to it.
// Switching the working directory is pointAtWorkspace's job, so the center
// tabs and every git surface move together.
func (cw *ChatWindow) addWorkspace(dir string) {
	if dir == "" || containsStr(cw.cfg.Workspaces, dir) {
		return
	}
	cw.cfg.Workspaces = append(cw.cfg.Workspaces, dir)
	_ = config.SaveConfig(cw.cfg)
}

func (cw *ChatWindow) removeWorkspace(dir string) {
	for i, w := range cw.cfg.Workspaces {
		if w == dir {
			cw.cfg.Workspaces = append(cw.cfg.Workspaces[:i], cw.cfg.Workspaces[i+1:]...)
			_ = config.SaveConfig(cw.cfg)
			return
		}
	}
}

// newConversation creates a conversation in the current workspace.

func (cw *ChatWindow) newConversation() {
	cw.newConversationIn(cw.workspace, "")
}

// newConversationIn creates a conversation in ws, run by the chosen agent.

func (cw *ChatWindow) newConversationIn(ws, agent string) bool {
	return cw.newConversationWithModel(ws, agent, "")
}

func (cw *ChatWindow) newConversationWithModel(ws, agent, ref string) bool {
	if aw := cw.agentWorkspace(agent); ws != "" && aw != "" {
		ws = aw
	}
	name, model := cw.defaultTarget()
	if ref != "" {
		provider, selected := splitModelRef(ref)
		if provider != "" {
			name = provider
		}
		model = selected
	}
	conv, err := cw.convManager.CreateConversation(defaultTitle, name, model)
	if err != nil {
		cw.toastErrorDetail("创建会话失败", err.Error())
		return false
	}
	conv.Workspace = ws
	conv.Agent = agent
	_ = cw.convManager.SaveConversation(conv)
	from := cw.draftOwner()
	cw.cur = conv
	cw.switchDraft(from, conv.ID)
	cw.provider = name
	cw.pointAtWorkspace(ws)
	cw.mode = modeChat
	cw.focusConvTab(conv)
	cw.scrollChatToEnd()
	cw.applyConversationAgent(conv)
	if ref != "" {
		cw.applyModel(name, model)
	}
	cw.reloadConvs()
	cw.emit("conversation.created", map[string]any{
		"conversationId": conv.ID, "agent": conv.Agent, "workspace": conv.Workspace,
	})
	return true
}

// The on-disk placeholder does not contain chunks received since sending.
func (cw *ChatWindow) loadChatConversation(id string) (*models.Conversation, error) {
	if live := cw.liveConversation(id); live != nil {
		return live, nil
	}
	return cw.convManager.LoadConversation(id)
}

// selectConversation opens the conversation in its working tree's tab group.
func (cw *ChatWindow) selectConversation(id string) {
	conv, err := cw.loadChatConversation(id)
	if err != nil {
		return
	}
	cw.openConversation(conv)
}

// openConversation shows conv in its working tree's tab group, adding its
// chat tab next to the sessions already open in that tree.
func (cw *ChatWindow) openConversation(conv *models.Conversation) {
	from := ""
	if cw.cur != nil {
		from = cw.cur.ID
	}
	cw.cur = conv
	cw.mode = modeChat
	cw.switchDraft(from, conv.ID)
	cw.pointAtWorkspace(conv.Workspace)
	cw.applyConversationAgent(conv)
	cw.applyConversationModel(conv)
	// A new list follows its end automatically. Reopening an existing tab
	// should preserve the previous search result or reading position.
	cw.focusConvTab(conv)
	// Refreshing the summary when a conversation is opened keeps its row
	// current with commits and checkouts made since the list was drawn.
	cw.bumpConvGit(conv.Workspace)
}

// applyConversationModel restores the model the conversation last used, so
// continuing it keeps that model instead of the global default.
func (cw *ChatWindow) applyConversationModel(conv *models.Conversation) {
	if isRemoteAgentRef(conv.Agent) {
		return
	}
	for i := len(conv.Turns) - 1; i >= 0; i-- {
		if t := conv.Turns[i]; t.Model != "" || t.Provider != "" {
			cw.applyModel(t.Provider, t.Model)
			return
		}
	}
}

// switchDraft moves the composer's text from one conversation to another:
// the outgoing conversation keeps its half-written message, and the incoming
// one brings back whatever it had the last time it was open.
func (cw *ChatWindow) switchDraft(from, to string) {
	if from == to {
		return
	}
	if from != "" {
		if cw.drafts == nil {
			cw.drafts = map[string]string{}
		}
		cw.drafts[from] = cw.draft
	}
	if to == "" {
		cw.draft = ""
		cw.flushDrafts()
		return
	}
	cw.draft = cw.drafts[to]
	cw.flushDrafts()
}

// sendDraft appends the draft as a user turn and streams the assistant reply.

func (cw *ChatWindow) sendDraft() {
	cw.sendTurnWithSource(cw.draft, true, nil)
}

func (cw *ChatWindow) sendDraftWithSource(src *models.MessageSource) {
	cw.sendTurnWithSource(cw.draft, true, src)
}

// Renderer actions send their own text and leave the pending draft alone.
func (cw *ChatWindow) sendTurn(text string, fromComposer bool) {
	cw.sendTurnWithSource(text, fromComposer, nil)
}

func (cw *ChatWindow) sendTurnWithSource(text string, fromComposer bool, src *models.MessageSource) {
	// One conversation answers one turn at a time: while a reply streams,
	// the composer keeps editing but Enter starts nothing.
	if cw.streamingCur() {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	// Plugin context references are expanded before the turn is stored, so the
	// model sees the referenced body and the saved message stays reproducible.
	text = cw.expandPluginContext(text)
	if cw.cur == nil {
		cw.newConversation()
	}
	if cw.cur == nil {
		return
	}
	conv := cw.cur
	if fromComposer && text == "/compact" && !isRemoteAgentRef(conv.Agent) {
		cw.draft = ""
		cw.flushDrafts()
		cw.compactConversationNow()
		return
	}
	if !cw.retainLocalRun(conv.ID) {
		return
	}
	if fromComposer {
		if q, ok := cw.draftQuote(); ok {
			// Append after expanding mentions so quoted @names stay literal.
			text += "\n\n" + capture.Quote(q.text, 0)
			delete(cw.draftQuotes, conv.ID)
		}
		cw.draft = ""
		cw.flushDrafts()
	}
	cw.closeDonePlan(conv)
	now := time.Now()
	user := conv.NewHumanMessage(cw.newID(), text, now)
	user.Source = src
	conv.Messages = append(conv.Messages, user)
	conv.UpdatedAt = now
	idx := len(conv.Messages)
	reply := conv.NewAgentMessage(cw.newID(), conv.Agent, authorNameOf(conv.Agent), now)
	reply.ParentID = user.ID
	cw.refreshActiveWork(conv, text)
	conv.Messages = append(conv.Messages, reply)
	cw.appendTurn(conv, user, reply)
	turn := conv.Turns[len(conv.Turns)-1]
	cw.emit("message.received", map[string]any{
		"conversationId": conv.ID, "agent": conv.Agent, "text": shorten(text, 4000),
	})
	cw.emit("turn.started", map[string]any{
		"conversationId": conv.ID, "turnId": turn.ID, "provider": turn.Provider, "model": turn.Model,
	})
	if isRemoteAgentRef(conv.Agent) && conv.Title == defaultTitle {
		conv.Title = titleFromText(text)
	}
	cw.streamFrom(conv, idx)
}

// New turns, edited prompts and retries use the same runtime and tools.
func (cw *ChatWindow) streamFrom(conv *models.Conversation, idx int) {
	replyID := conv.Messages[idx].ID
	conv.Messages[idx].Streaming = true
	// Take a workspace snapshot before the turn touches any files, so the
	// reply can be rolled back even without git.
	if conv.Workspace != "" {
		if st, err := snapshot.Open(conv.Workspace, ""); err == nil {
			if ss, err := st.Create(replyID, replyID); err == nil {
				conv.Messages[idx].SnapshotID = ss.ID
				_ = st.Prune(100)
			}
		}
	}
	_ = cw.convManager.SaveConversation(conv)
	cw.scrollChatToEnd()
	ctx, cancel := context.WithCancel(context.Background())
	cw.beginReply(conv, idx, cancel)
	cw.invalidate()
	if isRemoteAgentRef(conv.Agent) {
		cw.reloadConvs()
		text := lastUserText(conv, idx)
		kind, name, _ := strings.Cut(conv.Agent, ":")
		switch kind {
		case "acp":
			cw.acpChatStart(ctx, conv, name, replyID, text)
		case "a2a":
			go cw.runA2AChat(ctx, conv, name, replyID, text)
		case "agui":
			go cw.runAGUIChat(ctx, conv, name, replyID, text)
		}
		return
	}
	msgs := cw.chatMessages(conv, idx)
	ctx = llm.WithToolResultHook(ctx, cw.toolResultHook())
	cw.runStream(ctx, conv, replyID, idx, msgs)
}

// applyConversationAgent restores the client state for a conversation's agent.

func (cw *ChatWindow) applyConversationAgent(conv *models.Conversation) {
	cw.currentAgent = ""
	cw.currentApp = ""
	cw.systemPrompt = ""
	switch {
	case strings.HasPrefix(conv.Agent, "agent:"):
		cw.currentAgent = strings.TrimPrefix(conv.Agent, "agent:")
		// Restoring, not choosing: the conversation's own workspace stands.
		cw.restoreAgent(cw.currentAgent)
	case strings.HasPrefix(conv.Agent, "app:"):
		cw.applyApp(strings.TrimPrefix(conv.Agent, "app:"))
	case strings.HasPrefix(conv.Agent, "acp:"):
		cw.llmClient, cw.reactClient = nil, nil
		cw.acpWarmup(conv)
	case strings.HasPrefix(conv.Agent, "a2a:"), strings.HasPrefix(conv.Agent, "agui:"):
		cw.llmClient, cw.reactClient = nil, nil
	default:
		cw.restoreAgent("")
	}
}

// startAppSession loads or creates the app's own conversation and makes it
// current, so the right pane chats against the app.

func (cw *ChatWindow) startAppSession(id string) {
	cw.ensureAppState()
	if convID := cw.appConv[id]; convID != "" {
		if conv, err := cw.loadChatConversation(convID); err == nil {
			from := ""
			if cw.cur != nil {
				from = cw.cur.ID
			}
			cw.cur = conv
			cw.mode = modeChat
			cw.switchDraft(from, conv.ID)
			cw.applyApp(id)
			cw.scrollChatToEnd()
			return
		}
	}
	cw.newAppConversation(id)
}

// newAppConversation creates a fresh conversation bound to an app.

func (cw *ChatWindow) newAppConversation(id string) {
	a, ok := appByID(id)
	if !ok {
		return
	}
	name, model := cw.defaultTarget()
	conv, err := cw.convManager.CreateConversation(a.Title, name, model)
	if err != nil {
		cw.toastErrorDetail("创建应用会话失败", err.Error())
		return
	}
	conv.Agent = "app:" + id
	if cw.workspace != "" {
		conv.Workspace = cw.workspace
	}
	_ = cw.convManager.SaveConversation(conv)
	cw.appConv[id] = conv.ID
	from := cw.draftOwner()
	cw.cur = conv
	cw.switchDraft(from, conv.ID)
	cw.mode = modeChat
	cw.applyApp(id)
	cw.scrollChatToEnd()
}

// applyApp switches the client to an app's session: its system prompt and its
// own tool set, with no builtin or MCP tools.

func (cw *ChatWindow) applyApp(id string) {
	if _, ok := appByID(id); !ok {
		cw.applyAgent("")
		return
	}
	cw.currentAgent = ""
	cw.currentApp = id
	cw.agentMode = true
	cw.systemPrompt = cw.appSystemPrompt(id)
	cw.setupProvider(cw.provider)
}

// runStream drives one assistant reply, updating state on the main thread.

func (cw *ChatWindow) runStream(ctx context.Context, conv *models.Conversation, replyID string, upto int, msgs []llm.ChatMessage) {
	ctx = withA2UISink(ctx, func(raws []json.RawMessage) {
		cw.postMain(func() {
			if m := cw.activeReply(replyID); m != nil {
				m.A2UI = append(m.A2UI, raws...)
				cw.invalidate()
			}
		})
	})
	onChunk := func(chunk string) {
		cw.postMain(func() {
			m := cw.activeReply(replyID)
			if m == nil {
				return
			}
			m.Content += chunk
			appendSegmentText(m, "text", chunk)
			cw.syncLocalRun(conv)
		})
	}
	onReasoning := func(chunk string) {
		cw.postMain(func() {
			m := cw.activeReply(replyID)
			if m == nil {
				return
			}
			m.Reasoning += chunk
			appendSegmentText(m, "reasoning", chunk)
			cw.syncLocalRun(conv)
		})
	}
	onTool := func(info llm.ToolCallInfo) {
		cw.postMain(func() {
			m := cw.activeReply(replyID)
			if m == nil {
				return
			}
			applyToolCall(m, info)
			appendSegmentTool(m, info)
			cw.syncLocalRun(conv)
		})
		payload := map[string]any{
			"conversationId": conv.ID, "name": info.Name,
			"arguments": shorten(info.Arguments, 4000), "result": shorten(info.Result, 4000),
			"durationMs": info.Duration.Milliseconds(),
		}
		if info.Error != nil {
			payload["error"] = info.Error.Error()
		}
		cw.emit("tool.afterCall", payload)
	}
	// Capture the clients before a tab switch can replace them.
	client, react, group, groupReact := cw.llmClient, cw.reactClient, cw.groupClient, cw.groupReact
	snap := snapshotConversation(conv, upto)
	go func() {
		requestMsgs := msgs
		if !isRemoteAgentRef(conv.Agent) {
			requestMsgs, _ = cw.autoCompactTurn(ctx, conv, snap, upto, requestMsgs)
		}
		resp, err := chatLocal(ctx, client, react, group, groupReact, requestMsgs, onChunk, onTool, onReasoning)
		cw.postMain(func() {
			m := cw.activeReply(replyID)
			if m == nil {
				return
			}
			if resp != nil && m.Content == "" {
				m.Content = resp.Content
			}
			if resp != nil && m.Reasoning == "" {
				m.Reasoning = resp.Reasoning
			}
			if resp != nil && resp.TotalTokens > 0 {
				if t := turnOf(conv, replyID); t != nil {
					t.Input = resp.PromptTokens
					t.Output = resp.CompletionTokens
					t.Total = resp.TotalTokens
					t.Cached = resp.CachedTokens
					t.Reasoning = resp.ReasoningTokens
				}
			}
			cw.finishReply(conv, m, err, false)
			cw.generateTitle(conv)
			if err == nil {
				go cw.extractMemories(conv, lastUserText(conv, upto), m.Content)
			}
			if err != nil {
				cw.emit("turn.failed", map[string]any{"conversationId": conv.ID, "error": err.Error()})
			} else {
				duration := int64(0)
				if t := turnOf(conv, replyID); t != nil && !t.EndedAt.IsZero() {
					duration = t.EndedAt.Sub(t.StartedAt).Milliseconds()
				}
				payload := map[string]any{
					"conversationId": conv.ID, "reply": shorten(m.Content, 4000),
					"durationMs": duration,
				}
				if resp != nil {
					payload["promptTokens"] = resp.PromptTokens
					payload["completionTokens"] = resp.CompletionTokens
				}
				cw.emit("turn.completed", payload)
			}
		})
	}()
}

// turnProvider returns the provider of the conversation's last turn, falling
// back to the legacy conversation-level provider.
func turnProvider(conv *models.Conversation) string {
	if conv == nil {
		return ""
	}
	if n := len(conv.Turns); n > 0 {
		if conv.Turns[n-1].Provider != "" {
			return conv.Turns[n-1].Provider
		}
	}
	return conv.Provider
}

// turnModel returns the model of the conversation's last turn, falling back to
// the legacy conversation-level model.
func turnModel(conv *models.Conversation) string {
	if conv == nil {
		return ""
	}
	if n := len(conv.Turns); n > 0 {
		if conv.Turns[n-1].Model != "" {
			return conv.Turns[n-1].Model
		}
	}
	return conv.Model
}

// turnOf finds the turn whose reply is the message with replyID.
func turnOf(conv *models.Conversation, replyID string) *models.Turn {
	for i := len(conv.Turns) - 1; i >= 0; i-- {
		if conv.Turns[i].ReplyMsgID == replyID {
			return &conv.Turns[i]
		}
	}
	return nil
}

func (cw *ChatWindow) generateTitle(conv *models.Conversation) {
	if conv.Title != defaultTitle || len(conv.Messages) < 2 {
		return
	}
	user, assistant := firstExchange(conv)
	if user == "" || assistant == "" || strings.HasPrefix(assistant, "⚠️") {
		return
	}
	// Snapshot the fields the background helper needs so the goroutine does
	// not race the UI updating the conversation.
	snap := *conv
	go func() {
		resp, err := cw.auxChat(context.Background(), "title", &snap, []llm.ChatMessage{
			{Role: "system", Content: titleSystemPrompt},
			{Role: "user", Content: "用户：" + user + "\n助手：" + assistant},
		})
		if err != nil || resp == nil {
			return
		}
		title := cleanTitle(resp.Content)
		if title == "" {
			return
		}
		cw.postMain(func() {
			if conv.Title != defaultTitle {
				return
			}
			conv.Title = title
			conv.UpdatedAt = time.Now()
			_ = cw.convManager.SaveConversation(conv)
			cw.reloadConvs()
			cw.indexConversationAsync(conv)
		})
	}()
}

func firstExchange(conv *models.Conversation) (user, assistant string) {
	for _, m := range conv.Messages {
		switch m.Role {
		case "user":
			if user == "" {
				user = m.Content
			}
		case "assistant":
			if assistant == "" {
				assistant = m.Content
			}
		}
		if user != "" && assistant != "" {
			break
		}
	}
	return user, assistant
}

// titleFromText makes a short title from the user's first message.

func titleFromText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > 24 {
		return string(r[:24]) + "…"
	}
	return s
}

func cleanTitle(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "「」\"'“”‘’《》#*`")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 20 {
		r = r[:20]
	}
	return strings.TrimSpace(string(r))
}

// stopStreaming cancels the replies being generated in the conversation on
// screen. A reply running in another conversation is left alone, the way it
// already survived switching away from it.

func (cw *ChatWindow) stopStreaming() {
	if cw.cur == nil {
		return
	}
	cw.cancelConvStreams(cw.cur.ID)
}

// appendSegmentText appends streamed text to the last matching segment, or
// starts a new one so blocks stay in the order the model produced them.

func appendSegmentText(m *models.Message, kind, text string) {
	if n := len(m.Segments); n > 0 && m.Segments[n-1].Kind == kind {
		m.Segments[n-1].Text += text
		return
	}
	// The new block's start time times the block before it: a thinking
	// block runs from its own start to the next block's.
	m.Segments = append(m.Segments, models.Segment{Kind: kind, Text: text, At: time.Now()})
}

// appendSegmentTool records a tool call as its own segment, updating the
// existing one on the completion callback.

func appendSegmentTool(m *models.Message, info llm.ToolCallInfo) {
	for i := range m.Segments {
		s := &m.Segments[i]
		if s.Kind == "tool" && s.ToolCall != nil && s.ToolCall.ID == info.ID {
			if info.Arguments != "" {
				s.ToolCall.Arguments = info.Arguments
			}
			if info.Error != nil {
				s.ToolCall.Error = info.Error.Error()
			}
			if info.Result != "" {
				s.ToolCall.Result = info.Result
			}
			if info.Duration > 0 {
				s.ToolCall.DurationMs = info.Duration.Milliseconds()
			}
			return
		}
	}
	tc := models.ToolCall{ID: info.ID, Name: info.Name, Arguments: info.Arguments}
	if info.Error != nil {
		tc.Error = info.Error.Error()
	}
	if info.Result != "" {
		tc.Result = info.Result
	}
	if info.Duration > 0 {
		tc.DurationMs = info.Duration.Milliseconds()
	}
	m.Segments = append(m.Segments, models.Segment{Kind: "tool", ToolCall: &tc, At: time.Now()})
}

// applyToolCall records a tool call start or result on an assistant message.

func applyToolCall(m *models.Message, info llm.ToolCallInfo) {
	for i := range m.ToolCalls {
		if m.ToolCalls[i].ID == info.ID {
			if info.Arguments != "" {
				m.ToolCalls[i].Arguments = info.Arguments
			}
			if info.Error != nil {
				m.ToolCalls[i].Error = info.Error.Error()
			}
			if info.Result != "" {
				m.ToolCalls[i].Result = info.Result
			}
			if info.Duration > 0 {
				m.ToolCalls[i].DurationMs = info.Duration.Milliseconds()
			}
			return
		}
	}
	tc := models.ToolCall{ID: info.ID, Name: info.Name, Arguments: info.Arguments}
	if info.Error != nil {
		tc.Error = info.Error.Error()
	}
	if info.Result != "" {
		tc.Result = info.Result
	}
	if info.Duration > 0 {
		tc.DurationMs = info.Duration.Milliseconds()
	}
	m.ToolCalls = append(m.ToolCalls, tc)
}

// chatMessages are the conversation's turns with the active system prompt.

func (cw *ChatWindow) chatMessages(conv *models.Conversation, upto int) []llm.ChatMessage {
	out := buildMessages(conv, upto)
	sys := cw.systemPrompt
	if skills := cw.skillPrompt(); skills != "" {
		if sys != "" {
			sys += "\n\n"
		}
		sys += skills
	}
	// Context a view sent for this conversation goes in before the turn, so
	// the model sees what the user did in the app.
	if mem := cw.memoryPrompt(conv, lastHumanText(conv)); mem != "" {
		if sys != "" {
			sys += "\n\n"
		}
		sys += mem
	}
	if extra := cw.appModelContext[conv.ID]; extra != "" {
		if sys != "" {
			sys += "\n\n"
		}
		sys += extra
	}
	if sys != "" {
		out = append([]llm.ChatMessage{{Role: "system", Content: sys}}, out...)
	}
	return out
}

// buildMessages converts stored messages up to upto into LLM chat messages,
// replaying tool calls/results and using the stored compaction summary.
func buildMessages(conv *models.Conversation, upto int) []llm.ChatMessage {
	return llm.ProjectConversation(conv, upto, llm.DefaultProjectOptions())
}

// selectedDir is the directory the right panel's Git tab describes: the
// conversation on screen, or the window's workspace when no session is open.
func (cw *ChatWindow) selectedDir() string {
	if cw.cur != nil && cw.cur.Workspace != "" {
		return cw.cur.Workspace
	}
	return cw.workspace
}

// switchProvider changes the active model and reconfigures the client.
