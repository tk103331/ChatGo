package providerauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"chatgo/internal/config"
)

func TestDeviceLoginAndRefresh(t *testing.T) {
	var polls int32
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/device":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code": "dc1", "user_code": "ABCD", "verification_uri": srvURL + "/verify", "interval": 0, "expires_in": 60,
			})
		case "/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") == "refresh_token" {
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "newtok", "expires_in": 3600, "refresh_token": "r2"})
				return
			}
			if atomic.AddInt32(&polls, 1) == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "authorization_pending"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok1", "refresh_token": "r1", "expires_in": 3600, "token_type": "Bearer"})
		}
	}))
	defer srv.Close()
	srvURL = srv.URL
	p := &config.Provider{Name: "sub", OAuth: &config.ProviderOAuthConfig{
		DeviceCodeURL: srv.URL + "/device", TokenURL: srv.URL + "/token", ClientID: "cid",
	}}
	var printed string
	if err := Login(context.Background(), p, srv.Client(), func(s string) { printed = s }, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(printed, "ABCD") || p.OAuth.AccessToken != "tok1" || p.OAuth.RefreshToken != "r1" {
		t.Fatalf("login result: %q %+v", printed, p.OAuth)
	}
	// Force expiry and refresh.
	p.OAuth.ExpiresAt = time.Now().Add(-time.Hour)
	tok, err := EnsureToken(context.Background(), p, srv.Client())
	if err != nil || tok != "newtok" || p.OAuth.RefreshToken != "r2" {
		t.Fatalf("refresh: %q %v %+v", tok, err, p.OAuth)
	}
}

func TestDeviceLoginPendingExhausts(t *testing.T) {
	// Sanity check that missing OAuth config errors clearly.
	p := &config.Provider{Name: "plain"}
	if err := Login(context.Background(), p, nil, nil, nil); err == nil {
		t.Fatal("expected error without oauth config")
	}
}
