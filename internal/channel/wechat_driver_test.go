package channel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWeChatNotificationTargets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req sendMsgReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch req.Msg.ToUserID {
		case "alice":
			if req.Msg.ContextToken != "alice-token" {
				t.Errorf("wrong context token: %q", req.Msg.ContextToken)
			}
			_, _ = w.Write([]byte(`{"ret":0}`))
		case "unknown":
			if req.Msg.ContextToken != "" {
				t.Error("reused another recipient's context token")
			}
			_, _ = w.Write([]byte(`{"ret":-1,"errcode":100}`))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer srv.Close()
	d := NewWeChatDriver()
	d.client = NewWeChatClient(srv.URL, "token", "bot")
	d.replyTo.Store("alice", "alice-token")
	d.replyTo.Store("bob", "bob-token")
	for _, target := range []string{"alice", "unknown", "bob"} {
		err := d.Send(context.Background(), target, "task finished")
		if (err == nil) != (target == "alice") {
			t.Fatalf("send to %s: %v", target, err)
		}
	}
}
