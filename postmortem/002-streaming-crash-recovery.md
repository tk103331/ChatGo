# Postmortem: 流式回复中途退出丢失内容，且崩溃无恢复

## 问题概述

- 严重级别：P1（数据丢失）
- 影响范围：桌面端、Web 端流式生成中的对话
- 表现：应用退出、崩溃或断电时，正在生成的回复全部丢失；即使离开应用后重新
  打开，会话文件里还是空占位或旧内容。整文件写入也在极端情况下可能留下截断
  的 JSON。

## 现象与根因

1. `finishReply` 才调用一次 `SaveConversation`，流式过程中的文本只存在内存。
2. `SaveConversation` 直接 `os.WriteFile`，进程中断可能写坏目标文件。
3. 启动时没有检查残留的 `streaming` 状态，会话停留在“正在生成”。
4. 工作区没有 git 时，无法回退这一轮对文件的改动。

## 修复

- `pkg/models/conversation.go`：
  - `Message.Streaming` 持久化流式状态；`SaveConversation` 改为同目录临时文件
    + fsync + rename 原子写入。
  - `RecoverInterrupted()` 在启动时把残留的 `Streaming` 消息标记为 `Stopped`，
    保留已生成内容；空回复给出可重试错误并补齐 Turn 结束时间。
- 桌面端 `localRunLease` 每秒最多写盘一次部分内容；Web 端 `liveTurn.Update`
  每秒持久化一次；`finishReply`/`run` 结束清除 `Streaming`。
- 每轮回复开始前创建内容寻址工作区快照（`internal/snapshot`），不依赖 git；
  消息记录 `SnapshotID`，UI 可一键回退到该快照。
- 多端状态规则整理到 [docs/STATE_LEDGER.md](../docs/STATE_LEDGER.md)。

## 经验教训

1. **流式数据要增量落盘**，但必须节流，避免每个 delta 写一次磁盘。
2. **文件写入要原子化**；会话文件是用户数据，不能赌进程不会中途退出。
3. **启动恢复必须幂等**，重复执行不能再次破坏状态。
4. **回退不依赖 git**：普通项目也应该能按轮次回滚文件改动。

## 防回归

- `pkg/models/conversation_test.go`：`TestSaveConversationIsAtomic`、
  `TestRecoverInterruptedConversations`
- `internal/snapshot/snapshot_test.go`
- `eval/runner`：`crash_recovery_keeps_partial_reply`、
  `workspace_snapshot_restore`
