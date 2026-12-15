# 恢复实例按投影 steps 推状态

## Goal

重启后「运行实例」页里历史任务的实例不再显示「未开始 0/8」：旧投影保留 `steps`，恢复时按任务阶段推状态（已完成任务显示全完成、进行中显示到当前步骤）。

## Confirmed Facts

- 用户截图：左栏 17 个实例里 14 个显示「未开始 0/8 / 0/10 / 0/5」；只有刚跑过的显示「完成 9/9、38分5秒」。
- 真实投影：38 份里 **18 份 `version=None`**，但它们的 `steps` **不是空的**（5/6/8/9/10 个），只是没有 `at`。
- 上一版 `readProjection` 为「重算时间」把旧格式的 `steps` **清成 `[]`**；`run/list` 恢复时 `projection.steps.length === 0` → 不 `apply` → `initialRunState` 全 `pending` → 「未开始」。
- `followPatch` 已有按 `task.phase` 推状态的分支（`phase === 'finish'` → 全 `done`；否则之前的 done、当前的 running）——恢复只需把 `steps` 传进去。

## Requirements

1. **保留 steps**：`readProjection` 对旧格式返回 `{ ...parsed, stale: true }`（**steps 原样保留**），可重算的语义移到 `stale` 标记。
2. **重算看 stale**：`ensureDerived` 的 `outdated` 判断改成 `projection.stale === true`。
3. **恢复按阶段推状态**：`run/list` 恢复时用 `projection.steps` 调 `followPatch({ steps }, fact, null, false)`（不传 inferred，按 phase 推；已完成任务全 done）。
4. 测试：旧投影（v=None、有 steps）恢复后已完成任务全 `done`、进行中按 phase；新投影行为不变。

## Acceptance Criteria

- [ ] 旧投影恢复的实例不再全部 `pending`：已完成任务（`phase === 'finish'`）所有步骤 `done`。
- [ ] 进行中任务的实例按 `phase` 显示（之前的 `done`、当前的 `running`）。
- [ ] `readProjection` 的旧格式返回保留 `steps` 并带 `stale: true`；`ensureDerived` 据此重算。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `projections.ts` / `specruneTask.ts` / `rpc/run.ts` 的改动
- 测试

## Out of Scope

- 旧投影补真实事件时间（`at` 缺失是数据问题，甘特条仍零宽；已记录）

## Open Questions

（无）
