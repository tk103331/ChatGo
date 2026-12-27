// Package contract holds cross-client invariant cases for shared data shapes:
// conversation projection, message version switching and crash recovery. The
// JSON cases are shared with eval and should stay in sync with any client
// ledger implementation.
package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"chatgo/internal/llm"
	"chatgo/pkg/models"
)

type cases struct {
	Projection struct {
		Messages            []models.Message `json:"messages"`
		ExpectedRoles       []string         `json:"expected_roles"`
		ExpectedToolCallID  string           `json:"expected_tool_call_id"`
		ExpectedToolContent string           `json:"expected_tool_content"`
		ExpectedFinalText   string           `json:"expected_final_text"`
	} `json:"projection"`
	VersionSwitch struct {
		UserText string `json:"user_text"`
		OldReply string `json:"old_reply"`
		NewReply string `json:"new_reply"`
	} `json:"version_switch"`
	Recovery struct {
		Partial string `json:"partial"`
	} `json:"recovery"`
}

func loadCases(t *testing.T) cases {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c cases
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestProjectionContract(t *testing.T) {
	c := loadCases(t)
	conv := &models.Conversation{Messages: c.Projection.Messages}
	got := llm.ProjectConversation(conv, len(conv.Messages), llm.DefaultProjectOptions())
	if len(got) != len(c.Projection.ExpectedRoles) {
		t.Fatalf("roles count = %d, want %d: %+v", len(got), len(c.Projection.ExpectedRoles), got)
	}
	for i, role := range c.Projection.ExpectedRoles {
		if got[i].Role != role {
			t.Fatalf("message %d role = %q, want %q", i, got[i].Role, role)
		}
	}
	if got[2].ToolCallID != c.Projection.ExpectedToolCallID || got[2].Content != c.Projection.ExpectedToolContent {
		t.Fatalf("tool result = %+v", got[2])
	}
	if got[3].Content != c.Projection.ExpectedFinalText {
		t.Fatalf("final = %q", got[3].Content)
	}
}

func TestVersionSwitchContract(t *testing.T) {
	c := loadCases(t)
	conv := &models.Conversation{ID: "contract"}
	now := time.Now()
	u := conv.NewHumanMessage("u1", c.VersionSwitch.UserText, now)
	old := conv.NewAgentMessage("a1", "", "", now)
	old.Content = c.VersionSwitch.OldReply
	conv.Messages = []models.Message{u, old}
	conv.Turns = []models.Turn{{ID: "t1", UserMsgID: "u1", ReplyMsgID: "a1", StartedAt: now}}
	replacement := conv.NewAgentMessage("a2", "", "", now)
	replacement.Content = c.VersionSwitch.NewReply
	if !conv.BranchRegenerate(1, replacement) {
		t.Fatal("branch regenerate failed")
	}
	if idx, total := conv.VersionInfo("a2"); idx != 2 || total != 2 {
		t.Fatalf("version info = %d/%d", idx, total)
	}
	if !conv.SwitchVersion("a1") || conv.Messages[1].Content != c.VersionSwitch.OldReply {
		t.Fatalf("old branch not restored: %+v", conv.Messages)
	}
	if !conv.SwitchVersion("a2") || conv.Messages[1].Content != c.VersionSwitch.NewReply {
		t.Fatalf("new branch not restored: %+v", conv.Messages)
	}
}

func TestRecoveryContract(t *testing.T) {
	c := loadCases(t)
	dir := t.TempDir()
	cm, err := models.NewConversationManagerAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	conv := &models.Conversation{
		ID: "contract-recovery", Title: "t", Provider: "p", Model: "m", CreatedAt: now, UpdatedAt: now,
		Messages: []models.Message{
			{ID: "u1", Role: "user", Content: "hi"},
			{ID: "a1", Role: "assistant", Content: c.Recovery.Partial, Streaming: true},
		},
		Turns: []models.Turn{{ID: "t1", UserMsgID: "u1", ReplyMsgID: "a1", StartedAt: now}},
	}
	if err := cm.SaveConversation(conv); err != nil {
		t.Fatal(err)
	}
	if err := cm.RecoverInterrupted(); err != nil {
		t.Fatal(err)
	}
	got, err := cm.LoadConversation(conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages[1].Streaming || !got.Messages[1].Stopped || got.Messages[1].Content != c.Recovery.Partial {
		t.Fatalf("recovery = %+v", got.Messages[1])
	}
	if got.Turns[0].EndedAt.IsZero() {
		t.Fatal("turn end time missing")
	}
}
