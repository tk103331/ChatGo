# Postmortem: Skill 全文注入撑爆上下文，且无法按需选择

## 问题概述

- 严重级别：P2（成本与上下文质量）
- 影响范围：启用了较多 Skill 的会话
- 表现：每轮 system prompt 拼入所有启用 Skill 的完整正文，Skill 一多就挤占
  上下文并触发过早压缩；模型也无法在多个 Skill 间按任务自动选择。

## 现象与根因

`internal/ui/skills.go` 的 `skillPrompt` 遍历所有可见 Skill，把每个 `Body`
完整写入 system prompt。Skill 数量增长后：

- 每轮固定成本线性增长；
- 不相关的 Skill 说明干扰模型；
- 没有渐进披露（metadata -> 按需正文）的机制。

## 修复

- `internal/ui/skill_select.go`：
  - system prompt 默认只注入 Skill 目录（名称 + 描述）。
  - 与当前请求关键词（中英文）匹配的 Skill 自动加载正文，最多 3 个；
    显式通过 `/` 或工具菜单选中的 Skill 固定加载。
  - React Agent 自动注入内置 `skill` 工具，模型可以按名称加载任意 Skill 正文。
  - `skill_auto_select: false` 可恢复旧的全量注入行为以兼容。
- 工具缓存签名加入 Skill 列表，切换 Skill 后缓存自动失效。
- 授权、hooks、脱敏等工具运行时包装统一覆盖内置/插件/MCP/Skill 工具，避免
  新增工具路径绕过安全层（参见 `internal/ui/tool_approval.go`）。

## 经验教训

1. **静态拼 prompt 的功能会随用户数据增长失控**，必须渐进披露。
2. 自动选择要用可测试的确定性算法起步，效果不足时再引入模型/向量。
3. 多个入口（interactive / 后台任务 / Web）共享能力时，要明确各自的行为差异
   并用测试固定。

## 防回归

- `internal/ui/skill_select_test.go`：`TestSkillPromptAutoSelectsRelevantBody`、
  `TestSkillToolLoadsBodyByName`
- `eval/runner`：`context_projection_replays_tools`
