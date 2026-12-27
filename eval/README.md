# ChatGo 回归 Eval

轻量、无网络、无 Docker 的 agent 回归检查，运行真实 Go 包路径并用本地 mock
OpenAI 兼容服务驱动请求：

```bash
go run ./eval/runner
```

覆盖场景：

- 上下文投影保留工具调用与工具结果
- 上下文压缩确实降低 token 估算并注入摘要
- 流式响应逐块收集
- Provider 模型组故障迁移
- 崩溃后流式回复恢复（保留已生成内容）
- 记忆抽取、检索与工作区隔离
- 命令式 Hooks 阻止工具调用
- 工作区快照创建与回滚
- 看板卡片状态流转
- 真实 React Agent 工具调用循环（mock OpenAI SSE）
- 向量相似度与 OAuth token 检查
- Prompt App、快照差异、记忆整理、语音、Computer Use、远程主机、自动备份

每个场景输出 `PASS`/`FAIL`，任一失败退出码非零，可直接用于 CI
（`go run ./eval/runner`）。新增功能或修复线上问题时，先在
`postmortem/` 写清教训，再在这里补一个场景作为永久回归门禁。
