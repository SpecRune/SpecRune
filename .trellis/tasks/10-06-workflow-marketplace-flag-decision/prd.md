# workflow --marketplace 恒不可用 flag 的处置

## Goal

specrune workflow --marketplace 与 -m 两个 flag 被声明并读取，但唯一用途是触发硬错误「离线构建不可用」（core/internal/cli/workflow.go:41-43）——功能恒不可用（本次复核确认）。交付：裁决删除该 flag，还是保留并在规格里写明离线构建永远不可用；二选一并同步帮助与规格。评分为低影响。

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
