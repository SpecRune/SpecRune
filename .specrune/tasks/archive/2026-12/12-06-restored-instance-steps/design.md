# 设计：恢复实例按投影 steps 推状态

## 一、改动

| 文件 | 改动 |
|---|---|
| `projections.ts` | 旧格式返回 `{ ...parsed, steps: <原样>, stale: true }`；`DerivedProjection` 加 `stale?: true` |
| `specruneTask.ts` | `outdated = projection !== null && projection.stale === true`（原来看 `steps.length === 0`） |
| `rpc/run.ts` | 恢复：`followPatch({ steps: projection.steps }, task.fact, null, false)`——按 phase 推；`steps` 空的（真没有）就跳过 |

## 二、为什么保留 steps 而不是清空

- 旧 `steps` 有 `id`/`via`/`inferred`，**足以推状态**；缺的只是 `at`（甘特时间）。
- 清空 → 恢复实例全 pending（用户看到的「未开始」）；保留 + `stale` → 状态对、时间仍可重算。

## 三、`followPatch` 的 inferred 参数

- 恢复传 `inferred: false`：`current = phaseStep(ids, phase)`，之前的 `done`、当前的 `running`。
- 传 `true` 会把所有步骤标 `done`（对进行中任务错误）。
- `phase === 'finish'` 走 `followPatch` 的第一分支 → 全 `done`（已完成任务正确）。

## 四、兼容与回滚

- 新投影（`version: 2`）没有 `stale` → 行为不变。
- 回滚：`readProjection` 改回清空 + `outdated` 看 `steps.length`。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 保留 steps + `stale` 标记 | 状态正确、语义清晰 |
| B | 恢复时不看投影、直接按 phase 补全（忽略 steps） | 丢掉投影里「哪些步骤真的触发过」 |
| C | 恢复后跑一次 `ensureDerived` 重算 | 读会话（列表变慢，上一轮刚修掉） |

选 **A**。

## 五、决策摘要

- **选择**：方案 A。
- **原因**：旧 steps 够推状态；`stale` 让「要重算时间」与「有 steps 可用」彻底分开。
- **代价/权衡**：旧投影恢复的甘特条仍零宽（无 `at`，数据缺失）。
- **影响范围**：`projections.ts`、`specruneTask.ts`、`rpc/run.ts`、测试。
- **重新评估条件**：能从会话补出旧投影的 `at` 时再处理时间。
