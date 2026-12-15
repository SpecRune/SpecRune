# 派生图完成态保护与子代理标记

## Goal

已完成/归档任务的派生图不再显示「暂停/继续」（host 拒绝 + UI 隐藏）；子代理执行的步骤在图上带标记，用户能区分「主会话自己跑的」与「implement/check 子代理跑的」。

## Confirmed Facts

- `follow/control`（`rpc/follow.ts`）只检查「图是不是派生图」「有没有实例会话」，**不检查任务状态**——归档任务的 `status` 是 `completed`，仍会发「继续」消息。
- `WorkflowEntry`（`shared/types.ts`）没有任务状态字段；`followEntry` 只带 name/nodeCount/updatedAt/source/workspace。
- `WorkflowRow` 的暂停/继续按钮只看 `entry.source === 'specrune'`。
- 子代理聚合（任务 D）只把子会话的 `--step` 并进触发集合，**不记录来源**——图上无法区分主会话与子代理执行的步骤。

## Requirements

1. **host 拒绝**：`follow/control` 在 `task.fact.status === 'completed'`（或 `phase === 'finish'`）时返回 `blocked`，消息「任务已完成/已归档，无需继续」；暂停同样拒绝。
2. **移除工作流中心行上的暂停/继续**：`WorkflowRow` 不再渲染 follow 按钮（行上只保留名称/步数/时间/标签）；相关 props/样式一并清理。画布顶栏的暂停/继续保留。
3. **子代理标记**：`readTriggeredSteps` 返回 `{ id, via: 'main' | 'subagent' }[]`（主会话命中标 main，子会话命中标 subagent，同一步两处都有时 main 优先）；`deriveDocument` 对 `via === 'subagent'` 的步骤节点加标记——description 前缀「[子代理]」或 `data.via`（选实现简单且可见的一种）。
4. **画布按钮按会话状态启用**：`graph/list` 的派生 `WorkflowEntry` 带 `running`（实例所属会话的 agent 是否在跑），画布顶栏从 catalog 取；画布顶栏的暂停按钮只在 `running` 时可点、继续按钮只在空闲时可点，另一个禁用（灰色）；完成态两个都不显示；`SessionPort` 加 `running(session)` 查询。
5. 测试覆盖：完成态拒绝、UI 数据字段、子代理标记、主会话步骤无标记、running/idle 的按钮启用条件。

## Acceptance Criteria

- [ ] 工作流中心行上不再有暂停/继续按钮。
- [ ] 已完成/归档任务：画布上的暂停/继续不显示；`follow/control` 返回 `blocked`。
- [ ] 进行中任务的暂停/继续行为不变。
- [ ] 子代理执行的步骤节点带「子代理」标记；主会话执行的不带。
- [ ] 画布按钮：运行中会话暂停可点、继续禁用（灰）；空闲会话继续可点、暂停禁用；完成态都不显示。
- [ ] 既有测试 + 新增测试通过（基线失败除外）。

## 交付物

- `follow/control` 完成态拒绝 + `WorkflowEntry.status` + UI 隐藏（rpc/follow.ts、followTasks.ts、WorkflowRow.tsx）
- 子代理标记（workflowSteps.ts、deriveGraph.ts）
- 测试

## Out of Scope

- 子代理作为独立节点/独立图
- 修改 SpecRune 的 workflow.md
- 归档任务的实例清理策略（另开）

## Open Questions

- 「标记」的呈现：description 前缀（简单、图上有字）vs 节点徽标（要改卡片渲染）。design 选 description 前缀 + `data.via`，两者都留。
