# 实施：派生图增量投影与历史归档分组

> 定案见 design.md：方案 A。

## 第 1 步：投影缓存

- [x] 新增 `src/host/projections.ts`：`readProjection(dataDir, taskRef)` / `saveProjection(dataDir, projection)`（原子写，坏文件回 null）。
- [x] `specruneTask.ensure`：算完 document 后 `saveProjection`（cursor = 主会话最后事件 seq/time）。
- [x] `rpc/graph.ts` 的 `graph/load` 派生分支：先 `readProjection`，有 `document` 直接用（+ applyLayout）；没有才 phase 回退。
- [x] 测试：投影读写、graph/load 读投影（断言不调 readSession）、坏投影回退。

## 第 2 步：时间分组

- [x] `workflowList.ts`：`WorkflowGroupBy` 加 `'time'`；`arrangeList` 的 `groupKey` 对 `'time'` 返回今天/昨天/本周/更早（按 `updatedAt`）。
- [x] `WORKFLOW_VIEW`/`WORKFLOW_SWITCHER_VIEW` 的 `group` 选项加 `'time'`；UI 分组标题文案（i18n）。
- [x] 测试：四个时间桶的 `groupKey`（固定 now 时钟）。

## 第 3 步：验证

```bash
cd /Users/dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删 `projections.ts` + 接线；分组选项可单独回退。
