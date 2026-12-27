package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"chatgo/internal/config"
	"chatgo/internal/hooks"
	"chatgo/internal/webui"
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
	if et, ok := t.(tool.EnhancedInvokableTool); ok {
		return &enhancedRuntimeTool{inner: et, cw: cw, env: env}
	}
	return &runtimeTool{inner: t, cw: cw, env: env}
}

// enhancedRuntimeTool applies the same hooks/approval/redaction to an
// EnhancedInvokableTool, preserving multimodal ToolResult parts.
type enhancedRuntimeTool struct {
	inner tool.EnhancedInvokableTool
	cw    *ChatWindow
	env   *builtinToolEnv
}

func (t *enhancedRuntimeTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return t.inner.Info(ctx)
}

func (t *enhancedRuntimeTool) InvokableRun(ctx context.Context, arg *schema.ToolArgument, opts ...tool.Option) (*schema.ToolResult, error) {
	info, _ := t.inner.Info(ctx)
	name := ""
	if info != nil {
		name = info.Name
	}
	args := ""
	if arg != nil {
		args = arg.Text
	}
	pre, herr := t.cw.hooksManager().Run(ctx, "PreToolUse", name, map[string]any{
		"hook_event_name": "PreToolUse", "tool_name": name, "tool_input": rawJSONOrString(args),
	})
	if herr == nil {
		if pre.Blocked {
			reason := pre.Reason
			if reason == "" {
				reason = "hook 阻止了工具调用"
			}
			return nil, fmt.Errorf("工具调用被 hook 阻止: %s", reason)
		}
		if len(pre.UpdatedInput) > 0 {
			var obj map[string]any
			if json.Unmarshal(pre.UpdatedInput, &obj) == nil {
				if b, err := json.Marshal(obj); err == nil {
					args = string(b)
					arg = &schema.ToolArgument{Text: args}
				}
			}
		}
	}
	switch t.cw.toolApprovalDecision(name, args) {
	case "deny":
		return textToolResult("工具调用被审批规则拒绝：" + name + "。请换一种方式继续，或向用户说明原因。"), nil
	case "ask":
		ok, err := t.cw.requestToolApproval(ctx, t.env, name, args)
		if err != nil {
			return nil, err
		}
		if !ok {
			return textToolResult("用户拒绝了工具调用：" + name + "。请换一种不需要该工具的方式继续，或向用户说明原因。"), nil
		}
	}
	res, err := t.inner.InvokableRun(ctx, arg, opts...)
	if err != nil {
		return nil, err
	}
	summary, _ := summarizeToolResultParts(res)
	// Redact configured secrets in text parts.
	if res != nil {
		for i := range res.Parts {
			if res.Parts[i].Type == schema.ToolPartTypeText {
				res.Parts[i].Text = t.cw.redactSecrets(res.Parts[i].Text)
			}
		}
		summary, _ = summarizeToolResultParts(res)
	}
	post, perr := t.cw.hooksManager().Run(ctx, "PostToolUse", name, map[string]any{
		"hook_event_name": "PostToolUse", "tool_name": name,
		"tool_input": rawJSONOrString(args), "tool_result": summary,
	})
	if perr == nil && post.Blocked {
		reason := post.Reason
		if reason == "" {
			reason = "hook 阻止了工具结果"
		}
		return textToolResult("工具结果被 hook 拦截: " + reason), nil
	}
	return res, nil
}

func textToolResult(text string) *schema.ToolResult {
	return &schema.ToolResult{Parts: []schema.ToolOutputPart{{Type: schema.ToolPartTypeText, Text: text}}}
}

func summarizeToolResultParts(res *schema.ToolResult) (string, int) {
	if res == nil {
		return "", 0
	}
	var b strings.Builder
	images := 0
	for _, p := range res.Parts {
		switch p.Type {
		case schema.ToolPartTypeText:
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(p.Text)
		case schema.ToolPartTypeImage:
			images++
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString("[图片]")
		}
	}
	return b.String(), images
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
	switch t.cw.toolApprovalDecision(name, args) {
	case "deny":
		return "工具调用被审批规则拒绝：" + name + "。请换一种方式继续，或向用户说明原因。", nil
	case "ask":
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

// toolNeedsApproval reports whether the approval policy asks or denies this
// call (used by tests and callers that only need a boolean).
func (cw *ChatWindow) toolNeedsApproval(name, args string) bool {
	d := cw.toolApprovalDecision(name, args)
	return d == "ask" || d == "deny"
}

// toolApprovalDecision resolves the policy for a tool call: "allow", "deny"
// or "ask". The order is: off policy, always-approved tools, explicit
// user approval rules (tool name + argument regexp), mode all/dangerous.
func (cw *ChatWindow) toolApprovalDecision(name, args string) string {
	mode := "dangerous"
	if cw.cfg != nil {
		mode = cw.cfg.ToolApprovalMode()
	}
	if name == "" {
		return "allow"
	}
	if mode == "off" {
		return "allow"
	}
	if cw.cfg != nil && containsStr(cw.cfg.ApprovedTools, name) {
		return "allow"
	}
	if cw.cfg != nil {
		for _, rule := range cw.cfg.ApprovalRules {
			if rule.Tool != "" && rule.Tool != "*" && !strings.EqualFold(rule.Tool, name) {
				continue
			}
			if strings.TrimSpace(rule.ArgsPattern) != "" {
				re, err := regexp.Compile(rule.ArgsPattern)
				if err != nil || !re.MatchString(args) {
					continue
				}
			}
			switch strings.ToLower(strings.TrimSpace(rule.Decision)) {
			case "allow", "deny", "ask":
				return strings.ToLower(strings.TrimSpace(rule.Decision))
			}
		}
	}
	if mode == "all" {
		return "ask"
	}
	if cw.cfg != nil {
		if bt, ok := cw.findBuiltinTool(name); ok {
			switch bt.Type {
			case "commandline", "jssandbox":
				return "ask"
			case "filesystem":
				var in struct {
					Action string `json:"action"`
				}
				_ = json.Unmarshal([]byte(args), &in)
				if strings.EqualFold(strings.TrimSpace(in.Action), "write") {
					return "ask"
				}
				return "allow"
			case "plugin":
				return "ask"
			case "computeruse":
				var in struct {
					Action string `json:"action"`
				}
				_ = json.Unmarshal([]byte(args), &in)
				switch strings.ToLower(strings.TrimSpace(in.Action)) {
				case "status", "stop", "resume":
					return "allow"
				}
				return "ask"
			case "remotehost":
				var in struct {
					Action string `json:"action"`
				}
				_ = json.Unmarshal([]byte(args), &in)
				switch strings.ToLower(strings.TrimSpace(in.Action)) {
				case "list":
					return "allow"
				}
				return "ask"
			case "voice":
				return "ask"
			case "browser":
				var in struct {
					Action string `json:"action"`
				}
				_ = json.Unmarshal([]byte(args), &in)
				switch strings.ToLower(strings.TrimSpace(in.Action)) {
				case "click", "type", "open":
					return "ask"
				}
				return "allow"
			default:
				return "allow"
			}
		}
	}
	// MCP and other external tools may have side effects outside the app.
	switch name {
	case "skill", "ask_question", "update_plan", "a2ui", "knowledge_search", "memory", "subagent":
		return "allow"
	case "web_search", "duckduckgo_search", "bing_search", "google_search", "wikipedia", "http_request", "webview":
		return "allow"
	}
	return "ask"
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
	} else if !cw.hasUI() {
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
			cw.askQ = &askQuestion{id: cw.newID(), title: "需要工具授权", items: items, reply: reply, convID: convID}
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

// PendingInteractions exposes the desktop's pending ask/approval card to the
// unified web API. It runs on the main thread to read cw.askQ safely.
func (cw *ChatWindow) PendingInteractions() []webui.PendingEntry {
	if !cw.hasUI() {
		return nil
	}
	out := make(chan []webui.PendingEntry, 1)
	ran := make(chan struct{})
	cw.postMain(func() {
		defer close(ran)
		q := cw.askQ
		if q == nil {
			out <- nil
			return
		}
		items := make([]webui.AskItem, 0, len(q.items))
		for _, it := range q.items {
			items = append(items, webui.AskItem{Question: it.question, Options: it.options})
		}
		info := webui.InteractionInfo{ID: q.id, Kind: "ask", Items: items}
		out <- []webui.PendingEntry{{SessionID: q.convID, Interaction: info}}
	})
	select {
	case <-ran:
	case <-time.After(2 * time.Second):
		return nil
	}
	select {
	case res := <-out:
		return res
	default:
		return nil
	}
}

// AnswerInteraction answers the desktop's pending card from an external
// client (Web/phone/CLI). It refuses an answer to a superseded interaction.
func (cw *ChatWindow) AnswerInteraction(sessionID, interactionID, answer string, canceled bool) error {
	if !cw.hasUI() {
		return fmt.Errorf("当前没有可交互界面")
	}
	res := make(chan error, 1)
	cw.postMain(func() {
		q := cw.askQ
		if q == nil {
			res <- fmt.Errorf("没有待处理的交互")
			return
		}
		if q.id != "" && interactionID != "" && q.id != interactionID {
			res <- fmt.Errorf("交互已变化，请刷新后重试")
			return
		}
		if sessionID != "" && q.convID != "" && q.convID != sessionID {
			res <- fmt.Errorf("交互属于其他会话")
			return
		}
		if canceled {
			answer = "用户取消了提问"
		}
		if strings.TrimSpace(answer) == "" {
			res <- fmt.Errorf("回答为空")
			return
		}
		cw.askQ = nil
		select {
		case q.reply <- answer:
			res <- nil
		default:
			res <- fmt.Errorf("回答未能送达")
		}
		cw.invalidate()
	})
	select {
	case err := <-res:
		return err
	case <-time.After(5 * time.Second):
		return fmt.Errorf("等待主线程超时")
	}
}

// ApprovalGrants lists tools currently always allowed.
func (cw *ChatWindow) ApprovalGrants() []string {
	if cw.cfg == nil {
		return nil
	}
	return append([]string(nil), cw.cfg.ApprovedTools...)
}

// RevokeApproval removes a tool from the always-allowed list.
func (cw *ChatWindow) RevokeApproval(name string) error {
	if cw.cfg == nil {
		return nil
	}
	if !containsStr(cw.cfg.ApprovedTools, name) {
		return fmt.Errorf("未找到授权：%s", name)
	}
	var out []string
	for _, n := range cw.cfg.ApprovedTools {
		if n != name {
			out = append(out, n)
		}
	}
	cw.cfg.ApprovedTools = out
	return config.SaveConfig(cw.cfg)
}
