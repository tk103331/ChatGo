package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"chatgo/internal/config"
	"chatgo/internal/hooks"
)

// hooksManager loads ~/.chatgo/hooks.json lazily.
func (cw *ChatWindow) hooksManager() *hooks.Manager {
	if cw.hooks == nil {
		cw.hooks = hooks.New("")
	}
	return cw.hooks
}

// wrapToolRuntime adds hooks, secret redaction and (when enabled) user tool
// approval around one model-visible tool.
func (cw *ChatWindow) wrapToolRuntime(t tool.BaseTool, env *builtinToolEnv) tool.BaseTool {
	if t == nil {
		return nil
	}
	return &runtimeTool{inner: t, cw: cw, env: env}
}

type runtimeTool struct {
	inner tool.BaseTool
	cw    *ChatWindow
	env   *builtinToolEnv
}

func (t *runtimeTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return t.inner.Info(ctx)
}

func (t *runtimeTool) InvokableRun(ctx context.Context, args string, opts ...tool.Option) (string, error) {
	info, _ := t.inner.Info(ctx)
	name := ""
	if info != nil {
		name = info.Name
	}
	// PreToolUse hook: may block or rewrite arguments.
	prePayload := map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       name,
		"tool_input":      rawJSONOrString(args),
	}
	pre, err := t.cw.hooksManager().Run(ctx, "PreToolUse", name, prePayload)
	if err == nil {
		if pre.Blocked {
			reason := pre.Reason
			if reason == "" {
				reason = "hook 阻止了工具调用"
			}
			return "", fmt.Errorf("工具调用被 hook 阻止: %s", reason)
		}
		if len(pre.UpdatedInput) > 0 {
			var obj map[string]any
			if json.Unmarshal(pre.UpdatedInput, &obj) == nil {
				if b, err := json.Marshal(obj); err == nil {
					args = string(b)
				}
			}
		}
	}
	if t.cw.toolNeedsApproval(name, args) {
		ok, err := t.cw.requestToolApproval(ctx, t.env, name, args)
		if err != nil {
			return "", err
		}
		if !ok {
			return "用户拒绝了工具调用：" + name + "。请换一种不需要该工具的方式继续，或向用户说明原因。", nil
		}
	}
	out, err := runInnerTool(ctx, t.inner, args, opts...)
	if err == nil {
		out = t.cw.redactSecrets(out)
	}
	// PostToolUse hook observes the result and may block it.
	postPayload := map[string]any{
		"hook_event_name": "PostToolUse",
		"tool_name":       name,
		"tool_input":      rawJSONOrString(args),
		"tool_result":     out,
	}
	if post, herr := t.cw.hooksManager().Run(ctx, "PostToolUse", name, postPayload); herr == nil && post.Blocked {
		reason := post.Reason
		if reason == "" {
			reason = "hook 阻止了工具结果"
		}
		return "工具结果被 hook 拦截: " + reason, nil
	}
	return out, nil
}

// runInnerTool invokes an invokable tool, or collects a streamable one.
func runInnerTool(ctx context.Context, inner tool.BaseTool, args string, opts ...tool.Option) (string, error) {
	if inv, ok := inner.(tool.InvokableTool); ok {
		return inv.InvokableRun(ctx, args, opts...)
	}
	if st, ok := inner.(tool.StreamableTool); ok {
		sr, err := st.StreamableRun(ctx, args, opts...)
		if err != nil {
			return "", err
		}
		defer sr.Close()
		var b strings.Builder
		for {
			chunk, err := sr.Recv()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", err
			}
			b.WriteString(chunk)
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("tool does not support invocation")
}

// rawJSONOrString embeds valid JSON as JSON; anything else becomes a JSON
// string so hook input stays parseable.
func rawJSONOrString(s string) any {
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		return v
	}
	return s
}

// toolNeedsApproval reports whether the approval policy covers this call.
func (cw *ChatWindow) toolNeedsApproval(name, args string) bool {
	mode := "dangerous"
	if cw.cfg != nil {
		mode = cw.cfg.ToolApprovalMode()
	}
	if mode == "off" || name == "" {
		return false
	}
	if cw.cfg != nil && containsStr(cw.cfg.ApprovedTools, name) {
		return false
	}
	if mode == "all" {
		return true
	}
	if cw.cfg != nil {
		if bt, ok := cw.findBuiltinTool(name); ok {
			switch bt.Type {
			case "commandline", "jssandbox":
				return true
			case "filesystem":
				var in struct {
					Action string `json:"action"`
				}
				_ = json.Unmarshal([]byte(args), &in)
				return strings.EqualFold(strings.TrimSpace(in.Action), "write")
			case "plugin":
				return true
			default:
				return false
			}
		}
	}
	// MCP and other external tools may have side effects outside the app.
	switch name {
	case "skill", "ask_question", "update_plan", "a2ui", "knowledge_search", "memory":
		return false
	case "web_search", "duckduckgo_search", "bing_search", "google_search", "wikipedia", "http_request", "webview":
		return false
	}
	return true
}

// requestToolApproval asks the user (desktop panel, web UI or channel) and
// returns whether the call may run.
func (cw *ChatWindow) requestToolApproval(ctx context.Context, env *builtinToolEnv, name, args string) (bool, error) {
	if cw.cfg != nil && containsStr(cw.cfg.ApprovedTools, name) {
		return true, nil
	}
	// Bots run unattended; the bot owner configured those tools explicitly.
	if env != nil && env.channel != nil {
		return true, nil
	}
	preview := args
	if r := []rune(preview); len(r) > 1200 {
		preview = string(r[:1200]) + "\n…"
	}
	question := "允许执行工具「" + name + "」吗？\n" + preview
	items := []*askQuestionItem{{
		question: question,
		options:  []string{"允许一次", "始终允许", "拒绝"},
	}}
	answer := ""
	if env != nil && env.ask != nil {
		a, err := env.ask(ctx, items)
		if err != nil {
			return false, nil
		}
		answer = a
	} else if cw.window == nil && cw.dispatch == nil {
		// Headless runs (tests, standalone daemon) have nobody to ask.
		return true, nil
	} else {
		convID := ""
		if cw.cur != nil {
			convID = cw.cur.ID
		}
		reply := make(chan string, 1)
		ready := make(chan struct{})
		cw.postMain(func() {
			defer close(ready)
			cw.askQ = &askQuestion{title: "需要工具授权", items: items, reply: reply, convID: convID}
			cw.invalidate()
			cw.notifyAttention(convID, "需要工具授权", "允许执行 "+name+"？")
		})
		<-ready
		waitCtx, cancel := context.WithTimeout(ctx, askQuestionTimeout)
		defer cancel()
		select {
		case answer = <-reply:
		case <-waitCtx.Done():
			cw.postMain(func() {
				cw.askQ = nil
				cw.invalidate()
			})
			return false, fmt.Errorf("工具授权超时")
		}
	}
	if toolApprovalAlways(answer) {
		if cw.cfg != nil {
			cw.cfg.ApprovedTools = append(cw.cfg.ApprovedTools, name)
			_ = config.SaveConfig(cw.cfg)
		}
		return true, nil
	}
	return toolApprovalAllowed(answer), nil
}

func toolApprovalAllowed(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return strings.Contains(a, "允许") || strings.Contains(a, "always") ||
		a == "yes" || a == "allow" || a == "ok" || a == "是"
}

func toolApprovalAlways(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return strings.Contains(a, "始终") || strings.Contains(a, "always")
}

// configSecrets returns configured secret values long enough to redact.
func (cw *ChatWindow) configSecrets() []string {
	if cw.cfg == nil {
		return nil
	}
	set := map[string]bool{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if len(v) >= 6 {
			set[v] = true
		}
	}
	for _, p := range cw.cfg.Providers {
		add(p.APIKey)
	}
	for _, ch := range cw.cfg.Channels {
		add(ch.AppSecret)
	}
	add(cw.cfg.Relay.DesktopSecret)
	for _, d := range cw.cfg.Relay.Devices {
		add(d.E2EKey)
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	// Longest first so a shorter secret that is a prefix does not leave a
	// fragment behind.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && len(out[j]) > len(out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// redactSecrets replaces configured secrets in tool output before the model
// (and the stored conversation) can see them.
func (cw *ChatWindow) redactSecrets(s string) string {
	if s == "" {
		return s
	}
	for _, secret := range cw.configSecrets() {
		if strings.Contains(s, secret) {
			s = strings.ReplaceAll(s, secret, "[已隐藏的密钥]")
		}
	}
	return s
}
