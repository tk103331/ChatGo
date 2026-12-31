package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/jssandbox"
	"chatgo/internal/netx"
	"chatgo/pkg/models"

	"github.com/cloudwego/eino/schema"
)

// builtinToolParams returns the JSON-schema parameters a builtin tool accepts
// from the model.
func builtinToolParams(toolType string) map[string]*schema.ParameterInfo {
	switch toolType {
	case "httprequest":
		return map[string]*schema.ParameterInfo{
			"url":     {Type: schema.String, Desc: "请求 URL", Required: true},
			"method":  {Type: schema.String, Desc: "HTTP 方法，默认 GET"},
			"headers": {Type: schema.String, Desc: "请求头，JSON 对象字符串，可选"},
			"body":    {Type: schema.String, Desc: "请求体，可选"},
		}
	case "commandline":
		return map[string]*schema.ParameterInfo{
			"command": {Type: schema.String, Desc: "要执行的 shell 命令（" + shellDescription() + "）", Required: true},
		}
	case "filesystem":
		return map[string]*schema.ParameterInfo{
			"action":  {Type: schema.String, Desc: "操作：read（读）/ write（写）/ list（列出目录）", Required: true},
			"path":    {Type: schema.String, Desc: "相对工作目录的路径", Required: true},
			"content": {Type: schema.String, Desc: "写入的文本内容，action=write 时必填"},
			"offset":  {Type: schema.Integer, Desc: "读取起始行，从 0 开始，可选"},
			"limit":   {Type: schema.Integer, Desc: "读取行数，可选，默认 200"},
		}
	case "jssandbox":
		return map[string]*schema.ParameterInfo{
			"code":     {Type: schema.String, Desc: "JavaScript/TypeScript 代码，需 export 一个 run(input) 函数", Required: true},
			"input":    {Type: schema.String, Desc: "传入 run 函数的 JSON 输入，可选"},
			"function": {Type: schema.String, Desc: "要调用的导出函数名，默认 run"},
		}
	case "webview":
		return webviewParams()
	case "knowledge_search":
		return map[string]*schema.ParameterInfo{
			"query":          {Type: schema.String, Desc: "检索关键词或问题", Required: true},
			"knowledge_base": {Type: schema.String, Desc: "知识库名称，留空检索全部知识库"},
			"top_k":          {Type: schema.Integer, Desc: "返回片段数，默认 5，最多 20"},
		}
	case "memory":
		return map[string]*schema.ParameterInfo{
			"action":     {Type: schema.String, Desc: "操作：remember / update / search / list / forget", Required: true},
			"content":    {Type: schema.String, Desc: "action=remember 时要记住的内容"},
			"query":      {Type: schema.String, Desc: "action=search 时的检索问题"},
			"kind":       {Type: schema.String, Desc: "记忆类型：preference / project / decision / fact，可选"},
			"id":         {Type: schema.String, Desc: "action=forget/update 时的记忆 ID"},
			"top_k":      {Type: schema.Integer, Desc: "返回条数，默认 5"},
			"importance": {Type: schema.Number, Desc: "重要度 0~1，可选"},
			"durability": {Type: schema.String, Desc: "permanent 或 temporary，可选"},
			"tags":       {Type: schema.Array, Desc: "标签列表，可选"},
		}
	case "browser":
		return map[string]*schema.ParameterInfo{
			"action": {Type: schema.String, Desc: "操作：status / open / snapshot / click / type / screenshot", Required: true},
			"url":    {Type: schema.String, Desc: "action=open 时要打开的地址"},
			"ref":    {Type: schema.String, Desc: "snapshot 返回的元素引用，如 e12"},
			"text":   {Type: schema.String, Desc: "action=type 时要输入的文字"},
			"tab_id": {Type: schema.Integer, Desc: "浏览器标签页 ID，可选（open 会返回）"},
			"enter":  {Type: schema.Boolean, Desc: "action=type 后是否按回车"},
			"format": {Type: schema.String, Desc: "action=screenshot 时的格式：png（默认）或 jpeg"},
		}
	case "voice":
		return map[string]*schema.ParameterInfo{
			"action": {Type: schema.String, Desc: "操作：speak（朗读）/ transcribe（转写音频文件）", Required: true},
			"text":   {Type: schema.String, Desc: "action=speak 时要朗读的文本"},
			"path":   {Type: schema.String, Desc: "action=transcribe 时的本地音频文件路径"},
		}
	case "computeruse":
		return map[string]*schema.ParameterInfo{
			"action": {Type: schema.String, Desc: "操作：status / displays / request_permissions / stop / resume / letgo / screenshot / batch / windows / active_window / activate / ax_snapshot / click / rightclick / doubleclick / move / drag / scroll / type / key / hold / release / wait。支持多屏幕：先用 displays 或 screenshot 查看所有屏幕，再用 display 指定目标屏幕；推荐使用 batch 一次提交多步连续动作（自动按目标屏幕坐标系换算并在画面静止后回传该屏新截图）", Required: true},
			"display": {Type: schema.String, Desc: "目标屏幕（可选）：序号（\"1\"=主屏，\"2\"=副屏…）、屏幕 ID、名称关键词、方位（left/right/top/bottom）、cursor（光标所在屏）、active（当前前台窗口所在屏）或 all（全部屏幕拼接全景）；留空时 screenshot 默认主屏，操作及 observe 截图自动沿用上次截图屏幕"},
			"actions": {
				Type: schema.Array,
				Desc: "action=batch 时的顺序动作数组",
				ElemInfo: &schema.ParameterInfo{
					Type: schema.Object,
					SubParams: map[string]*schema.ParameterInfo{
						"do":        {Type: schema.String, Desc: "动作类型：click / rightclick / doubleclick / move / drag / scroll / type / key / hold / release / wait / activate", Required: true},
						"display":   {Type: schema.String, Desc: "可选：仅覆盖本步目标屏幕（如 \"1\"、\"2\"、\"right\"、\"all\"）"},
						"x":         {Type: schema.Number, Desc: "起点/目标 X 坐标（数字）"},
						"y":         {Type: schema.Number, Desc: "起点/目标 Y 坐标（数字）"},
						"to_x":      {Type: schema.Number, Desc: "drag 终点 X（数字）"},
						"to_y":      {Type: schema.Number, Desc: "drag 终点 Y（数字）"},
						"button":    {Type: schema.String, Desc: "鼠标按键：left / right / middle"},
						"count":     {Type: schema.Integer, Desc: "点击或按键重复次数（整数）"},
						"modifiers": {Type: schema.Array, Desc: "点击时同时按住的修饰键数组，如 [\"cmd\"]", ElemInfo: &schema.ParameterInfo{Type: schema.String}},
						"direction": {Type: schema.String, Desc: "scroll 方向：up / down / left / right"},
						"pages":     {Type: schema.Number, Desc: "scroll 页数（数字，如 0.5）"},
						"delta":     {Type: schema.Integer, Desc: "scroll 像素或格数（整数）"},
						"text":      {Type: schema.String, Desc: "type 要输入的文字"},
						"key":       {Type: schema.String, Desc: "key/hold/release 按键或组合键，如 enter、cmd+c"},
						"seconds":   {Type: schema.Number, Desc: "wait 等待秒数或 key 长按秒数（数字，如 0.8，最长 10）"},
						"app":       {Type: schema.String, Desc: "activate 要激活的应用名称"},
					},
				},
			},
			"x":       {Type: schema.Number, Desc: "目标坐标 X（数字，截图后自动按像素或 0~1000 网格换算为全局屏幕点位）"},
			"y":       {Type: schema.Number, Desc: "目标坐标 Y（数字，截图后自动按像素或 0~1000 网格换算为全局屏幕点位）"},
			"x2":      {Type: schema.Number, Desc: "drag 终点 X（数字）"},
			"y2":      {Type: schema.Number, Desc: "drag 终点 Y（数字）"},
			"dx":      {Type: schema.Integer, Desc: "scroll 水平滚动量（整数），正数向右"},
			"dy":      {Type: schema.Integer, Desc: "scroll 垂直滚动量（整数），正数向下"},
			"delta":   {Type: schema.Integer, Desc: "scroll 垂直滚动量（整数，兼容参数），正数向下"},
			"text":    {Type: schema.String, Desc: "action=type 时要输入的文字（支持 Unicode，自动避开输入法干扰）"},
			"key":     {Type: schema.String, Desc: "action=key/hold/release 时的按键或组合，如 enter、cmd+c、cmd+shift+p"},
			"app":     {Type: schema.String, Desc: "action=activate 时要激活的应用名称"},
			"seconds": {Type: schema.Number, Desc: "action=wait 时的等待秒数（数字，最长 10 秒）"},
			"observe": {Type: schema.Boolean, Desc: "操作完成后自动等待画面静止并回传截图（batch 默认 true，单步默认 false）"},
		}
	case "subagent":
		return map[string]*schema.ParameterInfo{
			"action":          {Type: schema.String, Desc: "操作：run（同步，默认）/ spawn（异步）/ list / read / wait / send / stop"},
			"task":            {Type: schema.String, Desc: "交给子代理的完整任务说明（run/spawn/send 必填）"},
			"agent":           {Type: schema.String, Desc: "执行子任务的 Agent 引用（留空沿用当前 Agent）"},
			"workspace":       {Type: schema.String, Desc: "子任务工作目录，留空沿用当前工作区"},
			"model":           {Type: schema.String, Desc: "指定模型（provider::model 或 ::model），可选"},
			"branch":          {Type: schema.String, Desc: "为子任务创建/签出 git worktree 的分支名，可选"},
			"new_branch":      {Type: schema.Boolean, Desc: "配合 branch：true 从 HEAD 新建分支，false 签出已有分支"},
			"id":              {Type: schema.String, Desc: "read/send/stop 的子任务会话 ID"},
			"ids":             {Type: schema.Array, Desc: "wait 时指定等待的子任务 ID 列表，留空等待全部"},
			"wait_any":        {Type: schema.Boolean, Desc: "wait：true 任意一个完成即返回，false 等待全部"},
			"timeout_seconds": {Type: schema.Integer, Desc: "wait 超时秒数，默认 60"},
		}
	case "update_plan":
		return map[string]*schema.ParameterInfo{
			"entries": {Type: schema.Array, Desc: "完整任务列表，每次提交全部条目：content（任务描述）、priority（high/medium/low）、status（pending/in_progress/completed）", Required: true},
		}
	case "ask_question":
		return map[string]*schema.ParameterInfo{
			"questions": {Type: schema.Array, Desc: "问题列表，每项含 question（问题文本）和 options（可选回答列表，留空则只有输入框）。一次问多个问题会用分页展示", Required: true},
		}
	case "a2ui":
		return map[string]*schema.ParameterInfo{
			"surface_id": {Type: schema.String, Desc: "界面唯一标识，同一轮内不要重复"},
			"catalog_id": {Type: schema.String, Desc: "A2UI catalog，留空使用 Basic Catalog"},
			"components": {Type: schema.Array, Desc: "A2UI 1.0 组件列表（扁平数组），必须有一个 id 为 root 的组件；元素形如 {id, component, child/children, 属性}"},
			"data_model": {Type: schema.Object, Desc: "界面初始数据模型，组件用 {@path: '/字段'} 绑定"},
			"messages":   {Type: schema.Array, Desc: "可选：直接提供完整 A2UI 1.0 envelope 列表，提供后忽略 surface_id/components/data_model"},
			"renderer":   {Type: schema.String, Desc: "渲染方式：auto（默认，按 catalog 和组件能力路由）/ native（只用 MyGo 原生）/ web（只用 WebView）"},
			"web_bundle": {Type: schema.String, Desc: "renderer=web 时选择已注册的 Web bundle：basic（默认）/ react（官方 @a2ui/react）/ copilot（@copilotkit/a2ui-renderer）；未知 ID 会报错"},
		}
	}
	return map[string]*schema.ParameterInfo{}
}

// builtinToolHandler returns the executor for a builtin tool, reading its
// runtime settings from the tool config.
func (cw *ChatWindow) builtinToolHandler(tool *config.BuiltinTool, root string, env *builtinToolEnv, conv ...*models.Conversation) func(context.Context, string) (string, error) {
	params := builtinToolParams(tool.Type)
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	log.Printf("[builtin] %s exposed params=%v", tool.Type, keys)
	switch tool.Type {
	case "httprequest":
		timeout := configSeconds(tool.Config["timeout"], 30)
		return func(ctx context.Context, args string) (string, error) {
			var in struct {
				URL     string `json:"url"`
				Method  string `json:"method"`
				Headers string `json:"headers"`
				Body    string `json:"body"`
			}
			if err := json.Unmarshal([]byte(args), &in); err != nil {
				return "", fmt.Errorf("参数解析失败: %w", err)
			}
			if strings.TrimSpace(in.URL) == "" {
				return "", fmt.Errorf("缺少必填参数 url")
			}
			return httpRequest(ctx, in.Method, in.URL, in.Headers, in.Body, timeout)
		}
	case "commandline":
		allowed := splitList(tool.Config["allowed_commands"])
		return func(ctx context.Context, args string) (string, error) {
			var in struct {
				Command string `json:"command"`
			}
			log.Printf("[builtin] commandline args=%q allowed=%v", args, allowed)
			_ = json.Unmarshal([]byte(args), &in)
			if in.Command == "" {
				in.Command = strings.TrimSpace(args)
			}
			cmd := in.Command
			// The allow list gates the command the model asked for, before
			// any rewrite: rtk turns it into "rtk <cmd>", whose first word
			// would not be in the list.
			if err := checkCommandAllowed(cmd, allowed); err != nil {
				return "", err
			}
			if cw.cfg.RTKEnabled {
				if rewritten, blocked := cw.rtkRewrite(cmd); blocked {
					return "RTK 已阻止该命令：" + rewritten, nil
				} else if rewritten != "" {
					cmd = rewritten
				}
			}
			log.Printf("[builtin] commandline command=%q rewritten=%q", in.Command, cmd)
			dir, err := conversationToolDir(root, conv...)
			if err != nil {
				return "", err
			}
			out, err := runCommand(ctx, cmd, nil, dir)
			log.Printf("[builtin] commandline command=%q out=%q err=%v", in.Command, out, err)
			return out, err
		}
	case "filesystem":
		return func(_ context.Context, args string) (string, error) {
			var raw map[string]any
			if err := json.Unmarshal([]byte(args), &raw); err != nil {
				return "", fmt.Errorf("参数解析失败: %w", err)
			}
			action := strVal(raw["action"])
			path := strVal(raw["path"])
			if path == "" {
				return "", fmt.Errorf("缺少必填参数 path")
			}
			dir, err := conversationToolDir(root, conv...)
			if err != nil {
				return "", err
			}
			abs, err := withinDir(dir, path)
			if err != nil {
				return "", err
			}
			switch strings.ToLower(strings.TrimSpace(action)) {
			case "read":
				data, err := os.ReadFile(abs)
				if err != nil {
					return "", err
				}
				lines := strings.Split(string(data), "\n")
				offset := intVal(raw["offset"], 0)
				limit := intVal(raw["limit"], 200)
				if offset < 0 {
					offset = 0
				}
				if limit <= 0 {
					limit = 200
				}
				if offset > len(lines) {
					offset = len(lines)
				}
				end := offset + limit
				if end > len(lines) {
					end = len(lines)
				}
				return strings.Join(lines[offset:end], "\n"), nil
			case "write":
				if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
					return "", err
				}
				if err := os.WriteFile(abs, []byte(strVal(raw["content"])), 0o644); err != nil {
					return "", err
				}
				return "已写入 " + abs, nil
			case "list":
				entries, err := os.ReadDir(abs)
				if err != nil {
					return "", err
				}
				var names []string
				for _, e := range entries {
					name := e.Name()
					if e.IsDir() {
						name += "/"
					}
					names = append(names, name)
				}
				sort.Strings(names)
				if len(names) == 0 {
					return "(空目录)", nil
				}
				return strings.Join(names, "\n"), nil
			}
			return "", fmt.Errorf("未知 action %q（应为 read/write/list）", action)
		}
	case "jssandbox":
		scfg := jssandbox.ParseConfig(tool.Config)
		return func(ctx context.Context, args string) (string, error) {
			var in struct {
				Code     string `json:"code"`
				Input    string `json:"input"`
				Function string `json:"function"`
			}
			if err := json.Unmarshal([]byte(args), &in); err != nil {
				return "", fmt.Errorf("参数解析失败: %w", err)
			}
			if strings.TrimSpace(in.Code) == "" {
				return "", fmt.Errorf("缺少必填参数 code")
			}
			return jssandbox.Run(ctx, in.Code, in.Input, in.Function, scfg)
		}
	case "webview":
		return cw.webviewTool
	case "knowledge_search":
		return cw.knowledgeSearchTool(tool.Config)
	case "memory":
		return cw.memoryTool(tool.Config, conv...)
	case "browser":
		return cw.browserTool(conv...)
	case "voice":
		return cw.voiceTool()
	case "computeruse":
		return cw.computerUseTool(env, conv...)
	case "subagent":
		return cw.subagentTool(env, conv...)
	case "ask_question":
		return cw.askQuestionTool(env, conv...)
	case "a2ui":
		return cw.a2uiTool
	case "update_plan":
		var target *models.Conversation
		if len(conv) > 0 {
			target = conv[0]
		}
		return cw.updatePlanTool(target)
	}
	return func(context.Context, string) (string, error) {
		return "工具 " + tool.Type + " 暂未实现", nil
	}
}

// Projectless sessions only need a directory when a tool or ACP process runs.
// Keep its files across turns without registering the directory as a project.
func conversationToolDir(root string, conv ...*models.Conversation) (string, error) {
	if root != "" || len(conv) == 0 || conv[0] == nil {
		return root, nil
	}
	id := conv[0].ID
	if !filepath.IsLocal(id) || filepath.Base(id) != id || id == "." {
		return "", fmt.Errorf("无效的会话 ID")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".chatgo", "session-files", id)
	return dir, os.MkdirAll(dir, 0o700)
}

// fileRoot is the default directory for standalone file operations.
func (cw *ChatWindow) fileRoot() string {
	if cw.workspace != "" {
		return cw.workspace
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// withinDir joins rel to root and rejects paths that escape it.
func withinDir(root, rel string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(filepath.Join(root, rel))
	if err != nil {
		return "", err
	}
	if abs != root && !strings.HasPrefix(abs, root+string(filepath.Separator)) {
		return "", fmt.Errorf("路径越权: %s", rel)
	}
	return abs, nil
}

// strVal coerces a decoded JSON value to a string.
func strVal(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}

// intVal coerces a decoded JSON value to an int, returning def otherwise.
func intVal(v any, def int) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return int(n)
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil {
			return n
		}
	}
	return def
}

// httpRequest performs an HTTP request and returns the status and body.
func httpRequest(ctx context.Context, method, url, headers, body string, timeout time.Duration) (string, error) {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = http.MethodGet
	}
	var rdr io.Reader
	if strings.TrimSpace(body) != "" {
		rdr = strings.NewReader(body)
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, method, url, rdr)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(headers) != "" {
		var h map[string]string
		if err := json.Unmarshal([]byte(headers), &h); err == nil {
			for k, v := range h {
				req.Header.Set(k, v)
			}
		}
	}
	resp, err := netx.Default().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return fmt.Sprintf("HTTP %d\n\n%s", resp.StatusCode, strings.TrimSpace(string(data))), nil
}

// checkCommandAllowed rejects a command whose program is not in the allow
// list, or passes it when the list is empty, wildcarded, or the program has
// no base name.
func checkCommandAllowed(command string, allowed []string) error {
	if len(allowed) == 0 || containsStr(allowed, "*") {
		return nil
	}
	first := command
	if i := strings.IndexAny(first, " \t"); i >= 0 {
		first = first[:i]
	}
	name := filepath.Base(first)
	if !containsCommand(allowed, name) {
		return fmt.Errorf("命令 %q 不在允许列表（%s）", first, strings.Join(allowed, ", "))
	}
	return nil
}

// containsCommand compares a command name against the allow list. Windows
// command names are case-insensitive and usually written with .exe, while the
// list stores bare lowercase names.
func containsCommand(allowed []string, name string) bool {
	return containsCommandFor(runtime.GOOS, allowed, name)
}

// containsCommandFor is containsCommand with the platform injected, so the
// Windows matching rules can be tested on any host.
func containsCommandFor(goos string, allowed []string, name string) bool {
	if goos != "windows" {
		return containsStr(allowed, name)
	}
	name = strings.TrimSuffix(strings.ToLower(name), ".exe")
	for _, a := range allowed {
		if strings.TrimSuffix(strings.ToLower(a), ".exe") == name {
			return true
		}
	}
	return false
}

// runCommand runs a shell command when its program is in the allow list.
func runCommand(ctx context.Context, command string, allowed []string, dir string) (string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", fmt.Errorf("缺少必填参数 command")
	}
	if err := checkCommandAllowed(command, allowed); err != nil {
		return "", err
	}
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, err := shellCommandContext(cctx, command, dir).CombinedOutput()
	result := strings.TrimSpace(string(out))
	if err != nil {
		return result + "\n" + err.Error(), nil
	}
	if result == "" {
		result = "(无输出)"
	}
	return result, nil
}

// configSeconds parses a seconds config value with a fallback default.
func configSeconds(v string, def int) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return time.Duration(def) * time.Second
}

// splitList splits a comma-separated config value into trimmed items.
func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// updatePlanTool records the agent's task list on the conversation, so the
// plan panel above the composer reflects it. The agent sends the whole list
// each time, matching the ACP rule: a plan update replaces the old one.
func (cw *ChatWindow) updatePlanTool(target *models.Conversation) func(context.Context, string) (string, error) {
	return func(_ context.Context, args string) (string, error) {
		var in struct {
			Entries []struct {
				Content  string `json:"content"`
				Priority string `json:"priority"`
				Status   string `json:"status"`
			} `json:"entries"`
		}
		if err := json.Unmarshal([]byte(args), &in); err != nil {
			return "", fmt.Errorf("参数解析失败: %w", err)
		}
		plan := make([]models.PlanEntry, 0, len(in.Entries))
		for _, e := range in.Entries {
			content := strings.TrimSpace(e.Content)
			if content == "" {
				continue
			}
			status := strings.ToLower(strings.TrimSpace(e.Status))
			switch status {
			case models.PlanPending, models.PlanInProgress, models.PlanCompleted:
			default:
				status = models.PlanPending
			}
			plan = append(plan, models.PlanEntry{
				Content:  content,
				Priority: strings.ToLower(strings.TrimSpace(e.Priority)),
				Status:   status,
			})
		}
		// The tool may have been built before a conversation was open, so the
		// captured target can be nil; resolve the current one at call time.
		done := make(chan struct{})
		var saved bool
		cw.postMain(func() {
			defer close(done)
			conv := target
			if conv == nil {
				conv = cw.cur
			}
			if conv == nil {
				return
			}
			conv.Plan = plan
			cw.refreshActiveWork(conv, "")
			_ = cw.convManager.SaveConversation(conv)
			saved = true
			cw.invalidate()
		})
		<-done
		if !saved {
			return "计划已记录（当前上下文不保存计划）", nil
		}
		entries := make([]map[string]any, 0, len(plan))
		for _, e := range plan {
			entries = append(entries, map[string]any{
				"content": e.Content, "priority": e.Priority, "status": e.Status,
			})
		}
		cw.emit("plan.updated", map[string]any{"entries": entries})
		doneN := 0
		for _, e := range plan {
			if e.Status == models.PlanCompleted {
				doneN++
			}
		}
		return fmt.Sprintf("计划已更新：%d/%d 项完成", doneN, len(plan)), nil
	}
}
