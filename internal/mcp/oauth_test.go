package mcp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	mcptransport "github.com/mark3labs/mcp-go/client/transport"
)

func TestFileTokenStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "srv.json")
	store := NewFileTokenStore(path)
	if _, err := store.GetToken(context.Background()); err == nil {
		t.Fatal("empty store must return ErrNoToken")
	}
	tok := &mcptransport.Token{
		AccessToken: "access-123", RefreshToken: "refresh-456",
		TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := store.SaveToken(context.Background(), tok); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetToken(context.Background())
	if err != nil || got.AccessToken != "access-123" || got.RefreshToken != "refresh-456" {
		t.Fatalf("token roundtrip failed: %+v, %v", got, err)
	}
	if got.IsExpired() {
		t.Fatal("token should be valid")
	}
}
