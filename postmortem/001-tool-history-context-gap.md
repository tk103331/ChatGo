# Postmortem: 工具调用历史在下一轮上下文中丢失

## 问题概述

- 严重级别：P1（Agent 多轮连续性）
- 影响范围：所有启用了工具的多轮会话
- 表现：第一轮模型调用 `filesystem` / `commandline` 等工具后，第二轮再发送
  消息，模型完全不知道上一轮调用过什么工具、参数与结果。

## 现象与根因

`internal/ui/conversation.go` 的 `buildMessages` 只把消息的 `Role` 与 `Content`
转成 `llm.ChatMessage`，而工具调用和结果存在 `Message.ToolCalls` /
`Message.Segments` 中；同时 `llm.ChatMessage` 原本只有 `Role`/`Content` 两个字段，
eino 消息转换也只填这两项。

结果：

1. 工具结果永远无法回放进模型上下文；
2. 长对话没有任何压缩，历史无限增长；
3. 所有启用 Skill 的正文被整体拼进 system prompt，token 占用进一步放大。

## 修复

- `internal/llm/context.go`：
  - `ChatMessage` 支持 `ToolCalls` / `ToolCallID` / `ToolName`，并统一转换到
    eino `schema.Message`。
  - `ProjectConversation` 按 `Segments` 顺序还原
    `assistant(tool_calls) -> tool(result)`，兼容旧数据的 `ToolCalls`。
  - 对较早轮次的工具输出做预算清理（默认保留最近 2 个用户轮次，历史输出截断
    到 4000 字符并带清理标记）。
  - `Estimate*Tokens`、`NeedCompaction`、`SummaryInput`、
    `BuildCompactionRequest` 提供压缩基础。
- `pkg/models.Conversation` 增加 `ContextSummary*` 状态，并校验摘要结束消息仍
  存在，重新生成旧消息后过期摘要自动失效。
- `internal/ui/context.go` 增加自动压缩（默认阈值 80%、保留最近 4 轮）与手动
  `/compact`，摘要失败不阻塞本轮对话。
- `internal/llm/client.go` / `react_agent.go` 统一复用 `toEinoMessage`。

## 经验教训

1. **存储结构存在不等于模型能看到**：转换到模型协议的投影层要有独立测试。
2. **压缩预算要按 turn 保留**，不能只固定保留最近 N 条消息；工具调用密集的
   turn 往往占掉绝大部分 token。
3. **摘要需要截止标记与失效校验**，否则编辑/重试后会用过期摘要覆盖上下文。
4. **工具输出会膨胀上下文**：旧工具结果必须在进入下一轮前清理。

## 防回归

- `internal/llm/context_test.go`
- `internal/ui/memory_test.go` 相关投影路径
- `eval/runner`：`context_projection_replays_tools`、
  `compaction_reduces_context`
