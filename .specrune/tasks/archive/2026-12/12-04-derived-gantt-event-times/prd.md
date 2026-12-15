# 派生实例甘特条按事件时间展开

## Goal

派生实例（跟随 SpecRune 任务）的步骤甘特条按**会话事件时间**展开：每段有真实区间、总时长等于任务实际跨度，不再是「全部 0 秒、每步一小截」。

## Confirmed Facts

- 甘特条宽度 = `pct(part.to) - pct(part.from)`（`OverviewTab`），`pct` 按 `runSpans` 的 `first → last` 比例。
- 派生实例的步骤状态由 `followPatch` **一次性**写入（`{ status: 'done' }`，不带时间）；`DerivedRuns.apply` 用**同一个 `now`** 写 `startedAt`/`finishedAt` → 所有步骤 `startedAt == finishedAt == now` → **每段宽度 0**、总时长 **0 秒**（用户截图：8/8 完成但每步只有一小截）。
- 普通实例（文件图运行）每步真实推进时 `applyPatch` 写当时的 `now`，有真实跨度——**原版无此问题**。
- `TriggeredStep` 已有 `at`（epoch 毫秒，触发该步骤的会话事件时间：`--step` / 命令 / 派发记录）——**但 `followPatch` 没用它**，`ShownStep` 也没透传。

## Requirements

1. **透传事件时间**：`ShownStep` 加 `at?: number`；`shownSteps` 从 `TriggeredStep.at` 带过来。
2. **patch 带区间**：`NodePatch` 加 `at?: number`（本步触发时间）与 `from?: number`（上一已触发步骤的时间，没有则同 `at`）。
3. **按序填时间**：`followPatch` 按 `follow.steps` 顺序生成 `nodes`：`at = steps[i].at`，`from = steps[i-1].at ?? steps[i].at`。
4. **apply 用它们**：`DerivedRuns.apply` 用 `from` 写 `startedAt`、`at` 写 `finishedAt`，合成流水的 `start`/结果事件也用这两个时间；没有 `at` 时回退 `now`（行为不变）。
5. **总时长**：`runSpans` 的 `first`/`last` 由真实事件时间决定 → 实例页「耗时」= 任务实际跨度。

## Acceptance Criteria

- [ ] 派生实例的步骤甘特条**非零宽度**（`runSpans` 的 `from !== to`），且按事件先后排列。
- [ ] 实例页「耗时」= 首末事件时间差（不再 0 秒）。
- [ ] 没有 `at` 的步骤（旧投影/无时间戳）仍用 `now`，行为与之前一致。
- [ ] 普通实例（文件图运行）的甘特条与耗时不变。
- [ ] 既有 + 新增测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `workflowSteps`/`deriveGraph` 透传 `at`
- `runProgress` 的 `NodePatch` + `derived.apply` 用区间
- `followPatch` 按序填时间
- 测试

## Out of Scope

- 精确到「步骤开始/结束」的毫秒级计时（`at` 是事件时间，不是执行区间）
- 普通实例的甘特条改动

## Open Questions

（无）
