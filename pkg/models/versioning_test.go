package models

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSendKeyPrefersOptimisticID(t *testing.T) {
	m := Message{ID: "real", OptimisticID: "opt"}
	if m.SendKey() != "opt" {
		t.Fatalf("send key = %q", m.SendKey())
	}
	m.OptimisticID = ""
	if m.SendKey() != "real" {
		t.Fatalf("send key = %q", m.SendKey())
	}
}

func TestRegenerateKeepsOldVersionAndSuffix(t *testing.T) {
	conv := &Conversation{ID: "c1"}
	now := time.Now()
	u1 := conv.NewHumanMessage("u1", "q1", now)
	a1 := conv.NewAgentMessage("a1", "", "", now)
	a1.Content = "old answer"
	u2 := conv.NewHumanMessage("u2", "q2", now)
	a2 := conv.NewAgentMessage("a2", "", "", now)
	a2.Content = "old follow-up"
	conv.Messages = []Message{u1, a1, u2, a2}
	conv.Turns = []Turn{
		{ID: "t1", UserMsgID: "u1", ReplyMsgID: "a1", StartedAt: now},
		{ID: "t2", UserMsgID: "u2", ReplyMsgID: "a2", StartedAt: now},
	}

	// Regenerate a1: old a1 + u2 + a2 must be stashed as the old branch.
	replacement := conv.NewAgentMessage("a1b", "", "", time.Now())
	replacement.Content = "new answer"
	if !conv.BranchRegenerate(1, replacement) {
		t.Fatal("branch regenerate failed")
	}
	if len(conv.Messages) != 2 || conv.Messages[1].ID != "a1b" {
		t.Fatalf("active path wrong: %+v", conv.Messages)
	}
	if len(conv.Versions("a1b")) != 2 {
		t.Fatalf("expected 2 versions, got %+v", conv.Versions("a1b"))
	}
	if idx, total := conv.VersionInfo("a1b"); idx != 2 || total != 2 {
		t.Fatalf("version info = %d/%d", idx, total)
	}
	if _, ok := conv.NeighborVersion("a1b", 1); ok {
		t.Fatal("no version after newest")
	}
	prev, ok := conv.NeighborVersion("a1b", -1)
	if !ok || prev.ID != "a1" {
		t.Fatalf("prev = %+v %v", prev, ok)
	}
	if !conv.SwitchVersion("a1") {
		t.Fatal("switch version failed")
	}
	if len(conv.Messages) != 4 || conv.Messages[1].ID != "a1" || conv.Messages[2].ID != "u2" || conv.Messages[3].ID != "a2" {
		t.Fatalf("old branch not restored: %+v", conv.Messages)
	}
	if len(conv.Turns) != 2 {
		t.Fatalf("old turns not restored: %+v", conv.Turns)
	}
	// Switch back to the new version: its branch has no suffix, so only u1 + a1b remain.
	if !conv.SwitchVersion("a1b") {
		t.Fatal("switch back failed")
	}
	if len(conv.Messages) != 2 || conv.Messages[1].ID != "a1b" {
		t.Fatalf("new branch wrong: %+v", conv.Messages)
	}
}

func TestEditCreatesRestorableOldBranch(t *testing.T) {
	conv := &Conversation{ID: "c1"}
	now := time.Now()
	u1 := conv.NewHumanMessage("u1", "original question", now)
	a1 := conv.NewAgentMessage("a1", "", "", now)
	a1.Content = "original answer"
	u2 := conv.NewHumanMessage("u2", "follow up", now)
	a2 := conv.NewAgentMessage("a2", "", "", now)
	a2.Content = "follow answer"
	conv.Messages = []Message{u1, a1, u2, a2}
	conv.Turns = []Turn{
		{ID: "t1", UserMsgID: "u1", ReplyMsgID: "a1", StartedAt: now},
		{ID: "t2", UserMsgID: "u2", ReplyMsgID: "a2", StartedAt: now},
	}
	if !conv.BranchEdit(0, "edited question") {
		t.Fatal("branch edit failed")
	}
	if len(conv.Messages) != 1 || conv.Messages[0].ID != "u1" || conv.Messages[0].Content != "edited question" {
		t.Fatalf("active after edit wrong: %+v", conv.Messages)
	}
	if len(conv.Turns) != 0 || len(conv.StashedTurns) != 2 {
		t.Fatalf("turns active=%d stashed=%d", len(conv.Turns), len(conv.StashedTurns))
	}
	versions := conv.Versions("u1")
	if len(versions) != 2 {
		t.Fatalf("expected 2 user versions, got %+v", versions)
	}
	old := versions[0]
	if old.ID == "u1" || old.Content != "original question" {
		t.Fatalf("old version wrong: %+v", old)
	}
	if !conv.SwitchVersion(old.ID) {
		t.Fatal("switch to old edit failed")
	}
	if len(conv.Messages) != 4 || conv.Messages[0].Content != "original question" ||
		conv.Messages[1].Content != "original answer" || conv.Messages[2].Content != "follow up" || conv.Messages[3].Content != "follow answer" {
		t.Fatalf("old branch not restored: %+v", conv.Messages)
	}
	if len(conv.Turns) != 2 {
		t.Fatalf("old turns missing: %+v", conv.Turns)
	}
}

func TestBranchConversationCopiesPrefix(t *testing.T) {
	dir := t.TempDir()
	cm, err := NewConversationManagerAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	src := &Conversation{
		ID: "src", Title: "source", Provider: "p", Model: "m", Workspace: "/w", Agent: "agent:A",
		CreatedAt: now, UpdatedAt: now,
	}
	u1 := src.NewHumanMessage("u1", "q1", now)
	a1 := src.NewAgentMessage("a1", "", "", now)
	a1.Content = "a1"
	u2 := src.NewHumanMessage("u2", "q2", now)
	a2 := src.NewAgentMessage("a2", "", "", now)
	a2.Content = "a2"
	src.Messages = []Message{u1, a1, u2, a2}
	src.Turns = []Turn{
		{ID: "t1", UserMsgID: "u1", ReplyMsgID: "a1", StartedAt: now},
		{ID: "t2", UserMsgID: "u2", ReplyMsgID: "a2", StartedAt: now},
	}
	branch, err := cm.BranchConversation(src, 1, "branch")
	if err != nil {
		t.Fatal(err)
	}
	if branch.ID == src.ID || branch.ParentID != "src" || branch.Agent != "agent:A" || branch.Workspace != "/w" {
		t.Fatalf("branch metadata wrong: %+v", branch)
	}
	if len(branch.Messages) != 2 || branch.Messages[1].Content != "a1" {
		t.Fatalf("branch messages wrong: %+v", branch.Messages)
	}
	if len(branch.Turns) != 1 || branch.Turns[0].ID != "t1" {
		t.Fatalf("branch turns wrong: %+v", branch.Turns)
	}
	if _, err := cm.LoadConversation(branch.ID); err != nil {
		t.Fatalf("branch not saved: %v", err)
	}
	_ = filepath.Join(dir, branch.ID+".json")
}
