# Postmortem: 新增内置工具绕过默认审批

## 问题概述

- 严重级别：P0（安全）
- 影响范围：启用 `computeruse` / `voice` / `remotehost` 内置工具的用户
- 表现：这些工具在 `toolApprovalDecision` 的 builtin 分支落入 `default: return "allow"`，
  启用后点击/输入/远程执行都不会弹审批。

## 根因

审批矩阵按 `BuiltinTool.Type` 分支维护，新增工具类型时只补了配置、参数、handler，
没有同步补审批策略和默认放行清单；`default` 返回 `allow` 让遗漏静默变成放行。

## 修复

- builtin 分支显式列出 `computeruse` / `remotehost` / `voice`：除只读 `status/list/stop/resume`
  外一律 `ask`。
- 增加 `TestComputerUseAndRemoteHostNeedApproval` 覆盖矩阵。
- 后续新增内置工具必须默认 `ask`，只读动作显式 allow。

## 经验教训

1. 安全策略的 `default` 必须是 **拒绝/询问**，不是允许。
2. 新工具类型与审批矩阵、参数 schema、默认启用状态必须在一个 checklist 里同步。
3. 安全行为需要测试从工具配置出发验证，而不是只测纯函数。

## 防回归

- `internal/ui/tool_approval_test.go`
