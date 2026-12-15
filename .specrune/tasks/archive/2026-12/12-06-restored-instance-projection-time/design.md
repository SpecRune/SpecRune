# 设计：恢复实例用投影时间兜底

## 一、兜底时间（`rpc/run.ts` 的 `restoreDerived`）

```
let steps = projection.steps
if (stale && steps.length) { triggered → 按 id 贴 at }
if (steps 仍全无 at) {
  const fallback = Date.parse(projection.savedAt) || projection.cursor.time
  if (有限) steps = steps.map(s => ({ ...s, at: fallback }))
}
```

- `at` 全部同刻 → 每段零宽（甘特条几乎不可见），但**时间戳是真实的**（投影写入时刻）。
- `apply` 的 `updatedAt` = 这个 `at`；`view().createdAt` = `earliestStartedAt` = 这个 `at`。
- 不写投影、不动节流。

## 二、横轴下限（`ganttSpan()`）

`Math.max(1000, end - start)` 抽成导出的 `ganttSpan(start, end)`（`src/client/model/runSpans.ts`），
`OverviewTab` 调它——组件内联时没有测试能钉住下限。

- 零跨度：`span = 1000`，每段 1ms 差 → `0.1%` 宽度（几乎不可见），不再 100%。
- 真实跨度 ≥ 1 秒：不受影响（`140 分钟` 仍是 140 分钟）。

## 二·补：恢复实例不 live（R1-4）

`phase=execute` 的恢复实例，`running` 段会拉到「现在」（跨度变成墙钟时间、条满宽）。
恢复实例是**历史快照**：`runSpans(state, createdAt, now, { finishedOnly })` 时 `live = false`；
`InstanceSummary` 带 `restored?: true`（`DerivedRuns.view()` 填），`OverviewTab` 传 `finishedOnly: item.restored === true`。

## 三、兼容与回滚

- 有事件时间的路径完全不变（`triggered.length > 0` 时不走兜底）。
- `savedAt` 解析失败回 `cursor.time`；两者都无效 → 保持无 `at`（回退 `now`，最后保底）。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | `savedAt` 兜底 + 横轴下限 1 秒 | 时间真实、条不再满宽 |
| B | 不写时间，UI 显示「时间未记录」 | 最诚实，但要改 UI 文案与布局 |
| C | 只改横轴下限 | 满宽没了，但「建立 = 现在」仍在 |

选 **A**；B 可作为后续改进。

## 四、决策摘要

- **选择**：方案 A。
- **原因**：`savedAt` 是投影自己记的真实时刻；横轴下限是独立的显示 bug。
- **代价/权衡**：零跨度实例仍显示「0 秒」，但时间戳是历史时刻（用户能看出是旧任务）。
- **影响范围**：`rpc/run.ts`、`OverviewTab.tsx`、测试。
- **重新评估条件**：能跨会话读事件时（DSH 提供按任务查会话）再算真实跨度。
