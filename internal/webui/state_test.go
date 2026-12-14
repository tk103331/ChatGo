package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"chatgo/internal/config"
	"chatgo/pkg/models"
)

type blockingRunner struct {
	*protocolRunner
	started chan struct{}
}

func (r *blockingRunner) Run(ctx context.Context, conv *models.Conversation, replyIdx int, req RunRequest, live Live) error {
	select {
	case r.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return ctx.Err()
}

func sharedServers(t *testing.T, runner Runner) (*Server, *Server, *models.ConversationManager) {
	t.Helper()
	dir := t.TempDir()
	cm, err := models.NewConversationManagerAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Providers: []config.Provider{{
			Name: "Local", Type: config.ProviderTypeOllama,
			Model: "llama3", Models: []string{"llama3"}, Enabled: true,
			BaseURL: "http://127.0.0.1:1",
		}},
		CurrentProvider: "Local",
		WebToken:        testWebToken,
	}
	state := NewRuntimeState()
	first, err := NewServerWithState(cfg, cm, "", runner, state)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewServerWithState(cfg, cm, "", runner, state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = first.Close()
		_ = second.Close()
	})
	return first, second, cm
}

func TestSharedRuntimeStateAcrossServers(t *testing.T) {
	runner := &blockingRunner{protocolRunner: &protocolRunner{}, started: make(chan struct{}, 1)}
	first, second, cm := sharedServers(t, runner)
	conv := newConversation(t, cm, "共享")

	_, _, _, events, cancel := second.state.events.Subscribe(0, "")
	defer cancel()

	w := serve(t, first, http.MethodPost, "/api/sessions/"+conv.ID+"/messages", `{"text":"hi"}`)
	if w.Code != http.StatusAccepted {
		t.Fatalf("start status %d: %s", w.Code, w.Body)
	}
	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}
	if w := serve(t, second, http.MethodPost, "/api/sessions/"+conv.ID+"/messages", `{"text":"again"}`); w.Code != http.StatusConflict {
		t.Fatalf("second server should see the run and reject a duplicate: %d %s", w.Code, w.Body)
	}
	w = serve(t, second, http.MethodGet, "/api/sessions/"+conv.ID, "")
	if w.Code != http.StatusOK {
		t.Fatalf("get status %d", w.Code)
	}
	var resp struct {
		Running bool `json:"running"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || !resp.Running {
		t.Fatalf("second server did not see the running session: %s (%v)", w.Body, err)
	}
	select {
	case e := <-events:
		if e.Type != "turn.started" {
			t.Fatalf("second server event = %+v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second server did not receive the first server's event")
	}
	if w := serve(t, second, http.MethodPost, "/api/sessions/"+conv.ID+"/cancel", ""); w.Code != http.StatusOK {
		t.Fatalf("cancel from second server status %d: %s", w.Code, w.Body)
	}
	waitIdle(t, first, conv.ID)
	if w := serve(t, second, http.MethodGet, "/api/sessions/"+conv.ID, ""); !strings.Contains(w.Body.String(), `"running":false`) {
		t.Fatalf("run should finish on both servers: %s", w.Body)
	}
}

func TestAPIOnlyServerServesWithoutWebAssets(t *testing.T) {
	first, _, _ := sharedServers(t, nil)
	if w := serve(t, first, http.MethodGet, "/api/sessions", ""); w.Code != http.StatusOK {
		t.Fatalf("API-only server failed: %d %s", w.Code, w.Body)
	}
	if w := serve(t, first, http.MethodGet, "/", ""); w.Code != http.StatusNotFound {
		t.Fatalf("API-only server should not serve a static directory: %d", w.Code)
	}
}

func TestReservedDesktopSessionVisibleAcrossServers(t *testing.T) {
	first, second, cm := sharedServers(t, &protocolRunner{})
	conv := newConversation(t, cm, "桌面对话")
	var canceled bool
	lease, ok := second.state.ReserveSession(conv.ID, func() { canceled = true })
	if !ok {
		t.Fatal("first reservation should succeed")
	}
	if _, ok := first.state.ReserveSession(conv.ID, nil); ok {
		t.Fatal("a second reservation must conflict")
	}

	w := serve(t, first, http.MethodGet, "/api/sessions/"+conv.ID, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"running":true`) {
		t.Fatalf("desktop run not visible as running: %d %s", w.Code, w.Body)
	}
	w = serve(t, first, http.MethodGet, "/api/sessions", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"running":true`) {
		t.Fatalf("desktop run missing from session list: %d %s", w.Code, w.Body)
	}
	if w := serve(t, first, http.MethodPost, "/api/sessions/"+conv.ID+"/messages", `{"text":"hi"}`); w.Code != http.StatusConflict {
		t.Fatalf("second client should not start a competing run: %d %s", w.Code, w.Body)
	}
	if w := serve(t, second, http.MethodPost, "/api/sessions/"+conv.ID+"/cancel", ""); w.Code != http.StatusOK || !canceled {
		t.Fatalf("cancel from listener did not reach desktop: %d canceled=%v %s", w.Code, canceled, w.Body)
	}

	lease.Release()
	if first.state.Running(conv.ID) {
		t.Fatal("released reservation still reported running")
	}
	w = serve(t, first, http.MethodGet, "/api/sessions/"+conv.ID, "")
	if !strings.Contains(w.Body.String(), `"running":false`) {
		t.Fatalf("released session still running: %s", w.Body)
	}
	if w := serve(t, first, http.MethodPost, "/api/sessions/"+conv.ID+"/cancel", ""); w.Code != http.StatusNotFound {
		t.Fatalf("cancel after release status = %d, want 404", w.Code)
	}
}

func TestSessionLeaseSnapshotServesLiveDesktopConversation(t *testing.T) {
	first, second, cm := sharedServers(t, &protocolRunner{})
	conv := newConversation(t, cm, "桌面会话")
	lease, ok := second.state.ReserveSession(conv.ID, nil)
	if !ok {
		t.Fatal("reserve failed")
	}
	defer lease.Release()

	conv.Title = "流式标题"
	conv.Messages = append(conv.Messages, conv.NewHumanMessage("u1", "问题", time.Now()))
	conv.Messages = append(conv.Messages, conv.NewAgentMessage("r1", "agent:Test", "Test", time.Now()))
	conv.Messages[1].Content = "实时回复"
	conv.UpdatedAt = time.Now()
	lease.Sync(conv)

	w := serve(t, first, http.MethodGet, "/api/sessions/"+conv.ID, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"content":"实时回复"`) ||
		!strings.Contains(w.Body.String(), `"running":true`) {
		t.Fatalf("web did not read the desktop snapshot: %d %s", w.Code, w.Body)
	}
	w = serve(t, first, http.MethodGet, "/api/sessions", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"title":"流式标题"`) ||
		!strings.Contains(w.Body.String(), `"preview":"实时回复"`) {
		t.Fatalf("web session list did not use the live snapshot: %d %s", w.Code, w.Body)
	}
}
