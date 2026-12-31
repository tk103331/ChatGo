package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"chatgo/internal/llm"
	"chatgo/pkg/models"
)

// subagentRun tracks one async child conversation.
type subagentRun struct {
	id       string
	parentID string
	cancel   context.CancelFunc
	done     chan struct{}
}

type subagentOpts struct {
	Task      string
	Agent     string
	Workspace string
	Model     string
	Branch    string
	NewBranch bool
	Title     string
	ParentID  string
	CardID    string
	OnDone    func(childID, reply string, err error)
}

// subagentTool delegates work to child conversations with their own context
// window and tool loop. It supports synchronous runs plus async lifecycle
// actions: spawn/list/read/wait/send/stop.
func (cw *ChatWindow) subagentTool(env *builtinToolEnv, conv ...*models.Conversation) func(context.Context, string) (string, error) {
	var parent *models.Conversation
	if len(conv) > 0 {
		parent = conv[0]
	}
	depth := 0
	if env != nil {
		depth = env.depth
	}
	return func(ctx context.Context, args string) (string, error) {
		if depth >= 2 {
			return "", fmt.Errorf("子代理嵌套过深（最多两层），请直接在当前会话完成任务")
		}
		var in struct {
			Action         string   `json:"action"`
			Task           string   `json:"task"`
			Agent          string   `json:"agent"`
			Workspace      string   `json:"workspace"`
			Model          string   `json:"model"`
			Branch         string   `json:"branch"`
			NewBranch      bool     `json:"new_branch"`
			ID             string   `json:"id"`
			IDs            []string `json:"ids"`
			WaitAny        bool     `json:"wait_any"`
			TimeoutSeconds int      `json:"timeout_seconds"`
		}
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return "", fmt.Errorf("参数解析失败: %w", err)
		}
		action := strings.ToLower(strings.TrimSpace(in.Action))
		if action == "" {
			action = "run"
		}
		switch action {
		case "run", "spawn":
			task := strings.TrimSpace(in.Task)
			if task == "" {
				return "", fmt.Errorf("缺少必填参数 task")
			}
			ws := strings.TrimSpace(in.Workspace)
			if ws == "" && parent != nil {
				ws = parent.Workspace
			}
			if strings.TrimSpace(in.Branch) != "" {
				wt, err := createSubagentWorktree(ws, in.Branch, in.NewBranch)
				if err != nil {
					return "", err
				}
				ws = wt
			}
			opts := subagentOpts{Task: task, Agent: in.Agent, Workspace: ws, Model: in.Model}
			if action == "spawn" {
				return cw.spawnSubagentAsync(parent, env, opts)
			}
			content, err := cw.runSubagent(ctx, parent, env, task, in.Agent, ws, in.Model)
			return content, err
		case "list":
			return cw.subagentList(parent)
		case "read":
			id := strings.TrimSpace(in.ID)
			if id == "" && len(in.IDs) > 0 {
				id = in.IDs[0]
			}
			return cw.subagentRead(parent, id)
		case "wait":
			timeout := time.Duration(in.TimeoutSeconds) * time.Second
			if timeout <= 0 {
				timeout = 60 * time.Second
			}
			if timeout > 5*time.Minute {
				timeout = 5 * time.Minute
			}
			return cw.subagentWait(ctx, parent, in.IDs, in.WaitAny, timeout)
		case "send":
			id := strings.TrimSpace(in.ID)
			if id == "" || strings.TrimSpace(in.Task) == "" {
				return "", fmt.Errorf("send 需要 id 和 task")
			}
			return cw.subagentSend(parent, env, id, in.Task)
		case "stop":
			id := strings.TrimSpace(in.ID)
			if id == "" {
				return "", fmt.Errorf("stop 需要 id")
			}
			return cw.subagentStop(id)
		default:
			return "", fmt.Errorf("未知 action %q（应为 run/spawn/list/read/wait/send/stop）", in.Action)
		}
	}
}

// createSubagentWorktree creates a git worktree for a child agent under
// ~/.chatgo/worktrees and returns its path.
func createSubagentWorktree(repo, branch string, newBranch bool) (string, error) {
	if strings.TrimSpace(repo) == "" {
		return "", fmt.Errorf("创建子代理 worktree 需要当前工作区是 git 仓库")
	}
	branch = strings.TrimSpace(branch)
	path := defaultWorktreePath(repo, branch)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	args := []string{"worktree", "add"}
	if newBranch {
		args = append(args, "-b", branch, path)
	} else {
		args = append(args, path, branch)
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil && !newBranch {
		// Branch may not exist yet: create it from HEAD.
		cmd2 := exec.Command("git", "worktree", "add", "-b", branch, path)
		cmd2.Dir = repo
		out2, err2 := cmd2.CombinedOutput()
		if err2 == nil {
			return path, nil
		}
		return "", fmt.Errorf("创建 worktree 失败: %s %s", strings.TrimSpace(string(out)), strings.TrimSpace(string(out2)))
	}
	if err != nil {
		return "", fmt.Errorf("创建 worktree 失败: %v %s", err, strings.TrimSpace(string(out)))
	}
	return path, nil
}

// newSubagentConversation creates the child conversation and its first
// user/assistant placeholder turn.
func (cw *ChatWindow) newSubagentConversation(parent *models.Conversation, parentEnv *builtinToolEnv, opts subagentOpts) (*models.Conversation, int, *builtinToolEnv, string, string, error) {
	if cw.convManager == nil {
		return nil, 0, nil, "", "", fmt.Errorf("子代理不可用：缺少会话存储")
	}
	agent := strings.TrimSpace(opts.Agent)
	if agent == "" && parent != nil {
		agent = parent.Agent
	}
	if models.OwnRuntime(agent) {
		agent = ""
	}
	ws := strings.TrimSpace(opts.Workspace)
	provName, model, _, _, _ := cw.taskAgentSpec(agent)
	modelRef := strings.TrimSpace(opts.Model)
	if modelRef != "" {
		if p, m := splitModelRef(modelRef); p != "" {
			provName, model = p, m
		} else if m != "" {
			model = m
		}
	}
	title := opts.Title
	if strings.TrimSpace(title) == "" {
		title = "子任务：" + titleFromText(opts.Task)
	}
	child, err := cw.convManager.CreateConversation(title, provName, model)
	if err != nil {
		return nil, 0, nil, "", "", fmt.Errorf("创建子会话失败: %w", err)
	}
	child.Workspace = ws
	child.Agent = agent
	if opts.ParentID != "" {
		child.ParentID = opts.ParentID
	} else if parent != nil {
		child.ParentID = parent.ID
	}
	if opts.CardID != "" {
		child.CardID = opts.CardID
	}
	child.SubagentStatus = "working"
	replyIdx := cw.appendSubagentTurn(child, opts.Task, provName, model)
	if err := cw.convManager.SaveConversation(child); err != nil {
		return nil, 0, nil, "", "", err
	}
	childEnv := cw.subagentEnv(parent, parentEnv)
	return child, replyIdx, childEnv, agent, modelRef, nil
}

func (cw *ChatWindow) subagentEnv(parent *models.Conversation, parentEnv *builtinToolEnv) *builtinToolEnv {
	childEnv := &builtinToolEnv{depth: 1}
	if parentEnv != nil {
		childEnv.depth = parentEnv.depth + 1
		childEnv.channel = parentEnv.channel
		childEnv.msgCtx = parentEnv.msgCtx
		childEnv.ask = parentEnv.ask
	}
	if childEnv.ask == nil && childEnv.channel == nil && cw.hasUI() {
		parentID := ""
		if parent != nil {
			parentID = parent.ID
		}
		childEnv.ask = func(actx context.Context, items []*askQuestionItem) (string, error) {
			return cw.askInPanel(actx, parentID, "子代理提问", items)
		}
	}
	return childEnv
}

// appendSubagentTurn appends a user/assistant placeholder turn to child and
// returns the reply index.
func (cw *ChatWindow) appendSubagentTurn(child *models.Conversation, task, provName, model string) int {
	now := time.Now()
	user := child.NewHumanMessage(cw.newID(), task, now)
	user.Source = &models.MessageSource{Kind: models.SourceSubagent, Label: "子代理"}
	reply := child.NewAgentMessage(cw.newID(), child.Agent, authorNameOf(child.Agent), now)
	reply.ParentID = user.ID
	reply.Streaming = true
	child.Messages = append(child.Messages, user, reply)
	child.Turns = append(child.Turns, models.Turn{
		ID: cw.newID(), UserMsgID: user.ID, ReplyMsgID: reply.ID,
		User: task, Provider: provName, Model: model, StartedAt: now,
	})
	child.SubagentStatus = "working"
	child.SubagentReply = ""
	return len(child.Messages) - 1
}

// executeSubagentTurn runs one turn of a child conversation and persists it.
// It returns the final text (or error).
func (cw *ChatWindow) executeSubagentTurn(ctx context.Context, child *models.Conversation, replyIdx int, agent, modelRef string, childEnv *builtinToolEnv) (string, error) {
	client, react, groupClient, groupReact, err := cw.taskClientWithEnvModel(agent, child.Workspace, modelRef, childEnv, child, nil)
	if err != nil {
		child.Messages[replyIdx].Streaming = false
		child.Messages[replyIdx].ReplyError = err.Error()
		child.Messages[replyIdx].Content = "⚠️ " + err.Error()
		if n := len(child.Turns); n > 0 {
			child.Turns[n-1].EndedAt = time.Now()
		}
		_ = cw.convManager.SaveConversation(child)
		return "", err
	}
	msgs := llm.ProjectConversation(child, replyIdx, llm.DefaultProjectOptions())
	if sys := cw.taskSystemPrompt(agent); sys != "" {
		msgs = append([]llm.ChatMessage{{Role: "system", Content: sys}}, msgs...)
	}
	onChunk := func(chunk string) {
		child.Messages[replyIdx].Content += chunk
		appendSegmentText(&child.Messages[replyIdx], "text", chunk)
	}
	onReasoning := func(chunk string) {
		child.Messages[replyIdx].Reasoning += chunk
		appendSegmentText(&child.Messages[replyIdx], "reasoning", chunk)
	}
	onTool := func(info llm.ToolCallInfo) {
		applyToolCall(&child.Messages[replyIdx], info)
		appendSegmentTool(&child.Messages[replyIdx], info)
	}
	ctx = llm.WithToolResultHook(ctx, cw.toolResultHook())
	resp, runErr := chatLocal(ctx, client, react, groupClient, groupReact, msgs, onChunk, onTool, onReasoning)
	replyPtr := &child.Messages[replyIdx]
	replyPtr.Streaming = false
	if resp != nil {
		if strings.TrimSpace(replyPtr.Content) == "" {
			replyPtr.Content = resp.Content
		}
		if replyPtr.Reasoning == "" {
			replyPtr.Reasoning = resp.Reasoning
		}
		t := cw.lastTurn(child)
		if t != nil {
			t.Input, t.Output, t.Total = resp.PromptTokens, resp.CompletionTokens, resp.TotalTokens
			t.Cached, t.Reasoning = resp.CachedTokens, resp.ReasoningTokens
		}
	}
	if runErr != nil {
		if ctx.Err() != nil {
			replyPtr.Stopped = true
		} else {
			replyPtr.ReplyError = runErr.Error()
			if strings.TrimSpace(replyPtr.Content) == "" {
				replyPtr.Content = "⚠️ " + runErr.Error()
			}
		}
	}
	if t := cw.lastTurn(child); t != nil {
		t.Assistant = replyPtr.Content
		t.EndedAt = time.Now()
	}
	_ = cw.convManager.SaveConversation(child)
	if runErr != nil {
		return strings.TrimSpace(replyPtr.Content), runErr
	}
	return strings.TrimSpace(replyPtr.Content), nil
}

func (cw *ChatWindow) lastTurn(conv *models.Conversation) *models.Turn {
	if conv == nil || len(conv.Turns) == 0 {
		return nil
	}
	return &conv.Turns[len(conv.Turns)-1]
}

func clipSubagentReply(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 6000 {
		return string(r[:6000]) + "\n…（已截断）"
	}
	return s
}

// runSubagent is the synchronous path used by `subagent` default action.
func (cw *ChatWindow) runSubagent(ctx context.Context, parent *models.Conversation, parentEnv *builtinToolEnv, task, agentRef, workspace, modelRef string) (string, error) {
	opts := subagentOpts{Task: task, Agent: agentRef, Workspace: workspace, Model: modelRef}
	child, replyIdx, childEnv, agent, modelRef, err := cw.newSubagentConversation(parent, parentEnv, opts)
	if err != nil {
		return "", err
	}
	content, runErr := cw.executeSubagentTurn(ctx, child, replyIdx, agent, modelRef, childEnv)
	if runErr != nil {
		child.SubagentStatus = "error"
		child.SubagentReply = clipSubagentReply(content)
	} else if ctx.Err() != nil {
		child.SubagentStatus = "stopped"
		child.SubagentReply = clipSubagentReply(content)
	} else {
		child.SubagentStatus = "done"
		child.SubagentReply = clipSubagentReply(content)
	}
	_ = cw.convManager.SaveConversation(child)
	cw.postMain(func() {
		cw.reloadConvs()
		cw.emit("subagent.completed", map[string]any{
			"parentId": child.ParentID, "conversationId": child.ID, "title": child.Title,
		})
		cw.invalidate()
	})
	if runErr != nil {
		return "", runErr
	}
	return fmt.Sprintf("[子任务已完成，会话 ID: %s]\n%s", child.ID, clipSubagentReply(content)), nil
}

// spawnSubagentAsync starts a child conversation in the background and
// returns immediately with its session ID.
func (cw *ChatWindow) spawnSubagentAsync(parent *models.Conversation, parentEnv *builtinToolEnv, opts subagentOpts) (string, error) {
	childID, msg, err := cw.spawnSubagentAsyncWithID(parent, parentEnv, opts)
	_ = childID
	return msg, err
}

// spawnSubagentAsyncWithID is spawnSubagentAsync returning the child ID too.
func (cw *ChatWindow) spawnSubagentAsyncWithID(parent *models.Conversation, parentEnv *builtinToolEnv, opts subagentOpts) (string, string, error) {
	cw.subagentsMu.Lock()
	running := len(cw.subagents)
	cw.subagentsMu.Unlock()
	if running >= 8 {
		return "", "", fmt.Errorf("同时运行的子代理过多（上限 8）")
	}
	opts.ParentID = ""
	child, replyIdx, childEnv, agent, modelRef, err := cw.newSubagentConversation(parent, parentEnv, opts)
	if err != nil {
		return "", "", err
	}
	parentID := ""
	if parent != nil {
		parentID = parent.ID
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &subagentRun{id: child.ID, parentID: parentID, cancel: cancel, done: make(chan struct{})}
	cw.subagentsMu.Lock()
	if cw.subagents == nil {
		cw.subagents = map[string]*subagentRun{}
	}
	cw.subagents[child.ID] = run
	cw.subagentsMu.Unlock()
	go func() {
		defer close(run.done)
		content, runErr := cw.executeSubagentTurn(ctx, child, replyIdx, agent, modelRef, childEnv)
		status := "done"
		if ctx.Err() != nil {
			status = "stopped"
		} else if runErr != nil {
			status = "error"
		}
		child.SubagentStatus = status
		child.SubagentReply = clipSubagentReply(content)
		_ = cw.convManager.SaveConversation(child)
		cw.subagentsMu.Lock()
		delete(cw.subagents, child.ID)
		cw.subagentsMu.Unlock()
		if opts.OnDone != nil {
			opts.OnDone(child.ID, child.SubagentReply, runErr)
		}
		if parent != nil || parentID != "" {
			cw.postMain(func() {
				cw.appendSubagentNotice(parentID, child, content, runErr)
				cw.reloadConvs()
				cw.emit("subagent.completed", map[string]any{
					"parentId": parentID, "conversationId": child.ID, "title": child.Title, "status": status,
				})
				cw.invalidate()
			})
		}
	}()
	return child.ID, fmt.Sprintf("[子任务已启动，会话 ID: %s]\n可用 subagent action=wait/read/send/stop 管理该子任务。", child.ID), nil
}

// appendSubagentNotice adds a system message to the parent conversation so
// the model sees the child result on the next turn.
func (cw *ChatWindow) appendSubagentNotice(parentID string, child *models.Conversation, content string, runErr error) {
	if parentID == "" || cw.convManager == nil {
		return
	}
	var parent *models.Conversation
	if cw.cur != nil && cw.cur.ID == parentID {
		parent = cw.cur
	} else if loaded, err := cw.convManager.LoadConversation(parentID); err == nil {
		parent = loaded
	}
	if parent == nil {
		return
	}
	body := clipSubagentReply(content)
	prefix := "[子代理已完成]"
	if runErr != nil {
		prefix = "[子代理失败]"
	}
	msg := models.Message{
		ID: cw.newID(), Role: "system", Timestamp: time.Now(),
		AuthorKind: models.AuthorKindSystem,
		Content:    prefix + " " + child.Title + "（会话 " + child.ID + "）\n" + clipSubagentReply(body),
	}
	parent.AssignSeq(&msg)
	parent.Messages = append(parent.Messages, msg)
	parent.UpdatedAt = time.Now()
	_ = cw.convManager.SaveConversation(parent)
}

func (cw *ChatWindow) subagentChildren(parent *models.Conversation) []models.Conversation {
	if cw.convManager == nil || parent == nil {
		return nil
	}
	all, err := cw.convManager.ListConversations()
	if err != nil {
		return nil
	}
	var out []models.Conversation
	for _, c := range all {
		if c.ParentID == parent.ID {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (cw *ChatWindow) subagentList(parent *models.Conversation) (string, error) {
	if parent == nil {
		return "", fmt.Errorf("当前没有父会话")
	}
	children := cw.subagentChildren(parent)
	if len(children) == 0 {
		return "(没有子任务)", nil
	}
	var b strings.Builder
	for _, c := range children {
		status := c.SubagentStatus
		if status == "" {
			status = "done"
		}
		fmt.Fprintf(&b, "- %s | %s | %s", c.ID, status, c.Title)
		if r := strings.TrimSpace(c.SubagentReply); r != "" {
			if rr := []rune(r); len(rr) > 120 {
				r = string(rr[:120]) + "…"
			}
			b.WriteString(" | " + strings.ReplaceAll(r, "\n", " "))
		}
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String()), nil
}

func (cw *ChatWindow) loadSubagentChild(parent *models.Conversation, id string) (*models.Conversation, error) {
	if cw.convManager == nil || strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("需要子会话 ID")
	}
	child, err := cw.convManager.LoadConversation(strings.TrimSpace(id))
	if err != nil {
		return nil, fmt.Errorf("加载子会话失败: %w", err)
	}
	if parent != nil && child.ParentID != parent.ID {
		return nil, fmt.Errorf("该会话不是当前会话的子任务")
	}
	return child, nil
}

func (cw *ChatWindow) subagentRead(parent *models.Conversation, id string) (string, error) {
	child, err := cw.loadSubagentChild(parent, id)
	if err != nil {
		return "", err
	}
	status := child.SubagentStatus
	if status == "" {
		status = "done"
	}
	content := strings.TrimSpace(child.SubagentReply)
	if content == "" {
		for i := len(child.Messages) - 1; i >= 0; i-- {
			if child.Messages[i].Role == "assistant" && strings.TrimSpace(child.Messages[i].Content) != "" {
				content = child.Messages[i].Content
				break
			}
		}
	}
	content = clipSubagentReply(content)
	if r := []rune(content); len(r) > 16000 {
		content = string(r[:16000]) + "\n…"
	}
	return fmt.Sprintf("[%s] %s\n状态：%s\n%s", child.ID, child.Title, status, content), nil
}

func (cw *ChatWindow) subagentWait(ctx context.Context, parent *models.Conversation, ids []string, any bool, timeout time.Duration) (string, error) {
	if parent == nil {
		return "", fmt.Errorf("当前没有父会话")
	}
	cw.subagentsMu.Lock()
	var runs []*subagentRun
	for _, r := range cw.subagents {
		if r.parentID != parent.ID {
			continue
		}
		if len(ids) > 0 && !containsStr(ids, r.id) {
			continue
		}
		runs = append(runs, r)
	}
	cw.subagentsMu.Unlock()
	if len(runs) > 0 {
		signal := make(chan struct{}, len(runs))
		for _, r := range runs {
			go func(run *subagentRun) {
				<-run.done
				signal <- struct{}{}
			}(r)
		}
		remaining := len(runs)
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		for remaining > 0 {
			select {
			case <-signal:
				remaining--
				if any {
					remaining = 0
				}
			case <-timer.C:
				remaining = 0
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
	} else if len(ids) > 0 {
		// Validate requested IDs exist (they may already be finished).
		for _, id := range ids {
			if _, err := cw.loadSubagentChild(parent, id); err != nil {
				return "", err
			}
		}
	}
	// Summarize requested or all children.
	children := cw.subagentChildren(parent)
	if len(ids) > 0 {
		var picked []models.Conversation
		for _, c := range children {
			if containsStr(ids, c.ID) {
				picked = append(picked, c)
			}
		}
		children = picked
	}
	var b strings.Builder
	for _, c := range children {
		status := c.SubagentStatus
		if status == "" {
			status = "done"
		}
		fmt.Fprintf(&b, "- %s | %s | %s\n", c.ID, status, c.Title)
		if r := strings.TrimSpace(c.SubagentReply); r != "" {
			b.WriteString(clipSubagentReply(r))
			b.WriteString("\n")
		}
	}
	if b.Len() == 0 {
		return "(没有匹配的子任务)", nil
	}
	return strings.TrimSpace(b.String()), nil
}

func (cw *ChatWindow) subagentSend(parent *models.Conversation, parentEnv *builtinToolEnv, id, task string) (string, error) {
	child, err := cw.loadSubagentChild(parent, id)
	if err != nil {
		return "", err
	}
	cw.subagentsMu.Lock()
	_, active := cw.subagents[id]
	cw.subagentsMu.Unlock()
	if active {
		return "", fmt.Errorf("子任务仍在运行，请先等待完成或停止")
	}
	replyIdx := cw.appendSubagentTurn(child, task, child.Provider, child.Model)
	if err := cw.convManager.SaveConversation(child); err != nil {
		return "", err
	}
	env := cw.subagentEnv(parent, parentEnv)
	modelRef := ""
	if child.Provider != "" && child.Model != "" {
		modelRef = child.Provider + "::" + child.Model
	}
	agent := child.Agent
	ctx, cancel := context.WithCancel(context.Background())
	run := &subagentRun{id: child.ID, parentID: child.ParentID, cancel: cancel, done: make(chan struct{})}
	cw.subagentsMu.Lock()
	if cw.subagents == nil {
		cw.subagents = map[string]*subagentRun{}
	}
	cw.subagents[id] = run
	cw.subagentsMu.Unlock()
	go func() {
		defer close(run.done)
		content, runErr := cw.executeSubagentTurn(ctx, child, replyIdx, agent, modelRef, env)
		status := "done"
		if ctx.Err() != nil {
			status = "stopped"
		} else if runErr != nil {
			status = "error"
		}
		child.SubagentStatus = status
		child.SubagentReply = clipSubagentReply(content)
		_ = cw.convManager.SaveConversation(child)
		cw.subagentsMu.Lock()
		delete(cw.subagents, id)
		cw.subagentsMu.Unlock()
		if child.ParentID != "" {
			cw.postMain(func() {
				cw.appendSubagentNotice(child.ParentID, child, content, runErr)
				cw.reloadConvs()
				cw.emit("subagent.completed", map[string]any{
					"parentId": child.ParentID, "conversationId": child.ID, "title": child.Title, "status": status,
				})
				cw.invalidate()
			})
		}
	}()
	return fmt.Sprintf("[已发送给子任务 %s]", id), nil
}

func (cw *ChatWindow) subagentStop(id string) (string, error) {
	cw.subagentsMu.Lock()
	run := cw.subagents[id]
	cw.subagentsMu.Unlock()
	if run == nil {
		return "", fmt.Errorf("子任务 %s 当前未运行", id)
	}
	run.cancel()
	return fmt.Sprintf("[已请求停止子任务 %s]", id), nil
}
