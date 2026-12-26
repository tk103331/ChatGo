package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	memstore "chatgo/internal/memory"
	"chatgo/pkg/models"
)

func (cw *ChatWindow) memoryOn() bool {
	return cw.cfg == nil || cw.cfg.MemoryOn()
}

// memoryPrompt injects the memories most relevant to query into the system
// prompt. It returns "" when memory is off, no store is open, or nothing
// matches.
func (cw *ChatWindow) memoryPrompt(conv *models.Conversation, query string) string {
	if cw.memStore == nil || !cw.memoryOn() || conv == nil || strings.TrimSpace(query) == "" {
		return ""
	}
	ws, agent := conv.Workspace, conv.Agent
	items, err := cw.memStore.Search(ws, agent, query, 5)
	if err != nil || len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 长期记忆\n以下是从之前会话记住的与当前任务相关的事实、偏好或决定（仅供参考）：\n")
	for _, m := range items {
		label := m.Kind
		if label == "" {
			label = "fact"
		}
		b.WriteString("- [")
		b.WriteString(label)
		b.WriteString("] ")
		b.WriteString(m.Content)
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}

// extractMemories runs the deterministic extraction heuristics over a
// completed turn and stores new candidates. It runs off the UI thread.
func (cw *ChatWindow) extractMemories(conv *models.Conversation, user, assistant string) {
	if cw.memStore == nil || cw.cfg == nil || !cw.memoryOn() || conv == nil {
		return
	}
	cands := memstore.ExtractCandidates(user, assistant)
	if len(cands) == 0 {
		return
	}
	ws, agent, convID := conv.Workspace, conv.Agent, conv.ID
	for _, c := range cands {
		c.Content = cw.redactSecrets(c.Content)
		importance := 0.5
		durability := "permanent"
		switch c.Kind {
		case "preference", "project":
			importance = 0.7
		case "decision":
			importance = 0.6
		case "temporary":
			durability = "temporary"
		}
		if _, err := cw.memStore.RememberFull(ws, agent, c.Content, c.Kind, convID, importance, durability, nil); err != nil {
			log.Printf("[memory] remember: %v", err)
		}
	}
}

// memoryTool is the builtin `memory` tool. It lets an agent explicitly save,
// search, list or forget long-term memories in the current conversation's
// scope.
func (cw *ChatWindow) memoryTool(cfg map[string]string, conv ...*models.Conversation) func(context.Context, string) (string, error) {
	defaultTopK := 5
	if s := strings.TrimSpace(cfg["top_k"]); s != "" {
		var n int
		if _, err := fmt.Sscanf(s, "%d", &n); err == nil && n > 0 {
			defaultTopK = n
		}
	}
	scope := func() (string, string, string) {
		if len(conv) > 0 && conv[0] != nil {
			return conv[0].Workspace, conv[0].Agent, conv[0].ID
		}
		return "", "", ""
	}
	return func(_ context.Context, args string) (string, error) {
		var in struct {
			Action     string   `json:"action"`
			Content    string   `json:"content"`
			Query      string   `json:"query"`
			Kind       string   `json:"kind"`
			ID         string   `json:"id"`
			TopK       int      `json:"top_k"`
			Importance float64  `json:"importance"`
			Durability string   `json:"durability"`
			Tags       []string `json:"tags"`
		}
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return "", fmt.Errorf("参数解析失败: %w", err)
		}
		if cw.memStore == nil {
			return "", fmt.Errorf("记忆库不可用")
		}
		ws, agent, convID := scope()
		action := strings.ToLower(strings.TrimSpace(in.Action))
		switch action {
		case "remember", "save", "add":
			content := cw.redactSecrets(strings.TrimSpace(in.Content))
			if content == "" {
				return "", fmt.Errorf("缺少必填参数 content")
			}
			m, err := cw.memStore.RememberFull(ws, agent, content, strings.TrimSpace(in.Kind), convID, in.Importance, in.Durability, in.Tags)
			if err != nil {
				return "", err
			}
			return "已记住：" + m.Content, nil
		case "update":
			if strings.TrimSpace(in.ID) == "" {
				return "", fmt.Errorf("缺少必填参数 id")
			}
			old, err := cw.memStore.Get(strings.TrimSpace(in.ID))
			if err != nil {
				return "", err
			}
			importance := old.Importance
			if in.Importance > 0 {
				importance = in.Importance
			}
			durability := old.Durability
			if strings.TrimSpace(in.Durability) != "" {
				durability = in.Durability
			}
			tags := old.Tags
			if in.Tags != nil {
				tags = in.Tags
			}
			if err := cw.memStore.SetMeta(old.ID, importance, durability, tags); err != nil {
				return "", err
			}
			return "已更新记忆", nil
		case "search", "recall":
			topK := in.TopK
			if topK <= 0 {
				topK = defaultTopK
			}
			items, err := cw.memStore.Search(ws, agent, in.Query, topK)
			if err != nil {
				return "", err
			}
			return formatMemories(items), nil
		case "list":
			items, err := cw.memStore.List(ws, defaultTopK)
			if err != nil {
				return "", err
			}
			return formatMemories(items), nil
		case "forget", "delete", "remove":
			if strings.TrimSpace(in.ID) == "" {
				return "", fmt.Errorf("缺少必填参数 id")
			}
			if err := cw.memStore.Delete(strings.TrimSpace(in.ID)); err != nil {
				return "", err
			}
			return "已忘记该记忆", nil
		default:
			return "", fmt.Errorf("未知 action %q（应为 remember/search/list/forget）", in.Action)
		}
	}
}

func formatMemories(items []memstore.Memory) string {
	if len(items) == 0 {
		return "(没有相关记忆)"
	}
	var b strings.Builder
	for _, m := range items {
		label := m.Kind
		if label == "" {
			label = "fact"
		}
		meta := fmt.Sprintf("%s %.1f %s", label, m.Importance, m.Durability)
		if len(m.Tags) > 0 {
			meta += " #" + strings.Join(m.Tags, " #")
		}
		fmt.Fprintf(&b, "- [%s] (%s) %s\n", meta, m.ID, m.Content)
	}
	return strings.TrimSpace(b.String())
}
