# 按源码重构 backend 规范层

## Goal

把 `.specrune/spec/backend/` 的全部 22 份规范（外加 `requirements/engineering.md`）逐份对照
`core/` 源码重写：每个锚点重新核对，删除历史叙事与决策过程，只保留范围/签名/契约/错误矩阵。
产出是一份**与代码现状一致、每块都能指向真实符号**的 backend 规范层。

## Confirmed Facts

- 审计分两路并行核对（注入链/IPC/dispatch、mem/jscompat/storage）+ 主会话逐文件读源码。
- 问题分三类：**行号整体漂移**（`workflow.go` 约 40 行、`context.go` 约 57 行、`hookserve.go`
  约 37 行、`snapshot.go` 约 70 行，各自一次插入导致全表失真）；**事实错误**（文件数、平台数、
  函数名写错或已删）；**历史叙事**（日期附记、被否决方案、自述缺勤）占大量篇幅。
- 用户裁决三件事：完整重构；剔除标准＝index.md 的「强制形态」；锚点口径＝签名用 `文件:行号`，
  行为用符号名。
- `specs --check` 真错误 0（剩余 30 条全是已分类的 path-example 文档示例）。

## Requirements

- R1 每份只留四件：范围与触发、签名、契约、错误矩阵。
- R2 签名写 `文件:行号`（写完核一次）；行为写符号名。
- R3 与 `requirements/` 重复的行为描述改成 `req:` 指针。
- R4 被外部引用的章节保留墓碑标题 + `{#slug}`。
- R5 每份改完立刻跑 `specs --check`，真错误为 0。
- R6 单份不超过 30720 B。

## Acceptance Criteria

- [x] `specrune specs --check` 真错误 0（文档示例不计）→ 30 条全为 path-example
- [x] backend 20 份 .md 全部重写，无一份超过 30720 B → 最大 `memory-guidelines.md` 28847 B
- [x] backend 下不再有「2026-xx-xx 修正」「上一版」「当时」类历史叙事，仅保留被引用的墓碑
- [x] 签名锚点抽查可解析 → check 子代理逐块核对五个文件，两处偏差（`store.go:987`、
      五宿主共享文件表）已当场修正

## Out of Scope

- 不改 `core/` 的 Go 代码——发现的代码问题只登记，不修。
- 不改 `requirements/` 中 engineering.md 以外的文件。
- 不新增闸门。

## Open Questions

- `memory-guidelines.md` 28847 B 已接近 30720 B 余量线（剩 1.9 KB）。按 index.md 的拆分纪律，
  超出时按主题纯搬运拆新文件——这是跨文件结构性改动，登记为后续任务，不在本轮动。
