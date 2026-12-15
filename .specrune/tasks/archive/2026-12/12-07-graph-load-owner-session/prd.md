# graph/load 的 stale 重算要用投影的 owner 会话

## Goal

打开派生图时（哪怕是在一个没有该任务历史的会话里），stale 投影的重算要用**投影记录的 owner 会话**，把 `1.1` 等缺失步骤补回来。

## Confirmed Facts

- 用户截图（`修复全项目审查发现的问题`）：步骤有 `1.0/1.3/1.4/1.5/2.1/2.2/2.3/3.2`，**没有 1.1**，但有 prd/design/implement 三件套卡片。
- 该任务投影 `12-06-fix-review-findings.json`：`version: 2`（旧格式 → stale）、`session: session-46d3e422…`（owner）。
- 用 owner 会话跑 `readTriggeredSteps` 现在能返回 `1.1`（cd 前缀修复后）。
- 但 `graph/load` 的 stale 重算用的是**打开图的会话**（`session` 参数），不是 `projection.session`。
  打开图的人常是另一个会话（没有该任务历史）→ 重算得空 → 退回投影的旧 steps → 1.1 永远不出现。
- `restoreDerived` 已有 `projection.session ?? session` 的写法（对照）；`graph/load` 漏了。

## Requirements

1. `graph/load` 的 stale 重算：`const source = projection.session ?? session`，用它 `readTriggeredSteps`。
2. 测试：viewer 会话认不出、投影记录 owner 能认出 → 图里补回 1.1/2.1。

## Acceptance Criteria

- [ ] `graph/load` 在「打开会话空 + 投影有 owner」时用 owner 重算，步骤含 1.1。
- [ ] 打开会话能认出时行为不变。
- [ ] 都没有时退回投影 steps（不报错）。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `rpc/graph.ts` 的 stale 重算来源
- 测试

## Out of Scope

- 新格式（`version: 4`）投影不重算（可信）；本任务只影响 stale。
