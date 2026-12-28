# ChatGo 

**A simple AI chat client built for learning purposes.**

A simple cross-platform AI chat client built with Go and [MyGo](https://github.com/egoist/mygo), with multi-provider models, Agents, tools, MCP, ACP and a built-in terminal.

![ChatGo](https://img.shields.io/badge/Go-1.27.1+-00ADD8?style=flat&logo=go&height=35)
![License](https://img.shields.io/badge/license-MIT-blue)
![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-lightgrey)

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/chatgo)

## ✨ Features

- 🎨 **Native UI** - MyGo's GPU-drawn interface and its own light and dark themes, with a self-drawn title bar
- 🏠 **Quick Start Home** - Centered composer with capability cards and project (workspace) / Agent selectors
- 🤖 **Multi-Provider, Multi-Model** - OpenAI, Anthropic, Claude, Ollama, Qwen, DeepSeek, Gemini, the local magpie gateway and any OpenAI-compatible API. Each provider holds a list of models; every type ships a disabled example config with its brand logo
- 🧵 **Provider Groups** - Bundle the models of several providers into one logical model name and route across them with fallback, round-robin or random selection
- 🧩 **Agents** - Built-in Chat, custom Agents (whitelist of models, built-in tools, MCP servers and Skills), ACP Agents (local coding CLIs, with version check and one-click upgrade) and remote A2A Agents (settings page, rooms, scheduled tasks and IM channels)
- 🔧 **Tools & MCP** - Built-in tools and whole MCP servers toggle per chat/agent, with search; an MCP marketplace is bundled
- 📚 **Skills** - Scans local SKILL directories, with per-agent selection and search; only the Skill catalog is injected by default and relevant Skills load automatically, while React Agents can load any Skill on demand with the `skill` tool
- 🧠 **Context & Memory** - Compacts long conversations (auto threshold or `/compact`, preserving active work and key paths/identifiers), clears old tool outputs, replays tool-call history and shows context usage in the composer; local long-term memory is extracted and searched per workspace/agent, with importance/durability/tags, hybrid vector search, optional LLM extraction/query rewrite/merge, consolidation and a Settings → Memory page
- 🌿 **Message Versions & Branches** - Editing or regenerating keeps old versions with a version switcher; branch from any message, open a side chat or duplicate a conversation; optimistic messages use a stable send identity
- 🗂️ **Organization & Search** - Pin, archive, folders and duplicate conversations; SQLite FTS5 message search with CJK bigram segmentation
- 💰 **Model Cost & Tool Model** - Settings → General configures the tool model (with a live test) and context compaction; provider cards expose OAuth login, monthly budget and context-window overrides; `tool_model` handles titles/summaries/memory extraction and consolidation with separate usage records; the capability table provides context/vision/prices, `chatgo models sync` imports the models.dev catalog, `chatgo auth login` runs generic OAuth device-code login with refresh, Stats shows cached/reasoning tokens and estimated cost, and `chatgo quota` tracks monthly budgets
- 🤝 **Subagents & Board** - `subagent` supports sync and async lifecycle (`spawn/list/read/wait/send/stop`), parallel child tasks, branch worktrees, and parent notifications on completion; the board auto-starts todo cards in the background up to a parallel limit and moves them to review when done
- 🛡️ **Safety & Recovery** - Tool approval (once/always/deny, mode and grants managed in Settings → Tools), parameter-level `approval_rules` (allow/deny/ask), unified `/api/pending` and approval-grant revoke APIs, command hooks in `~/.chatgo/hooks.json`, secret redaction in tool output, atomic workspace snapshots with diff and single-file restore, backup export/import (`chatgo backup`) and MCP OAuth (`chatgo mcp login`)
- ✨ **Prompts & Extensions** - Settings → Prompts manages `prompts` snippets and form-based `prompt_apps`; optional browser relay (Settings → Browser Extension, `browser` tool and `chatgo browser` CLI) drives your signed-in browser in its own tab group
- 🎙️ **Voice & Desktop Automation** - Read replies aloud (system TTS or OpenAI-compatible `/audio/speech`), transcribe audio (Whisper or `/audio/transcriptions`), Settings → Voice configures TTS/STT backends; `voice` tool and `chatgo voice` CLI; `computeruse` tool and `chatgo computeruse` CLI for screenshot (downscaled/compressed and returned as an image part to vision models)/active window/activate app/click/right-click/double-click/drag/scroll/type/key through OS tools (approval-gated, with Accessibility & Screen Recording permission checks, secure-input blocking, rate limiting, audit log, unattended guards, `ax_snapshot` accessibility outline, `windows` listing, post-action `observe` screenshots, automatic fallback when the model has no vision capability, Settings → Desktop Automation page and a global emergency-stop hotkey)
- 💾 **Data & Backup** - Settings → Data manages `auto_backup` (directory, interval, keep count), immediate backups, and full export/import zip files
- 📖 **Knowledge Bases** - Index local text documents into a pure-Go SQLite FTS5 store and retrieve them offline; agents search them with the `knowledge_search` tool
- 🗂️ **Workspaces & Panels** - Sessions grouped by workspace and collapsible; resizable chat / preview / file panels with a multi-tab file preview and a Git diff panel
- 🌲 **Git Worktrees** - Manage every working tree of a repository: create one (checking out an existing branch or creating a new one), lock and unlock, remove, prune stale records, and make any tree the current workspace so each agent works in its own tree without stepping on the others
- 📱 **Native Mobile App** - MyGo-native iOS/Android app connects through a self-hosted relay: Chat, Rooms, scheduled tasks, live tool calls, approvals, attachments, push notifications and end-to-end encrypted API/event traffic, without opening an inbound port on the desktop
- 🪄 **Quick Task Panel** - Select text or a folder in any app and hand it to an agent from a floating panel, running in the background, with clipboard fallback and command-line / URL launch
- ⌨️ **Terminal** - Multi-tab bottom terminal (Ghostty VT)
- 💬 **Streaming Output** - Real-time streaming responses with Markdown rendering, wrapped long code lines, and message actions in the header
- 💾 **Persistence** - Config and chat history live under `~/.chatgo`

## 📸 Screenshots

### Home
Centered composer with capability cards, plus project and Agent selectors.

### Chat
Workspace-grouped session list, Markdown message area, model / Agent / tool / Skill controls, optional file-preview and Git panels, and a bottom terminal.

## 🚀 Quick Start

### Installation

#### Build from Source

```bash
# Clone the repository
git clone https://github.com/tk103331/ChatGo.git
cd ChatGo

# Build (requires Go 1.27.1+; the matching toolchain is downloaded automatically)
go build -o chatgo .

# Run
./chatgo
```

> **Dependency note:** MyGo is pure Go (no cgo), so the native UI cross-compiles from any platform. The built-in terminal loads Ghostty's `libghostty-vt` at run time (downloaded once into the user cache, or bundled by `mygo build`).

#### Install with Go

```bash
go install github.com/tk103331/ChatGo@latest
```

### First Use

1. Open model settings from the home page or press `⌘K` to find a provider. Enter the connection details, check the preferred model and select **启用并返回 Chat**. You can test one model from its row, or select **停止测试** at any time while keeping results already completed. Your draft stays in the composer until you send it. ACP, A2A and AG-UI agents use their own runtimes and can be selected directly.
2. Start without a project or choose one to search its files with `@`. You can also drag files into the composer. In Git projects, search covers tracked and untracked files, and matching file names surface first even when they are nested deeper in the project. Type `/` to insert a configured prompt or open a prompt app form. Press Enter to confirm a menu choice and continue editing.
3. Open the model or agent picker, type to filter and use ↑, ↓ and Enter to choose. A new chat keeps its model choice and draft separate from the current conversation. Draft text and references to quoted messages are saved locally in `~/.chatgo/drafts.json` and survive restarts.
4. Press `⌘K` or `Ctrl+K` and click **草稿** or type `draft` to find drafts on the home screen and in active or archived chats. Press Enter to resume typing. Quick Open excludes draft bodies from search.

### Main Desktop Window Shortcuts

| macOS | Windows / Linux | Action |
| --- | --- | --- |
| `⌘K` | `Ctrl+K` | Find chats by title, projects, features or settings. Search for a model name to open its provider settings. |
| `⌘⇧F` | `Ctrl+Shift+F` | Search local chat titles and message text, including archived chats. Open a message match and press Enter to find the next one. |
| `⌘F` | `Ctrl+F` | Search the grouped Settings pages by keyword or find messages in the current chat. |
| `⌘N` | `Ctrl+N` | Focus the new chat composer and resume your draft. |

In Quick Open, select **搜索历史消息** to reuse the same query for message search. When there are more than 50 results, use `Page Up` / `Page Down` or the footer buttons to move between pages. After opening a message match, the find bar locates the matching messages; select **返回搜索结果** to restore the previous query and selected chat. Use ↑ and ↓ to select a result, Enter to open it and Esc to close the dialog.

## ⚙️ Configuration

### Supported Providers

| Provider | Type | Description |
|----------|------|-------------|
| **OpenAI** | `openai` | OpenAI (GPT-4o, o1, …) and OpenAI-compatible endpoints |
| **Anthropic** | `anthropic` | Anthropic Messages API |
| **Claude** | `claude` | Anthropic Claude |
| **Ollama** | `ollama` | Locally deployed open-source models |
| **Qwen** | `qwen` | Alibaba Tongyi Qianwen |
| **DeepSeek** | `deepseek` | DeepSeek AI |
| **Gemini** | `gemini` | Google Gemini |
| **magpie** | `magpie` | The [magpie](https://usemagpie.ai) gateway running on this machine, which re-exports every model configured in magpie over an OpenAI-compatible API at `http://127.0.0.1:3425/v1`; no API key |
| **Custom** | `custom` | Any API; `api_type` selects the upstream protocol (`openai`, `openai_responses`, `claude`, `gemini`) and the request goes straight to that protocol's client |

Each provider can list several models, and the model selector shows them all.

### Provider Groups

A provider group bundles several providers into one logical model name, which
the model selector then offers like any other model. Every member names a
provider and the models it should serve; pick a provider first, then tick the
models it contributes. Three routing strategies are available:

| Strategy | Key | Behaviour |
|----------|-----|-----------|
| Fallback | `fallback` | Always try the first member, move to the next one when a request fails before producing output |
| Round-robin | `round_robin` | Rotate the starting member on every request, then fall back through the rest |
| Random | `random` | Pick a random starting member, then fall back through the rest |

When the selected model is not served by the first member, that member falls
back to its other selected models instead of being skipped. Failures that happen
after a member already streamed text or ran a tool are not retried, because
their output was already delivered. Create and edit groups
with the **新增组** button on the **Settings → Models** page.

### Configuration File

The configuration is saved at `~/.chatgo/config.yaml` on every platform; chat history lives in `~/.chatgo/conversations`.

### Configuration Example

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

  # custom: pick the upstream protocol with api_type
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

# Remote agents spoken to over the Agent2Agent protocol. The agent card is
# fetched from <url>/.well-known/agent-card.json, or from <url> when it points
# at the card itself. Both v1.0 and v0.3 agents are accepted.
a2a_agents:
  - name: "Research Agent"
    url: "https://agent.example.com"
    api_key: "sk-..."          # sent as Authorization: Bearer <key>
    headers:                   # optional extra HTTP headers
      X-Tenant: "team-a"

mcp_servers: []
current_provider: "OpenAI"

# Protect the browser UI and the MCP / AG-UI / A2A endpoints.
web_enabled: true
web_token: ""                  # empty: a new random token every start
```

### Configure in UI

- **Settings → Models**: add/edit providers and their model lists (each row shows the provider logo)
- **Settings → Models → 新增组**: bundle the models of several providers into one routed model name
- **Settings → Built-in tools**: enable built-in tools and fill their config
- **Settings → ACP**: manage local ACP connections (Claude Code, OpenCode, …)
- **Settings → A2A**: manage remote Agent2Agent connections and test their agent cards
- **Settings → Appearance**: theme mode and language
- **Agent** page: create custom Agents (models, built-in tools, MCP servers, Skills)
- **知识库** page: create knowledge bases, import documents, rebuild the index and test retrieval
- **MCP** page: your servers plus an embedded marketplace

### Local Web & agent endpoints

Turn on **Settings → Web** to serve the browser UI from the desktop process
(`http://127.0.0.1:8422`). The same listener exposes three agent protocols:

- **MCP** — Streamable HTTP at `POST /mcp`. Tools: `chat` (runs one turn and
  returns `conversation_id` + text) and `list_agents`.
- **AG-UI** — `POST /agui` with a standard `RunAgentInput`; the response is an
  SSE stream of `RUN_STARTED`, text/tool events and `RUN_FINISHED`.
- **A2A** — agent card at `GET /.well-known/agent-card.json`, JSON-RPC at
  `POST /a2a/invoke`, and HTTP+JSON at `/a2a/message:send` /
  `/a2a/message:stream`. Point a ChatGo A2A connection at the card URL to use
  the desktop agent as a remote agent.

AG-UI `forwardedProps` and A2A request metadata accept `agent`, `workspace`,
`provider`, `model`, `tools` and `skills`. MCP `chat` takes the same values as
arguments. `agent` uses the same references as the UI: empty for plain Chat,
or `agent:Name`, `acp:Name`, `a2a:Name`.

In the desktop app these endpoints run the full local agent (files, shell,
MCP and ACP). In standalone `webd` they run the same plain chat client as
the web UI, without desktop tools. Both inherit the Web listener's trust
boundary. The desktop app binds loopback only. If you start
`webd -addr 0.0.0.0:8422`, anyone who can reach the port can drive it and
read the stored conversations; put it behind a trusted network or reverse
proxy.

Token authentication is always on. With an empty `web_token`, the server
generates a fresh random token on every start, and `webd` prints it in the
startup log. Save a long-lived token in **Settings → Web** (or `web_token`)
to keep the same value across restarts. The browser asks for it once and
keeps an HttpOnly cookie; MCP, AG-UI and A2A clients send
`Authorization: Bearer <token>` (or `X-ChatGo-Token`). The settings page
shows the active token and can generate, copy or clear the saved one.
`webd` also accepts `-token` to override the stored token for that run.
Clearing the saved token does not disable authentication: the next start
generates a random token again.

### Self-hosted relay & native mobile app

**Settings → Mobile** turns on a relay link. The desktop dials out over WSS,
so it needs no public IP and no inbound port; the relay only forwards `/api`
and never stores conversation content. Phones pair with a one-time code and
receive a revocable device token. The native app lives in `cmd/mobile` and
supports Chat, Rooms, scheduled tasks and a Projects tab with read-only file
browsing, Git status/diff/commit and an interactive PTY terminal that
reconnects to the same desktop shell, including session rename/delete, group
speaking rules, per-task workspaces and new-project creation.

Linux 服务器一键安装中继（systemd + nginx，默认 8080）：

```sh
curl -fsSL https://raw.githubusercontent.com/tk103331/ChatGo/main/scripts/install-relay.sh \
  | sudo bash -s -- --port 8080 --public-url http://<server>:8080
```

或使用仓库内脚本：`sudo bash scripts/install-relay.sh --help`。生产环境请加
`--domain` 与 `--tls-cert/--tls-key` 启用 HTTPS。

手动运行中继：

```sh
go build -o relayd ./cmd/relayd
./relayd -addr 127.0.0.1:8787 -data relay.db

# iOS simulator app
mygo build -platform ios/simulator ./cmd/mobile
```

See [docs/RELAY.md](docs/RELAY.md) for deployment, pairing, APNs/FCM and
mobile signing.

## 💡 Usage

### Shortcuts

- **Enter**: send
- **Shift + Enter**: new line
- **Cmd/Ctrl + F** opens your recent questions. Use **↑ / ↓** to select a question and **Enter** to jump to it. Once you type a search term, **Enter** moves to the next match and **Shift + Enter** to the previous one. Press **Esc** to return to the composer.
- **Cmd/Ctrl + Shift + Space**: open the compact chat window. Its title bar has a new-chat button; choose **Continue last conversation** or **New conversation** for the shortcut in **Settings → Shortcuts**
- **Cmd/Ctrl + Shift + K**: open the quick task panel (change it in Settings → Shortcuts)

### Find and quote messages

Click a message excerpt in sidebar search to jump to that message. Search counts matching messages and uses the Markdown source of user messages and final replies. Each chat tab keeps its own search and reading position.

Long conversations show question ticks on the left; hover a tick to preview the question and its reply summary, or click it to jump to that turn.

Hover over a message and click the reply arrow to quote it above your draft. Click the preview to jump to the original or `×` to remove the quote. ChatGo appends the Markdown quote after your question when you send it. The preview indicates when a quote is clipped to the first 6,000 characters.

At the end of a long reply you can also copy it, quote it, or jump back to its start. If you stop generation or the connection fails, ChatGo keeps the text received so far. Click Retry under the latest interrupted reply to replace it while keeping your draft.

### Quick Task Panel

> The packaged app can install the `chatgo` command from **Settings → Quick task → Command line** (a link in `~/.local/bin`).

A panel floating over every app that hands the current context to an agent:

- **Selected text** appears in a preview above the input when you press the shortcut. Click the preview to edit the quote or `×` to remove it and keep your instructions. The panel indicates when it clips a quote to the first 6,000 characters. Press Enter to send or Shift+Enter for a new line.
- The panel starts with the active project. Select or copy a folder in Finder before pressing the shortcut, or run `chatgo .` to use that folder. Click the project name to search known projects, `+` to browse folders, or `×` beside the project to clear it.
- Conversations without a project have their own sidebar group. Built-in file and command tools and ACP use `~/.chatgo/session-files/<conversation ID>/` when they need a working directory. Generated files remain available across turns.
- Click the magnifying glass to search when the panel lists three or more agents. In any agent, project or model search, use Up/Down to move the highlight and Enter to choose it. Esc closes the open popup first, then hides the panel. Active tasks keep running.
- Scroll up to pause automatic scrolling and click the down arrow to return to the latest text. Copy preserves the original Markdown. After a task ends, click the pencil to edit the original instruction and quote; sending again creates a new task. A failed, stopped or empty task offers Retry with the same choices, while Open in main window still opens its conversation.
- **Auto popup** (experimental): turn on "show the panel after selecting text" in Settings → Quick task to get a small ask strip next to the selection. It needs the macOS Accessibility permission; without it the shortcut and clipboard fallback still work.
- **Background**: tasks run without switching the main window, notify when done, and can be opened in the main window at any time.
- The panel offers agent, project and model pickers; the model list follows the selected agent, and it has no preset or worktree controls. Choose which agents the panel shows under **Settings → Quick task → Agents in the panel**; leaving none chosen shows every agent.

Command line and links:

```sh
chatgo .                                   # open the panel in this directory
chatgo --dir ~/code/repo --prompt "fix the tests"
open "chatgo://quick?dir=/Users/me/repo&q=explain this project"
```

Configuration (`~/.chatgo/config.yaml`):

```yaml
quick_panel:
  enabled: true
  shortcut: "CmdOrCtrl+Shift+K"   # quick task panel shortcut
  auto_popup: false        # needs the Accessibility permission
  exclude_apps: []          # bundle IDs AutoPopup ignores
  min_chars: 2
  default_agent: ""
  background: true
  clipboard_fallback: true
  explorer_menu: false     # Windows: folder context menu
  auto_copy_selection: false  # Windows: simulate Ctrl+C on the shortcut
```

- **Windows**: turn on "add to the Explorer context menu" in Settings → Quick task, then right-click a folder to open the panel. Turning on "copy the selection on the shortcut" (a simulated Ctrl+C that briefly uses the clipboard) skips the manual copy.
- **Linux**: reads the X11 PRIMARY selection (needs `xclip`, `xsel` or `wl-clipboard`); auto popup is not supported yet. The rest works through the clipboard, drag and drop and the command line.
- System-wide selection and Finder directory capture are fully supported on macOS only.

### Memory, prompts and channels

- In **Settings → 记忆**, switch between **记忆设置** and **管理记忆**. Management lists all stored memories (beyond the previous 500-item cap) with keyword search across content, tags, type, workspace and Agent, durability filtering, pagination, inline editing of content/tags/durability/importance, optimistic conflict detection against background updates, and confirmation before deleting.
- In **Settings → 提示词**, search and filter prompt templates and prompt apps by name, content, description or field variables. Select **使用** to append a template or rendered prompt app into the new-chat draft without auto-sending, **创建副本** to clone an existing item with a unique name and preserved app fields, or **复制全文**. Duplicate slash tokens are rejected and failed config writes roll back cleanly.
- In **Settings → 渠道**, search and filter channels by status (including error state with a one-click **重连** button). Unsaved channel edits survive switching between channels in the current window with an **未保存** indicator and **撤销更改**, toggling one channel no longer overwrites another open channel's state, extra credential fields persist reliably, and active QR sign-ins can be cancelled directly via **取消扫码** or automatically when switching/collapsing channels.

### Usage, skills and plugins

- Statistics default to 30 local calendar days. Choose today, 7 days or 90 days to change the range. Each active chat or task session counts once per period and once on each active day. Totals include auxiliary model usage. A notice flags incomplete cost estimates when prices or token breakdowns are missing.
- Switch between daily tokens and estimated cost. Search by provider and model, sort by tokens, cost or record count, and use **复制明细** to copy matching rows.
- In Skills, press `⌘F` or `Ctrl+F` to search by name, description and source. Use the arrow keys to change previews, filter by enabled state, and rescan to refresh files after edits.
- Filter installed plugins by type and status or search by author, features and permissions. Unsaved settings survive filtering and switching plugins in the current window. Save or discard edits before closing it.

### Knowledge bases, agents and MCP

- Press `⌘F` or `Ctrl+F` to filter knowledge bases by name and description, or documents by title and path. Enter opens the first match. Search results show ten passages per page. Select **定位原文** to jump to the matching chunk and **返回检索结果** to return to the same page. Copy includes the entire passage.
- Find agents by model, tool, MCP server or skill. **使用** selects the agent for a new chat. **复制** opens an independent draft that becomes a new agent on save.
- Filter MCP servers by connection status or search by name, command, host or available tools. Open **工具** to search tool names and descriptions. Manage plugin-provided services through their plugins.

### Tasks, board and project files

- Press `⌘F` or `Ctrl+F` in Auto Tasks or Board to search. Combine space-separated terms with a status filter. Copying a task opens a disabled draft that becomes a separate task on save. Stop desktop runs from their cards or review failures and retry.
- Editing a board card changes its title and description. Filters leave the background queue unchanged. Pausing automatic starts sets parallelism to zero and lets active runs finish. Retrying a failed card creates a new conversation.
- Creating a file opens it in the editor. Open editors follow renamed folders. If another program changed a file, cancel the overwrite prompt and use **重新加载** to read the latest version.
- Provider settings show ten configured models per page with search for long lists. After testing, select **只看失败** to inspect failures. **重试全部失败项** retries every failed model on that provider, including those outside the search results.

### Task completion notifications

1. Enable a bot under **Settings → Channels** on desktop. Send it a direct message or mention it in a message in the intended group or channel.
2. Create or edit an **Auto Task**. Under **Completion notifications**, select the channel and choose a recent chat. Search by name or ID. If the platform omits the name, use the chat type and last message time to identify it.
3. Optionally send a test notification to confirm the destination, then save. The test sends a fixed message without running the task.

ChatGo keeps the last 30 chats per channel locally. The list contains IDs, chat types, available names and last message times. It excludes message bodies and reply tokens. You can also enter an ID manually or choose a default from recent chats under **Settings → Channels → Channel tools**. New messages and changes to the default leave saved task recipients unchanged.

Scheduled runs and manual runs from desktop, Web or mobile send the task name, status and completion time. Prompts, replies and error details stay out of channel notifications. Select the no-notification option to turn delivery off.

Channel notifications are off by default. Supported destinations include Feishu, Telegram, Slack, Discord, WeCom, WeChat and plugins that can send messages proactively. WeChat recipients should message the bot first. The DingTalk driver only supports replies. Delivery failures leave the task outcome unchanged.

### Sessions

Grouped by workspace; create, rename, delete, and search. Hide or show the list from the title bar.

### Agents

- **Built-in Chat** remembers its global model / tool / MCP / Skill selection and reloads it on start
- **Custom Agents** define an availability whitelist in Settings (models are multi-select), all enabled by default and temporary toggles in chat
- **ACP Agents** expose the modes and options the protocol provides, and each connection can check its CLI's installed version against the newest release (npm registry or GitHub releases), with a one-click upgrade where the install method is known

### Knowledge Bases

The **知识库** page manages local text knowledge bases. Documents are chunked by
Markdown heading, segmented (Han text into overlapping bigrams, latin words
lowercased) and indexed into SQLite FTS5, so retrieval is fully offline and
needs no embedding service. Imports are incremental: a file whose content hash
is unchanged is skipped.

- Import single files, whole directories (hidden directories are skipped), or pasted text
- Supported text types: Markdown, txt, rst/adoc/org, JSON/YAML/TOML/INI, CSV, logs and common source files
- `重建索引` re-reads every file document and drops the ones deleted on disk
- The built-in retrieval box shows the ranked passages with their BM25 score, for tuning
- The `knowledge_search` built-in tool exposes the same retrieval to agents: enable it in **Settings → Tools**, optionally pinning a default knowledge base and `top_k`

Storage lives in `~/.chatgo/knowledge/kb.db`. Everything is pure Go
(`modernc.org/sqlite`), so the app still builds with `CGO_ENABLED=0`.

### Tools, MCP & Skills

Toggle built-in tools and whole MCP servers, and pick Skills, from the composer; each menu has a search box.

### Panels & Terminal

The title bar toggles the session list, the file tree and the terminal. Double-click a file for a tabbed preview (code, image, SVG, diff); the terminal supports multiple tabs.

### Git Worktrees

**New tab → Worktree** in the center area opens the worktree panel, which
lists every working tree of the current repository and marks the main tree,
the current workspace, and any detached, locked or prunable one.

- **Create**: a branch name is all that is needed; an empty directory name
  follows the branch. Tick *创建新分支* to create the branch at HEAD, otherwise
  an existing branch is checked out — a branch already checked out in another
  tree is refused, as git itself refuses it
- **Set as workspace**: makes the tree the current workspace, so sessions,
  tabs, terminals and file tools all run in that directory; every workspace
  keeps its own set of center tabs
- **Lock / unlock**: a locked tree is never pruned, and its reason is shown on
  the card
- **Remove / prune**: removal asks first; a record whose directory is gone is
  dropped with *清理* (`git worktree prune`)

Once a repository has more than one working tree, a worktree selector appears
beside the branch selector in the Git panel.

New trees are created under `~/.chatgo/worktrees/<repo>/<name>`, so they never
show up in the repository's own status, and a `/` in a branch name is
flattened into a single directory level.

## 🛠️ Tech Stack

- **Go 1.27.1+** - Main programming language
- **[MyGo](https://github.com/egoist/mygo)** - Native UI framework (GPU-drawn, no webview, no cgo)
- **Ghostty VT** - Terminal emulator via MyGo's terminal plugin
- **Cloudwego Eino** - LLM abstraction layer and React Agent framework
- **JSON files** - Chat history storage (`~/.chatgo/conversations`)

## 📦 Project Structure

```
ChatGo/
├── main.go                  # Application entry point
├── internal/
│   ├── config/              # Configuration (providers, agents, tools, presets)
│   ├── llm/                 # LLM client and React Agent
│   ├── mcp/                 # MCP server support
│   ├── jssandbox/           # Isolated JS/TS sandbox runtime
│   └── ui/                  # MyGo native interface
│       ├── app.go           # State, view entry, window and title bar
│       ├── provider_client.go # Provider/model clients, tools and MCP boot
│       ├── conversation.go  # Conversations, streaming, titles, segments
│       ├── notify.go        # Toast and session notifications
│       ├── welcome.go       # Home page
│       ├── chat.go          # Chat composer and toolbar
│       ├── chatpanel.go     # File tree, preview tabs and Git panel
│       ├── worktree.go      # Worktree panel and the worktree selector
│       ├── worktree_state.go # Reading a repository's linked working trees
│       ├── worktree_ops.go  # Creating, removing, locking and pruning them
│       ├── sidebar.go       # Workspace-grouped session list
│       ├── message.go       # Message rows and actions
│       ├── agents.go        # Agent management and editor
│       ├── skills.go        # Skill scanning and selection
│       ├── mcp.go           # MCP page and marketplace
│       ├── acp.go           # ACP connections and catalog
│       ├── acp_client.go    # ACP client callbacks and session updates
│       ├── acp_session.go   # ACP session lifecycle and runtime
│       ├── terminal.go      # Multi-tab terminal panel
│       ├── settings*.go     # Settings tabs (providers and groups, mcp, tools, appearance, channels)
│       ├── selection.go     # Availability whitelists
│       ├── models.go        # Model references
│       ├── theme.go         # Appearance persistence
│       ├── kit/             # ChatGo's widgets, drawn on MyGo primitives
│       ├── uikit/           # Window theme runtime and shared drawing
│       ├── theme/           # Metrics shared by ChatGo's widgets
│       ├── icons/           # Embedded Lucide icons
│       └── assets/          # Embedded brand marks, provider and agent icons
├── pkg/
│   └── models/              # Data models
└── README.md
```

## 🤝 Contributing

Contributions are welcome! Please feel free to submit issues or pull requests.

## 📄 License

MIT License - See [LICENSE](LICENSE) file for details

## 🙏 Acknowledgments

- [MyGo](https://github.com/egoist/mygo) - Native UI framework
- [Cloudwego Eino](https://github.com/cloudwego/eino) - Powerful LLM application development framework
- [simple-icons](https://simpleicons.org) - Provider brand marks

## 📮 Contact

- GitHub: [@tk103331](https://github.com/tk103331)
- Issues: [GitHub Issues](https://github.com/tk103331/ChatGo/issues)

---

⭐ If this project helps you, please give it a star!
