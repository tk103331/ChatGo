# ChatGo 性能基线

运行：

```bash
./scripts/perf-baseline.sh -benchtime=50x
```

当前基准覆盖：

- `internal/llm`：200 条消息（含工具调用/结果）的上下文投影、token 估算、压缩输入切片。
- `internal/msgindex`：100 条消息会话的 FTS5 索引重建与中文/英文混合搜索。
- `internal/memory`：2000 条记忆的关键词检索（含重要度与时间衰减排序）。

记录方式：在同一台机器上分别运行基线提交和改动提交，保存 `-benchmem` 输出；
性能回归超过 20% 时需要在 PR 中说明原因或补优化。后续可把该脚本接入 CI 的
定时任务，并增加桌面滚动/流式渲染与快照扫描基准。

## 示例基线（2026-12-27，Apple M 系列，`-benchtime=20x`）

```
BenchmarkProjectConversation200      ~221 µs/op
BenchmarkEstimateTokens200           ~106 µs/op
BenchmarkSummaryInput200             ~193 µs/op
BenchmarkIndexConversation100        ~5.37 ms/op
BenchmarkSearchIndex                 ~1.31 ms/op
BenchmarkMemorySearch2000            ~6.44 ms/op
```
