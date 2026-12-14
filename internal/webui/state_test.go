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
