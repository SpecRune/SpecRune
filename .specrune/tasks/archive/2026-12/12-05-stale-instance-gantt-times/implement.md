# 实施：旧实例甘特时间修正

> 定案见 design.md：方案 A。

## 第 1 步：修正

- [x] `derived.ts`：`latestAt` 提前算；`changed === false` 时跑 `fixTimes` + 更新 `updatedAt`。
- [x] `fixTimes(state, patch)`：重写节点 `startedAt`/`finishedAt` 与合成流水 `at`（幂等）。

## 第 2 步：测试

- [x] 旧实例（先无 at apply、再带 at apply）→ 时间被修正、流水跟着改、`updatedAt` = 2000。
- [x] 变异（去掉 `fixTimes` 调用）→ 该用例红。

## 第 3 步：验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删 `fixTimes` 调用。
