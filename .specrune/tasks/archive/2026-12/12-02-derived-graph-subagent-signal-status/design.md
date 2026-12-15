# 设计：派生图子代理标记与实例状态修正

## 一、子代理信号

- 现状：标记依赖子会话的 `--step`，实际子代理不跑。
- 改为：`readTriggeredSteps` 之后，另查「当前会话的 descendants 是否有近期 tool/call」：
  - `traceSession(sessionId)` 拿 descendants；
  - 对每个子会话 `readSession`，找最近一条 `tool/call` 的 `time`；
  - 若最近活动在窗口内（2 分钟）且晚于本任务的 `task create` 边界 → 子代理活跃。
- 标记：`specruneTask.ensure` 把 `subagentActive` 传给 `deriveDocument`；**当前步骤不是主会话自己 `--step` 跑的**、且子代理活跃时，节点加 `active: true` → `description` 加「[子代理] 」、`data.via = 'subagent'`。
- **来源与活跃分开**：`via`（子代理跑过 / 派发记录补的）只写数据，不产生视觉标记；视觉上的「[子代理]」只表示「现在正在执行」。
- 子代理结束后（无近期活动）活跃标记消失（下一轮 ensure 重建图）；来源数据保留。

## 一点五、派发记录信号

- 主会话的 `specrune_implement` / `specrune_check` / `specrune_research` tool/call（`data.name`）是「派了哪个角色的子代理」的直接证据，按 `task create` 边界过滤后映射：
  - `specrune_implement` → `2.1`（实现）；**本任务第一次 `specrune_check` 之后**再派 → `2.3`（按审查结论修复）
  - `specrune_check` → `2.2`（审查）
  - `specrune_research` → `1.2`（调研）
- 这些步骤并入触发集合（`via: 'subagent'`），图上出现对应节点；即使子代理没跑 `--step` 也能显示。
- 与「子会话近期活动」互补：派发记录决定「画哪些步骤」，近期活动决定「当前步骤的 [子代理] 标记」。

## 一点六、命令信号与覆盖表

命令类信号（同样按 `task create` 边界过滤）：
- `specrune task create` → `1.0`（创建任务）
- `specrune task start` → `1.4`（激活任务）
- `specrune task finish` / `specrune task archive` → `3.4`（收尾）
- `git commit` → `3.3`（提交，近似：任何 commit 都算这一步）

**14 步信号覆盖表**（设计记录）：

| 步骤 | 信号来源 | 丢失风险 |
|---|---|---|
| 1.0 创建任务 | `task create` 命令 | 低（命令补） |
| 1.1 需求探索 | 仅 `--step 1.1` | 高（已知缺口） |
| 1.2 调研 | `specrune_research` 派发 + `--step` | 低（派发补） |
| 1.3 配置上下文 | 仅 `--step 1.3` | 高（已知缺口） |
| 1.4 激活任务 | `task start` 命令 | 低（命令补） |
| 1.5 完成标准 | 仅 `--step 1.5` | 高（已知缺口） |
| 2.1 实现 | `specrune_implement` 派发 + `--step` | 低（派发补） |
| 2.2 审查 | `specrune_check` 派发 + `--step` | 低（派发补） |
| 2.3 修复 | `specrune_check` 之后的 `specrune_implement` 派发 + `--step` | 低（派发补） |
| 2.4 回滚 | 仅 `--step 2.4` | 高（已知缺口） |
| 3.1 调试复盘 | 仅 `--step 3.1` | 高（已知缺口） |
| 3.2 更新规范 | 仅 `--step 3.2` | 高（已知缺口） |
| 3.3 提交 | `git commit` 命令 | 低（近似） |
| 3.4 收尾 | `task finish`/`archive` 命令 | 低（命令补） |

六步高风险的根治要 SpecRune 的 skill/agent 每步记录（如 `specrune step done N.N`），不在本任务范围，记录为后续。

## 一点七、只画有证据的步骤（用户反馈）

- 用户反馈：「明明本次任务没有触发调研，为什么有调研流程图」「历史子代理做了啥要显示」「打了勾但写还没开始」。
- 改 `shownSteps`：
  - 触发集合非空 → **只画触发集合**（`--step` + 命令 + 派发记录），不再补 1.0–1.5。
  - 触发集合空 → 只画 phase 的第一步（plan→1.1、execute→2.1、finish→3.4）。
- 标记：`via === 'subagent'` 的步骤始终带「[子代理] 」（历史来源可见）；`active` 只给当前步骤追加「执行中」。
- UI：运行实例页/画布的步骤状态文字按 `state.nodes[id].status` 显示（done→已完成、running→执行中、pending→未开始），与图标一致。

## 一点八、现场生成带会话（用户反馈）

- 用户重启后看到图只剩 2.1：`graph/load`/`run/latest` 在实例不存在时现场生成，用空触发集合 → 只画 phase 第一步；`ensure` 还没跑。
- 修复：`graph/load`/`run/latest` 加可选 `session`；有 session → `readTriggeredSteps` + `shownSteps`（与实例同源）；无 → 空集合回退。
- 客户端：`useWorkflow` 的 `graph/load` 传 `props.session`；`useCanvasDisplay`/`useDisplayStats` 的 `run/latest` 传当前会话。

## 二、实例状态修复

- 排查顺序：`ensure` 的 `found` 是否命中（`sameDir` 路径）、`derived.apply` 的图名是否一致、`tracked` 签名是否误跳过、`graph/list` 的 `view()` 是否读到最新 state、UI 是否缓存。
- 预期修复点：`advance` 的 patch 用完整步骤表（14 步）而 `state.nodes` 只有图里节点——确认 `apply` 只更新存在的节点、不丢；`tracked` 签名按「图名 + patch」而非只 patch；`graph/list` 返回前刷新。
- 测试：端到端（ensure → advance → graph/list 的 state 有 done/running）。

## 三、兼容与回滚

- 标记是展示层；实例状态修复不影响图结构。
- 回滚：revert 两处改动。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 子会话近期 tool/call → 当前步骤标 [子代理] | 不依赖 --step，能反映「子代理在干活」 |
| B | SpecRune 派发时写 delegate 记录，派生图读 | 更精确到「派发了哪个角色」，要改 SpecRune 端 |
| C | 子代理作为独立节点 | 图结构复杂化 |

选 **A**：不改 SpecRune 端，信号可得；精度是「当前步骤」，够用。

## 四、决策摘要

- **选择**：方案 A（子会话近期活动）。
- **原因**：子代理不跑 `--step`，但一定有 tool/call；窗口内活动是可靠近似。
- **代价/权衡**：窗口（2 分钟）是启发式；子代理长时间思考（无工具调用）时标记会闪断。
- **影响范围**：workflowSteps.ts、specruneTask.ts、deriveGraph.ts、rpc/graph.ts、测试。
- **重新评估条件**：需要精确角色/步骤时改方案 B（SpecRune 派发记录）。
