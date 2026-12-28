# ChatGo

**一个简单的 AI 聊天客户端，仅用于学习目的。**

一个简单的跨平台 AI 聊天客户端，使用 Go 与 [MyGo](https://github.com/egoist/mygo) 构建，支持多模型、Agent、工具、MCP、ACP 以及内置终端。

![ChatGo](https://img.shields.io/badge/Go-1.27.1+-00ADD8?style=flat&logo=go)
![License](https://img.shields.io/badge/license-MIT-blue)
![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-lightgrey)

## ✨ 特性

- 🎨 **原生界面** - MyGo GPU 自绘，沿用其原生浅色/深色主题，自绘标题栏
- 🏠 **首页快速开始** - 居中输入框 + 能力卡片，并可选项目（工作区）与 Agent
- 🤖 **多 Provider、多模型** - 支持 OpenAI、Anthropic、Claude、Ollama、Qwen、DeepSeek、Gemini、本机 magpie 网关及任意 OpenAI 兼容接口；每个 Provider 可配置多个模型，每种类型自带一条默认不启用的示例配置与品牌 logo
- 🧩 **Agent** - 内置 Chat、自定义 Agent（模型/内置工具/MCP/Skill 白名单）、ACP Agent（本地编码 CLI，支持检查版本与一键升级）与远程 A2A Agent（设置页、群聊、自动任务和渠道均可使用）
- 🔧 **工具与 MCP** - 按会话/Agent 勾选内置工具与整个 MCP 服务器，支持检索；内置 MCP 市场
- 📚 **Skill** - 扫描本地 SKILL 目录，按 Agent 选择并支持检索；默认只注入目录并按任务自动加载相关 Skill，React Agent 可调用 `skill` 工具按需读取正文
- 🧠 **上下文与记忆** - 总结历史上下文（自动阈值或 `/compact`，保留 active-work 与关键路径/标识符）、清理旧工具输出、回放工具调用历史、输入框上下文用量提示；本地长期记忆按工作区/Agent 隔离抽取与检索，支持重要度/持久性/标签、向量混合检索、LLM 抽取/查询改写/合并、整理与「设置 → 记忆」管理页
- 🌿 **消息版本与分支** - 编辑/重新生成保留旧版本并可切换；支持从任意消息分支、旁路会话、复制会话；乐观消息使用稳定发送身份
- 🗂️ **会话组织与搜索** - 置顶、归档、文件夹、复制会话；SQLite FTS5 消息索引搜索（CJK 二元分词）
- 💰 **模型成本与工具小模型** - 「设置 → 通用」配置工具模型（支持在线测试）与上下文压缩；Provider 卡片支持 OAuth 登录、月度预算与上下文窗口覆盖；`tool_model` 用于标题/摘要/记忆抽取与整理等辅助调用，辅助调用用量单独记录；模型能力表提供上下文窗口/视觉/价格，支持 `chatgo models sync` 同步 models.dev 目录；`chatgo auth login` 提供通用 OAuth 设备码登录与自动刷新；统计页展示缓存/推理 token 与估算成本，`chatgo quota` 查看月度预算使用
- 🤝 **子代理与看板** - `subagent` 支持同步/异步（spawn/list/read/wait/send/stop）、并行子任务、按分支创建 worktree、子代理完成后向父会话注入结果；看板支持自动并行拉取待办卡片后台执行并在完成后进入待验收
- 🛡️ **安全与恢复** - 工具授权（一次/始终/拒绝，模式与授权管理在「设置 → 工具」）、参数级 `approval_rules`（allow/deny/ask）、统一 `/api/pending` 与授权撤销 API、`~/.chatgo/hooks.json` 命令式 Hooks、工具输出密钥脱敏、工作区原子快照与单文件差异恢复、备份导出导入（`chatgo backup`）与 MCP OAuth（`chatgo mcp login`）
- ✨ **提示词与扩展** - 「设置 → 提示词」管理 `prompts` 提示词片段与带表单的 `prompt_apps` 斜杠命令；可选的浏览器扩展中继（「设置 → 浏览器扩展」、`browser` 工具与 `chatgo browser` CLI）复用已登录浏览器
- 🎙️ **语音与桌面自动化** - 消息朗读（系统 TTS 或 OpenAI 兼容 `/audio/speech`）、音频转写（Whisper 或 `/audio/transcriptions`）、「设置 → 语音」配置 TTS/STT 后端；`voice` 工具与 `chatgo voice` CLI；`computeruse` 工具与 `chatgo computeruse` CLI 提供截图（自动缩放/压缩后以图片回传视觉模型）/前台窗口/激活应用/点击/右键/双击/拖拽/滚动/输入/按键（走审批；含辅助功能与屏幕录制权限检测、安全输入拦截、频率限制、审计日志、无人值守拦截、可访问性树 `ax_snapshot`、窗口列表 `windows`、操作后自动观察截图 `observe`、按模型视觉能力自动降级、设置 → 桌面自动化页与全局紧急停止快捷键）
- 💾 **数据与备份** - 「设置 → 数据」配置 `auto_backup`（目录、间隔、保留份数）、立即备份，以及完整备份 zip 的导出/导入
- 🗂️ **工作区与面板** - 会话按工作区分组、可折叠；聊天/预览/文件面板可拖拽；多 Tab 文件预览与 Git 差异面板
- 🌲 **Git Worktree** - 管理仓库的全部工作树：新建（签出已有分支或创建新分支）、锁定/解锁、删除、清理失效记录，并可把任一工作树设为当前工作区，让每个 Agent 在自己的工作树里互不干扰
- 📱 **原生手机 App** - MyGo 原生 iOS/Android App 通过自建中继连接桌面：会话、群聊、自动任务、工具调用、审批、附件、推送，以及端到端加密的 API/事件流；桌面无需公网 IP、无需入站端口
- 🪄 **快捷任务浮窗** - 在任意应用里划词或选中目录，用一个浮窗直接交给 Agent 执行；支持后台运行、剪贴板兜底与命令行 / URL 唤起
- ⌨️ **终端** - 底部多 Tab 终端（Ghostty VT）
- 💬 **流式输出** - 实时流式应答，Markdown 渲染，长代码自动换行；消息操作集中在消息头部
- 💾 **持久化** - 配置与对话历史保存在 `~/.chatgo`

## 📸 截图

### 首页
居中输入框与能力卡片，底部可选项目与 Agent。

### 聊天
左侧按工作区分组的会话列表，右侧 Markdown 消息区、模型/Agent/工具/Skill 控件，可选文件预览与 Git 面板，底部终端。

## 🚀 快速开始

### 安装

#### 从源码编译

```bash
# 克隆仓库
git clone https://github.com/tk103331/ChatGo.git
cd ChatGo

# 编译（需要 Go 1.27.1+，会自动下载匹配的工具链）
go build -o chatgo .

# 运行
./chatgo
```

> **依赖提示**：MyGo 为纯 Go 实现（无 cgo），可在任意平台交叉编译原生 UI。内置终端在运行时加载 Ghostty 的 `libghostty-vt`（首次下载到用户缓存，或用 `mygo build` 打包进应用）。

#### 使用 Go 安装

```bash
go install github.com/tk103331/ChatGo@latest
```

### 初次使用

1. 在首页点击「配置模型」，或按 `⌘K` 搜索服务名。填写连接信息，确认首选模型，点击「启用并返回 Chat」。编辑模型时可以只测试某一个模型，也可以随时「停止测试」并保留已完成的结果。草稿会一直保留，按 Enter 才会发送。ACP、A2A 和 AG-UI 使用各自的运行环境，可以直接选择对应的 Agent。
2. 输入消息即可开始「无项目」会话。选择项目后可以输入 `@` 搜索文件，也可以把文件拖进输入框；Git 项目会同时搜索已跟踪和未跟踪的文件，整个工作区的文件名命中项会优先展示。输入 `/` 可选择已配置的提示词或填写提示词应用表单。按 Enter 确认菜单选项后，还可以继续编辑。
3. 打开模型或 Agent 选择器后，直接输入关键词，用 ↑ ↓ 和 Enter 选择。新会话的模型选择和草稿独立于当前对话。草稿文字和引用消息的位置自动保存到本机 `~/.chatgo/drafts.json`，重启后可继续编辑。
4. 按 `⌘K` 或 `Ctrl+K`，点击「草稿」或输入 `draft`，即可查看首页、普通会话和已归档会话中的草稿。按 Enter 打开后直接续写。快速打开不会检索草稿正文。

### 桌面主窗口快捷键

| macOS | Windows / Linux | 操作 |
| --- | --- | --- |
| `⌘K` | `Ctrl+K` | 搜索会话标题、项目、功能和设置。输入模型名也能直达对应的服务配置。 |
| `⌘⇧F` | `Ctrl+Shift+F` | 搜索本地会话标题和消息正文，包括归档会话。打开正文匹配项后按 Enter 查看下一条。 |
| `⌘F` | `Ctrl+F` | 在设置页搜索分组下的页面和关键词，在对话中查找当前会话的消息。 |
| `⌘N` | `Ctrl+N` | 聚焦新会话输入框，继续编辑未发出的草稿。 |

「快速打开」中可以点击「搜索历史消息」沿用当前关键词。超过 50 条结果时可用 `Page Up` / `Page Down` 或底部分页按钮翻页。打开历史消息后，查找栏会带你定位匹配内容，点击「返回搜索结果」回到原关键词和选中项。用 ↑ ↓ 选择，Enter 打开，Esc 关闭。

## ⚙️ 配置

### 支持的 Provider

| Provider | 类型 | 说明 |
|----------|------|------|
| **OpenAI** | `openai` | OpenAI（GPT-4o、o1 等）及 OpenAI 兼容接口 |
| **Anthropic** | `anthropic` | Anthropic Messages API |
| **Claude** | `claude` | Anthropic Claude |
| **Ollama** | `ollama` | 本地部署的开源模型 |
| **Qwen** | `qwen` | 阿里通义千问 |
| **DeepSeek** | `deepseek` | DeepSeek AI |
| **Gemini** | `gemini` | Google Gemini |
| **magpie** | `magpie` | 本机运行的 [magpie](https://usemagpie.ai) 网关，把 magpie 里配置的全部模型以 OpenAI 兼容接口暴露在 `http://127.0.0.1:3425/v1`，无需 API Key |
| **Custom** | `custom` | 任意 API；通过 `api_type` 选择上游协议（`openai`、`openai_responses`、`claude`、`gemini`），请求直接按该协议发送，不经中间转换 |

每个 Provider 可列出多个模型，模型选择器会全部列出。

### 模型组

模型组把多个模型聚合成一个逻辑模型名，在模型选择器里与普通模型一样可选。
每个成员先选 Provider，再勾选该 Provider 下要参与路由的模型。支持三种路由策略：

| 策略 | 取值 | 行为 |
|------|------|------|
| 故障迁移 | `fallback` | 固定先请求第一个成员，未产生任何输出就失败时换下一个 |
| 依次轮询 | `round_robin` | 每次请求轮换起始成员，失败后按顺序重试其余成员 |
| 随机访问 | `random` | 随机选择起始成员，失败后按顺序重试其余成员 |

当所选模型不在某个成员下时，该成员改用它自己勾选的其他模型，而不是被跳过。
已经流式输出或执行过工具的请求不会重试，避免重复输出。在**设置 → 模型**页点击**新增组**创建和编辑模型组。

### 配置文件

配置文件保存在 `~/.chatgo/config.yaml`（各平台一致）；对话历史保存在 `~/.chatgo/conversations`。

### 配置示例

```yaml
providers:
  - name: "OpenAI"
    type: "openai"
    api_key: "sk-..."
    base_url: "https://api.openai.com/v1"
    model: "gpt-4o"
    models: ["gpt-4o", "gpt-4o-mini"]

  - name: "Ollama"
    type: "ollama"
    base_url: "http://localhost:11434"
    model: "llama3.2"
    enabled: true

  # custom：用 api_type 指定上游协议
  - name: "MyClaudeProxy"
    type: "custom"
    api_type: "claude"          # openai | openai_responses | claude | gemini
    api_key: "sk-..."
    base_url: "https://proxy.example.com"
    model: "claude-sonnet-4-5"
    models: ["claude-sonnet-4-5"]
    enabled: true

provider_groups:
  - name: "Claude Pool"
    strategy: "fallback"       # fallback | round_robin | random
    enabled: true
    members:
      - provider: "MyClaudeProxy"
        models: ["claude-sonnet-4-5"]

# 通过 Agent2Agent 协议访问的远程 Agent。Agent Card 从
# <url>/.well-known/agent-card.json 获取；url 直接指向卡片时则直接读取。
# v1.0 与 v0.3 的 Agent 都可以接入。
a2a_agents:
  - name: "Research Agent"
    url: "https://agent.example.com"
    api_key: "sk-..."          # 以 Authorization: Bearer <key> 发送
    headers:                   # 可选的自定义 HTTP 请求头
      X-Tenant: "team-a"

mcp_servers: []
current_provider: "OpenAI"

# 保护浏览器界面与 MCP / AG-UI / A2A 端点
web_enabled: true
web_token: ""                  # 留空：每次启动随机生成
```

### 在界面中配置

- **设置 → 模型**：增删 Provider 及其模型列表（每行显示 Provider logo）
- **设置 → 模型 → 新增组**：把多个 Provider 的模型聚合成一个带路由策略的模型名
- **设置 → 内置工具**：启用内置工具并填写配置
- **设置 → ACP**：管理本地 ACP 连接（Claude Code、OpenCode 等）
- **设置 → A2A**：管理远程 Agent2Agent 连接并测试 Agent Card
- **设置 → 外观**：主题模式与语言
- **Agent** 页：创建自定义 Agent（模型、内置工具、MCP 服务器、Skill）
- **知识库** 页：新建知识库、导入文档、重建索引与检索测试
- **MCP** 页：我的服务与内置市场

### 本地 Web 与 Agent 端点

打开 **设置 → Web** 后，桌面进程会在 `http://127.0.0.1:8422` 提供浏览器界面，
同一个端口还暴露三种 Agent 协议：

- **MCP**：`POST /mcp`（Streamable HTTP）。工具为 `chat`（运行一轮并返回
  `conversation_id` 与文本）和 `list_agents`。
- **AG-UI**：`POST /agui`，接收标准 `RunAgentInput`，以 SSE 返回
  `RUN_STARTED`、文本/工具事件与 `RUN_FINISHED`。
- **A2A**：Agent Card 位于 `GET /.well-known/agent-card.json`，JSON-RPC 位于
  `POST /a2a/invoke`，HTTP+JSON 位于 `/a2a/message:send` 与
  `/a2a/message:stream`。在 ChatGo 的 A2A 设置里填入 Card 地址，即可把桌面
  Agent 当作远程 Agent 使用。

AG-UI 的 `forwardedProps` 与 A2A 请求的 metadata 支持 `agent`、`workspace`、
`provider`、`model`、`tools`、`skills`；MCP 的 `chat` 工具以参数传入同样的值。
`agent` 与界面中的引用一致：留空为普通 Chat，或 `agent:Name`、`acp:Name`、
`a2a:Name`。

桌面版中这些端点会运行完整的本地 Agent（文件、Shell、MCP 与 ACP）；
独立 `webd` 中则与 Web 界面一样只运行普通对话，没有桌面工具。两者都继承
Web 监听地址的信任边界。桌面版只监听回环地址；若使用
`webd -addr 0.0.0.0:8422` 对外监听，任何能访问该端口的人都能驱动它并读取
本地会话，请只在可信网络或反向代理后使用。

令牌认证始终启用。`web_token` 留空时，每次启动都会随机生成一个令牌，
`webd` 会在启动日志中打印它。在 **设置 → Web**（或 `web_token`）保存
长期令牌后，重启会继续使用同一个值。浏览器首次访问需要输入一次令牌，
之后使用 HttpOnly Cookie；MCP、AG-UI、A2A 客户端发送
`Authorization: Bearer <token>`（或 `X-ChatGo-Token`）。设置页会显示
当前有效令牌，并支持生成、复制和清除长期令牌。`webd` 也支持 `-token`
覆盖本次运行的令牌。清除长期令牌不会关闭认证，下次启动会重新随机生成。

### 自建中继与手机 App

在 **设置 → 手机** 启用中继后，桌面主动通过 WSS 外连，不需要公网 IP 或端口映射；中继只转发 `/api`，不保存会话内容。手机用一次性配对码换取可吊销的设备令牌。原生 App 位于 `cmd/mobile`，支持会话、群聊和自动任务。

```sh
# 中继（生产环境请在前面加 TLS）
go build -o relayd ./cmd/relayd
./relayd -addr 127.0.0.1:8787 -data relay.db

# iOS 模拟器 App
mygo build -platform ios/simulator ./cmd/mobile
```

部署、配对、APNs/FCM 与手机签名见 [docs/RELAY.md](docs/RELAY.md)。

## 💡 使用

### 快捷键

- **Enter**：发送
- **Shift + Enter**：换行
- **Cmd/Ctrl + F** 打开提问记录。用 **↑ / ↓** 选择问题，按 **Enter** 跳到原文。输入关键词后，按 **Enter** 跳到下一条匹配消息，**Shift + Enter** 跳到上一条，**Esc** 回到输入框。
- **Cmd/Ctrl + Shift + Space**：打开紧凑聊天窗口，标题栏可新建会话；在 **设置 → 快捷键** 可选择打开时「继续上次会话」或「新建会话」
- **Cmd/Ctrl + Shift + K**：打开快捷任务浮窗（可在 设置 → 快捷键 修改）

### 查找和引用消息

点击侧栏搜索结果中的正文摘要，可直接定位到匹配消息。对话内按消息计数，搜索用户消息和最终回复的 Markdown 原文。每个对话标签页会分别保留查找内容和阅读位置。

长对话左侧会显示提问导航刻度：悬停可预览该轮提问和回复摘要，点击即可跳到对应消息。

悬停在消息上，点击「引用回复」即可在草稿上方查看引用。点击预览可跳回原消息，点 `×` 可移除引用。发送时会在问题后附上 Markdown 引用，超过 6000 字的内容会标明截取范围。

长回复末尾也可以复制、引用或跳回回复开头。停止生成或连接中断时，已经收到的正文会保留。点击最后一条回复下的「重试」可重新生成该回复，输入框中的草稿会保留。

### 快捷任务浮窗

> 打包版可在 **设置 → 快捷任务 → 命令行** 里一键安装 `chatgo` 命令（链接到 `~/.local/bin/chatgo`）。

一个浮在任意应用之上的小面板，用来把当前上下文直接交给 Agent：

- **划词提问**时，在其他应用选中文本后按快捷键，浮窗会在输入框上方预览引用。点击预览可编辑原文，点旁边的 `×` 可移除引用并保留指令。引用超过 6000 字时，浮窗会提示截取范围。按 Enter 发送，Shift+Enter 换行。
- **项目选择**：浮窗会带入当前项目，也可以在 Finder 选中或复制目录后按快捷键，或用 `chatgo .` 打开。点项目名可搜索已有项目，点 `+` 浏览其他目录，点项目旁的 `×` 即可切换到「无项目」。
- **无项目会话**在侧栏单独分组。内置文件、命令工具和 ACP 需要工作目录时，会使用 `~/.chatgo/session-files/<会话 ID>/`，同一会话可以继续使用生成的文件。
- 有三个或更多 Agent 时，点击放大镜可**搜索 Agent**。在 Agent、项目或模型的搜索弹层里，用 ↑/↓ 移动高亮，Enter 选中当前项。Esc 先收起弹层，再按一次隐藏浮窗，运行中的任务会继续执行。
- **查看回复**时，向上滚动可暂停跟随新内容，点击向下箭头回到底部。复制按钮保留 Markdown 原文。任务结束后，点铅笔可重新编辑原指令和引用，再次发送会新建任务。失败、停止或没有文本回复时，结果页提供「重试」，沿用原来的选择；「在主窗口打开」仍可查看原会话。
- **自动弹出**（实验）：设置 → 快捷任务里开启「选中文本后自动弹出浮窗」后，划词结束会在选区旁出现一条提问快捷条。它需要 macOS 的辅助功能权限；未授权时只保留快捷键与剪贴板兜底。
- **后台执行**：任务默认在后台运行，不打断主窗口当前会话；完成后弹通知，可随时「在主窗口打开」继续。
- 浮窗提供 Agent、项目与模型选择；模型列表跟随所选 Agent，不提供预设动作或 worktree 选择。可在 **设置 → 快捷任务 → 浮窗里显示的 Agent** 多选要显示的 Agent，不选则显示全部。

命令行与链接：

```sh
chatgo .                                   # 以当前目录为工作区打开浮窗
chatgo --dir ~/code/repo --prompt "修一下测试"
open "chatgo://quick?dir=/Users/me/repo&q=解释这个项目"
```

配置（`~/.chatgo/config.yaml`）：

```yaml
quick_panel:
  enabled: true
  shortcut: "CmdOrCtrl+Shift+K"   # 快捷任务浮窗的快捷键
  auto_popup: false        # 划词自动弹出，需辅助功能权限
  exclude_apps: []          # 自动弹窗忽略的 Bundle ID
  min_chars: 2
  default_agent: ""
  background: true
  clipboard_fallback: true
  explorer_menu: false     # Windows：资源管理器右键菜单
  auto_copy_selection: false  # Windows：按快捷键时模拟 Ctrl+C
```

- **Windows**：设置 → 快捷任务 → 「添加到资源管理器右键菜单」后，右键文件夹即可打开浮窗；也可开启「按快捷键时自动复制当前选区」（模拟 Ctrl+C，会短暂使用剪贴板），省掉手动复制的步骤。
- **Linux**：读取 X11 PRIMARY 选区（需要 `xclip`、`xsel` 或 `wl-clipboard`），自动弹出暂不支持；其余功能用剪贴板、拖拽与命令行。
- 系统级划词与 Finder 目录读取目前仅在 macOS 上完整实现。

### 记忆、提示词与消息渠道

- 在 **设置 → 记忆** 中可切换「记忆设置」和「管理记忆」。管理页支持加载全部记忆（不再受 500 条限制）、按内容/标签/类型/工作区/Agent 搜索、按永久/临时筛选、分页浏览，支持直接编辑正文、标签、持久度与重要度，保存时校验并发修改避免覆盖后台更新，删除前增加确认。
- 在 **设置 → 提示词** 中支持按名称、内容、说明或变量筛选提示词与提示词应用。点「使用」可直接追加到新会话草稿且不自动发送，点「创建副本」自动生成不重名副本并保留应用字段配置，也支持「复制全文」。保存或删除失败会自动回滚，避免内存配置与磁盘不一致。
- 在 **设置 → 渠道** 中支持关键词搜索与状态筛选（含异常渠道一键「重连」）。切换或收起渠道会在当前窗口保留未保存草稿并标记「未保存」，可随时「撤销更改」；开关某个渠道不会影响其他展开中的表单，额外凭证字段正常保存，扫码接入支持点「取消扫码」或在切换/收起渠道时自动中止，防止旧回调串入其他渠道。

### 用量统计、Skill 和插件

- 统计页默认显示近 30 天，可切换到今天、近 7 天或近 90 天。日期按本地时间计算，普通会话和任务会话在整个时段内各计一次，日图按天去重。辅助调用计入用量和费用。缺少定价或输入输出明细时，页面会提示估算不完整。
- 切换每日 Token 和估算成本，按服务名、模型名搜索明细，按 Token、成本或记录数降序排列。「复制明细」只复制当前匹配项。
- 在 Skill 页按 `⌘F` / `Ctrl+F`，组合名称、描述和来源查找，用上下键切换预览。可按启用状态筛选。修改磁盘文件后点「重新扫描」刷新预览。
- 「我的插件」支持按类型、状态、作者、功能和权限查找。筛选或切换插件会在当前窗口保留未保存的配置，关闭窗口前请保存或撤销更改。

### 知识库、Agent 和 MCP

- 在知识库列表按 `⌘F` / `Ctrl+F` 搜索名称和描述，进入知识库后可按标题和路径找文档。按 Enter 打开首项。检索结果每页 10 条，点「定位原文」跳到对应分块，再点「返回检索结果」继续浏览原页。复制按钮会复制完整片段。
- 在 Agent 管理页搜索模型、工具、MCP 服务或技能，点「使用」将 Agent 带到新会话。点「复制」可修改副本，保存前不会创建新 Agent。
- 在 MCP 页按连接状态筛选，搜索服务名、命令、主机或已连接服务的工具。点「工具」可按名称和说明继续查找。插件提供的服务由对应插件管理。

### 任务、看板和项目文件

- 在「自动任务」或「看板」按 `⌘F` / `Ctrl+F` 搜索，多个关键词用空格分隔，可叠加状态筛选。复制任务会打开编辑页，副本默认停用，保存后才会创建。桌面启动的任务可以从卡片停止，失败后可查看原因并重试。
- 编辑看板卡片只更新标题和说明。筛选不改变后台队列。「暂停自动启动」会把并行数设为零，已启动的任务继续运行。重试失败卡片会新建会话。
- 文件树中新建文件会直接打开编辑器。重命名文件夹时，已打开的编辑器会跟随新路径。若文件已被外部修改，保存时可取消并选择「重新加载」。
- 模型服务每页显示 10 个已配置模型。长列表支持搜索。测试后点「只看失败」检查错误，「重试全部失败项」会重试该服务下所有失败的模型，包括当前搜索范围之外的模型。

### 自动任务完成通知

1. 在桌面端 **设置 → 渠道** 启用机器人。私聊机器人发一条消息，或在目标群聊、频道里 @机器人 发一条消息。
2. 在 **自动任务 → 新建任务或编辑 → 完成通知** 选择渠道，从「接收目标」中选择最近会话。可按名称或 ID 搜索。平台未提供名称时，可根据会话类型和最近来信时间辨认。
3. 可点击「发送测试通知」确认收件人，再保存任务。测试只发送一条固定消息，无需运行任务。

每个渠道在本机保留最近 30 个会话的 ID、类型、可用名称和最近来信时间。此列表不保存消息正文或回复令牌。也可手动填写 ID，或在 **设置 → 渠道 → 渠道工具** 从最近会话中选择默认接收目标。新消息和默认值变更都不会改变已保存任务的接收人。

定时运行或从桌面、Web、手机手动运行结束后，机器人会发送任务名称、状态和完成时间。通知不包含提示词、回复和错误详情。选择「不发送渠道通知」即可关闭。

渠道通知默认关闭。可使用飞书、Telegram、Slack、Discord、企业微信、微信及支持主动发送的插件渠道。微信接收者需先向机器人发消息，当前钉钉连接仅支持回复。发送失败不会改变任务的执行结果。

### 会话

按工作区分组；支持新建、重命名、删除与搜索；可在标题栏隐藏/显示列表。

### Agent

- **内置 Chat**：记住全局的模型/工具/MCP/Skill 选择，下次启动自动恢复
- **自定义 Agent**：在设置里定义可用白名单（模型可多选），默认全启用，聊天中可临时关闭
- **ACP Agent**：按 ACP 协议提供的模式与选项控制；每个连接可检查 CLI 已安装版本与最新发布版（npm registry 或 GitHub Releases），已知安装方式的提供一键升级

### 知识库

**知识库**页管理本地文本知识库。文档按 Markdown 标题切块，经分词（中文切成重叠二元组、
英文小写化）后写入 SQLite FTS5，检索完全离线、不需要任何嵌入服务。导入是增量的：
内容哈希未变的文件会被跳过。

- 支持导入单个文件、整个目录（自动跳过隐藏目录）或粘贴文本
- 支持的文本类型：Markdown、txt、rst/adoc/org、JSON/YAML/TOML/INI、CSV、日志与常见源码文件
- `重建索引` 会重新读取所有文件型文档，并移除磁盘上已删除的文档
- 内置检索测试框会显示命中片段与 BM25 分数，便于调参
- 内置工具 `knowledge_search` 把同一套检索暴露给 Agent：在**设置 → 工具**中启用，可指定默认知识库与 `top_k`

数据保存在 `~/.chatgo/knowledge/kb.db`。全部为纯 Go 实现（`modernc.org/sqlite`），
因此仍可用 `CGO_ENABLED=0` 构建。

### 工具、MCP 与 Skill

在输入框工具栏勾选内置工具、整台 MCP 服务器与 Skill；每个菜单都带搜索框。

### 面板与终端

标题栏可切换会话列表、文件树与终端。双击文件打开多 Tab 预览（代码/图片/SVG/差异）；终端支持多 Tab。

### Git Worktree

中间区域「新建标签 → Worktree」打开工作树面板，列出当前仓库的全部工作树，并标出主工作树、当前工作区、detached、已锁定与可清理状态。

- **新建**：填分支名即可，目录名留空则跟随分支。勾选「创建新分支」则在 HEAD 上建新分支，否则签出已有分支（已被其他工作树签出的分支会被挡住，这也是 git 本身的限制）
- **设为工作区**：把该工作树设为当前工作区，会话、标签、终端与文件工具随之切到这个目录；每个工作区各自保留自己的标签页
- **锁定/解锁**：锁定的工作树不会被清理，锁定原因会显示在卡片上
- **删除/清理**：删除前会确认；目录已丢失的工作树记录可用「清理」（`git worktree prune`）移除

仓库有多个工作树时，右侧 Git 面板的分支选择器旁会出现工作树下拉，可直接切换。

新建的工作树统一放在 `~/.chatgo/worktrees/<仓库名>/<目录名>` 下，不会污染仓库本身，分支名里的 `/` 会被压平成一级目录。

## 🛠️ 技术栈

- **Go 1.27.1+** - 主要编程语言
- **[MyGo](https://github.com/egoist/mygo)** - 原生 UI 框架（GPU 自绘，无 webview、无 cgo）
- **Ghostty VT** - 通过 MyGo 终端插件提供终端模拟
- **Cloudwego Eino** - LLM 抽象层与 React Agent 框架
- **JSON 文件** - 对话历史存储（`~/.chatgo/conversations`）

## 📦 项目结构

```
ChatGo/
├── main.go                  # 应用入口
├── internal/
│   ├── config/              # 配置（Provider/Agent/工具/预置示例）
│   ├── llm/                 # LLM 客户端与 React Agent
│   ├── mcp/                 # MCP 服务器支持
│   ├── jssandbox/           # 隔离的 JS/TS 沙箱运行时
│   └── ui/                  # MyGo 原生界面
│       ├── app.go           # 状态、视图入口、窗口与标题栏
│       ├── provider_client.go # Provider/模型客户端、工具与 MCP 启动
│       ├── conversation.go  # 会话、流式、标题与分段
│       ├── notify.go        # Toast 与会话通知
│       ├── welcome.go       # 首页
│       ├── chat.go          # 聊天输入与工具栏
│       ├── chatpanel.go     # 文件树、预览 Tab 与 Git 面板
│       ├── worktree.go      # Worktree 面板与工作树选择器
│       ├── worktree_state.go # 工作树读取与解析
│       ├── worktree_ops.go  # 工作树新建、删除、锁定与清理
│       ├── sidebar.go       # 按工作区分组的会话列表
│       ├── message.go       # 消息行与操作
│       ├── agents.go        # Agent 管理与编辑
│       ├── skills.go        # Skill 扫描与选择
│       ├── mcp.go           # MCP 页面与市场
│       ├── acp.go           # ACP 连接与目录
│       ├── acp_client.go    # ACP 客户端回调与会话更新
│       ├── acp_session.go   # ACP 会话生命周期与运行时
│       ├── terminal.go      # 多 Tab 终端面板
│       ├── settings*.go     # 设置标签页（模型/MCP/工具/外观/渠道）
│       ├── selection.go     # 可用性白名单
│       ├── models.go        # 模型引用
│       ├── theme.go         # 外观设置持久化
│       ├── kit/             # 基于 MyGo 图元自绘的 ChatGo 组件
│       ├── uikit/           # 窗口主题运行时与共享绘制
│       ├── theme/           # ChatGo 组件共享的尺寸度量
│       ├── icons/           # 内嵌 Lucide 图标
│       └── assets/          # 内嵌品牌标识、服务商与 Agent 图标
├── pkg/
│   └── models/              # 数据模型
└── README.md
```

## 🤝 贡献

欢迎贡献！请随时提交 Issue 或 Pull Request。

## 📄 许可证

MIT License - 详见 [LICENSE](LICENSE) 文件

## 🙏 致谢

- [MyGo](https://github.com/egoist/mygo) - 原生 UI 框架
- [Cloudwego Eino](https://github.com/cloudwego/eino) - 强大的 LLM 应用开发框架
- [simple-icons](https://simpleicons.org) - Provider 品牌图标

## 📮 联系方式

- GitHub: [@tk103331](https://github.com/tk103331)
- Issues: [GitHub Issues](https://github.com/tk103331/ChatGo/issues)

---

⭐ 如果这个项目对你有帮助，请给个 Star！
