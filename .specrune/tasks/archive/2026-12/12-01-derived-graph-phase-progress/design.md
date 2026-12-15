# 设计：派生图按任务阶段补全已完成步骤

## 一、目标与边界

`shownSteps` 在触发集合为空时，从「只返回一个代表步骤」改为「按 phase 返回已完成的步骤集合」。改动全在 workflow-lite fork 的 host 层：

- `src/host/deriveGraph.ts`：`shownSteps` 的 phase 推断。
- `src/host/specruneTask.ts`：把 `readCurrentStep` 结果传给 `shownSteps`。
- 测试：三种 phase、显式触发回归、边完整性。

## 二、phase 推断规则

| phase | 触发集合为空时显示 |
|---|---|
| `plan` | 1.0–1.5（plan 阶段的全部步骤） |
| `execute` | 1.0 到当前步骤（`readCurrentStep`）；当前步骤缺失或不在表里 → 2.1（execute 第一个步骤） |
| `finish` | 全部 14 步 |

- 「当前步骤」用 `readCurrentStep`（最后一次 `--step`），与状态高亮同源。
- 边界：当前步骤是 2.x 时，显示 1.x 全部 + 2.x 到该步骤；是 1.x 时只显示到该步骤（不预绘 2.x）。

## 二点五、子代理聚合（并入本任务）

派生图跟随的是**主会话**，而 `specrune-implement`/`specrune-check`/`specrune-research` 是独立子会话（`origin: subagent`），它们的 `--step` 调用不在主会话事件里。

- `readTriggeredSteps` 改为：读主会话 `--step` + `sessionQuery.traceSession(sessionId)` 的 descendants（`parentSession` 链上指向当前会话的子会话）各自的 `--step`，取并集（去重、按 workflow.md 顺序）。
- 只聚合**当前会话的 descendants**；别的会话的任务不混入。
- 子会话可能很多（implement/check/fix 各一轮），按 `traceSession` 返回的 descendants 遍历；任何子会话读取失败跳过，不影响主会话。
- 图名/实例仍按主会话的任务认领；子会话不单独建图。

## 三、边生成

不变：步骤链、分支（2.2→2.3 fail、2.2→3.2 pass）、回环（2.3→2.1）、资源读写（1.1 写三份、2.1 读、2.2 写 review、2.3 读）——都只在两端节点存在时生成。finish 时全部步骤都在，边自然齐全。

## 四、签名与调用

```ts
shownSteps(
  steps: readonly WorkflowStep[],
  triggered: readonly string[],
  phase: TaskFact['phase'],
): WorkflowStep[]
```

- 有触发集合 → 现状（只画已触发）。
- 空 → 按上表推断；execute 固定补到 2.1（`readCurrentStep` 非空时触发集合必非空，不进入推断分支）。
- `specruneTask.ensure` 与 `graph/load` fallback 都不传当前步骤。

## 五、兼容与回滚

- 有 `--step` 的任务行为不变；只是无 `--step` 时图更完整。
- 回滚：revert `shownSteps` 与调用点。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 按 phase 推断已完成步骤（finish 全部、execute 到当前、plan 1.0–1.5） | 任务完成时流程完整；进行中不预绘未来；与「进行到哪画到哪」一致 |
| B | 永远显示全部 14 步 | 进行中会预绘未到步骤，违背用户先前要求 |
| C | 只显示当前步骤（现状） | 完成时只剩一个节点，流程与连线全丢——用户已反馈不接受 |
| D | 用任务目录里的 checkbox 进度推断 | 更精确，但 implement.md 的勾选状态不是稳定信号（子代理写、可能不勾），实现复杂 |

选 **A**：phase 是任务事实里的稳定字段，规则简单可测；finish 时完整、进行中不过度。

## 六、决策摘要

- **选择**：方案 A（phase 推断）。
- **原因**：完成态要完整流程图，进行中要按进度；phase 是唯一稳定信号。
- **代价/权衡**：execute 时依赖 `readCurrentStep`，没有 `--step` 时只能到 2.1（不精确，但不会预绘）。
- **影响范围**：deriveGraph.ts、specruneTask.ts、graph/load fallback、测试。
- **重新评估条件**：若任务目录能提供可靠的步骤进度（如 checkbox 或 task.json 的 step 字段），再改为精确推断。
