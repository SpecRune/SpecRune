# 设计：派生实例甘特条按事件时间展开

## 一、数据流

```
readTriggeredSteps → TriggeredStep { id, via, at }（已有）
  → shownSteps → ShownStep { ..., at }（新增透传）
  → followPatch → NodePatch { status, at, from }（新增）
  → DerivedRuns.apply → NodeRunState { startedAt: from, finishedAt: at }
  → runSpans → { from, to } 非零 → 甘特条有宽度
```

## 二、细节

- **`shownSteps`**：`fired` 从 `Map<id, via>` 改成 `Map<id, TriggeredStep>`，`pick` 时带 `at`。
- **`followPatch`**：按 `follow.steps` 顺序遍历；本步有 `at` 用它，没有就取**后面最近**有时间的步骤（再没有往前找），
  `from` 取前面最近的——都没有时整条不写（`apply` 回退 `now`）。
- **`DerivedRuns.apply`**：
  - `const atIso = nodePatch.at === undefined ? now : isoOf(nodePatch.at)`；
  - `const fromIso = nodePatch.from === undefined ? atIso : isoOf(nodePatch.from)`；
  - `statusFields(current, status, atIso)` → `finishedAt = atIso`；
  - `done/failed` 补 `startedAt`：有 `from` 用 `fromIso`，**没有 `from` 退回 `previous`**（上次 `updatedAt`）——
    保住「无 at 时行为不变」与 P0-2 的既有断言（R1-4）；
  - 合成流水：`start` 用 `fromIso`，结果事件用 `atIso`。
- **`runSpans`**：补段逻辑已用 `startedAt`/`finishedAt`；**`last` 的初始值改为「没有事件才用 `createdAt`」**
  （`createdAt` 是实例创建时刻，拿它当右端会把耗时算成墙钟时间，R1-1）。
- **`DerivedRuns.view()` 的 `createdAt`**：取实例里最早的 `startedAt`（没有才用实例创建时刻），
  让 `runSpans` 的左端是任务开始而不是「打开实例」。
- **`followPatch` 的时间兜底**：本步没有 `at` 时取**后面最近**有时间的步骤（没有则往前），
  `from` 取前面最近的——否则 `now` 会把右端拉到打开时刻（R1-1/R1-2）。

## 三、兼容与回滚

- 无 `at` 的路径（旧投影、`run/latest` 现场建实例）回退 `now`，行为不变。
- 普通实例走 `RunProgress.applyPatch`，不经过 `NodePatch.at`，不受影响。
- 回滚：去掉 `at`/`from` 字段，`apply` 回到 `now`。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | `TriggeredStep.at` → `ShownStep.at` → `NodePatch.at/from` → `apply` | 用已有数据，改动集中 |
| B | 甘特条对零宽段给最小宽度（CSS） | 治标：总时长仍 0 秒、时间轴仍是一个点 |
| C | 从会话事件里重算每步的 start/end | 事件只有「触发点」，没有执行区间，做不到更准 |

选 **A**。

## 四、决策摘要

- **选择**：方案 A（事件时间透传到 apply）。
- **原因**：`at` 已有、语义正确（触发时刻）、改动集中在四个文件；B 治标、C 不可行。
- **代价/权衡**：`at` 是事件时间不是精确执行区间——甘特条反映「步骤按时间的发生与间隔」，不是 CPU 耗时。
- **影响范围**：`workflowSteps.ts`、`deriveGraph.ts`、`runProgress.ts`、`derived.ts`、`specruneTask.ts`、测试。
- **重新评估条件**：DSH 提供真实执行区间后，改用区间。
