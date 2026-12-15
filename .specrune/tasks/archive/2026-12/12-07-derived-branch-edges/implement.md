# 实施：派生图分支边语义与坏投影重算

> 定案见 design.md：方案 A。

## 第 1 步：分支边

- [x] `deriveGraph.ts`：加 `BRANCH_STEPS = new Set(['2.2','2.3'])`；`STEP_BRANCHES` 补 `2.3->2.1: 'pass'`、`2.3->2.4: 'fail'`。
- [x] 相邻链循环跳过 `BRANCH_STEPS`；`STEP_LOOPS` 里的 `2.3->2.1` 删掉（已进 `STEP_BRANCHES`）。

## 第 2 步：资源终态

- [x] `deriveDocument`：`task.phase === 'finish'` 时资源节点 `data.final = true`。
- [x] `shared/model.ts` 的 `DATA_KEYS` 加 `final`（读写都要带上）。
- [x] `shared/validate.ts` 的 `resource_unread`：`data.final === true` 跳过。

## 第 3 步：stale 投影重算

- [x] `rpc/graph.ts` 的派生分支：stale + 有 session → 先 `readTriggeredSteps(..., { skipChildren: true, requireScoped: true })`，
      非空用重算的 steps，空则 `mergeSteps` 兜底。
- [x] `rpc/run.ts` 的 `restoreDerived`：同样。

## 第 4 步：测试

- [x] `deriveGraph.spec`：2.2 出边全带条件、无 `2.2→2.4`；2.3→2.4 = fail、2.3→2.1 = pass。
- [x] `graphDerived.spec`：构造「2.1/2.2/2.3/2.4 都在」的图 → `analyzeGraph` 的 `cycles` 里该环 `exits.length > 0`
      （不再报 `loop_without_exit`）；构造「缺 2.3」的图 → 不报 `mixed_conditional_edges`。
- [x] `graphDerived.spec`：`phase: 'finish'` 的派生图 → `reportProblems` 里没有 `resource_unread`。
- [x] `graphDerived.spec`：stale 投影 + 当前会话能认出任务 → steps 用重算的（含投影缺的步骤）；
      认不出 → 用投影的（不报错）。

## 第 5 步：验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删 `BRANCH_STEPS` / `final` / stale 重算三处，恢复相邻链与 `mergeSteps`。

## 实施记录（workflow-lite fork `6a3c755` 之上，未提交）

- **`final` 落在资源节点**：资源节点的 `data` 走 `readResourceData` / `canonicalResource` / `RESOURCE_KEYS`
  （`DATA_KEYS` 是**步骤节点**的键，加在那里资源节点照样丢），所以加在 `ResourceData.final` +
  `RESOURCE_KEYS` + `readResourceData`；设计文档里的「`DATA_KEYS` 要加 `final`」按这个落。
- **测试**：
  - `deriveGraph.spec`：`分支步骤的出边全带条件：2.2 不再连到 2.4`、`资源终态：phase finish 时资源节点带 final`；
    另更新 14 步完整边（`2.3->2.4#fail` / `2.3->2.1#pass`，无 `2.3->3.2`）与分支链用例。
  - `graphDerived.spec`：`环 2.1→2.2→2.3 有带条件的出口`（`cycle.exits === ['2.3->2.4#fail']`）、
    `缺 2.3 不报 mixed_conditional_edges`、`phase finish 不报 resource_unread`、
    `graph/load` 与 `run/list` 的 stale 重算（认得出补步骤 / 认不出用投影）。
  - `model.spec`：`资源终态 final：只认 true、写盘带在末尾、往返不丢`。
- **变异验证**（改坏 → 对应测试红）：删 `BRANCH_STEPS` 跳过 → 4 红（含 `mixed_conditional_edges`）；
  删 `2.3->2.4` → 2 红（含 `loop_without_exit`）；删 `final` 跳过 → 1 红；删 `final` 读写（各一处）→ 1 红；
  关掉 `graph/load` / `restoreDerived` 的重算 → 各 1 红。
- **验证结果**：`test` 1153 passed / 3 failed（与基线同三条：watchKit 1 + listView 2）；
  `biome check src/ tests/` exit 0（170 warnings 与基线一致，改动文件 0 诊断）；`tsc --noEmit` 无输出。
- **待办（3.2 更新规范）**：`workflow-lite-bridge.md` 的「重启后按投影恢复实例」仍写着
  「按当前 taskDir 重建图结构（用投影的 steps/document，**不读会话**）」——stale 投影现在会读会话重算，
  这一条要跟着改。
