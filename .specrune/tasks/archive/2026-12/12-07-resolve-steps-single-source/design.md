# 设计：resolveSteps 单一入口

## 一、接口

```ts
export interface ResolveStepsInput {
  defs: readonly WorkflowStep[]        // 任务定义（workflow.md）
  phase: TaskFact['phase']
  projection: { steps?: readonly StepSeed[]; document?: WorkflowDocument } | null
  fresh: readonly TriggeredStep[]      // 本次重算（可能为空）
  taskDir: string                      // 产物证据
}

export function resolveSteps(input: ResolveStepsInput): WorkflowStep[]
```

内部固定顺序：
1. `union(projection.steps, fresh)`（fresh 优先，**永不替换**）；
2. `shownSteps(defs, union, phase)`；
3. `withArtifactEvidence(defs, {taskDir}, ...)`（按 defs 排序）。

四个调用点（看图加载 / 实例恢复 / 跟随缓存 / 派发计划）只负责：
取 projection、取 fresh、调 `resolveSteps`。

## 二、signalsRev

```ts
export const SIGNALS_REV = 1   // 识别逻辑变更时 +1
```
投影写入 `signals: SIGNALS_REV`；`readProjection` 里
`stale = version !== PROJECTION_VERSION || parsed.signals !== SIGNALS_REV`。

## 三、快照测试

`tests/host/derivedSnapshots.spec.ts`：从 `~/.dsh/workflow-lite/projections` 读 53 个，
对每个跑 `resolveSteps`，断言 `steps.map(id)` 等于快照（存在 `tests/fixtures/derived-steps.json`）。
缺目录时 skip（CI 无用户数据）。

## 四、完整性自检

`assertGraphShape(document, defs)`：
- 步骤在定义中的索引单调递增；
- 非单步图无孤立节点（无入边且无出边）。
违例返回 `warn` 列表（不抛错）。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 单一函数 + 并集 + signalsRev | 结构上消灭「漏改一处」 |
| B | 只加测试，不改结构 | 下一处新增入口仍会漏 |
| C | 把步骤固化进投影 | 违背「派生图不落盘」契约 |

选 **A**。

## 决策摘要

- **选择**：A。
- **原因**：六次 bug 都源于「同一逻辑多处实现 + 二元合并 + 隐式顺序」。
- **代价**：一次较大重构，需完整回归。
- **影响范围**：`deriveGraph.ts`、`rpc/{graph,run,plan}.ts`、`specruneTask.ts`、测试。
- **重新评估条件**：新增任何「读派生图」入口时。
