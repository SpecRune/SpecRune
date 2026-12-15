# 设计：派生图增量投影与历史归档分组

## 一、投影缓存（事件溯源 projection + tracking record）

- **文件**：`dataDir/projections/<taskRef 归一>.json`（如 `12-03-derived-graph-incremental-projection.json`）。
- **结构**：`{ task, cursor: { seq, time }, steps: TriggeredStep[], document?, savedAt }`。
- **写**：`specruneTask.ensure` 在算完 `triggered`/`base`/`document` 后写（原子写）。
- **读**：`graph/load` 的派生分支优先读投影（`document` 有就用）——**不调 `readSession`**；没有才 phase 回退。
- **游标**：`cursor.seq` = 主会话最后事件 seq（`readSessionLog` 的 events 长度）；`cursor.time` = 最后事件时间。`ensure` 判断：投影存在且 `readSessionLog` 缓存命中（5 分钟内）→ 复用投影，不重算。
- **失效**：会话有新事件（`readSession` 的 events 长度 > cursor.seq）→ 重算并更新投影。

## 二、graph/load 秒开

- 派生分支：`projection = readProjection(task.taskRef)` → 有 `document` → 直接用（+ `applyLayout`）→ **0 次 `readSession`**。
- 无投影 → phase 回退（1 步）——首次打开（assemble 未跑）的兜底。

## 三、时间分组

- `WorkflowListView.group` 加 `'time'`。
- `arrangeList` 的分组键：`today`（今天）/ `yesterday`（昨天）/ `thisWeek`（本周）/ `older`（更早）——按 `updatedAt` 与本地时区判定。
- 工作流页与选择器共用 `WORKFLOW_SWITCHER_VIEW`/`WORKFLOW_VIEW` 的 `group` 选项。

## 四、兼容与回滚

- 投影是**只读缓存**（可删，自动重建）；不影响派生图内容只读。
- 回滚：删 `projections.ts` + 接线。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 投影缓存 + 游标 + graph/load 读投影 | 秒开、简单；依赖 ensure 先跑一次 |
| B | 监听 DSH `session/event` 增量更新投影 | 更实时，但 DSH 事件订阅接线复杂 |
| C | 每次 readSession 全量 | 现状 8 秒，不可接受 |

选 **A**。

## 五、决策摘要

- **选择**：方案 A（投影缓存）。
- **原因**：事件溯源标准做法，改动小；`graph/load` 零会话读。
- **代价/权衡**：首次（assemble 未跑）仍 phase 回退 1 步；投影过期由 ensure 重算。
- **影响范围**：`projections.ts`、`specruneTask.ts`、`rpc/graph.ts`、`workflowList.ts`、`WorkflowSwitcher`/`WorkflowList`、测试。
- **重新评估条件**：DSH 提供增量会话读取 API 后，游标可真正增量。
