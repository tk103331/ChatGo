package webui

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type fakeDesktopPending struct {
	pending []PendingEntry
	grants  []string
	answer  string
	revoked string
}

func (f *fakeDesktopPending) PendingInteractions() []PendingEntry { return f.pending }
func (f *fakeDesktopPending) AnswerInteraction(sessionID, interactionID, answer string, canceled bool) error {
	f.answer = sessionID + "|" + interactionID + "|" + answer
	return nil
}
func (f *fakeDesktopPending) ApprovalGrants() []string { return f.grants }
func (f *fakeDesktopPending) RevokeApproval(name string) error {
	f.revoked = name
	return nil
}

func TestPendingAndApprovalGrantAPI(t *testing.T) {
	s, _ := testServer(t)
	fake := &fakeDesktopPending{
		pending: []PendingEntry{{
			SessionID: "c1",
			Interaction: InteractionInfo{
				ID: "i1", Kind: "ask",
				Items: []AskItem{{Question: "允许执行工具？", Options: []string{"允许一次", "拒绝"}}},
			},
		}},
		grants: []string{"commandline"},
	}
	s.SetDesktopPending(fake)

	w := serve(t, s, http.MethodGet, "/api/pending", "")
	if w.Code != http.StatusOK {
		t.Fatalf("pending status %d: %s", w.Code, w.Body)
	}
	var got struct {
		Pending []PendingEntry `json:"pending"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Pending) != 1 || got.Pending[0].Interaction.ID != "i1" || got.Pending[0].SessionID != "c1" {
		t.Fatalf("pending = %+v", got)
	}
	w = serve(t, s, http.MethodPost, "/api/pending/c1/answer", `{"id":"i1","answer":"允许一次"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("answer status %d: %s", w.Code, w.Body)
	}
	if fake.answer != "c1|i1|允许一次" {
		t.Fatalf("answer recorded = %q", fake.answer)
	}
	w = serve(t, s, http.MethodGet, "/api/approval-grants", "")
	if !strings.Contains(w.Body.String(), "commandline") {
		t.Fatalf("grants = %s", w.Body)
	}
	w = serve(t, s, http.MethodDelete, "/api/approval-grants/commandline", "")
	if w.Code != http.StatusOK || fake.revoked != "commandline" {
		t.Fatalf("revoke status=%d revoked=%q", w.Code, fake.revoked)
	}
}
