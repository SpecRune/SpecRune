# 修复杂项：原子写、doctor、归档与显示

## Goal

WriteFileAtomic Windows 回退双删致数据丢失；doctor 证据卡 CRLF/BOM 失配；legacyjournal 坏块文件仍被删；spec.go Layer/Package 推导错位；speccheck 去重键失配；managedremoval 非严格分支缺校验；ipc 头部无上限；ui padRight 宽度；templatehash .gitignore 排除；store 空警告；YAML 转义；snapshot 索引跨进程竞态。

## 上游移交的已知遗留（2026-10-11，来自 10-11-fix-config-update-safety）

- **不可合并的 settings.json 会丢掉所有权条目，于是 uninstall 摘不掉我们的钩子。**
  实测路径：init 过 claude → 把 `.claude/settings.json` 改成非法 JSON → 重跑 init →
  `PruneOrphanManifestKeys` 剪掉 `.claude/settings.json` 这条清单条目。根因是 update 侧
  遇到「合并不了」时该路径不进模板集，剪枝的归属判据（`manifestWriteSources`）据此认为它已
  不再分发。后果不是数据丢失而是**卸载残留**：`BuildStructuredFileSpecs` 的擦除计划遍历清单，
  条目没了就不再摘钩子。修复方向是让归属判据仍认这条路径、同时保持它不在**写**集合里——
  这会动到 storage 规范钉死的唯一判据来源，故留给本任务裁决。
- 相关：cc/pi 合并内核的畸形结构守卫（`isMap`）已随该任务落地；本任务若再改
  `mergeClaudeSettingsDoc` / `mergePiSettingsDoc`，勿把守卫移除（合并内核已接进
  `UpdateTemplateSet`，只读命令也会走它）。

## Confirmed Facts

- TBD

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Out of Scope

- TBD

## Open Questions

- TBD
