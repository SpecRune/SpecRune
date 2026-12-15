# 实施：派生图按任务阶段补全已完成步骤

> 定案见 design.md：方案 A（phase 推断）。`shownSteps` **不加** `currentStep` 参数（生产路径不可达，
> 见第 1 步与 `review.md` R1-2）。

## 第 0 步：验证前提

- [x] `shownSteps` 现状（空触发只返回一个代表步骤）。
- [x] `specruneTask.ensure` 的调用点与 `readCurrentStep` 结果。
- [x] `graph/load` fallback 的 `shownSteps` 调用。

## 第 1 步：`shownSteps` phase 推断

- [x] ~~签名加 `currentStep?: string | null`~~ → **不加**：能读到当前步骤就说明会话里有 `--step`，触发集合
  非空、`shownSteps` 提前返回，参数在生产路径不可达（review R1-2）。`execute` 固定补到 2.1。
- [x] 空触发时：
  - `finish` → 全部 `steps`；
  - `execute` → 从 1.0 到 2.1（该阶段第一个步骤；表里没有 2.x 时按同阶段前缀回落）；
  - `plan` → 1.0–1.5（`1.` 前缀的全部步骤）。
- [x] 有触发集合时保持现状（只画已触发）。

## 第 1.5 步：子代理聚合

- [x] `readTriggeredSteps` 增加子会话聚合：`sessionQuery.traceSession(sessionId)` → descendants（`parentSession` 指向当前会话）→ 每个子会话 `readSession` 收集 `--step`，与主会话取并集（去重、按 workflow.md 顺序）；只收主会话最近一次任务命令之后的（R1-1）。
- [x] 子会话读取失败跳过；只聚合当前会话的 descendants。

## 第 2 步：调用点

- [x] `specruneTask.ensure`：不传 `currentStep`（见第 1 步）；状态高亮仍读 `readCurrentStep`。
- [x] `graph/load` fallback：用 phase 推断（该路径没有会话 id，拿不到当前步骤）。

## 第 3 步：测试

- [x] `tests/host/deriveGraph.spec.ts`：
  - finish + 空触发 → 14 步、4 资源、完整边（链/分支/回环/读写）；
  - execute + 空触发 → 1.0–2.1，无 2.2+；
  - plan + 空触发 → 1.0–1.5；
  - 有触发集合 → 只画已触发（回归）。
- [x] `tests/host/specruneTask.spec.ts`：finish 任务无 `--step` → 图 14 步（端到端）。

## 第 4 步：验证

```bash
cd /Users/Dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。既有失败不计入本任务。

## 回滚

- revert `shownSteps` 与调用点；有 `--step` 的任务不受影响。

## 实施偏差（Round 1 fix 后）

- **`shownSteps` 没有 `currentStep` 参数**：见第 1 步，理由与变异结果写在 `review.md` 的 R1-2 fix。
- **子代理的 `--step` 按任务归属收**：只收主会话最近一次 `task create` / `task start` 之后的事件
  （子会话自己的边界更晚时用它自己的），并先用子会话创建时间预过滤；见 `review.md` 的 R1-1 / R1-3 fix。
- **`STEP_COMMAND` 子串匹配误命中**：既有问题，本任务 defer，理由见 `review.md` 的 R1-4。
