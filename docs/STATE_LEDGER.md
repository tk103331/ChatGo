# 多端会话状态规则（Thread State Ledger）

桌面端、Web、手机中继共享同一批会话文件与事件流。以下是所有端和后续改动
必须遵守的规则，目的是避免“流式内容刷新后消失”“切会话串台”“旧快照覆盖新内容”。

## 消息与流式状态

1. 发送消息时先追加 user + assistant 占位消息，并设置
   `Message.Streaming = true`，保存后再启动模型。
2. 流式过程中（桌面端 `syncLocalRun`、Web 端 `liveTurn.Update`）**秒级节流**
   落盘已生成的 content / segments，最多每秒一次。
3. 回复结束（正常、停止、失败）必须把 `Streaming` 置为 `false` 再保存；失败
   保留已收到正文，错误写入 `ReplyError`。
4. 启动时 `ConversationManager.RecoverInterrupted()` 会把残留的
   `Streaming` 消息转为 `Stopped`，保留部分内容；空回复生成可重试提示。
   恢复逻辑必须幂等。

## 事件流

- `/api/events`（Web）与手机中继事件带单调递增 `Seq`，断线重连用 `since`
  回放；超出环形缓冲则返回 `resync`，客户端必须重新拉取会话快照。
- `turn.started` / `turn.finished` 只表达运行状态；`session.updated` 只表示
  需要重新拉快照；不要在一个事件里混用“状态重置”和“回合完成”语义。
- 桌面端正在运行的会话通过 `RuntimeState` 的 `SessionLease.Sync` 发布不可变
  快照，其他端读取时优先于磁盘文件，避免读到半写状态。

## 文件与压缩状态

- 会话文件使用原子写（临时文件 + fsync + rename），禁止直接 `os.WriteFile`。
- `ContextSummary` 必须同时保存 `ContextSummaryThrough`（消息 Seq）与
  `ContextSummaryLastID`；投影时若最后一条被压缩消息已被编辑/重试删除，摘要
  自动失效，不能继续注入旧摘要。
- 每条助手消息可带 `SnapshotID`（本轮开始前的工作区快照），回退只作用于该
  消息开始前，不依赖 git。

## 规则测试

- `pkg/models/conversation_test.go`
- `internal/llm/context_test.go`
- `internal/webui/events_test.go`
- `internal/webui/state_test.go`
