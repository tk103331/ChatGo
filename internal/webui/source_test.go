package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chatgo/pkg/models"
)

func TestSendMessageRecordsWebAndMobileSource(t *testing.T) {
	s := protocolServer(t, &protocolRunner{chunks: []string{"ok"}})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	conv, err := s.cm.CreateConversation("src-test", "Local", "llama3")
	if err != nil {
		t.Fatal(err)
	}

	// Default browser request -> Web
	resp, data := postJSON(t, ts, "/api/sessions/"+conv.ID+"/messages", `{"text":"from web"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("web send status %d: %s", resp.StatusCode, data)
	}
	waitRunDone(s, conv.ID)

	loaded, err := s.cm.LoadConversation(conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Messages) < 1 || loaded.Messages[0].Source == nil {
		t.Fatalf("missing web source: %+v", loaded.Messages)
	}
	if loaded.Messages[0].Source.Kind != models.SourceWeb || loaded.Messages[0].Source.Label != "Web" {
		t.Fatalf("web source = %+v", loaded.Messages[0].Source)
	}

	// Mobile client body marker -> 移动端
	resp, data = postJSON(t, ts, "/api/sessions/"+conv.ID+"/messages", `{"text":"from phone","client":"mobile"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("mobile send status %d: %s", resp.StatusCode, data)
	}
	waitRunDone(s, conv.ID)

	loaded, err = s.cm.LoadConversation(conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	var mobileMsg *models.Message
	for i := range loaded.Messages {
		if loaded.Messages[i].Content == "from phone" {
			mobileMsg = &loaded.Messages[i]
		}
	}
	if mobileMsg == nil || mobileMsg.Source == nil || mobileMsg.Source.Kind != models.SourceMobile || mobileMsg.Source.Label != "移动端" {
		t.Fatalf("mobile source = %+v", mobileMsg)
	}
}

func TestExternalProtocolsRecordSource(t *testing.T) {
	s := protocolServer(t, &protocolRunner{chunks: []string{"ok"}})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// MCP
	resp, data := postJSON(t, ts, "/mcp", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"chat","arguments":{"message":"from mcp"}}}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mcp status %d: %s", resp.StatusCode, data)
	}

	// AG-UI
	resp, data = postJSON(t, ts, "/agui", `{"threadId":"t-src","runId":"r1","messages":[{"id":"m1","role":"user","content":"from agui"}]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("agui status %d: %s", resp.StatusCode, data)
	}

	// A2A
	resp, data = postJSON(t, ts, "/a2a/invoke", `{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m1","role":"user","parts":[{"text":"from a2a"}]}}}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("a2a status %d: %s", resp.StatusCode, data)
	}

	convs, err := s.cm.ListConversations()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]*models.MessageSource{}
	for _, c := range convs {
		for _, m := range c.Messages {
			if m.IsHuman() {
				found[strings.TrimSpace(m.Content)] = m.Source
			}
		}
	}
	checks := map[string][2]string{
		"from mcp":  {models.SourceMCP, "MCP"},
		"from agui": {models.SourceAGUI, "AG-UI"},
		"from a2a":  {models.SourceA2A, "A2A"},
	}
	for text, want := range checks {
		got := found[text]
		if got == nil || got.Kind != want[0] || got.Label != want[1] {
			t.Fatalf("%q source = %+v, want %v", text, got, want)
		}
	}
}

func waitRunDone(s *Server, convID string) {
	if rs := s.getRun(convID); rs != nil {
		<-rs.done
	}
}
