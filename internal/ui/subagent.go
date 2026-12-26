package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"chatgo/internal/llm"
	"chatgo/pkg/models"
)

// subagentTool delegates a self-contained task to a child conversation with
// its own context window and its own tool loop. The child conversation is
// persisted and linked to its parent through ParentID, so the user can open
// it afterwards like any other chat.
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
			Task      string `json:"task"`
			Agent     string `json:"agent"`
			Workspace string `json:"workspace"`
			Model     string `json:"model"`
		}
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return "", fmt.Errorf("参数解析失败: %w", err)
		}
		task := strings.TrimSpace(in.Task)
		if task == "" {
			return "", fmt.Errorf("缺少必填参数 task")
		}
		return cw.runSubagent(ctx, parent, env, task, in.Agent, in.Workspace, in.Model)
	}
}

func (cw *ChatWindow) runSubagent(ctx context.Context, parent *models.Conversation, parentEnv *builtinToolEnv, task, agentRef, workspace, modelRef string) (string, error) {
	if cw.convManager == nil {
		return "", fmt.Errorf("子代理不可用：缺少会话存储")
	}
	agent := strings.TrimSpace(agentRef)
	if agent == "" && parent != nil {
		agent = parent.Agent
	}
	if models.OwnRuntime(agent) {
		// A remote agent cannot act as a local subagent; use the built-in
		// local runtime instead of failing silently.
		agent = ""
	}
	ws := strings.TrimSpace(workspace)
	if ws == "" && parent != nil {
		ws = parent.Workspace
	}
	provName, model, _, _, _ := cw.taskAgentSpec(agent)
	if modelRef = strings.TrimSpace(modelRef); modelRef != "" {
		if p, m := splitModelRef(modelRef); p != "" {
			provName, model = p, m
		} else if m != "" {
			model = m
		}
	}
	title := "子任务：" + titleFromText(task)
	child, err := cw.convManager.CreateConversation(title, provName, model)
	if err != nil {
		return "", fmt.Errorf("创建子会话失败: %w", err)
	}
	child.Workspace = ws
	child.Agent = agent
	if parent != nil {
		child.ParentID = parent.ID
	}
	now := time.Now()
	user := child.NewHumanMessage(cw.newID(), task, now)
	reply := child.NewAgentMessage(cw.newID(), agent, authorNameOf(agent), now)
	reply.Streaming = true
	child.Messages = append(child.Messages, user, reply)
	turn := models.Turn{
		ID: cw.newID(), UserMsgID: user.ID, ReplyMsgID: reply.ID,
		User: task, Provider: provName, Model: model, StartedAt: now,
	}
	child.Turns = append(child.Turns, turn)
	replyIdx := len(child.Messages) - 1
	if err := cw.convManager.SaveConversation(child); err != nil {
		return "", err
	}

	// The child runs with its own context but sends questions and approvals
	// to the parent chat's UI while that chat is on screen.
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

	client, react, groupClient, groupReact, err := cw.taskClientWithEnvModel(agent, ws, modelRef, childEnv, child, nil)
	if err != nil {
		child.Messages[replyIdx].Streaming = false
		child.Messages[replyIdx].ReplyError = err.Error()
		child.Messages[replyIdx].Content = "⚠️ " + err.Error()
		turn.EndedAt = time.Now()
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
		turn.Input, turn.Output, turn.Total = resp.PromptTokens, resp.CompletionTokens, resp.TotalTokens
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
	turn.Assistant = replyPtr.Content
	turn.EndedAt = time.Now()
	child.Turns[len(child.Turns)-1] = turn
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
	content := strings.TrimSpace(replyPtr.Content)
	if r := []rune(content); len(r) > 16000 {
		content = string(r[:16000]) + "\n…（结果过长已截断，完整内容见子会话）"
	}
	return fmt.Sprintf("[子任务已完成，会话 ID: %s]\n%s", child.ID, content), nil
}
