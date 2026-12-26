package team

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestHostInviteJoinChannelFlow(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHost(t.TempDir()+"/team.json", "Test Team")
	if err != nil {
		t.Fatal(err)
	}
	url := h.StartOnListener(ln)
	defer h.Close()

	admin := &Client{URL: url, Token: h.AdminToken(), HTTP: &http.Client{Timeout: 5 * time.Second}}
	// Create invite via raw request.
	body, _ := json.Marshal(map[string]any{"ttl_hours": 1})
	req, _ := http.NewRequest("POST", url+"/team/invites", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+h.AdminToken())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var inv struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&inv)
	if inv.Code == "" {
		t.Fatalf("invite code empty, status=%d", resp.StatusCode)
	}
	// Join twice: second must fail (single-use).
	join := func(name string) (*Client, int) {
		b, _ := json.Marshal(map[string]any{"code": inv.Code, "name": name})
		r, err := http.Post(url+"/team/join", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			return nil, r.StatusCode
		}
		var out struct {
			MemberID string `json:"member_id"`
			Token    string `json:"token"`
			Name     string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&out)
		return &Client{URL: url, Token: out.Token, MemberID: out.MemberID, Name: out.Name}, 200
	}
	member, code := join("Alice")
	if code != 200 || member == nil {
		t.Fatalf("join failed status=%d", code)
	}
	if _, code := join("Bob"); code != 409 {
		t.Fatalf("reused invite status=%d, want 409", code)
	}
	// Host creates a channel; member lists and posts; host reads.
	cb, _ := json.Marshal(map[string]any{"name": "dev"})
	req2, _ := http.NewRequest("POST", url+"/team/channels", bytes.NewReader(cb))
	req2.Header.Set("Authorization", "Bearer "+h.AdminToken())
	r2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	if r2.StatusCode != 200 {
		t.Fatalf("create channel status=%d", r2.StatusCode)
	}
	chs, err := member.Channels()
	if err != nil || len(chs) != 2 {
		t.Fatalf("channels = %+v err=%v", chs, err)
	}
	if _, err := member.Post("dev", "hello team", ""); err != nil {
		t.Fatal(err)
	}
	msgs, err := admin.Messages("dev", 10)
	if err != nil || len(msgs) != 1 || msgs[0].Text != "hello team" || msgs[0].Author != "Alice" {
		t.Fatalf("messages = %+v err=%v", msgs, err)
	}
	// Unauthorized requests fail.
	noauth := &Client{URL: url}
	if _, err := noauth.Channels(); err == nil {
		t.Fatal("unauthorized channels should fail")
	}
	// Persistence: reload from disk.
	h2, err := NewHost(h.path, "Test Team")
	if err != nil {
		t.Fatal(err)
	}
	if len(h2.State().Members) != 1 || len(h2.State().Channels) != 2 {
		t.Fatalf("state not persisted: %+v", h2.State())
	}
}
