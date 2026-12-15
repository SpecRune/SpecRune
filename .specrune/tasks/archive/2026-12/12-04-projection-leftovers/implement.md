# 实施：投影遗留项收尾

> 定案见 design.md：方案 A。

## 第 1 步：分层 TTL

- [ ] `workflowSteps.ts`：`readSessionLog` 加 `maxAgeMs` 参数（默认 `LOG_CACHE_TTL_MS`）；`readTriggeredSteps`/`readCurrentStepAt`/`subagentActive` 的 options 透传。
- [ ] `specruneTask.ts`：导出 `ENSURE_CACHE_MS = 3_000`，`ensureDerived` 的所有会话读传它。
- [ ] 测试：`readTriggeredSteps` 用 `maxAgeMs: 0` 时第二次调用会重读（spy 计数 +1）；默认值时不重读。

## 第 2 步：slug 归一

- [ ] `projections.ts`：`projectionSlug` 用完整 taskRef 归一（去前缀、`/`→`-`）。
- [ ] `readProjection`：新 slug 读不到时回退旧 basename slug（兼容旧文件）。
- [ ] 测试：活跃 vs 归档同名 taskRef 得到不同 slug；旧 slug 文件仍能读。

## 第 3 步：可观测测试

- [ ] `specruneTask.spec`：fast path 测试——第二次 ensure（会话不变）不调 `readTriggeredSteps`（用哨兵投影 steps 或 spy）。
- [ ] `graphDerived.spec`：`graph/list` 无实例 + 3 步投影 → `nodeCount === 3`；删投影分支必红。

## 第 4 步：验证

```bash
cd /Users/dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- `maxAgeMs` 默认值即旧行为；slug 改回 basename。
