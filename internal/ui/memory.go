package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"chatgo/internal/embeddings"
	"chatgo/internal/llm"
	memstore "chatgo/internal/memory"
	"chatgo/pkg/models"
)

func (cw *ChatWindow) memoryOn() bool {
	return cw.cfg == nil || cw.cfg.MemoryOn()
}

func (cw *ChatWindow) embeddingClient() *embeddings.Client {
	if cw.cfg == nil {
		return nil
	}
	return embeddings.FromConfig(cw.cfg)
}

// rewriteMemoryQuery asks the tool model for concise search keywords when
// query rewrite is enabled.
func (cw *ChatWindow) rewriteMemoryQuery(ctx context.Context, conv *models.Conversation, query string) string {
	if cw.cfg == nil || !cw.cfg.QueryRewriteOn() || strings.TrimSpace(query) == "" {
		return query
	}
	actx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	resp, err := cw.auxChat(actx, "memory-query", conv, []llm.ChatMessage{
		{Role: "system", Content: "把用户的问题改写成适合检索长期记忆的简短关键词（中英文均可），只输出关键词，不要解释。"},
		{Role: "user", Content: query},
	})
	if err != nil || resp == nil || strings.TrimSpace(resp.Content) == "" {
		return query
	}
	rewritten := strings.Join(strings.Fields(strings.TrimSpace(resp.Content)), " ")
	if r := []rune(rewritten); len(r) > 200 {
		rewritten = string(r[:200])
	}
	if rewritten == "" {
		return query
	}
	return rewritten
}

// searchMemories runs hybrid keyword + vector retrieval, optionally rewriting
// the query first.
func (cw *ChatWindow) searchMemories(ctx context.Context, conv *models.Conversation, query string, limit int) ([]memstore.Memory, error) {
	if cw.memStore == nil {
		return nil, fmt.Errorf("记忆库不可用")
	}
	if limit <= 0 {
		limit = 5
	}
	ws, agent := "", ""
	if conv != nil {
		ws, agent = conv.Workspace, conv.Agent
	}
	q := cw.rewriteMemoryQuery(ctx, conv, query)
	var qvec []float32
	minSim := 0.25
	if cw.cfg != nil && cw.cfg.Memory.MinSimilarity > 0 {
		minSim = cw.cfg.Memory.MinSimilarity
	}
	if client := cw.embeddingClient(); client != nil {
		ectx, cancel := context.WithTimeout(ctx, 3*time.Second)
		vecs, err := client.Embed(ectx, []string{q})
		cancel()
		if err == nil && len(vecs) > 0 {
			qvec = vecs[0]
		}
	}
	if len(qvec) > 0 {
		return cw.memStore.SearchHybrid(ws, agent, q, qvec, minSim, limit)
	}
	return cw.memStore.Search(ws, agent, q, limit)
}

// memoryPrompt injects the memories most relevant to query into the system
// prompt. It returns "" when memory is off, no store is open, or nothing
// matches.
func (cw *ChatWindow) memoryPrompt(conv *models.Conversation, query string) string {
	if cw.memStore == nil || !cw.memoryOn() || conv == nil || strings.TrimSpace(query) == "" {
		return ""
	}
	items, err := cw.searchMemoriesWithTimeout(conv, query, 5)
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

// searchMemoriesWithTimeout bounds network-backed memory intelligence so a
// slow embedding/rewrite provider never blocks the composer for long.
func (cw *ChatWindow) searchMemoriesWithTimeout(conv *models.Conversation, query string, limit int) ([]memstore.Memory, error) {
	netBacked := false
	if cw.cfg != nil {
		netBacked = strings.TrimSpace(cw.cfg.Memory.EmbeddingProvider) != "" || cw.cfg.QueryRewriteOn()
	}
	if !netBacked {
		ws, agent := "", ""
		if conv != nil {
			ws, agent = conv.Workspace, conv.Agent
		}
		return cw.memStore.Search(ws, agent, query, limit)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	return cw.searchMemories(ctx, conv, query, limit)
}

type llmMemoryCandidate struct {
	Kind       string   `json:"kind"`
	Content    string   `json:"content"`
	Importance float64  `json:"importance"`
	Durability string   `json:"durability"`
	Tags       []string `json:"tags"`
}

func parseLLMMemories(text string) []llmMemoryCandidate {
	text = strings.TrimSpace(text)
	if i := strings.Index(text, "```"); i >= 0 {
		if j := strings.Index(text[i+3:], "\n"); j >= 0 {
			text = text[i+3+j+1:]
		}
		if k := strings.Index(text, "```"); k >= 0 {
			text = text[:k]
		}
	}
	if i := strings.IndexAny(text, "[{"); i > 0 {
		text = text[i:]
	}
	var raw []llmMemoryCandidate
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &raw); err != nil {
		var wrapper struct {
			Memories []llmMemoryCandidate `json:"memories"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(text)), &wrapper) == nil {
			raw = wrapper.Memories
		} else {
			return nil
		}
	}
	var out []llmMemoryCandidate
	for _, c := range raw {
		c.Content = strings.TrimSpace(c.Content)
		if len([]rune(c.Content)) < 6 || len([]rune(c.Content)) > 300 {
			continue
		}
		out = append(out, c)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

// extractMemories extracts and stores memories from a completed turn. With
// memory.llm_extract enabled it asks the tool model, falling back to the
// deterministic heuristics on any failure.
func (cw *ChatWindow) extractMemories(conv *models.Conversation, user, assistant string) {
	if cw.memStore == nil || cw.cfg == nil || !cw.memoryOn() || conv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ws, agent, convID := conv.Workspace, conv.Agent, conv.ID
	var stored []memstore.Memory
	usedLLM := false
	if cw.cfg.LLMExtractOn() {
		resp, err := cw.auxChat(ctx, "memory-extract", conv, []llm.ChatMessage{
			{Role: "system", Content: "从这一轮对话中抽取值得长期记住的新事实、用户偏好、项目信息或决定。只输出 JSON 数组，每项 {\"kind\":\"preference|project|decision|fact\",\"content\":\"...\",\"importance\":0.0-1.0,\"durability\":\"permanent|temporary\",\"tags\":[\"...\"]}；没有值得记住的内容输出 []。不要记录密钥、一次性信息或闲聊。"},
			{Role: "user", Content: "用户：" + user + "\n助手：" + assistant},
		})
		if err == nil && resp != nil {
			cands := parseLLMMemories(resp.Content)
			usedLLM = true
			for _, c := range cands {
				content := cw.redactSecrets(c.Content)
				kind := strings.TrimSpace(c.Kind)
				if kind == "" {
					kind = "fact"
				}
				m, err := cw.memStore.RememberFull(ws, agent, content, kind, convID, c.Importance, c.Durability, c.Tags)
				if err == nil {
					stored = append(stored, m)
				} else {
					log.Printf("[memory] remember: %v", err)
				}
			}
		}
	}
	if !usedLLM {
		cands := memstore.ExtractCandidates(user, assistant)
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
			if m, err := cw.memStore.RememberFull(ws, agent, c.Content, c.Kind, convID, importance, durability, nil); err != nil {
				log.Printf("[memory] remember: %v", err)
			} else {
				stored = append(stored, m)
			}
		}
	}
	if len(stored) > 0 {
		cw.indexMemoryEmbeddings(ctx, stored)
	}
}

// indexMemoryEmbeddings computes and stores vectors for memories when an
// embedding provider is configured.
func (cw *ChatWindow) indexMemoryEmbeddings(ctx context.Context, items []memstore.Memory) error {
	client := cw.embeddingClient()
	if client == nil || len(items) == 0 {
		return nil
	}
	texts := make([]string, 0, len(items))
	targets := make([]memstore.Memory, 0, len(items))
	for _, m := range items {
		if m.EmbedModel == client.Model && len(m.Embedding) > 0 {
			continue
		}
		texts = append(texts, m.Content)
		targets = append(targets, m)
	}
	if len(texts) == 0 {
		return nil
	}
	vecs, err := client.Embed(ctx, texts)
	if err != nil {
		log.Printf("[memory] embed: %v", err)
		return err
	}
	if len(vecs) != len(targets) {
		return fmt.Errorf("返回的向量数量与记忆数量不一致")
	}
	for i, v := range vecs {
		if len(v) == 0 {
			return fmt.Errorf("向量为空")
		}
		if err := cw.memStore.SetEmbeddingFor(targets[i], client.Model, v); err != nil {
			return err
		}
	}
	return nil
}

// backfillMemoryEmbeddings vectors memories that lack embeddings in batches.
func (cw *ChatWindow) backfillMemoryEmbeddings(ctx context.Context) error {
	client := cw.embeddingClient()
	if client == nil || cw.memStore == nil {
		return nil
	}
	for round := 0; round < 10; round++ {
		missing, err := cw.memStore.AllMissingEmbedding(client.Model, 32)
		if err != nil || len(missing) == 0 {
			return err
		}
		if err := cw.indexMemoryEmbeddings(ctx, missing); err != nil {
			return err
		}
		if len(missing) < 32 {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	remaining, err := cw.memStore.AllMissingEmbedding(client.Model, 1)
	if err != nil {
		return err
	}
	if len(remaining) > 0 {
		return fmt.Errorf("本批处理已结束，仍有缺失向量，请再次重建")
	}
	return nil
}

// consolidateMemories runs cleanup/merge, optionally using the tool model for
// borderline duplicate pairs.
func (cw *ChatWindow) consolidateMemories(ctx context.Context) (expired, merged int, err error) {
	if cw.memStore == nil {
		return 0, 0, fmt.Errorf("记忆库不可用")
	}
	if cw.cfg != nil && cw.cfg.ConsolidateLLMOn() {
		mergedText := func(mctx context.Context, a, b memstore.Memory) (string, bool) {
			actx, cancel := context.WithTimeout(mctx, 20*time.Second)
			defer cancel()
			resp, err := cw.auxChat(actx, "memory-merge", nil, []llm.ChatMessage{
				{Role: "system", Content: "合并两条近似记忆为一条简洁准确的中文事实，保留重要细节与标识符，只输出合并后的文本，不要解释。"},
				{Role: "user", Content: "A: " + a.Content + "\nB: " + b.Content},
			})
			if err != nil || resp == nil {
				return "", false
			}
			text := strings.TrimSpace(resp.Content)
			text = strings.Trim(text, "\"'“”「」`")
			if text == "" {
				return "", false
			}
			return text, true
		}
		return cw.memStore.ConsolidateWithLLM(ctx, time.Now(), 30, mergedText)
	}
	return cw.memStore.Consolidate(time.Now(), 30)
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
	var convPtr *models.Conversation
	if len(conv) > 0 {
		convPtr = conv[0]
	}
	scope := func() (string, string, string) {
		if convPtr != nil {
			return convPtr.Workspace, convPtr.Agent, convPtr.ID
		}
		return "", "", ""
	}
	return func(ctx context.Context, args string) (string, error) {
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
			cw.indexMemoryEmbeddings(ctx, []memstore.Memory{m})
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
			items, err := cw.searchMemories(ctx, convPtr, in.Query, topK)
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
