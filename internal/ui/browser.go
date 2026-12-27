package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"chatgo/internal/browserrelay"
	"chatgo/internal/config"
	"chatgo/pkg/models"
)

// startBrowserRelay starts the local browser-extension bridge when enabled.
func (cw *ChatWindow) startBrowserRelay() {
	if cw.cfg == nil || !cw.cfg.BrowserRelay.Enabled || cw.browserHub != nil {
		return
	}
	token := strings.TrimSpace(cw.cfg.BrowserRelay.Token)
	if token == "" {
		token = newWebToken()
		cw.cfg.BrowserRelay.Token = token
		_ = config.SaveConfig(cw.cfg)
	}
	hub := browserrelay.NewHub(token)
	addr, err := hub.Start(cw.cfg.BrowserRelay.Listen)
	if err != nil {
		log.Printf("[browser-relay] start: %v", err)
		cw.settings.browserMsg = "中继启动失败：" + err.Error()
		return
	}
	cw.browserHub = hub
	cw.settings.browserMsg = "中继已启动：" + addr
	log.Printf("[browser-relay] listening on %s (token %s), extension path /browser/ws", addr, token)
}

func (cw *ChatWindow) stopBrowserRelay() {
	if cw.browserHub != nil {
		_ = cw.browserHub.Close()
		cw.browserHub = nil
	}
}

// browserTool is the builtin `browser` tool backed by the browser extension
// relay.
func (cw *ChatWindow) browserTool(conv ...*models.Conversation) func(context.Context, string) (string, error) {
	return func(ctx context.Context, args string) (string, error) {
		var in struct {
			Action string `json:"action"`
			URL    string `json:"url"`
			Ref    string `json:"ref"`
			Text   string `json:"text"`
			TabID  int    `json:"tab_id"`
			Enter  bool   `json:"enter"`
			Format string `json:"format"`
		}
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return "", fmt.Errorf("参数解析失败: %w", err)
		}
		action := strings.ToLower(strings.TrimSpace(in.Action))
		switch action {
		case "status", "open", "snapshot", "click", "type", "screenshot":
		default:
			return "", fmt.Errorf("未知 action %q（应为 status/open/snapshot/click/type/screenshot）", in.Action)
		}
		if in.Action == "" {
			return "", fmt.Errorf("缺少必填参数 action")
		}
		if cw.browserHub == nil {
			return "", fmt.Errorf("浏览器中继未启用：请在 设置 → 浏览器扩展 中启用")
		}
		params := map[string]any{}
		if in.URL != "" {
			params["url"] = in.URL
		}
		if in.Ref != "" {
			params["ref"] = in.Ref
		}
		if in.Text != "" {
			params["text"] = in.Text
		}
		if in.TabID != 0 {
			params["tabId"] = in.TabID
		}
		if in.Enter {
			params["enter"] = true
		}
		if in.Format != "" {
			params["format"] = in.Format
		}
		data, err := cw.browserHub.Exec(ctx, action, params)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
}
