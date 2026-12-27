# Postmortem: 插入设置页导致硬编码索引错位

## 问题概述

- 严重级别：P2（UI 功能错位）
- 表现：新增“记忆”设置页后，`TestACPWarmErrorShownInSettings`、插件市场测试失败：
  本应打开 ACP/插件页却显示了记忆页。

## 根因

`settingsTabMetas` 顺序与 `settingsXxxTab = iota` 常量一一对应，但部分旧测试硬编码
`cw.settings.tab = 2` 代表 ACP。把“记忆”插在工具与 ACP 之间导致后续所有索引 +1。

## 修复

- 新设置页一律追加到 `settingsTabMetas` 末尾，并同步追加常量。
- 跳转统一使用 `openSettingsTab("id")` 名称而不是数字索引。
- 修复后保持原有索引兼容。

## 经验教训

1. 对外/对测试暴露顺序索引时，只能追加不能插入。
2. 能用稳定字符串 ID 就不要再让调用方依赖数字位置。
3. 新增功能测试要覆盖旧页面仍能正确打开。

## 防回归

- `internal/ui/settings_tabs_test.go`
- `TestACPWarmErrorShownInSettings`、`TestPluginsPageTwoTabs`
