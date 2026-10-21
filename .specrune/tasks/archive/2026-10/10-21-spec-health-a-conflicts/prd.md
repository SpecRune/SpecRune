# 规格体检第一批：A 级契约冲突收口

## Goal

修掉 spec-health 全量体检报出的 4 处**新旧契约并存**，以及 1 处需要实测才能定数的模板计数。

## Confirmed Facts

- 机械闸门 `specs --check` 真错误 0、文档示例 30；以下全部是它看不见的语义问题。
- A1：`requirements/task-workflow.md:184` 已有 R1（canceled 捡回），而 `requirements/task-set-status-pathway.md:74,76-77` 仍写「`task start` 仅 planning → in_progress」+「先 set-status 再 start」。
- A2：`requirements/consistency.md:211-215`（R5）要求 canceled 块给**两条**命令；`requirements/task-workflow.md:205-208`（R4）已改为**一条**命令 + 留痕。
- A3：`requirements/task-lifecycle.md:109` 说 MY TASKS 用 `!IsUnboundStatus`，同文件 `:253-256` 与 `backend/disk-format.md:145-146` 明令必须用 `IsActiveTask`。
- A5：`requirements/task-lifecycle.md:98-99` 说归档写 `completedAt` 的判据是 `!IsUnboundStatus`；`task-set-status-pathway.md:72`、`disk-format.md:159-164` 说的是「非 canceled 且日期缺失」（`completionDateMissing`）。
- A4：`rg -c '\[workflow-state:'` 实测 scaffold.go **12**、workflowtemplates.go **10**、安装副本 **11**——三处数字与三份规格里写的任何一个都不符。
- 代码侧 `recordStartState`（`core/internal/trellis/store.go:747`）确实有 `revived` 分支与 `从 canceled 捡回` 留痕行，A1 的「已落地」一侧是真话。

## Requirements

1. A1 侧把 `task-set-status-pathway.md` 的 `task start` 行改成现行事实（含 canceled 捡回与留痕），删掉「先 set-status 再 start」这条多余路径。
2. A2 侧给 `consistency.md` R5 加取代指针，正文保留为历史。
3. A3 侧把 `task-lifecycle.md:109` 的谓词改成 `IsActiveTask`。
4. A5 侧把 `task-lifecycle.md` 里归档 `completedAt` 判据拆成「非 canceled」+「日期缺失」两条。
5. A4 侧按实测把三处块数改成同一个数，并给出可复跑的命令。

## Acceptance Criteria

- `specs --check` 仍真错误 0。
- 全文 `rg 'IsUnboundStatus'` 的每一处命中，要么是「它只回答解绑」，要么已被 `IsActiveTask` 取代。
- `rg -c '\[workflow-state:'` 的数字与规格写的一致。

## Out of Scope

B 级（锚点/测试名/路径失准 7 条）与 C 级（guides 乱码、清单表膨胀）另开 PR。
