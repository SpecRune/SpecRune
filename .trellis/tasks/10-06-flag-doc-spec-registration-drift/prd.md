# 已实现选项在帮助与规格两侧都缺登记

## Goal

一批已实现但两侧都没登记的选项：帮助侧 initHelp 与根帮助都没列 init --dir / --platform / --json，且 --dev / --desc / --root / --contextKey 是未文档别名；规格侧同样缺登记的有 init --json、snapshot show --full、inject --quiet、mem --include-children、session record --content-file / --stdin / --idempotency-key、context --mode 取值清单。交付：逐条裁决写进帮助 / 写进规格 / 删除，并按需求规格 §14 帮助自发现契约同步。评分为低影响。

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
