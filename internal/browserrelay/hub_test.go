package browserrelay

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func startTestHub(t *testing.T, token string) (*Hub, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHub(token)
	url := h.StartOnListener(ln)
	t.Cleanup(func() { _ = h.Close() })
	return h, url
}

func TestHubAuthAndExecRoundTrip(t *testing.T) {
	h, base := startTestHub(t, "secret")
	// Missing token rejected.
	resp, err := http.Get(base + "/browser/status")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status without token = %d", resp.StatusCode)
	}
	// Connect fake extension.
	wsURL := "ws" + strings.TrimPrefix(base, "http") + "/browser/ws?token=secret&name=fake"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.WriteJSON(map[string]any{"type": "hello", "name": "fake"})
	for !h.Connected() {
		time.Sleep(5 * time.Millisecond)
	}
	go func() {
		for {
			var cmd command
			if err := conn.ReadJSON(&cmd); err != nil {
				return
			}
			data, _ := json.Marshal(map[string]any{"echo": cmd.Action, "params": cmd.Params})
			_ = conn.WriteJSON(map[string]any{"type": "result", "id": cmd.ID, "ok": true, "data": json.RawMessage(data)})
		}
	}()
	out, err := h.Exec(context.Background(), "snapshot", map[string]any{"tabId": 7})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "snapshot") || !strings.Contains(string(out), "7") {
		t.Fatalf("exec result = %s", out)
	}
	// HTTP exec endpoint works with Bearer token.
	req, _ := http.NewRequest(http.MethodPost, base+"/browser/exec", strings.NewReader(`{"action":"status"}`))
	req.Header.Set("Authorization", "Bearer secret")
	r2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Body.Close()
	var parsed map[string]any
	_ = json.NewDecoder(r2.Body).Decode(&parsed)
	if parsed["ok"] != true {
		t.Fatalf("http exec = %+v", parsed)
	}
}

func TestHubExecWithoutExtension(t *testing.T) {
	h, _ := startTestHub(t, "")
	if _, err := h.Exec(context.Background(), "status", nil); err == nil {
		t.Fatal("expected error without extension")
	}
}
