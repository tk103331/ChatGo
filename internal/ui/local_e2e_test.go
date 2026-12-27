package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"chatgo/internal/board"
	"chatgo/internal/config"
	memstore "chatgo/internal/memory"
	"chatgo/pkg/models"
)

func TestE2EVerifyToolModelAndSettings(t *testing.T) {
	isolateHome(t)
	var got bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = true
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"x","object":"chat.completion","created":1,"model":"gpt-4","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":1,"total_tokens":6}}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	cw := worktreeWindow(t, dir)
	cw.cfg.Providers = []config.Provider{{Name: "OpenAI", Type: config.ProviderTypeOpenAI, APIKey: "k", BaseURL: srv.URL, Model: "gpt-4", Models: []string{"gpt-4"}, Enabled: true}}
	cw.provider, cw.model = "OpenAI", "gpt-4"
	cw.section = sectionSettings
	cw.settings.tab = settingsGeneralTab
	tr := cw.tester(1200, 900, "测试工具模型")
	if err := tr.Click("测试工具模型"); err != nil {
		t.Fatal(err)
	}
	cw.waitFor("tool model test", func() bool {
		return strings.Contains(cw.settings.generalTest, "测试通过")
	})
	if !got {
		t.Fatal("mock model endpoint was not called")
	}
	t.Logf("tool model result: %s", cw.settings.generalTest)
}

func TestE2EVerifyBrowserRelayToggle(t *testing.T) {
	isolateHome(t)
	cw := worktreeWindow(t, t.TempDir())
	cw.cfg.BrowserRelay.Listen = "127.0.0.1:0"
	cw.section = sectionSettings
	cw.settings.tab = settingsBrowserTab
	tr := cw.tester(1200, 900, "启用浏览器中继")
	clickSwitch(t, tr, "启用浏览器中继")
	cw.waitFor("browser relay start", func() bool { return cw.browserHub != nil })
	defer cw.stopBrowserRelay()
	if !cw.cfg.BrowserRelay.Enabled || cw.cfg.BrowserRelay.Token == "" {
		t.Fatalf("relay settings not saved: %+v", cw.cfg.BrowserRelay)
	}
	saved, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !saved.BrowserRelay.Enabled || saved.BrowserRelay.Token != cw.cfg.BrowserRelay.Token {
		t.Fatalf("persisted relay = %+v", saved.BrowserRelay)
	}
	t.Logf("browser relay started: %s", cw.settings.browserMsg)
}

func TestE2EVerifyDataBackupButton(t *testing.T) {
	home := isolateHome(t)
	cw := worktreeWindow(t, t.TempDir())
	backupDir := filepath.Join(home, "backups")
	cw.cfg.AutoBackup.Dir = backupDir
	cw.cfg.AutoBackup.Keep = 3
	cw.section = sectionSettings
	cw.settings.tab = settingsDataTab
	tr := cw.tester(1200, 900, "立即备份")
	if err := tr.Click("立即备份"); err != nil {
		t.Fatal(err)
	}
	cw.waitFor("backup", func() bool { return strings.Contains(cw.settings.dataStatus, "已备份到") })
	entries, err := os.ReadDir(backupDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("no backup created: %v %v", entries, err)
	}
	t.Logf("backup result: %s", cw.settings.dataStatus)
}

func TestE2EVerifyApprovalDensityAndMemoryToggles(t *testing.T) {
	home := isolateHome(t)
	cw := worktreeWindow(t, t.TempDir())
	cw.section = sectionSettings
	cw.settings.tab = settingsToolsTab
	tr := cw.tester(1200, 900, "全部询问")
	if err := tr.Click("全部询问"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	tr.Frame()
	if cw.cfg.ToolApproval != "all" {
		t.Fatalf("approval mode = %q", cw.cfg.ToolApproval)
	}
	cw.settings.tab = settingsAppearanceTab
	tr = cw.tester(1200, 900, "舒适")
	if err := tr.Click("舒适"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if cw.cfg.Density != "comfortable" {
		t.Fatalf("density = %q", cw.cfg.Density)
	}
	cw.settings.tab = settingsMemoryTab
	tr = cw.tester(1200, 900, "启用长期记忆")
	clickSwitch(t, tr, "启用长期记忆")
	tr.Frame()
	tr.Frame()
	if cw.cfg.MemoryOn() {
		t.Fatal("memory switch did not turn off")
	}
	data, err := os.ReadFile(filepath.Join(home, ".chatgo", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tool_approval: all", "density: comfortable", "memory_enabled: false"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("saved config lacks %q:\n%s", want, data)
		}
	}
	t.Log("approval, density and memory settings persisted")
}

func sseChildServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, payload := range []string{
			`{"id":"x","object":"chat.completion.chunk","created":1,"model":"gpt-4","choices":[{"index":0,"delta":{"role":"assistant","content":"child "},"finish_reason":null}]}`,
			`{"id":"x","object":"chat.completion.chunk","created":1,"model":"gpt-4","choices":[{"index":0,"delta":{"content":"answer"},"finish_reason":null}]}`,
			`{"id":"x","object":"chat.completion.chunk","created":1,"model":"gpt-4","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		} {
			fmt.Fprintf(w, "data: %s\n\n", payload)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
}

func TestE2EVerifyAsyncSubagentLifecycle(t *testing.T) {
	home := isolateHome(t)
	srv := sseChildServer(t)
	defer srv.Close()
	cw := worktreeWindow(t, t.TempDir())
	cm, err := models.NewConversationManagerAt(filepath.Join(home, "convs"))
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.cfg.Providers = []config.Provider{{Name: "OpenAI", Type: config.ProviderTypeOpenAI, APIKey: "k", BaseURL: srv.URL, Model: "gpt-4", Models: []string{"gpt-4"}, Enabled: true}}
	cw.provider, cw.model = "OpenAI", "gpt-4"
	parent := &models.Conversation{ID: "parent1", Title: "Parent", Provider: "OpenAI", Model: "gpt-4"}
	if err := cm.SaveConversation(parent); err != nil {
		t.Fatal(err)
	}
	call := func(args string) string {
		t.Helper()
		out, err := cw.subagentTool(nil, parent)(context.Background(), args)
		if err != nil {
			t.Fatalf("subagent %s: %v", args, err)
		}
		return out
	}
	spawn := call(`{"action":"spawn","task":"child task"}`)
	childID := ""
	if i := strings.Index(spawn, "会话 ID: "); i >= 0 {
		rest := spawn[i+len("会话 ID: "):]
		if j := strings.IndexAny(rest, "\n]"); j >= 0 {
			childID = rest[:j]
		}
	}
	if childID == "" {
		t.Fatalf("no child id in spawn result: %q", spawn)
	}
	cw.waitFor("async subagent finish", func() bool {
		out, err := cw.subagentTool(nil, parent)(context.Background(), `{"action":"read","id":"`+childID+`"}`)
		return err == nil && strings.Contains(out, "状态：done") && strings.Contains(out, "child answer")
	})
	if out := call(`{"action":"list"}`); !strings.Contains(out, childID) || !strings.Contains(out, "done") {
		t.Fatalf("list = %q", out)
	}
	if out := call(`{"action":"wait","timeout_seconds":2}`); !strings.Contains(out, "child answer") {
		t.Fatalf("wait = %q", out)
	}
	// A send starts another turn on the same child conversation.
	if out := call(`{"action":"send","id":"` + childID + `","task":"follow up"}`); !strings.Contains(out, "已发送") {
		t.Fatalf("send = %q", out)
	}
	cw.waitFor("subagent send turn finish", func() bool {
		out, err := cw.subagentTool(nil, parent)(context.Background(), `{"action":"wait","ids":["`+childID+`"],"timeout_seconds":3}`)
		return err == nil && strings.Contains(out, "done") && strings.Contains(out, "child answer")
	})
	// Parent gets the completion notice persisted.
	cw.waitFor("parent notice", func() bool {
		loaded, err := cm.LoadConversation(parent.ID)
		if err != nil {
			return false
		}
		for _, m := range loaded.Messages {
			if m.Role == "system" && strings.Contains(m.Content, "[子代理已完成]") {
				return true
			}
		}
		return false
	})
	t.Logf("child %s lifecycle ok", childID)
}

func TestE2EVerifyBoardAutoParallel(t *testing.T) {
	home := isolateHome(t)
	srv := sseChildServer(t)
	defer srv.Close()
	cw := worktreeWindow(t, t.TempDir())
	cm, err := models.NewConversationManagerAt(filepath.Join(home, "convs"))
	if err != nil {
		t.Fatal(err)
	}
	cw.convManager = cm
	cw.cfg.Providers = []config.Provider{{Name: "OpenAI", Type: config.ProviderTypeOpenAI, APIKey: "k", BaseURL: srv.URL, Model: "gpt-4", Models: []string{"gpt-4"}, Enabled: true}}
	cw.provider, cw.model = "OpenAI", "gpt-4"
	store := board.NewStore(filepath.Join(home, "board.json"))
	cw.board.store = store
	cw.board.loaded = true
	if err := store.SetParallel(1); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddCard("card one", "task one", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddCard("card two", "task two", "", ""); err != nil {
		t.Fatal(err)
	}
	cw.refreshBoard()
	cw.boardAutoRun()
	cw.waitFor("board auto parallel cards review", func() bool {
		b, err := store.Load()
		if err != nil || len(b.Cards) != 2 {
			return false
		}
		for _, c := range b.Cards {
			if c.Column != board.ColumnReview || c.ConvID == "" || c.LastReply == "" {
				return false
			}
		}
		return true
	})
	b, _ := store.Load()
	for _, c := range b.Cards {
		t.Logf("card %s column=%s conv=%s reply=%q", c.Title, c.Column, c.ConvID, c.LastReply)
	}
}

func TestE2EVerifyMemoryIntelligence(t *testing.T) {
	home := isolateHome(t)
	var chatCalls, embedCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/embeddings") {
			embedCalls++
			raw := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(raw)
			var req struct {
				Input []string `json:"input"`
			}
			_ = json.Unmarshal(raw, &req)
			data := make([]map[string]any, len(req.Input))
			for i := range req.Input {
				data[i] = map[string]any{"index": i, "embedding": []float32{1, 0}}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/chat/completions") {
			chatCalls++
			raw := make([]byte, r.ContentLength)
			_, _ = r.Body.Read(raw)
			body := string(raw)
			content := "OK"
			switch {
			case strings.Contains(body, "长期记住"):
				content = `[{"kind":"preference","content":"用户偏好暗色主题","importance":0.8,"durability":"permanent","tags":["ui"]}]`
			case strings.Contains(body, "改写"):
				content = "暗色 主题 偏好"
			case strings.Contains(body, "合并两条近似记忆"):
				content = "deploy service with docker compose (merged)"
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "chat1", "object": "chat.completion", "created": 1, "model": "gpt-4",
				"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": content}, "finish_reason": "stop"}},
				"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	cw := worktreeWindow(t, t.TempDir())
	cw.cfg.Providers = []config.Provider{{
		Name: "OpenAI", Type: config.ProviderTypeOpenAI, APIKey: "k", BaseURL: srv.URL + "/v1",
		Model: "gpt-4", Models: []string{"gpt-4"}, Enabled: true,
	}}
	cw.cfg.ToolModel = "OpenAI::gpt-4"
	yes := true
	cw.cfg.Memory.LLMExtract = &yes
	cw.cfg.Memory.QueryRewrite = &yes
	cw.cfg.Memory.ConsolidateLLM = &yes
	cw.cfg.Memory.EmbeddingProvider = "OpenAI"
	cw.cfg.Memory.EmbeddingModel = "emb-1"
	cw.cfg.Memory.MinSimilarity = 0.25
	store, err := memstore.Open(filepath.Join(home, "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cw.memStore = store
	conv := &models.Conversation{ID: "c1", Workspace: "/w"}
	cw.extractMemories(conv, "请记住我喜欢暗色主题", "好的")
	items, err := store.All(10)
	if err != nil || len(items) != 1 || items[0].Content != "用户偏好暗色主题" || len(items[0].Tags) != 1 || items[0].Tags[0] != "ui" {
		t.Fatalf("llm extraction result = %+v err=%v", items, err)
	}
	if items[0].EmbedModel != "emb-1" || len(items[0].Embedding) == 0 {
		t.Fatalf("memory was not embedded: model=%q vec=%v", items[0].EmbedModel, items[0].Embedding)
	}
	if got := cw.rewriteMemoryQuery(context.Background(), conv, "随便问问"); got != "暗色 主题 偏好" {
		t.Fatalf("rewrite = %q", got)
	}
	found, err := cw.searchMemories(context.Background(), conv, "nothing", 5)
	if err != nil || len(found) == 0 || found[0].Content != "用户偏好暗色主题" {
		t.Fatalf("hybrid search = %+v err=%v", found, err)
	}
	_, _ = store.RememberFull("/w", "", "deploy service with docker compose production", "project", "", 0.5, "permanent", nil)
	_, _ = store.RememberFull("/w", "", "deploy service with docker compose staging", "project", "", 0.5, "permanent", nil)
	expired, merged, err := cw.consolidateMemories(context.Background())
	if err != nil || merged < 1 {
		t.Fatalf("llm consolidate: expired=%d merged=%d err=%v", expired, merged, err)
	}
	all, _ := store.All(20)
	sawMerged := false
	for _, m := range all {
		if strings.Contains(m.Content, "merged") {
			sawMerged = true
		}
	}
	if !sawMerged {
		t.Fatalf("merged content missing: %+v", all)
	}
	if chatCalls == 0 || embedCalls == 0 {
		t.Fatalf("mock calls chat=%d embed=%d", chatCalls, embedCalls)
	}
	t.Logf("memory intelligence ok (chat=%d embed=%d)", chatCalls, embedCalls)
}
