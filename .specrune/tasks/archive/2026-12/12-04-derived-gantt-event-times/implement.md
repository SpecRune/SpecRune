# 实施：派生实例甘特条按事件时间展开

> 定案见 design.md：方案 A。

## 第 1 步：透传事件时间

- [x] `deriveGraph.ts` 的 `ShownStep` 加 `at?: number`；`shownSteps` 的 `fired` 存整个 `TriggeredStep`，`pick` 时带 `at`。
- [x] 测试：`shownSteps` 保留 `at`。

## 第 2 步：patch 带区间

- [x] `runProgress.ts` 的 `NodePatch` 加 `at?: number` / `from?: number`（注释：epoch 毫秒，派生实例用）。
- [x] `specruneTask.ts` 的 `followPatch`：按 `follow.steps` 顺序生成 `nodes`；本步无 `at` 时取后面最近的步骤时间（`from` 取前面最近的），全无则整条不写。
- [x] 测试：`followPatch` 的 patch 带正确 `at`/`from`（顺序、首步 from=at）。

## 第 3 步：apply 用区间

- [x] `derived.ts` 的 `apply`：`atIso`/`fromIso`（无 `at` 回退 `now`）；`statusFields(..., atIso)`；`done/failed` 的 `startedAt` 有 `from` 用 `fromIso`、没有退回 `previous`；合成流水 `start` 用 `fromIso`、结果用 `atIso`。
- [x] 测试：两步 patch（at=1000/2000）→ `runSpans` 两段 `from !== to`；总跨度 = 1000ms。

## 第 4 步：验证

```bash
cd /Users/dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 去掉 `at`/`from`，`apply` 回到 `now`；普通实例不受影响。
