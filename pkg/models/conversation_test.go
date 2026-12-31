package models

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveConversationIsAtomic(t *testing.T) {
	dir := t.TempDir()
	cm, err := NewConversationManagerAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	conv, err := cm.CreateConversation("t", "p", "m")
	if err != nil {
		t.Fatal(err)
	}
	if err := cm.SaveConversation(conv); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
	loaded, err := cm.LoadConversation(conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != conv.ID {
		t.Fatalf("loaded %q want %q", loaded.ID, conv.ID)
	}
}

func TestRecoverInterruptedConversations(t *testing.T) {
	dir := t.TempDir()
	cm, err := NewConversationManagerAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	conv := &Conversation{
		ID: "c1", Title: "t", Provider: "p", Model: "m",
		CreatedAt: now, UpdatedAt: now,
		Messages: []Message{
			{ID: "u1", Role: "user", Content: "hi"},
			{ID: "a1", Role: "assistant", Content: "partial answer", Streaming: true},
		},
		Turns: []Turn{{ID: "t1", UserMsgID: "u1", ReplyMsgID: "a1", StartedAt: now}},
	}
	if err := cm.SaveConversation(conv); err != nil {
		t.Fatal(err)
	}
	empty := &Conversation{
		ID: "c2", Title: "t2", Provider: "p", Model: "m",
		CreatedAt: now, UpdatedAt: now,
		Messages: []Message{
			{ID: "u2", Role: "user", Content: "hi"},
			{ID: "a2", Role: "assistant", Streaming: true},
		},
	}
	if err := cm.SaveConversation(empty); err != nil {
		t.Fatal(err)
	}

	if err := cm.RecoverInterrupted(); err != nil {
		t.Fatal(err)
	}
	got, err := cm.LoadConversation("c1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages[1].Streaming || !got.Messages[1].Stopped {
		t.Fatalf("partial reply not recovered: %+v", got.Messages[1])
	}
	if got.Messages[1].Content != "partial answer" {
		t.Fatalf("partial content lost: %q", got.Messages[1].Content)
	}
	if got.Turns[0].EndedAt.IsZero() {
		t.Fatal("turn should end on recovery")
	}
	got2, err := cm.LoadConversation("c2")
	if err != nil {
		t.Fatal(err)
	}
	if got2.Messages[1].Streaming || !got2.Messages[1].Stopped || got2.Messages[1].ReplyError == "" {
		t.Fatalf("empty reply not recovered: %+v", got2.Messages[1])
	}
	// Recovery is idempotent.
	if err := cm.RecoverInterrupted(); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Fatalf("unexpected temp file %s", filepath.Base(e.Name()))
		}
	}
}

func TestMessageSourceJSONAndBranchEdit(t *testing.T) {
	plain := Message{ID: "u1", Role: "user", Content: "hi"}
	if got := plain.SourceLabel(); got != "" {
		t.Fatalf("plain SourceLabel = %q, want empty", got)
	}
	raw, err := json.Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"source"`) {
		t.Fatalf("plain UI message should omit source in JSON: %s", raw)
	}

	sourced := Message{
		ID: "u2", Role: "user", Content: "解释这段话",
		Source: &MessageSource{Kind: SourceSelection, Label: "Safari", Detail: "com.apple.Safari"},
	}
	if got := sourced.SourceLabel(); got != "Safari" {
		t.Fatalf("SourceLabel = %q, want Safari", got)
	}
	raw, err = json.Marshal(sourced)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Message
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Source == nil || decoded.Source.Kind != SourceSelection || decoded.Source.Label != "Safari" || decoded.Source.Detail != "com.apple.Safari" {
		t.Fatalf("decoded source = %+v", decoded.Source)
	}

	conv := &Conversation{ID: "c1", Messages: []Message{sourced}}
	if !conv.BranchEdit(0, "换个问法") {
		t.Fatal("BranchEdit failed")
	}
	if conv.Messages[0].SourceLabel() != "Safari" {
		t.Fatalf("active edited source = %q, want Safari", conv.Messages[0].SourceLabel())
	}
	if len(conv.StashedMessages) != 1 || conv.StashedMessages[0].SourceLabel() != "Safari" {
		t.Fatalf("stashed source = %+v", conv.StashedMessages)
	}
	if conv.Messages[0].Source == conv.StashedMessages[0].Source {
		t.Fatal("edited and stashed messages should not share Source pointer")
	}
}
