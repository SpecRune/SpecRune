# 派生图增量投影与历史归档分组

## Goal

用「事件溯源投影 + 游标」让派生图打开**秒开**（不读会话）；历史派生图像 SpecRune 面板归档一样**按时间日期分组**排列。

## Confirmed Facts

- 现状：`graph/load` 已改为「实例 document / phase 回退」（不读会话），但**没有投影缓存**——重启后实例空、首次打开仍按 phase（1 步）。
- `ensure`（assemble 每轮）仍全量 `readSession`（5500 事件，8 秒）——**投影**应缓存下来，供 `graph/load` 直接读。
- 事件溯源标准做法（eventsourcing 8.3.0「Projections」文档）：projection（投影状态）+ **tracking record（游标，记录已处理位置）**，重启从游标续。
- 历史派生图 475 个，列表按 `updatedAt` 排序但无时间分组；SpecRune 面板（`specrune session log`）按时间线倒序、按日期分段。

## Requirements

1. **投影缓存**：`dataDir/projections/<taskRef 归一>.json` 存 `{ task, cursor: { seq, time }, steps: TriggeredStep[], document, savedAt }`——`ensure` 全量算完后写；`graph/load` 优先读投影（秒开，不读会话）。
2. **游标**：记录会话事件最后处理的 `seq`/时间；`ensure` 用 `readSessionLog` 的 5 分钟缓存 + 投影游标判断是否需要重算（会话无新事件时复用缓存）。
3. **历史分组**：`WorkflowListView` 的 `group` 加 `'time'`——按 `updatedAt` 分「今天 / 昨天 / 本周 / 更早」四组；工作流页与选择器都可用。
4. 测试：投影缓存读写、`graph/load` 读投影不读会话、时间分组。

## Acceptance Criteria

- [ ] 打开历史派生图**秒开**：有投影缓存时 `graph/load` 不调 `readSession`（可断言）。
- [ ] 投影缓存持久化（`dataDir/projections/`），重启后仍秒开。
- [ ] 历史派生图按时间分组：今天/昨天/本周/更早（`updatedAt` 判定）。
- [ ] 既有测试 + 新增测试通过（基线除外）。

## 交付物

- `projections.ts`（投影缓存读写）+ `workflowSteps`/`specruneTask` 接线
- `graph/load` 读投影
- `WorkflowListView` 的 `time` 分组
- 测试

## Out of Scope

- DSH 的 `readSession` 增量 API（外部限制：只能全量读，靠 5 分钟缓存 + 投影缓存规避）
- 上游 `specrune progress` 命令

## Open Questions

- 投影文件名：`taskRef` 的 slug（`12-03-xxx`）——design 定。
