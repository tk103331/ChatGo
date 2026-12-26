package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"chatgo/internal/config"
	"chatgo/internal/llm"
	usagestore "chatgo/internal/usage"
	"chatgo/pkg/models"
)

func TestAuxChatUsesToolModelAndRecordsUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"x","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok-title"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":3,"total_tokens":13,"prompt_tokens_details":{"cached_tokens":2}}}`)
	}))
	defer srv.Close()

	st, err := usagestore.Open(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cw := testWindow()
	cw.usageStore = st
	cw.cfg.Providers = []config.Provider{{
		Name: "Cheap", Type: config.ProviderTypeCustom, APIType: "openai",
		APIKey: "k", BaseURL: srv.URL, Model: "cheap-mini",
		Models: []string{"cheap-mini"}, Enabled: true,
	}}
	cw.cfg.ToolModel = "Cheap::cheap-mini"
	cw.provider = "Cheap"
	cw.model = "cheap-mini"
	conv := &models.Conversation{ID: "c1", Provider: "Cheap", Model: "cheap-mini"}

	chat, prov, model, ok := cw.toolChatTarget(conv)
	if !ok || chat == nil || prov != "Cheap" || model != "cheap-mini" {
		t.Fatalf("tool target = %q/%q ok=%v", prov, model, ok)
	}
	resp, err := cw.auxChat(t.Context(), "title", conv, []llm.ChatMessage{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Content, "ok-title") {
		t.Fatalf("content = %q", resp.Content)
	}
	entries, err := st.Entries(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Purpose != "title" || entries[0].Model != "cheap-mini" {
		t.Fatalf("usage entries = %+v", entries)
	}
}

func TestModelCapabilityContextWindow(t *testing.T) {
	cw := testWindow()
	cw.cfg.ProviderGroups = nil
	cw.cfg.Providers = []config.Provider{{Name: "OpenAI", Model: "gpt-4o-mini", Enabled: true}}
	if got := cw.contextWindowFor("OpenAI", "gpt-4o-mini"); got != 128000 {
		t.Fatalf("context window = %d", got)
	}
	cw.cfg.ModelCaps = []config.ModelCapability{{Model: "OpenAI::gpt-4o-mini", ContextWindow: 32000}}
	if got := cw.contextWindowFor("OpenAI", "gpt-4o-mini"); got != 32000 {
		t.Fatalf("override context window = %d", got)
	}
}
