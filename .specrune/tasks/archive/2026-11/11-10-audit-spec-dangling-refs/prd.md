# 抽查并修复 .specrune/spec/ 悬空引用

## Goal

抽查 `.specrune/spec/` 内的悬空引用（指向不存在的文件、任务、章节或归档对象），修复发现的坏引用。

## Confirmed Facts

- 项目为单仓库模式，Spec 层为 backend。
- 上一会话（#101, 2026-11-09）做过历史改名/退役/unknown 版本清理，可能残留旧引用。

## Requirements

- 扫描 `.specrune/spec/**/*.md` 中的内部引用：相对路径链接、指向 `.specrune/tasks/`（含 archive）的任务引用、指向同规范内章节锚点。
- 对每个引用核对目标是否存在；不存在的列为悬空。
- 修复：能找到正确新目标的改指新目标；确认已删除且无替代的移除引用并保持上下文可读。

## Acceptance Criteria

- [ ] 产出悬空引用清单（文件:行、坏引用、处置）。
- [ ] 所有发现的坏引用均已修复，或给出不修的理由。
- [ ] 修复后复扫为零新增悬空引用。

## Out of Scope

- 规范内容的语义改写（矛盾、过时断言走 spec-health）。
- 外部 URL 的可达性校验。

## Open Questions

- 无
