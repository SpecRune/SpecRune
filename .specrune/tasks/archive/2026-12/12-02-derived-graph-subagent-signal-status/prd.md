# 派生图子代理标记与实例状态修正

## Goal

子代理（implement/check/research）在图上可见——不依赖它们跑 `--step`；运行实例页的步骤状态正确反映任务进度（不再全部「还没开始」）。

## Confirmed Facts

- 任务 F 的子代理标记依赖 `readTriggeredSteps` 聚合子会话的 `--step`；但实际派发的 implement/check 子代理**不跑 `--step`**（直接读任务文件干活）。本任务主会话与子代理在 `task create` 之后都没有 `--step` 调用 → 触发集合空 → 无 `[子代理]` 标记。
- 子会话是 DSH 的 `origin: subagent` 会话，`parentSession` 指向主会话；`traceSession` 能拿到 descendants，子会话的 `tool/call`（bash/write 等）能证明「子代理在干活」。
- 运行实例页截图：实例「派生图完成态保护与子代理标记」显示 0/7、0 秒、步骤全部「还没开始」；而任务已 in_progress、图上已画 1.0–2.1。`advance` 的 `followPatch` 理论应把 1.x 标 done、2.1 running；需要排查 `ensure` 的 `found`、`derived.apply`、`tracked` 签名或 UI 缓存。

## Requirements

1. **子代理信号**：`readTriggeredSteps` 之外新增「子代理活跃」判定——子会话（当前会话的 descendants）在最近一轮有 `tool/call` 活动（或子会话 `running`），且主会话当前步骤已知/可推断。
2. **标记**：`via === 'subagent'` 的步骤（派发记录/子会话 `--step` 证明的）**始终**带「[子代理] 」标记——历史子代理做了什么要看得见；`active` 只用于给「当前步骤」追加「执行中」提示。主会话 `--step` 命中的步骤一律不标。
3. **实例状态**：排查并修复运行实例页步骤状态不推进——`ensure` 的 `found` 匹配、`derived.apply` 的图名、`tracked` 签名、`graph/list` 的 state 读取、UI 缓存；修复后实例页显示 1.x done、当前步骤 running。
4. **派发记录信号**：主会话的 `specrune_implement` / `specrune_check` / `specrune_research` tool/call 作为触发信号，按角色映射到步骤（implement→2.1、check→2.2、research→1.2），并入触发集合——派了审查子代理，图上就出现 2.2 审查节点（带 [子代理] 标记）。
5. **命令信号**：`specrune task create` → 1.0、`specrune task start` → 1.4、`specrune task finish`/`task archive` → 3.4、`git commit` → 3.3（近似，按 `task create` 边界过滤）。
6. **信号覆盖表**：14 步逐条列出信号来源与丢失风险，记录在 prd/design；明确 1.1/1.3/1.5/2.4/3.1/3.2 六步目前只依赖 `--step`（无稳定替代），属已知缺口。
7. **只显示有证据的步骤**：去掉 phase 补全（execute 不再补 1.0–1.5）——触发集合非空时只画触发集合；空时只画 phase 的第一步（1.1/2.1/3.4）。不再出现「没触发调研却画了调研」。
8. **状态文字与图标一致**：运行实例页/画布步骤的 done/running/pending 文字要与图标一致（勾=已完成、▷=执行中），不再出现「打了勾但写还没开始」。
9. **现场生成带会话**：`graph/load` 与 `run/latest` 的派生图现场生成接受可选 `session`，用 `readTriggeredSteps` + `shownSteps` 生成（与实例同源）；没有 session 时才回退空集合（只画 phase 第一步）。客户端调用点（`useWorkflow`/`useCanvasDisplay`/`useDisplayStats`）传当前会话。
10. 测试覆盖：子代理活跃/不活跃的标记、派发记录补步骤、命令信号、实例状态推进（端到端）、只画有证据步骤、状态文字、现场生成带 session。

## Acceptance Criteria

- [ ] 派子代理执行的步骤始终带「[子代理]」标记（历史来源可见，不依赖 `--step`）；执行中额外显示「（执行中）」，结束后标记保留。
- [ ] 运行实例页的步骤状态反映进度：已完成的 1.x 标 done、当前步骤 running，不再全部「还没开始」。
- [ ] 主会话自己执行的步骤不误标子代理。
- [ ] 派 `specrune_check` 审查子代理后，图上出现 2.2 审查节点；派 `specrune_implement` 后出现 2.1；派 `specrune_research` 后出现 1.2（按 `task create` 边界过滤）。
- [ ] 命令信号：`task create` 后 1.0 出现、`task start` 后 1.4、`task finish`/`archive` 后 3.4、`git commit` 后 3.3（近似）。
- [ ] 14 步信号覆盖表写入 prd/design，六步已知缺口明确记录。
- [ ] 只显示有证据的步骤：任务未触发调研时图上不出现 1.2；触发集合为空时只画该阶段第一步。
- [ ] 运行实例页/画布的状态文字与图标一致：done→已完成、running→执行中、pending→还没开始。
- [ ] 重启后打开任务 G 的图（实例未建/已建均可），显示 1.0/1.4/2.1/2.2，不是只有 2.1。
- [ ] 既有测试 + 新增测试通过（基线失败除外）。

## 交付物

- 子代理活跃判定与标记（workflowSteps.ts / specruneTask.ts / deriveGraph.ts）
- 实例状态修复（specruneTask.ts / derived.ts / rpc/graph.ts 按排查结果）
- 测试

## Out of Scope

- 子代理作为独立节点/独立图
- 修改 SpecRune 的 workflow.md
- 子代理会话的 UI 展示（只在主图标记）

## Open Questions

- 子代理活跃的判定窗口（最近一轮 tool/call / 会话 running）——design 选「子会话有 tool/call 且最近 2 分钟内、且晚于本任务 `task create` 边界」作为近似（Round 1 核查后从 10 分钟收紧，见 review.md）。
