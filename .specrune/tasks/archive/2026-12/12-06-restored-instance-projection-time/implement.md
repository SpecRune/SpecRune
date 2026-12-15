# 实施：恢复实例用投影时间兜底

> 定案见 design.md：方案 A。

## 第 1 步：兜底时间

- [x] `rpc/run.ts` 的 `restoreDerived`：贴完 `at` 后，若所有 steps 仍无 `at`，用
      `Date.parse(projection.savedAt) || projection.cursor.time` 兜底（有效才贴）。

## 第 2 步：横轴下限

- [x] `src/client/ui/hub/runs/OverviewTab.tsx`：`Math.max(1, ...)` → `Math.max(1000, ...)`。

## 第 3 步：测试

- [x] `graphDerived.spec`：跨会话任务（会话空）恢复 → `createdAt` 与 `updatedAt` = 投影 `savedAt`（变异去掉兜底 → 红）。
- [x] 同会话任务（有事件时间）不触发兜底：既有「补时间」测试（跨度 ~19 分钟）仍绿。
- [x] 横轴下限抽成导出的 `ganttSpan()`（`src/client/model/runSpans.ts`），补 2 条测试（零跨度 → 1 秒、1ms 段 = 0.100%）。
- [x] 补测试：兜底第二分支（`savedAt` 无效 → `cursor.time`）、恢复实例 summary 带 `restored`。
- [x] `runSpans` 加 `finishedOnly` + `InstanceSummary.restored` + `OverviewTab` 接线（R1-4）。

## 第 4 步：验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删兜底那几行；横轴下限改回 1。
