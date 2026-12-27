# Postmortem: 后台写盘与测试临时目录清理竞态

## 问题概述

- 严重级别：P1（测试不稳定/潜在退出数据丢失）
- 表现：`go test ./internal/ui` 偶发 `TempDir RemoveAll cleanup: directory not empty`，
  路径集中在新加入的 `.chatgo/snapshots`、消息索引或用量库。

## 根因

为不阻塞 UI，快照创建、消息索引更新被放进 goroutine；测试结束时后台仍可能在写文件。
同时这些写入没有和生命周期绑定，应用退出时也可能写一半。

## 修复

- 工作区快照创建移到回合开始的主流程（在首次 Save 前完成）。
- 消息索引更新改为同步小事务写入（单会话索引成本可控）。
- 启动时的批量索引/整理仍可异步，但不写测试临时目录（使用独立默认 HOME）。
- 原子写（临时文件 + rename）继续作为所有持久化文件的默认方式。

## 经验教训

1. 后台写文件必须明确“谁拥有生命周期”，测试与退出路径要能等它结束。
2. UI 热路径的小型 SQLite 写操作可以同步，避免引入不可观测的竞态。
3. 临时目录 cleanup 报错应视为真实竞态信号，不要简单重试或忽略。

## 防回归

- `go test ./internal/ui -count=1` 多次运行
- `internal/snapshot`、`internal/msgindex`、`pkg/models` 单测
