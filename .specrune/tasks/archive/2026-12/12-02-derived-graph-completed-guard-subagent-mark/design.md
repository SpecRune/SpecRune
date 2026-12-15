# 设计：派生图完成态保护与子代理标记

## 一、完成态保护

- host：`rpc/follow.ts` 的 `follow/control` 在 `task.fact.status === 'completed'`（或 `phase === 'finish'`）时返回 `blocked`，消息「任务已完成/已归档，无需继续」；pause 同样拒绝。放在「图是不是派生图」之后、「找 session」之前。
- 数据：`WorkflowEntry` 加 `status?: string`；`followEntry` 填 `task.fact.status`（归档任务从 `task.json` 读到的就是 `completed`）。
- UI：**移除 `WorkflowRow` 的 follow 按钮**（行上不渲染暂停/继续，相关 props/样式清理）；`WorkflowList`/`HubWorkflows` 的 onFollow 不再使用。画布顶栏的暂停/继续保留。

## 二、子代理标记

- `readTriggeredSteps` 返回 `TriggeredStep[]`：`{ id: string; via: 'main' | 'subagent' }`。
  - 主会话命中的步骤标 `main`；子会话命中的标 `subagent`；同一步两处都有时 `main` 优先。
  - 去重逻辑按 id 合并。
- `deriveDocument`：`via === 'subagent'` 的步骤节点 `data.description` 前加「[子代理] 」，并写 `data.via: 'subagent'`（给以后徽标留数据）。
- `shownSteps` 的签名改为接收 `TriggeredStep[]`（或保持字符串数组 + 单独的 via map；实现选简单的一种，测试钉住）。

## 二点五、按会话状态启用按钮

- host：`SessionPort` 加 `running(session): Promise<boolean>`（`resolveAgent` → `agent.status === 'running'`，老宿主没有 status 时回 `false` 或按「未知」处理）；`graph/list` 的派生分支用 `derived.sessionOf(name)` 查会话状态，entry 加 `running?: boolean`。
- UI：画布顶栏（`Launch` 的 followMode）的暂停按钮 `disabled={!running}`、继续按钮 `disabled={running === true}`；禁用态用灰色。
- 完成态（`status === 'completed'`）优先：画布两个按钮都不渲染（`followMode` 为 false）。
- 没有实例会话（`sessionOf` 空）时：两个按钮都禁用（不知道状态，不误点）。

## 三、兼容与回滚

- 主会话步骤的图与之前一致（无标记）。
- 回滚：revert 两个仓库改动。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | description 前缀「[子代理]」+ `data.via` | 改动小、图上可见；不碰卡片渲染 |
| B | 节点徽标（改 StepCard 渲染） | 更醒目，但要改卡片组件与样式，范围扩大 |
| C | 子代理作为独立节点 | 图结构复杂化，偏离「步骤投影」 |

选 **A**：最小可见标记，数据留给以后升级徽标。

## 四、决策摘要

- **选择**：方案 A（description 前缀 + data.via）。
- **原因**：图结构不变，标记可见；不改卡片渲染。
- **代价/权衡**：标记是文本，不如图标醒目。
- **影响范围**：workflowSteps.ts、deriveGraph.ts、follow.ts、followTasks.ts、WorkflowRow.tsx、测试。
- **重新评估条件**：需要更醒目的视觉时再改徽标。
