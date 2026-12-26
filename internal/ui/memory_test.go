package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	memstore "chatgo/internal/memory"
	"chatgo/pkg/models"
)

func TestMemoryToolAndPrompt(t *testing.T) {
	st, err := memstore.Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cw := testWindow()
	cw.memStore = st
	conv := &models.Conversation{ID: "c1", Workspace: "/work/a", Agent: ""}

	run := cw.memoryTool(map[string]string{"top_k": "5"}, conv)
	out, err := run(t.Context(), `{"action":"remember","content":"以后请使用中文回答","kind":"preference"}`)
	if err != nil || !strings.Contains(out, "已记住") {
		t.Fatalf("remember = %q, %v", out, err)
	}
	out, err = run(t.Context(), `{"action":"search","query":"中文"}`)
	if err != nil || !strings.Contains(out, "中文回答") {
		t.Fatalf("search = %q, %v", out, err)
	}
	// Another workspace must not see it.
	other := cw.memoryTool(map[string]string{"top_k": "5"}, &models.Conversation{ID: "c2", Workspace: "/work/b"})
	out, err = other(t.Context(), `{"action":"search","query":"中文"}`)
	if err != nil || !strings.Contains(out, "没有相关记忆") {
		t.Fatalf("cross-workspace search = %q, %v", out, err)
	}

	conv.Messages = append(conv.Messages, conv.NewHumanMessage("u1", "请用中文回答我", time.Now()))
	prompt := cw.memoryPrompt(conv, "请用中文回答我")
	if !strings.Contains(prompt, "长期记忆") || !strings.Contains(prompt, "中文回答") {
		t.Fatalf("memory prompt = %q", prompt)
	}

	// Extraction stores a preference, and memory tool can list/forget it.
	cw.extractMemories(&models.Conversation{ID: "c3", Workspace: "/work/c"}, "记住：部署目录是 /srv/app", "好的，已记住")
	store := cw.memoryTool(map[string]string{"top_k": "10"}, &models.Conversation{ID: "c3", Workspace: "/work/c"})
	out, err = store(t.Context(), `{"action":"list"}`)
	if err != nil || !strings.Contains(out, "/srv/app") {
		t.Fatalf("list after extract = %q, %v", out, err)
	}
	if _, err := store(t.Context(), `{"action":"forget"}`); err == nil {
		t.Fatal("forget without id should fail")
	}
}
