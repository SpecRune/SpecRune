# 实施：旧投影恢复补事件时间

> 定案见 design.md：方案 A。

## 第 1 步：sessionId 级缓存

- [x] `workflowSteps.ts`：加 `eventsCache: Map<string, { at: number; events: unknown[]; cwd?: string }>`；
      `readSessionLog` 先查它（TTL 同 `maxAgeMs`），命中则只算 `boundary`；未命中读会话并写它。
- [x] `clearSessionCache()` 同时清两个缓存。

## 第 2 步：恢复补时间

- [x] `rpc/run.ts` 的 `restoreDerived`：`projection.stale === true` 且有 `session` 时，
      `readTriggeredSteps(query, session, taskRef 的 taskDir, { skipChildren: true })` →
      按 id 把 `at` 贴到 `projection.steps` 上（**步骤集合不变**）。
- [x] 认不出（`triggered` 为空）→ 用原 steps。
- [x] 不写投影。

## 第 3 步：测试

- [x] `workflowSteps.spec`：同一会话两个不同 `taskDir` → `readSession` 只调一次（计数）。
- [x] `graphDerived.spec`：stale 投影 + 会话里有该任务事件（带 time） → 恢复实例 `runSpans` 跨度 > 0、
      每段 `from !== to`。（首步没有上一步，`followPatch` 的 `from` 回退到自己的 `at`，首段天然零宽；
      测试断言「总跨度 > 0 + 除首段外每段有宽度」，并钉住 2.1 的段用的是事件时间。）
- [x] `graphDerived.spec`：stale 投影 + 会话里认不出 → 恢复成功、步骤数等于投影的。

## 第 4 步：验证

- 测试：2184 passed / 3 failed，失败的正是基线 `watchKit` 1 + `listView` 2（与本次改动无关）。
- `biome check src/ tests/`：通过（1090 files）。
- `tsc --noEmit`：通过。

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删补时间那几行；缓存改造可保留（纯优化）。
