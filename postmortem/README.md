# Postmortem 复盘制度

每次线上事故或一次较大的架构修正都记录在这里。目的不是追责，而是让同一类
错误没有第二次机会：**教训必须沉淀成规则和自动化测试**，否则不算修完。

## 模板

```markdown
# Postmortem: 一句话标题

## 事故/问题概述
- 严重级别、影响范围、发现方式

## 现象与根因
- 具体文件与代码路径
- 为什么现有测试没有发现

## 修复
- 改动点（文件:行）
- 行为变化

## 经验教训（规则）
1. 可以写成永久约束的句子

## 防回归
- 对应测试文件与场景名（同时补进 eval/runner）
```

## 规则

1. **不重复踩坑**：改一个区域前先读相关的 postmortem。
2. **教训要变成测试**：每个 P0/P1 问题至少有一个自动化用例保护，优先加入
   `internal/**` 单测或 `eval/runner` 场景。
3. **共享逻辑必须只有一份**：权限、历史过滤、token 估算、状态恢复等被多处
   使用的逻辑必须抽公共函数，禁止多个消费方各写一套。
4. **参数不能假装生效**：签名里存在的限制参数必须被使用或删除。
5. **协议/状态机有文档**：多端事件、流式状态、压缩状态见
   [docs/STATE_LEDGER.md](../docs/STATE_LEDGER.md)。

## 索引

- [001 工具历史在下一轮丢失](001-tool-history-context-gap.md)
- [002 流式回复崩溃丢失与快照回退](002-streaming-crash-recovery.md)
- [003 Skill 全文注入与自动选择](003-skill-full-body-injection.md)
- [004 新增内置工具绕过默认审批](004-computeruse-approval-bypass.md)
- [005 后台写盘与测试临时目录清理竞态](005-background-writers-test-races.md)
- [006 插入设置页导致硬编码索引错位](006-settings-tab-index-shift.md)
- [007 记忆表新增列需兼容旧库](007-ai-memory-migration.md)
