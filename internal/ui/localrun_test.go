package ui

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/webui"
	"chatgo/pkg/models"
)

func TestDesktopStreamReservesSharedRuntimeState(t *testing.T) {
	cw := testWindow()
	cw.dispatch = func(f func()) { f() }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !cw.beginStream("c1", "m1", cancel) {
		t.Fatal("beginStream should acquire the shared reservation")
	}
	if !cw.runtimeState().Running("c1") || !cw.streamingConv("c1") {
		t.Fatal("desktop stream not visible in shared runtime state")
	}
	if !cw.runtimeState().Cancel("c1") || ctx.Err() == nil {
		t.Fatal("listener cancel did not reach the desktop stream")
	}
	if cw.runtimeState().Running("c1") || cw.streamingConv("c1") || cw.streamingMsg("m1") {
		t.Fatal("cancelled desktop stream still holds its reservation")
	}
}

func TestDesktopRunVisibleToWebAndBlocksSend(t *testing.T) {
	cw := testWindow()
	conv := &models.Conversation{ID: "c1"}
	cw.cur = conv
	cw.draft = "hello"
	var canceled bool
	lease, ok := cw.runtimeState().ReserveSession("c1", func() { canceled = true })
	if !ok {
		t.Fatal("reserve failed")
	}
	defer lease.Release()

	if !cw.streamingConv("c1") || !cw.streamingCur() {
		t.Fatal("desktop does not see the foreign run")
	}
	cw.sendDraft()
	if len(conv.Messages) != 0 || cw.draft != "hello" {
		t.Fatal("sendDraft started while another listener owns the conversation")
	}
	cw.cancelConvStreams("c1")
	if !canceled {
		t.Fatal("stop action did not cancel the foreign run")
	}
}

func TestDesktopStreamVisibleThroughWebServer(t *testing.T) {
	cw := webTestWindow(t)
	cw.cfg.WebToken = "test-token"
	cw.cfg.Providers = []config.Provider{{
		Name: "Local", Type: config.ProviderTypeOllama, Model: "llama3",
		Models: []string{"llama3"}, Enabled: true, BaseURL: "http://127.0.0.1:1",
	}}
	cw.cfg.CurrentProvider = "Local"
	cm := cw.convManager
	conv, err := cm.CreateConversation("桌面会话", "Local", "llama3")
	if err != nil {
		t.Fatal(err)
	}
	if err := cm.SaveConversation(conv); err != nil {
		t.Fatal(err)
	}
	srv, err := webui.NewServerWithState(cw.cfg, cm, "", cw.WebRuntime(), cw.runtimeState())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	cw.dispatch = func(f func()) { f() }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !cw.beginStream(conv.ID, "reply-1", cancel) {
		t.Fatal("desktop stream did not start")
	}

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	do := func(method, path, body string) (int, string) {
		req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer test-token")
		req.Header.Set("Content-Type", "application/json")
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data)
	}
	if code, body := do(http.MethodGet, "/api/sessions/"+conv.ID, ""); code != http.StatusOK ||
		!strings.Contains(body, `"running":true`) {
		t.Fatalf("desktop stream not visible: %d %s", code, body)
	}
	if code, _ := do(http.MethodPost, "/api/sessions/"+conv.ID+"/messages", `{"text":"hi"}`); code != http.StatusConflict {
		t.Fatalf("web started a duplicate run: %d", code)
	}
	if code, body := do(http.MethodPost, "/api/sessions/"+conv.ID+"/cancel", ""); code != http.StatusOK {
		t.Fatalf("cancel failed: %d %s", code, body)
	}
	if ctx.Err() == nil {
		t.Fatal("web cancel did not reach the desktop stream")
	}
	if cw.runtimeState().Running(conv.ID) {
		t.Fatal("cancelled desktop stream still holds the shared reservation")
	}
}

func TestDesktopStreamPublishesThrottledSnapshot(t *testing.T) {
	cw := webTestWindow(t)
	cw.cfg.WebToken = "test-token"
	cw.cfg.Providers = []config.Provider{{
		Name: "Local", Type: config.ProviderTypeOllama, Model: "llama3",
		Models: []string{"llama3"}, Enabled: true, BaseURL: "http://127.0.0.1:1",
	}}
	cw.cfg.CurrentProvider = "Local"
	cm := cw.convManager
	conv, err := cm.CreateConversation("桌面会话", "Local", "llama3")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	conv.Messages = append(conv.Messages,
		conv.NewHumanMessage("u1", "问题", now),
		conv.NewAgentMessage("r1", "agent:Test", "Test", now))
	if err := cm.SaveConversation(conv); err != nil {
		t.Fatal(err)
	}
	srv, err := webui.NewServerWithState(cw.cfg, cm, "", cw.WebRuntime(), cw.runtimeState())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	get := func() string {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/sessions/"+conv.ID, nil)
		req.Header.Set("Authorization", "Bearer test-token")
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return string(data)
	}
	cw.dispatch = func(f func()) { f() }
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !cw.beginStream(conv.ID, "r1", cancel) {
		t.Fatal("beginStream failed")
	}
	conv.Messages[1].Content = "第一段"
	cw.syncLocalRun(conv)
	if body := get(); !strings.Contains(body, `"content":"第一段"`) {
		t.Fatalf("first live snapshot missing: %s", body)
	}
	conv.Messages[1].Content = "第二段"
	cw.syncLocalRun(conv)
	if body := get(); strings.Contains(body, `"content":"第二段"`) {
		t.Fatalf("snapshot was not throttled: %s", body)
	}
	time.Sleep(210 * time.Millisecond)
	cw.syncLocalRun(conv)
	if body := get(); !strings.Contains(body, `"content":"第二段"`) {
		t.Fatalf("throttled snapshot did not update: %s", body)
	}
}

func TestAutoTaskUsesSharedLeaseAndStops(t *testing.T) {
	cw := webTestWindow(t)
	cw.autoRunning = map[string]bool{}
	requested := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requested <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer func() {
		close(release)
		srv.Close()
	}()
	cw.cfg.Providers = []config.Provider{{
		Name: "Local", Type: config.ProviderTypeCustom, APIType: "openai",
		BaseURL: srv.URL, Model: "m", Models: []string{"m"}, Enabled: true,
	}}
	cw.cfg.Chat.Provider, cw.cfg.Chat.Model = "Local", "m"
	cw.cfg.UseReactAgent = false
	cw.cfg.AutoTasks = []config.AutoTask{{ID: "t1", Name: "任务", Prompt: "hi", Enabled: true}}
	callbacks := make(chan func(), 8)
	cw.dispatch = func(f func()) { callbacks <- f }
	run := func() {
		t.Helper()
		select {
		case f := <-callbacks:
			f()
		case <-time.After(2 * time.Second):
			t.Fatal("missing main-thread callback")
		}
	}
	cw.startAutoTask(0)
	select {
	case <-requested:
	case <-time.After(2 * time.Second):
		t.Fatal("auto task never reached the provider")
	}
	convs, err := cw.convManager.ListConversations()
	if err != nil || len(convs) == 0 {
		t.Fatalf("task conversation missing: %v %+v", err, convs)
	}
	convID := convs[0].ID
	cw.cur = &models.Conversation{ID: convID}
	if !cw.runtimeState().Running(convID) {
		t.Fatal("auto task did not reserve the shared session lease")
	}
	if !cw.runtimeState().Cancel(convID) {
		t.Fatal("shared cancel found no auto task")
	}
	run() // cancelLocalRun -> stopLocalRun cancels the provider request
	run() // completion callback releases the lease
	if cw.runtimeState().Running(convID) || cw.autoRunning["t1"] {
		t.Fatal("stopped auto task still holds running state")
	}
}
