package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	mcptransport "github.com/mark3labs/mcp-go/client/transport"

	"chatgo/internal/config"
	"chatgo/internal/netx"
)

// FileTokenStore persists an OAuth token for one MCP server.
type FileTokenStore struct {
	mu   sync.Mutex
	path string
}

// NewFileTokenStore returns a store at path.
func NewFileTokenStore(path string) *FileTokenStore { return &FileTokenStore{path: path} }

// DefaultTokenPath returns ~/.chatgo/mcp-oauth/<server>.json.
func DefaultTokenPath(server string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo", "mcp-oauth", sanitizeServerName(server)+".json"), nil
}

func sanitizeServerName(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "server"
	}
	return string(out)
}

// GetToken implements mcptransport.TokenStore.
func (s *FileTokenStore) GetToken(ctx context.Context) (*mcptransport.Token, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil, mcptransport.ErrNoToken
	}
	if err != nil {
		return nil, err
	}
	var tok mcptransport.Token
	if err := json.Unmarshal(data, &tok); err != nil {
		return nil, mcptransport.ErrNoToken
	}
	if tok.AccessToken == "" && tok.RefreshToken == "" {
		return nil, mcptransport.ErrNoToken
	}
	return &tok, nil
}

// SaveToken implements mcptransport.TokenStore.
func (s *FileTokenStore) SaveToken(ctx context.Context, token *mcptransport.Token) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if token == nil {
		return errors.New("nil token")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(token, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".oauth-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(name, 0o600)
	return os.Rename(name, s.path)
}

// DeleteToken removes the stored token for a server.
func DeleteToken(server string) error {
	path, err := DefaultTokenPath(server)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// OAuthConfig converts the server's YAML OAuth section to the transport
// config, wiring the persistent token store and proxy-aware HTTP client.
func OAuthConfig(server config.MCPServer) mcptransport.OAuthConfig {
	cfg := server.OAuth
	oc := mcptransport.OAuthConfig{
		RedirectURI: "http://127.0.0.1:33418/callback",
		PKCEEnabled: true,
		HTTPClient:  netx.Client(0),
	}
	if cfg != nil {
		if cfg.RedirectURI != "" {
			oc.RedirectURI = cfg.RedirectURI
		}
		oc.ClientID = cfg.ClientID
		oc.ClientSecret = cfg.ClientSecret
		oc.TokenEndpointAuthMethod = cfg.TokenEndpointAuthMethod
		oc.Scopes = cfg.Scopes
		oc.AuthServerMetadataURL = cfg.AuthServerMetadataURL
		if cfg.PKCE {
			oc.PKCEEnabled = true
		}
	}
	if path, err := DefaultTokenPath(server.Name); err == nil {
		oc.TokenStore = NewFileTokenStore(path)
	}
	return oc
}
