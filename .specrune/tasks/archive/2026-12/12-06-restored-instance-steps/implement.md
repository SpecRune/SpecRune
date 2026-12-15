# 实施：恢复实例按投影 steps 推状态

> 定案见 design.md：方案 A。

## 第 1 步：保留 steps + stale

- [x] `projections.ts`：`DerivedProjection` 加 `stale?: true`；旧格式返回 `{ ...parsed, stale: true }`（steps 原样）。
- [x] `specruneTask.ts`：`outdated = projection?.stale === true`。
- [x] `rpc/run.ts`：恢复时 `followPatch({ steps: projection.steps }, task.fact, null, false)`。

## 第 2 步：测试

- [x] 旧投影（v=None、steps 有 3 个）+ 任务 `phase: 'finish'` → 恢复后 3 个全 `done`。
- [x] 旧投影 + 任务 `phase: 'execute'` → 按 phase 推（有 done、有 running）。
- [x] `readProjection` 旧格式 → `stale: true` 且 `steps` 保留。
- [x] `ensureDerived` 对 `stale` 投影仍重算（现有测试改成断言 `stale`）。

## 第 3 步：验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 改回清空 steps + `steps.length` 判断。
