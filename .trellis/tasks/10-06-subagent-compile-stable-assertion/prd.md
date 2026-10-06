# 子代理路径的字节稳定闸门

## Goal

需求规格 §4.3-1 把「前缀逐字节稳定」定为对外硬约束。逐轮路径已由 §27 闭环（session_snapshot_test.go 锁死「同段不落、变段落」），但子代理 context compile 一侧的 CompileResult.Stable 与 PreviousSnapshotID 已实现（trellis/context.go）却零测试断言——全仓 *_test.go 无任何引用（本次 grep 复核）。交付：为编译结果补行为断言（同段两次 stable 为真且 previousSnapshotId 非空、内容变化段 stable 为假），让该硬约束在两条路径上都有自动化闸门。评分为中。

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
