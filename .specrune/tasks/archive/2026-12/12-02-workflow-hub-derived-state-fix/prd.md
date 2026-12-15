# 工作流中心派生实例状态与生命周期修复

## Goal

修复工作流中心/运行实例页对派生实例的整套契约：进度统计、状态形状、步骤时序、多路径一致性与实例生命周期，让派生实例在 UI 上与普通实例一样可靠（进度、画布、甘特、时间轴、步数、会话归属）。

## Confirmed Facts（调研报告 P0/P1）

- **P0-1**：`DerivedRuns.view()` 的 summary 没有 `statePath`，客户端用 `statePath === undefined` 判「不记状态」→ 派生实例永远落「不记进度」组（但旁边又显示 5/11，自相矛盾）；不能过滤、不显示进度、RunDelete 不显示删状态选项。
- **P0-2**：`DerivedRuns.apply()` 的 done 节点只有 `finishedAt`，缺 `round`/`startedAt`，也没有 `state.log` → 画布已走边为空（全虚线）、甘特条零长度、时间轴永远空、`runCursor` 最后一步错误。
- **P0-3**：`followPatch` 以主会话最后 `--step` 为最高优先级；子代理完成 2.2 后主会话最后仍是 2.1 → 2.1 running、2.2 pending。`run/latest` 的 inferred 只覆盖现场新建实例。
- **P1-1**：`taskBoundary` 在「旧 create + 新 start」时选旧 create → `readCurrentStep`/`readTriggeredSteps` 带入旧任务步骤。
- **P1-2**：`graph/load` 不建实例、`run/list` 只读、`run/latest` 唯一现场建实例——多路径不一致（工作流页步数 1 vs 图 4 步）。
- **P1-3**：`run/latest` 先到先占 session（viewer 会话），覆盖真实任务会话。
- **P1-4**：`ensure` 异步无串行化，旧 document 可能覆盖新 document。
- **P1-5**：任务切换/改名遗留旧实例，派生实例无法删除。
- **P1-6**：`graph/list` 没有 session，步数必然退化 1 步。
- **P1-7**：`useHubRun` 缓存签名漏 `total`，新增步骤不刷新详情。
- **P2**：版本/标签/改名/删除/移动/编辑未在派生图隐藏；`run/history` 无派生分支；无证据时 phase 占位被标 done；`createdAt`/同步 stat 等。

## Requirements

1. **tracked 契约**：`InstanceSummary` 加 `tracked?: boolean`（或 `derived?: true`）；`DerivedRuns.view()` 标 `tracked: true`；客户端所有「是否记状态」判据改用 `tracked`，`statePath` 只用于路径显示。
2. **状态形状**：`DerivedRuns.apply()` 复用 `statusFields()`，补 `round`/`startedAt`/`finishedAt`；追加合成 `RunLogEntry`（start/done/failed/skipped），或让 `runSpans`/`runCursor` 对「无流水但节点有时间」完整 fallback；`takenEdges()` 把 done/failed/waiting/skipped 视为「开始过」。
3. **步骤时序**：`TriggeredStep`/`readCurrentStep` 带事件时间；`followPatch` 用「最新证据时间」决定 current——旧 `--step` 不能压过后续子代理证据；子代理结束后其步骤计入 done。
4. **taskBoundary 按任务身份**：传入 `taskRef`/`taskDir`，选择属于当前任务的最近边界；「旧 create + 新 start」不串任务。
5. **多路径统一**：抽唯一 `ensureDerived()`（`specruneTask`/`graph/load`/`run/latest` 都走）；`graph/list` 带 session；`run/latest` 不写 owner session（区分 viewer 与 owner）。
6. **生命周期**：每 workflow 串行队列/generation；任务切换/改名清理旧实例；派生实例可删除（内存）。
7. **缓存**：`useHubRun.stampOf` 加 `total`；document 增长时更新 `updatedAt`/revision。
8. **P2 配套**：派生图隐藏版本保存/标签/改名/删除/移动/编辑；`run/history` 派生分支；phase 占位不标 done。

## Acceptance Criteria

- [ ] 运行实例页：2.2 审查完成显示「完成」（绿色）、2.1 不再标「执行中」；进度 5/11 与分组一致（不再「不记进度」）。
- [ ] 画布：已走边非空（实线）；甘特条非零长度；时间轴有事件；最后一步正确。
- [ ] 工作流页步数与图一致（无实例时也不退化 1 步）。
- [ ] 跨会话打开不抢占任务会话；暂停/继续停对会话。
- [ ] 任务切换/改名后旧实例清理；派生实例可删除。
- [ ] 新增步骤后详情列表刷新（stamp 含 total）。
- [ ] 全量测试 + 新增测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `derived.ts`/`runState.ts`/`runProgress.ts`/`runSpans.ts`/`runCursor.ts`：tracked + 状态形状 + 流水
- `workflowSteps.ts`/`specruneTask.ts`：证据时间 + taskBoundary + inferred
- `rpc/graph.ts`/`rpc/run.ts`：ensureDerived + graph/list session + owner session
- `useHubRun.ts`/HubRuns/HubWorkflows：缓存与 UI 判据
- 测试（派生实例状态、多路径、跨会话、清理）

## Out of Scope

- 上游 `specrune progress` 命令（另议）
- 普通实例（非派生）行为变更

## Open Questions

- 合成流水的时间区间：用「上一状态时间 → 当前状态时间」，无历史时用 apply 时刻（design 定）。
