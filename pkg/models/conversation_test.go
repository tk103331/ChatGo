package models

import (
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
