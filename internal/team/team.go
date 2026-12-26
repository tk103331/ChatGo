// Package team implements a lightweight shared-channel host: one computer
// hosts channels, other members join with single-use invite codes, and only
// messages explicitly posted to channels are stored/shared. It is a plain
// HTTP service with JSON files under ~/.chatgo/team.
package team

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Message is one channel post.
type Message struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	AuthorID  string    `json:"author_id"`
	Text      string    `json:"text"`
	ReplyTo   string    `json:"reply_to,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Channel is one team channel.
type Channel struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Archived bool      `json:"archived,omitempty"`
	Messages []Message `json:"messages"`
	Created  time.Time `json:"created_at"`
}

// Member is one joined member.
type Member struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	TokenHash string    `json:"token_hash"`
	JoinedAt  time.Time `json:"joined_at"`
}

// Invite is a single-use invite code with an expiry.
type Invite struct {
	Code      string     `json:"code"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	UsedBy    string     `json:"used_by,omitempty"`
}

// State is the persisted team document.
type State struct {
	Version  int       `json:"version"`
	Name     string    `json:"name"`
	Channels []Channel `json:"channels"`
	Members  []Member  `json:"members"`
	Invites  []Invite  `json:"invites"`
}

// HostInfo is written to ~/.chatgo/team/host.json for local admin CLI calls.
type HostInfo struct {
	URL        string `json:"url"`
	AdminToken string `json:"admin_token"`
	HostName   string `json:"host_name"`
}

// Host runs the team HTTP service and owns its state file.
type Host struct {
	mu         sync.Mutex
	path       string
	name       string
	adminToken string
	state      State
	srv        *http.Server
	addr       string
	infoPath   string
}

// DefaultPath returns ~/.chatgo/team/team.json.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo", "team", "team.json"), nil
}

// HostInfoPath returns ~/.chatgo/team/host.json.
func HostInfoPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo", "team", "host.json"), nil
}

// ClientPath returns ~/.chatgo/team/client.json.
func ClientPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo", "team", "client.json"), nil
}

// NewHost loads or creates a host state at path.
func NewHost(path, name string) (*Host, error) {
	if path == "" {
		p, err := DefaultPath()
		if err != nil {
			return nil, err
		}
		path = p
	}
	if strings.TrimSpace(name) == "" {
		name = "Team Host"
	}
	h := &Host{path: path, name: name, adminToken: randomToken(24)}
	if data, err := os.ReadFile(path); err == nil {
		var st State
		if json.Unmarshal(data, &st) == nil && st.Version > 0 {
			if st.Name != "" {
				h.name = st.Name
			}
			h.state = st
		}
	}
	if h.state.Version == 0 {
		h.state = State{Version: 1, Name: h.name, Channels: []Channel{{ID: newID("ch"), Name: "general", Created: time.Now().UTC()}}}
	}
	if err := h.saveLocked(); err != nil {
		return nil, err
	}
	return h, nil
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newID(prefix string) string {
	return prefix + "_" + randomToken(6)
}

func hashToken(tok string) string {
	// Simple stable hash is enough for comparing member tokens stored on the
	// same host; tokens are random 192-bit values.
	b := make([]byte, len(tok))
	copy(b, tok)
	for i := range b {
		b[i] ^= byte(i*31 + 7)
	}
	return hex.EncodeToString(b)
}

func tokenEqual(hash, token string) bool {
	return subtle.ConstantTimeCompare([]byte(hash), []byte(hashToken(token))) == 1
}

func (h *Host) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return err
	}
	h.state.Name = h.name
	h.state.Version = 1
	data, err := json.MarshalIndent(h.state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(h.path), ".team-*.tmp")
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
	return os.Rename(name, h.path)
}

// Start listens on addr (default 127.0.0.1:23111), writes host.json and
// serves in the background.
func (h *Host) Start(addr string) (string, error) {
	if strings.TrimSpace(addr) == "" {
		addr = "127.0.0.1:23111"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}
	h.addr = ln.Addr().String()
	h.srv = &http.Server{Handler: h.Handler()}
	go func() { _ = h.srv.Serve(ln) }()
	url := "http://" + h.addr
	if p, err := HostInfoPath(); err == nil {
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		data, _ := json.MarshalIndent(HostInfo{URL: url, AdminToken: h.adminToken, HostName: h.name}, "", "  ")
		_ = os.WriteFile(p, data, 0o600)
	}
	return url, nil
}

// StartOnListener is Start on an existing listener (tests).
func (h *Host) StartOnListener(ln net.Listener) string {
	h.addr = ln.Addr().String()
	h.srv = &http.Server{Handler: h.Handler()}
	go func() { _ = h.srv.Serve(ln) }()
	return "http://" + h.addr
}

// Close stops the server.
func (h *Host) Close() error {
	if h.srv == nil {
		return nil
	}
	return h.srv.Close()
}

// AdminToken returns the local admin token.
func (h *Host) AdminToken() string { return h.adminToken }

// State returns a snapshot of the team state.
func (h *Host) State() State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state
}

func (h *Host) isAdmin(r *http.Request) bool {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return tok != "" && tok == h.adminToken
}

func (h *Host) memberFor(r *http.Request) (Member, bool) {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if tok == "" {
		return Member{}, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range h.state.Members {
		if tokenEqual(m.TokenHash, tok) {
			return m, true
		}
	}
	return Member{}, false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

// Handler serves the team API.
func (h *Host) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /team/info", h.handleInfo)
	mux.HandleFunc("POST /team/invites", h.handleInvite)
	mux.HandleFunc("POST /team/join", h.handleJoin)
	mux.HandleFunc("GET /team/channels", h.handleChannels)
	mux.HandleFunc("POST /team/channels", h.handleCreateChannel)
	mux.HandleFunc("POST /team/channels/{id}/archive", h.handleArchive)
	mux.HandleFunc("GET /team/channels/{id}/messages", h.handleMessages)
	mux.HandleFunc("POST /team/channels/{id}/messages", h.handlePost)
	return mux
}

func (h *Host) handleInfo(w http.ResponseWriter, r *http.Request) {
	if h.isAdmin(r) {
		h.mu.Lock()
		st := h.state
		h.mu.Unlock()
		writeJSON(w, 200, map[string]any{"name": h.name, "role": "host", "channels": len(st.Channels), "members": len(st.Members)})
		return
	}
	m, ok := h.memberFor(r)
	if !ok {
		writeErr(w, 401, "未授权")
		return
	}
	writeJSON(w, 200, map[string]any{"name": h.name, "role": "member", "member_id": m.ID, "member_name": m.Name})
}

type createInviteReq struct {
	TTLHours int `json:"ttl_hours,omitempty"`
}

func (h *Host) handleInvite(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeErr(w, 401, "只有组织者可以创建邀请")
		return
	}
	var req createInviteReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	ttl := req.TTLHours
	if ttl <= 0 || ttl > 24*30 {
		ttl = 24 * 7
	}
	code := randomToken(9)
	inv := Invite{Code: code, ExpiresAt: time.Now().Add(time.Duration(ttl) * time.Hour)}
	h.mu.Lock()
	h.state.Invites = append(h.state.Invites, inv)
	err := h.saveLocked()
	h.mu.Unlock()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"code": code, "expires_at": inv.ExpiresAt})
}

type joinReq struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func (h *Host) handleJoin(w http.ResponseWriter, r *http.Request) {
	var req joinReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	if req.Code == "" || req.Name == "" {
		writeErr(w, 400, "需要邀请码和名字")
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	idx := -1
	for i := range h.state.Invites {
		if h.state.Invites[i].Code == req.Code {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeErr(w, 404, "邀请码不存在")
		return
	}
	inv := &h.state.Invites[idx]
	if inv.UsedAt != nil {
		writeErr(w, 409, "邀请码已使用")
		return
	}
	if time.Now().After(inv.ExpiresAt) {
		writeErr(w, 409, "邀请码已过期")
		return
	}
	token := randomToken(24)
	m := Member{ID: newID("m"), Name: req.Name, TokenHash: hashToken(token), JoinedAt: time.Now().UTC()}
	h.state.Members = append(h.state.Members, m)
	now := time.Now().UTC()
	inv.UsedAt = &now
	inv.UsedBy = m.ID
	if err := h.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"member_id": m.ID, "name": m.Name, "token": token})
}

func (h *Host) authorized(r *http.Request) (Member, bool, bool) {
	if h.isAdmin(r) {
		return Member{ID: "host", Name: h.name + "（组织者）"}, true, true
	}
	m, ok := h.memberFor(r)
	return m, false, ok
}

type channelView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived,omitempty"`
	Messages int    `json:"messages"`
}

func (h *Host) handleChannels(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.authorized(r); !ok {
		writeErr(w, 401, "未授权")
		return
	}
	h.mu.Lock()
	out := make([]channelView, 0, len(h.state.Channels))
	for _, c := range h.state.Channels {
		out = append(out, channelView{ID: c.ID, Name: c.Name, Archived: c.Archived, Messages: len(c.Messages)})
	}
	h.mu.Unlock()
	writeJSON(w, 200, map[string]any{"channels": out})
}

func (h *Host) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeErr(w, 403, "只有组织者可以创建频道")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeErr(w, 400, "需要频道名")
		return
	}
	h.mu.Lock()
	c := Channel{ID: newID("ch"), Name: strings.TrimSpace(req.Name), Created: time.Now().UTC()}
	h.state.Channels = append(h.state.Channels, c)
	err := h.saveLocked()
	h.mu.Unlock()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"id": c.ID, "name": c.Name})
}

func (h *Host) findChannelLocked(id string) *Channel {
	for i := range h.state.Channels {
		if h.state.Channels[i].ID == id || h.state.Channels[i].Name == id {
			return &h.state.Channels[i]
		}
	}
	return nil
}

func (h *Host) handleArchive(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		writeErr(w, 403, "只有组织者可以归档频道")
		return
	}
	id := r.PathValue("id")
	var req struct {
		Archived bool `json:"archived"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	h.mu.Lock()
	c := h.findChannelLocked(id)
	if c == nil {
		h.mu.Unlock()
		writeErr(w, 404, "频道不存在")
		return
	}
	c.Archived = req.Archived
	err := h.saveLocked()
	h.mu.Unlock()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (h *Host) handleMessages(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.authorized(r); !ok {
		writeErr(w, 401, "未授权")
		return
	}
	id := r.PathValue("id")
	h.mu.Lock()
	c := h.findChannelLocked(id)
	if c == nil {
		h.mu.Unlock()
		writeErr(w, 404, "频道不存在")
		return
	}
	msgs := append([]Message(nil), c.Messages...)
	h.mu.Unlock()
	limit := 100
	if n, err := parseInt(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 1000 {
		limit = n
	}
	if len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	writeJSON(w, 200, map[string]any{"channel": c.ID, "name": c.Name, "messages": msgs})
}

func parseInt(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &n)
	return n, err
}

func (h *Host) handlePost(w http.ResponseWriter, r *http.Request) {
	m, _, ok := h.authorized(r)
	if !ok {
		writeErr(w, 401, "未授权")
		return
	}
	id := r.PathValue("id")
	var req struct {
		Text    string `json:"text"`
		ReplyTo string `json:"reply_to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		writeErr(w, 400, "消息不能为空")
		return
	}
	h.mu.Lock()
	c := h.findChannelLocked(id)
	if c == nil {
		h.mu.Unlock()
		writeErr(w, 404, "频道不存在")
		return
	}
	if c.Archived {
		h.mu.Unlock()
		writeErr(w, 409, "频道已归档")
		return
	}
	msg := Message{ID: newID("msg"), Author: m.Name, AuthorID: m.ID, Text: strings.TrimSpace(req.Text), ReplyTo: req.ReplyTo, CreatedAt: time.Now().UTC()}
	c.Messages = append(c.Messages, msg)
	err := h.saveLocked()
	h.mu.Unlock()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, msg)
}

// Client talks to a team host with stored membership credentials.
type Client struct {
	URL      string `json:"url"`
	Token    string `json:"token"`
	MemberID string `json:"member_id,omitempty"`
	Name     string `json:"name,omitempty"`
	HTTP     *http.Client
}

// MemberClient is the persisted client config.
type MemberClient struct {
	URL      string `json:"url"`
	Token    string `json:"token"`
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
}

// SaveClient stores member credentials.
func SaveClient(c MemberClient) error {
	p, err := ClientPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(p, data, 0o600)
}

// LoadClient reads stored member credentials.
func LoadClient() (MemberClient, error) {
	p, err := ClientPath()
	if err != nil {
		return MemberClient{}, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return MemberClient{}, err
	}
	var c MemberClient
	return c, json.Unmarshal(data, &c)
}

func (c *Client) do(method, path string, body any, out any) error {
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 30 * time.Second}
	}
	var rd *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	} else {
		rd = strings.NewReader("")
	}
	req, err := http.NewRequest(method, strings.TrimRight(c.URL, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 400 {
		var em struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &em)
		if em.Error == "" {
			em.Error = resp.Status
		}
		return errors.New(em.Error)
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// Channels lists the team channels.
func (c *Client) Channels() ([]channelView, error) {
	var resp struct {
		Channels []channelView `json:"channels"`
	}
	if err := c.do("GET", "/team/channels", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Channels, nil
}

// Messages reads a channel's latest messages.
func (c *Client) Messages(channel string, limit int) ([]Message, error) {
	var resp struct {
		Messages []Message `json:"messages"`
	}
	path := "/team/channels/" + urlPath(channel) + "/messages"
	if limit > 0 {
		path += fmt.Sprintf("?limit=%d", limit)
	}
	if err := c.do("GET", path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Messages, nil
}

// Post sends a message to a channel.
func (c *Client) Post(channel, text, replyTo string) (Message, error) {
	var msg Message
	err := c.do("POST", "/team/channels/"+urlPath(channel)+"/messages", map[string]any{"text": text, "reply_to": replyTo}, &msg)
	return msg, err
}

func urlPath(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), " ", "%20")
}

// SortMessages is a helper for deterministic tests/output.
func SortMessages(msgs []Message) {
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].CreatedAt.Before(msgs[j].CreatedAt) })
}

// CreateChannel creates a channel (host/admin token required).
func (c *Client) CreateChannel(name string) (channelView, error) {
	var out struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	err := c.do("POST", "/team/channels", map[string]any{"name": name}, &out)
	return channelView{ID: out.ID, Name: out.Name}, err
}

// ArchiveChannel archives or reopens a channel (host/admin token required).
func (c *Client) ArchiveChannel(id string, archived bool) error {
	return c.do("POST", "/team/channels/"+urlPath(id)+"/archive", map[string]any{"archived": archived}, &struct{}{})
}

// CreateInvite creates a single-use invite (host/admin token required).
func (c *Client) CreateInvite(ttlHours int) (code string, expires time.Time, err error) {
	var out struct {
		Code      string    `json:"code"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	err = c.do("POST", "/team/invites", map[string]any{"ttl_hours": ttlHours}, &out)
	return out.Code, out.ExpiresAt, err
}

// Join redeems an invite code and returns a member client.
func Join(baseURL, code, name string) (*Client, MemberClient, error) {
	c := &Client{URL: baseURL}
	var out struct {
		MemberID string `json:"member_id"`
		Token    string `json:"token"`
		Name     string `json:"name"`
	}
	if err := c.do("POST", "/team/join", map[string]any{"code": code, "name": name}, &out); err != nil {
		return nil, MemberClient{}, err
	}
	mc := MemberClient{URL: baseURL, Token: out.Token, MemberID: out.MemberID, Name: out.Name}
	return &Client{URL: baseURL, Token: out.Token, MemberID: out.MemberID, Name: out.Name}, mc, nil
}
