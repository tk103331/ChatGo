// Command runner is ChatGo's lightweight regression eval. It runs key agent
// invariants against local mock providers with no network or Docker required:
//
//	go run ./eval/runner
//
// Exit code is non-zero when any scenario fails, so CI can use it as a gate.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"

	"chatgo/internal/backup"
	"chatgo/internal/board"
	"chatgo/internal/computeruse"
	"chatgo/internal/config"
	"chatgo/internal/embeddings"
	"chatgo/internal/hooks"
	"chatgo/internal/llm"
	"chatgo/internal/memory"
	"chatgo/internal/msgindex"
	"chatgo/internal/promptapps"
	"chatgo/internal/providerauth"
	"chatgo/internal/remotehost"
	"chatgo/internal/snapshot"
	"chatgo/internal/voice"
	"chatgo/pkg/models"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

type scenario struct {
	name string
	run  func() error
}

func main() {
	scenarios := []scenario{
		{"context_projection_replays_tools", evalProjection},
		{"compaction_reduces_context", evalCompaction},
		{"streaming_response_collects_chunks", evalStreaming},
		{"provider_group_fallback", evalGroupFallback},
		{"crash_recovery_keeps_partial_reply", evalRecovery},
		{"memory_extract_and_scope", evalMemory},
		{"hooks_block_tool", evalHooks},
		{"workspace_snapshot_restore", evalSnapshot},
		{"board_card_lifecycle", evalBoard},
		{"message_version_branch", evalVersionBranch},
		{"message_index_search", evalMessageIndex},
		{"model_capability_cost", evalModelCaps},
		{"prompt_app_render", evalPromptApp},
		{"snapshot_diff_file_restore", evalSnapshotDiff},
		{"memory_consolidate", evalMemoryConsolidate},
		{"voice_http_roundtrip", evalVoiceHTTP},
		{"computeruse_command_build", evalComputerUse},
		{"remotehost_command_build", evalRemoteHost},
		{"autobackup_export", evalAutoBackup},
		{"react_agent_tool_loop", evalReactToolLoop},
		{"embeddings_vector_search", evalEmbeddings},
		{"compile_oauth_device_flow", evalProviderOAuth},
	}
	failed := 0
	for _, sc := range scenarios {
		err := sc.run()
		if err != nil {
			failed++
			fmt.Printf("FAIL %-42s %v\n", sc.name, err)
		} else {
			fmt.Printf("PASS %-42s\n", sc.name)
		}
	}
	fmt.Printf("\n%d/%d scenarios passed\n", len(scenarios)-failed, len(scenarios))
	if failed > 0 {
		os.Exit(1)
	}
}

func sseServer(chunks []string, status int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != 0 && status != http.StatusOK {
			http.Error(w, "mock error", status)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, c := range chunks {
			payload := map[string]any{
				"id": "mock", "object": "chat.completion.chunk",
				"choices": []map[string]any{{"index": 0, "delta": map[string]any{"content": c}, "finish_reason": nil}},
			}
			b, _ := json.Marshal(payload)
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
}

func tempDir() string {
	d, _ := os.MkdirTemp("", "chatgo-eval-*")
	return d
}

func mockProvider(url string) config.Provider {
	return config.Provider{
		Name: "mock", Type: config.ProviderTypeCustom, APIType: "openai",
		APIKey: "test", BaseURL: url, Model: "mock-model", Enabled: true,
	}
}

func evalProjection() error {
	conv := &models.Conversation{Messages: []models.Message{
		{ID: "u1", Role: "user", Content: "read file", Seq: 1},
		{ID: "a1", Role: "assistant", Content: "done", Seq: 2, Segments: []models.Segment{
			{Kind: "text", Text: "checking"},
			{Kind: "tool", ToolCall: &models.ToolCall{ID: "c1", Name: "filesystem", Arguments: `{"path":"a.txt"}`, Result: "hello"}},
			{Kind: "text", Text: "the file says hello"},
		}},
	}}
	msgs := llm.ProjectConversation(conv, len(conv.Messages), llm.DefaultProjectOptions())
	sawToolCall, sawToolResult := false, false
	for _, m := range msgs {
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			sawToolCall = true
		}
		if m.Role == "tool" && m.ToolCallID == "c1" && strings.Contains(m.Content, "hello") {
			sawToolResult = true
		}
	}
	if !sawToolCall || !sawToolResult {
		return fmt.Errorf("tool history not replayed: %+v", msgs)
	}
	return nil
}

func evalCompaction() error {
	srv := sseServer([]string{"summary text"}, 0)
	defer srv.Close()
	client, err := llm.NewClient(mockProvider(srv.URL))
	if err != nil {
		return err
	}
	conv := &models.Conversation{}
	for i := 0; i < 12; i++ {
		u := conv.NewHumanMessage(fmt.Sprintf("u%d", i), strings.Repeat("question ", 40), time.Now())
		a := conv.NewAgentMessage(fmt.Sprintf("a%d", i), "", "", time.Now())
		a.Content = strings.Repeat("answer ", 40)
		conv.Messages = append(conv.Messages, u, a)
	}
	before := llm.EstimateMessagesTokens(llm.ProjectConversation(conv, len(conv.Messages), llm.DefaultProjectOptions()))
	input, ok := llm.SummaryInput(conv, len(conv.Messages), 2)
	if !ok {
		return fmt.Errorf("no compaction input")
	}
	sys, usr := llm.BuildCompactionRequest(input.Older)
	resp, err := client.Chat(context.Background(), []llm.ChatMessage{{Role: "system", Content: sys}, {Role: "user", Content: usr}}, func(string) {})
	if err != nil || resp == nil || strings.TrimSpace(resp.Content) == "" {
		return fmt.Errorf("summary request failed: %v %+v", err, resp)
	}
	conv.ContextSummary = resp.Content
	conv.ContextSummaryThrough = input.ThroughSeq
	conv.ContextSummaryLastID = input.LastID
	after := llm.EstimateMessagesTokens(llm.ProjectConversation(conv, len(conv.Messages), llm.DefaultProjectOptions()))
	if after >= before {
		return fmt.Errorf("compaction did not reduce tokens: before=%d after=%d", before, after)
	}
	projected := llm.ProjectConversation(conv, len(conv.Messages), llm.DefaultProjectOptions())
	if len(projected) == 0 || !strings.Contains(projected[0].Content, "summary text") {
		return fmt.Errorf("summary not injected")
	}
	return nil
}

func evalStreaming() error {
	srv := sseServer([]string{"hello ", "world"}, 0)
	defer srv.Close()
	client, err := llm.NewClient(mockProvider(srv.URL))
	if err != nil {
		return err
	}
	var got strings.Builder
	resp, err := client.Chat(context.Background(), []llm.ChatMessage{{Role: "user", Content: "hi"}}, func(chunk string) {
		got.WriteString(chunk)
	})
	if err != nil {
		return err
	}
	if got.String() != "hello world" || resp.Content != "hello world" {
		return fmt.Errorf("stream chunks=%q resp=%q", got.String(), resp.Content)
	}
	return nil
}

func evalGroupFallback() error {
	bad := sseServer(nil, http.StatusInternalServerError)
	defer bad.Close()
	ok := sseServer([]string{"ok"}, 0)
	defer ok.Close()
	providers := []config.Provider{
		mockProvider(bad.URL),
		mockProvider(ok.URL),
	}
	providers[0].Name = "bad"
	providers[1].Name = "good"
	g := config.ProviderGroup{
		Name: "g", Strategy: config.StrategyFallback, Enabled: true,
		Members: []config.GroupMember{
			{Provider: "bad", Models: []string{"m"}},
			{Provider: "good", Models: []string{"m"}},
		},
	}
	gc, err := llm.NewGroupClient(g, providers)
	if err != nil {
		return err
	}
	resp, err := gc.ChatNonBlocking(context.Background(), []llm.ChatMessage{{Role: "user", Content: "hi"}})
	if err != nil || resp.Content != "ok" {
		return fmt.Errorf("fallback failed: %v %+v", err, resp)
	}
	return nil
}

func evalRecovery() error {
	dir := tempDir()
	cm, err := models.NewConversationManagerAt(dir)
	if err != nil {
		return err
	}
	now := time.Now()
	conv := &models.Conversation{
		ID: "c1", Title: "t", Provider: "p", Model: "m", CreatedAt: now, UpdatedAt: now,
		Messages: []models.Message{
			{ID: "u1", Role: "user", Content: "hi"},
			{ID: "a1", Role: "assistant", Content: "partial", Streaming: true},
		},
	}
	if err := cm.SaveConversation(conv); err != nil {
		return err
	}
	if err := cm.RecoverInterrupted(); err != nil {
		return err
	}
	got, err := cm.LoadConversation("c1")
	if err != nil {
		return err
	}
	if got.Messages[1].Streaming || !got.Messages[1].Stopped || got.Messages[1].Content != "partial" {
		return fmt.Errorf("recovery wrong: %+v", got.Messages[1])
	}
	return nil
}

func evalMemory() error {
	st, err := memory.Open(filepath.Join(tempDir(), "memory.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	if _, err := st.Remember("/a", "", "以后请使用中文回答", "preference", "c1"); err != nil {
		return err
	}
	got, err := st.Search("/a", "", "中文", 5)
	if err != nil || len(got) == 0 {
		return fmt.Errorf("memory search failed: %v %+v", err, got)
	}
	other, _ := st.Search("/b", "", "中文", 5)
	if len(other) != 0 {
		return fmt.Errorf("memory leaked across workspace")
	}
	if len(memory.ExtractCandidates("记住：部署目录是 /srv/app", "")) == 0 {
		return fmt.Errorf("extraction returned nothing")
	}
	return nil
}

func evalHooks() error {
	dir := tempDir()
	path := filepath.Join(dir, "hooks.json")
	cfg := `{"hooks":{"PreToolUse":[{"matcher":".*","hooks":[{"type":"command","command":"exit 2"}]}]}}`
	if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
		return err
	}
	res, err := hooks.New(path).Run(context.Background(), "PreToolUse", "commandline", map[string]any{})
	if err != nil || !res.Blocked {
		return fmt.Errorf("hook did not block: %+v %v", res, err)
	}
	return nil
}

func evalSnapshot() error {
	ws, base := tempDir(), tempDir()
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("v1"), 0o644); err != nil {
		return err
	}
	st, err := snapshot.Open(ws, base)
	if err != nil {
		return err
	}
	snap, err := st.Create("before", "m1")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("v2"), 0o644); err != nil {
		return err
	}
	if err := st.Restore(snap.ID); err != nil {
		return err
	}
	b, _ := os.ReadFile(filepath.Join(ws, "a.txt"))
	if string(b) != "v1" {
		return fmt.Errorf("snapshot restore failed: %q", b)
	}
	return nil
}

func evalBoard() error {
	st := board.NewStore(filepath.Join(tempDir(), "board.json"))
	c, err := st.AddCard("task", "body", "/w", "")
	if err != nil {
		return err
	}
	if _, err := st.Move(c.ID, board.ColumnDoing); err != nil {
		return err
	}
	b, err := st.Load()
	if err != nil || len(b.Cards) != 1 || b.Cards[0].Column != board.ColumnDoing {
		return fmt.Errorf("board move failed: %+v %v", b, err)
	}
	return nil
}

func evalVersionBranch() error {
	conv := &models.Conversation{ID: "c1"}
	now := time.Now()
	u := conv.NewHumanMessage("u1", "q", now)
	a := conv.NewAgentMessage("a1", "", "", now)
	a.Content = "old"
	conv.Messages = []models.Message{u, a}
	rep := conv.NewAgentMessage("a2", "", "", now)
	rep.Content = "new"
	if !conv.BranchRegenerate(1, rep) || len(conv.Versions("a2")) != 2 {
		return fmt.Errorf("regenerate did not keep versions")
	}
	if !conv.SwitchVersion("a1") || conv.Messages[1].Content != "old" {
		return fmt.Errorf("switch back failed: %+v", conv.Messages)
	}
	return nil
}

func evalMessageIndex() error {
	ix, err := msgindex.Open(filepath.Join(tempDir(), "messages.db"))
	if err != nil {
		return err
	}
	defer ix.Close()
	conv := &models.Conversation{ID: "c1", Title: "部署手册", Messages: []models.Message{
		{ID: "m1", Role: "user", Content: "如何部署 kubernetes 服务"},
	}}
	if err := ix.IndexConversation(conv); err != nil {
		return err
	}
	hits, err := ix.Search("kubernetes", 5)
	if err != nil || len(hits) != 1 {
		return fmt.Errorf("index search failed: %v %+v", err, hits)
	}
	return nil
}

func evalModelCaps() error {
	cfg := &config.Config{}
	info := cfg.LookupModelCapability("openai", "gpt-4o-mini")
	if info.ContextWindow == 0 || info.Cost(1000000, 0, 0) <= 0 {
		return fmt.Errorf("capability lookup failed: %+v", info)
	}
	return nil
}

func evalPromptApp() error {
	if ops := promptapps.Placeholders("翻译 {{text}} 到 {{lang}}"); len(ops) != 2 {
		return fmt.Errorf("placeholders = %v", ops)
	}
	out := promptapps.Render("翻译 {{text}} 到 {{lang}}", map[string]string{"text": "你好", "lang": "英文"})
	if !strings.Contains(out, "你好") || !strings.Contains(out, "英文") {
		return fmt.Errorf("render = %q", out)
	}
	return nil
}

func evalSnapshotDiff() error {
	ws, base := tempDir(), tempDir()
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("v1"), 0o644); err != nil {
		return err
	}
	st, err := snapshot.Open(ws, base)
	if err != nil {
		return err
	}
	snap, err := st.Create("s", "m")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("v2"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(ws, "new.txt"), []byte("new"), 0o644); err != nil {
		return err
	}
	diff, err := st.Diff(snap.ID)
	if err != nil || len(diff.Modified) != 1 || len(diff.Added) != 1 {
		return fmt.Errorf("diff = %+v err=%v", diff, err)
	}
	if err := st.RestoreFile(snap.ID, "a.txt", false); err != nil {
		return err
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "a.txt")); string(b) != "v1" {
		return fmt.Errorf("single-file restore failed: %q", b)
	}
	return nil
}

func evalMemoryConsolidate() error {
	st, err := memory.Open(filepath.Join(tempDir(), "memory.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	if _, err := st.RememberFull("/w", "", "部署服务使用 docker compose 配置", "project", "c1", 0.6, "permanent", []string{"a"}); err != nil {
		return err
	}
	if _, err := st.RememberFull("/w", "", "部署服务使用 docker compose 配置文件", "project", "c2", 0.9, "permanent", []string{"b"}); err != nil {
		return err
	}
	expired, merged, err := st.Consolidate(time.Now(), 30)
	if err != nil || expired != 0 || merged != 1 {
		return fmt.Errorf("consolidate expired=%d merged=%d err=%v", expired, merged, err)
	}
	return nil
}

func evalVoiceHTTP() error {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/audio/speech":
			_, _ = w.Write([]byte("mp3"))
		case "/v1/audio/transcriptions":
			_, _ = w.Write([]byte(`{"text":"hi"}`))
		}
	}))
	defer srv.Close()
	played := ""
	svc := &voice.Service{TTSProvider: "x", TTSBaseURL: srv.URL + "/v1", PlayFile: func(ctx context.Context, p string) error {
		b, _ := os.ReadFile(p)
		played = string(b)
		return nil
	}}
	if err := svc.Speak(context.Background(), "hello"); err != nil || played != "mp3" {
		return fmt.Errorf("tts: %v %q", err, played)
	}
	p := filepath.Join(tempDir(), "a.mp3")
	_ = os.WriteFile(p, []byte("x"), 0o644)
	stt := &voice.Service{STTProvider: "x", STTBaseURL: srv.URL + "/v1"}
	if text, err := stt.Transcribe(context.Background(), p); err != nil || text != "hi" {
		return fmt.Errorf("stt: %v %q", err, text)
	}
	return nil
}

func evalComputerUse() error {
	calls := 0
	svc := &computeruse.Service{Run: func(ctx context.Context, name string, args ...string) (string, error) {
		calls++
		return "", nil
	}}
	if err := svc.Click(context.Background(), 1, 2); err != nil {
		return err
	}
	if err := svc.Key(context.Background(), "cmd+c"); err != nil {
		return err
	}
	if calls != 2 {
		return fmt.Errorf("calls = %d", calls)
	}
	return nil
}

func evalRemoteHost() error {
	var cmdline string
	svc := remotehost.New([]config.RemoteHost{{Name: "h", Host: "example", User: "u", Workdir: "/w"}})
	svc.Run = func(ctx context.Context, name string, args ...string) (string, error) {
		cmdline = name + " " + strings.Join(args, " ")
		return "ok", nil
	}
	if _, err := svc.Exec(context.Background(), "h", "ls"); err != nil {
		return err
	}
	if !strings.Contains(cmdline, "ssh") || !strings.Contains(cmdline, "u@example") {
		return fmt.Errorf("cmd = %q", cmdline)
	}
	return nil
}

func evalAutoBackup() error {
	src, dir := tempDir(), tempDir()
	if err := os.WriteFile(filepath.Join(src, "config.yaml"), []byte("a: 1"), 0o644); err != nil {
		return err
	}
	if _, err := backup.AutoBackupDir(src, dir, 2); err != nil {
		return err
	}
	return nil
}

type evalEchoTool struct{ called bool }

func (e *evalEchoTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "echo", Desc: "echo text",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"text": {Type: schema.String, Desc: "text to echo", Required: true},
		}),
	}, nil
}

func (e *evalEchoTool) InvokableRun(ctx context.Context, args string, opts ...tool.Option) (string, error) {
	e.called = true
	var in struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	return "echo:" + in.Text, nil
}

func evalReactToolLoop() error {
	step := 0
	toolSawResult := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		step++
		w.Header().Set("Content-Type", "text/event-stream")
		if !strings.Contains(string(body), `"role":"tool"`) {
			chunks := []string{
				`{"id":"x","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"echo","arguments":"{\"text\":\"ping\"}"}}]},"finish_reason":null}]}`,
				`{"id":"x","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
			}
			for _, c := range chunks {
				fmt.Fprintf(w, "data: %s\n\n", c)
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		if strings.Contains(string(body), "echo:ping") {
			toolSawResult = true
		}
		for _, c := range []string{"final: ", "ping"} {
			payload, _ := json.Marshal(map[string]any{
				"id": "x", "object": "chat.completion.chunk", "created": 1, "model": "m",
				"choices": []map[string]any{{"index": 0, "delta": map[string]any{"content": c}, "finish_reason": nil}},
			})
			fmt.Fprintf(w, "data: %s\n\n", payload)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	echo := &evalEchoTool{}
	rc, err := llm.NewReactClientWithEinoTools(mockProvider(srv.URL), []tool.BaseTool{echo}, &llm.ReactAgentConfig{MaxStep: 3})
	if err != nil {
		return err
	}
	var streamed strings.Builder
	resp, err := rc.Chat(context.Background(), []llm.ChatMessage{{Role: "user", Content: "call echo"}}, func(s string) {
		streamed.WriteString(s)
	}, nil)
	if err != nil {
		return err
	}
	if !echo.called || !toolSawResult || resp == nil || !strings.Contains(resp.Content, "ping") {
		return fmt.Errorf("tool loop failed: called=%v sawResult=%v resp=%+v step=%d", echo.called, toolSawResult, resp, step)
	}
	return nil
}

func evalEmbeddings() error {
	vecs := [][]float32{{1, 0}, {0.9, 0.1}}
	if embeddings.Cosine(vecs[0], vecs[1]) < 0.9 {
		return fmt.Errorf("cosine too low")
	}
	return nil
}

func evalProviderOAuth() error {
	p := &config.Provider{Name: "x", OAuth: &config.ProviderOAuthConfig{AccessToken: "tok", ExpiresAt: time.Now().Add(time.Hour)}}
	tok, err := providerauth.EnsureToken(context.Background(), p, nil)
	if err != nil || tok != "tok" {
		return fmt.Errorf("token ensure: %q %v", tok, err)
	}
	return nil
}
