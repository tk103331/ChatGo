# Postmortem: 记忆表新增列需兼容旧库

## 问题概述

- 严重级别：P1（老用户升级即失败）
- 背景：记忆系统从纯关键词升级到重要度/标签/向量字段。

## 处理

- `CREATE TABLE IF NOT EXISTS` 只对新库生效，旧库通过逐条 `ALTER TABLE ... ADD COLUMN`
  幂等迁移补列（重要度、持久性、标签、embedding、embed_model）。
- 查询统一读取新列并对 NULL 做默认值处理；旧数据 embedding 为空时回退关键词检索。
- 启动时后台分批回填缺失向量，不阻塞启动。

## 经验教训

1. 任何 SQLite schema 变更都要写增量迁移，并考虑旧行默认值。
2. 向量等可选能力必须可降级：没配置 embedding 时功能仍然完整可用。
3. 新字段的读取路径要统一封装，避免多个查询各自 Scan 漏列。

## 防回归

- `internal/memory/memory_test.go`
- `internal/embeddings/embeddings_test.go`
