# 恢复实例用投影时间兜底

## Goal

启动 app 后恢复的历史实例不再显示「建立 = 打开 app 的时刻」，也不再出现「每步占满整行」的假甘特条：拿不到会话事件时间时用**投影自己的 `savedAt`** 兜底，并把横轴下限从 1ms 提到 1 秒。

## Confirmed Facts

- 用户重启后截图：左栏几个实例的「建立/更新」都是 **09:04**（打开 app 的时刻），耗时 **0 秒**，每步甘特条**占满整行**。
- 实测（`11-28-autoupdate-cross-version-dedupe`，投影 `savedAt = 2026-12-03T17:16:17.395Z`、`cursor.time` 同值）：
  - 恢复后 `createdAt = 2026-12-06T01:09:34.735Z`（= 现在）、`updatedAt = 09:09+08`（= 现在）；
  - `runSpans` 的 `start/end` 只差 **1ms**；
  - `OverviewTab` 的 `span = Math.max(1, end - start)` = 1 → 每段 1ms 差被放大成 **100%** 宽度 → 满宽。
- 根因两条：(a) `restoreDerived` 补时间失败（本会话认不出这个任务）时 `followPatch` 不带 `at` → `apply` 回退 `now`；
  (b) 横轴的除零保护用 1ms，太细。

## Requirements

1. **投影时间兜底**：`restoreDerived` 在拿不到会话事件时间时，用 `projection.savedAt`（解析失败回退 `cursor.time`）作为 `at`，
   贴到投影的 steps 上——实例的「建立/更新」= 投影写入时刻（历史时间），不是打开 app 的时刻。
2. **横轴下限**：`OverviewTab` 的 `span` 下限从 `1` 改 `1000`（1 秒）——零跨度实例不再被放大成满宽条。
3. 测试：跨会话任务（会话认不出）恢复后 `createdAt`/`updatedAt` = 投影 `savedAt`；同会话任务（有事件时间）不受影响。

## Acceptance Criteria

- [ ] 拿不到事件时间的恢复实例，`createdAt`/`updatedAt` = 投影 `savedAt`（不是打开 app 的时刻）。
- [ ] 零跨度实例的甘特条宽度接近 0（每段不超过 1%），不再满宽。
- [ ] 有真实事件时间的实例（同会话任务）跨度不变（`12-04` 仍 ~140 分钟）。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `rpc/run.ts` 的兜底时间
- `OverviewTab.tsx` 的横轴下限
- 测试

## Out of Scope

- 从别的会话读事件（跨会话拿不到原会话，数据缺失）

## Open Questions

（无）
