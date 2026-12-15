# 设计：工作流中心派生实例状态与生命周期修复

## 一、tracked 契约（P0-1）

- `InstanceSummary` 加 `tracked?: boolean`；`DerivedRuns.view()` 设 `tracked: true`；磁盘实例 `summarize()` 设 `tracked: record.statePath !== undefined`。
- 客户端判据统一改：`runBucket`/`isActive`/`KindMark`/`RunHead`/`InfoTab`/`RunTopBar`/`RunView`/`RunDelete` 用 `tracked` 替代 `statePath === undefined`；`statePath` 只用于路径显示与「复制路径」。
- 派生实例保持 `editable: false`。

## 二、状态形状（P0-2）

- `DerivedRuns.apply()` 使用 `runState.statusFields()`（与 `RunProgress.applyPatch` 同源）：
  - running：`round` +1、`startedAt`；
  - done/failed：`round`、`startedAt`（若缺，用上一状态时间/apply 时刻）、`finishedAt`；
  - 追加合成 `RunLogEntry`（`start` → `done`/`failed`），时间区间用「上一状态时间 → apply 时刻」；无历史时用 apply 时刻。
- `takenEdges()` 的 `started()` 放宽：done/failed/waiting/skipped 都算开始过（有 `startedAt`/`finishedAt` 或 round）。
- `runSpans`/`runCursor` 对派生状态做 fallback（无 log 用 startedAt/finishedAt）。

## 三、步骤时序（P0-3 + P1-1）

- `TriggeredStep` 加 `at?: number`（事件时间）；`readCurrentStep` 返回 `{ id, at }`。
- `followPatch(follow, task, current: { id, at } | null, inferred, evidenceAt)`：
  - current 只在「没有更晚的 triggered 证据」时生效；否则 inferred=true（触发集合全 done）。
- `taskBoundary(events, taskRef)`：用任务身份（taskDir/taskRef）匹配边界；旧 create 不串新 start。

## 四、多路径统一（P1-2/P1-3/P1-6）

- 新增 `ensureDerived(deps, task, session, triggered, options)`：统一 document/state/session 生成；`specruneTask.ensure`/`graph/load`/`run/latest` 都调用。
- `run/latest`/`graph/load` 的 session 只作 viewer（读触发集合），不写 `DerivedInstance.session`；owner 只由 `specruneTask.ensure` 写。
- `GraphListRequest` 加 `session?: string`；`graph/list` 用 session 读触发集合算 nodeCount；`HubWorkflows`/`refreshCatalog` 传当前会话。

## 五、生命周期与缓存（P1-4/P1-5/P1-7）

- 每 workflow 一条 Promise 串行队列 + generation；`ensure` 返回 generation，旧 generation 不覆盖新 document。
- 任务切换/改名：`ensure` 设置新 followedBySession 前清理旧实例；`DerivedRuns.removeById`；`run/delete` 对派生实例允许内存删除。
- `useHubRun.stampOf` 加 `total`；`DerivedRuns.ensure` 在 document 节点集变化时更新 `state.updatedAt`。

## 六、P2 配套

- `graph/versionSave`/`graph/rename`/`run/bind`/`run/delete` 对派生图补 host 守卫；UI 隐藏版本/标签/改名/删除/移动/编辑。
- `run/history` 派生分支返回空历史。
- phase 占位（无真实证据）不标 done：`shownSteps` 返回 `hasEvidence` 或 `followPatch` 接收 `hasEvidence`。

## 七、兼容与回滚

- 只影响派生实例；普通实例路径不变。
- 回滚：revert 各文件；`tracked` 对旧 summary 缺省按 `statePath !== undefined` 兼容。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 在现有 `DerivedRuns` 上补齐契约（tracked/statusFields/log/ensureDerived/队列） | 改动集中、与普通实例语义对齐 |
| B | 派生实例改用磁盘 RunRecord（伪状态文件） | 违背「派生不落盘」契约 |
| C | 只修 UI 显示（不修状态形状） | 治标不治本，画布/甘特仍错 |

选 **A**。

## 八、决策摘要

- **选择**：方案 A（补契约）。
- **原因**：派生实例与普通实例共享 UI/状态契约，必须在数据层补齐而不是 UI 打补丁。
- **代价/权衡**：状态形状改动大，需多处测试同步。
- **影响范围**：derived/runState/runProgress/runSpans/runCursor/workflowSteps/specruneTask/graph/run/UI/测试。
- **重新评估条件**：上游 progress 命令落地后，步骤时序可简化。
