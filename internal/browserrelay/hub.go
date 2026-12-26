// Package browserrelay is the local bridge between ChatGo and its browser
// extension. The extension opens a WebSocket to /browser/ws; ChatGo (the CLI
// or the browser tool) POSTs actions to /browser/exec and the hub forwards
// them to the connected extension, waiting for the result.
package browserrelay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Info is written to ~/.chatgo/browser-relay.json so the CLI can find the
// running hub and its token.
type Info struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// Hub routes commands to one connected extension.
type Hub struct {
	token string
	mu    sync.Mutex
	conn  *websocket.Conn
	name  string
	seq   int
	wait  map[string]chan response
	srv   *http.Server
	addr  string
}

type command struct {
	Type   string         `json:"type"` // cmd
	ID     string         `json:"id"`
	Action string         `json:"action"`
	Params map[string]any `json:"params,omitempty"`
}

type response struct {
	Type  string          `json:"type"` // result
	ID    string          `json:"id"`
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// NewHub creates a hub requiring token for both extension and CLI access.
func NewHub(token string) *Hub {
	return &Hub{token: strings.TrimSpace(token), wait: map[string]chan response{}}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  16 << 10,
	WriteBufferSize: 16 << 10,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

func (h *Hub) authorized(r *http.Request) bool {
	if h.token == "" {
		return true
	}
	if r.URL.Query().Get("token") == h.token {
		return true
	}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") && strings.TrimSpace(strings.TrimPrefix(auth, "Bearer ")) == h.token {
		return true
	}
	return r.Header.Get("X-ChatGo-Token") == h.token
}

// Handler serves /browser/ws, /browser/exec and /browser/status.
func (h *Hub) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/browser/ws", h.handleWS)
	mux.HandleFunc("/browser/exec", h.handleExec)
	mux.HandleFunc("/browser/status", h.handleStatus)
	return mux
}

// Start listens on addr (default 127.0.0.1:8423), writes the info file and
// serves in the background. It returns the base URL.
func (h *Hub) Start(addr string) (string, error) {
	if strings.TrimSpace(addr) == "" {
		addr = "127.0.0.1:8423"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}
	h.addr = ln.Addr().String()
	h.srv = &http.Server{Handler: h.Handler()}
	go func() { _ = h.srv.Serve(ln) }()
	info := Info{URL: "http://" + h.addr, Token: h.token}
	if path, err := InfoPath(); err == nil {
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		if data, err := json.MarshalIndent(info, "", "  "); err == nil {
			_ = os.WriteFile(path, data, 0o600)
		}
	}
	return info.URL, nil
}

// StartOnListener is Start on an existing listener (used by tests).
func (h *Hub) StartOnListener(ln net.Listener) string {
	h.addr = ln.Addr().String()
	h.srv = &http.Server{Handler: h.Handler()}
	go func() { _ = h.srv.Serve(ln) }()
	return "http://" + h.addr
}

// Close stops the hub and rejects pending commands.
func (h *Hub) Close() error {
	h.mu.Lock()
	conn := h.conn
	h.conn = nil
	pending := h.wait
	h.wait = map[string]chan response{}
	h.mu.Unlock()
	for _, ch := range pending {
		select {
		case ch <- response{OK: false, Error: "relay closed"}:
		default:
		}
	}
	if conn != nil {
		_ = conn.Close()
	}
	if h.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		return h.srv.Shutdown(ctx)
	}
	return nil
}

// InfoPath returns ~/.chatgo/browser-relay.json.
func InfoPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo", "browser-relay.json"), nil
}

// Connected reports whether an extension is attached.
func (h *Hub) Connected() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conn != nil
}

// Name returns the extension's reported name, if any.
func (h *Hub) Name() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.name
}

// Exec sends one action to the extension and waits for its result.
func (h *Hub) Exec(ctx context.Context, action string, params map[string]any) (json.RawMessage, error) {
	h.mu.Lock()
	conn := h.conn
	if conn == nil {
		h.mu.Unlock()
		return nil, errors.New("浏览器扩展未连接")
	}
	h.seq++
	id := fmt.Sprintf("%d", h.seq)
	ch := make(chan response, 1)
	h.wait[id] = ch
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.wait, id)
		h.mu.Unlock()
	}()

	cmd := command{Type: "cmd", ID: id, Action: action, Params: params}
	h.mu.Lock()
	err := conn.WriteJSON(cmd)
	h.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if !res.OK {
			if res.Error == "" {
				res.Error = "extension returned an error"
			}
			return nil, errors.New(res.Error)
		}
		return res.Data, nil
	case <-time.After(45 * time.Second):
		return nil, errors.New("浏览器扩展响应超时")
	}
}

func (h *Hub) handleWS(w http.ResponseWriter, r *http.Request) {
	if !h.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "extension"
	}
	h.mu.Lock()
	if h.conn != nil {
		_ = h.conn.Close()
	}
	h.conn = conn
	h.name = name
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		if h.conn == conn {
			h.conn = nil
			h.name = ""
			for id, ch := range h.wait {
				select {
				case ch <- response{OK: false, Error: "extension disconnected"}:
				default:
				}
				delete(h.wait, id)
			}
		}
		h.mu.Unlock()
		_ = conn.Close()
	}()
	for {
		var msg struct {
			Type   string          `json:"type"`
			ID     string          `json:"id"`
			Name   string          `json:"name"`
			OK     bool            `json:"ok"`
			Error  string          `json:"error"`
			Data   json.RawMessage `json:"data"`
			Result json.RawMessage `json:"result"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		switch msg.Type {
		case "hello":
			if msg.Name != "" {
				h.mu.Lock()
				h.name = msg.Name
				h.mu.Unlock()
			}
		case "result":
			data := msg.Data
			if len(data) == 0 {
				data = msg.Result
			}
			h.mu.Lock()
			ch := h.wait[msg.ID]
			delete(h.wait, msg.ID)
			h.mu.Unlock()
			if ch != nil {
				select {
				case ch <- response{Type: "result", ID: msg.ID, OK: msg.OK, Error: msg.Error, Data: data}:
				default:
				}
			}
		}
	}
}

func (h *Hub) handleStatus(w http.ResponseWriter, r *http.Request) {
	if !h.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"connected": h.Connected(), "name": h.Name(),
	})
}

func (h *Hub) handleExec(w http.ResponseWriter, r *http.Request) {
	if !h.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Action string         `json:"action"`
		Params map[string]any `json:"params"`
		// Shorthand fields for the CLI.
		URL    string `json:"url,omitempty"`
		Ref    string `json:"ref,omitempty"`
		Text   string `json:"text,omitempty"`
		TabID  int    `json:"tab_id,omitempty"`
		Enter  bool   `json:"enter,omitempty"`
		Format string `json:"format,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if body.Action == "" {
		http.Error(w, "action is required", http.StatusBadRequest)
		return
	}
	params := body.Params
	if params == nil {
		params = map[string]any{}
	}
	if body.URL != "" {
		params["url"] = body.URL
	}
	if body.Ref != "" {
		params["ref"] = body.Ref
	}
	if body.Text != "" {
		params["text"] = body.Text
	}
	if body.TabID != 0 {
		params["tabId"] = body.TabID
	}
	if body.Enter {
		params["enter"] = true
	}
	if body.Format != "" {
		params["format"] = body.Format
	}
	data, err := h.Exec(r.Context(), body.Action, params)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": data})
}
