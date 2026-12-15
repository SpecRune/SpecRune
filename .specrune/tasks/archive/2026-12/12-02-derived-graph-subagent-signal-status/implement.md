# 实施：派生图子代理标记与实例状态修正

> 定案见 design.md：方案 A（子会话近期 tool/call → 当前步骤标 [子代理]）；实例状态按排查结果修。

## 第 0 步：排查实例状态（先做）

- [x] 复现：任务 in_progress、图已画 1.0–2.1，运行实例页显示全部「还没开始」。
- [x] 检查 `ensure` 的 `found`（`sameDir`）、`derived.apply` 的图名、`tracked` 签名、`graph/list` 的 `view()`、UI 是否缓存。
- [x] 定位根因并记录到 implement.md 或 review.md。

### 排查结论

用真实会话日志（`session-adeeeea0…`，任务 F 的 `task create` → 当前）+ 真实任务目录跑
`readTriggeredSteps` → `shownSteps` → `followPatch` → `DerivedRuns.ensure/apply`：

- `found`（`sameDir`）能命中：`workspaceRegistry.list()` 的 path 与 `repoRootFor(session)` 都是
  `/Users/Dae/Downloads/codes/SpecRune`，扫描出的 `taskDir` 与服务的 `taskDir` 逐字相同。
- `derived.apply` 的图名与 `ensure` 相同（都用 `found.name`）。
- 真实数据下 `followPatch` 产出 `1.0–1.5 done + 2.1 running`，`apply` 成功 → **源码路径本身能推进**。
- `graph/list` 不用 `view()`（只用 `documentOf`）；运行实例页走 `run/list` → `derived.list()` →
  `view()`，读的是内存状态，没有缓存层。

**根因（两条叠加）**：

1. **`run/latest` 现场建的实例全 pending**：模板视图「上次执行」在实例不存在时 `derived.ensure`
   建实例，但不传 session、不 apply 任何状态 → `initialRunState` 全 `pending`（0/7、0 秒）。
2. **运行实例页只在挂载时拉一次 `run/list`**（`HubRuns` 的 `useEffect`），页面打开后不再刷新 →
   用户看到的是那一刻的快照；任务后来推进，页面仍显示「全部还没开始」。

**顺带确认的隐患**（一并修）：

- `tracked` 签名只存 patch：实例被回收重建后，旧签名会挡住新实例的首次写入（签名改为「图名 + patch」，
  新实例时清掉）。
- `apply` 无条件写 patch 里的节点：patch 比图宽时会把图外步骤写进 state（改为只更新图内节点）。
- `DerivedRuns.ensure` 更新 document 时不同步 `state.nodes`：图增长（新步骤出现）后新节点永远拿不到
  状态（现在 ensure 时补 `pending`、删图外节点）。

**修复**：`run/latest` 建实例后按 phase 应用 `followPatch`；`HubRuns` 每 5 秒刷新（页面可见时）；
`tracked` 签名与实例生命周期对齐；`apply` 只更新图内节点；`ensure` 同步 state 节点集合。

### 排查中发现的信号误判（同批修复）

真实日志里 `readTriggeredSteps` 把写文档的命令（`cat > prd.md <<'EOF'`、`python3 - <<PY`）里出现的
`specrune task create` / `specrune task finish` / `git commit` 当成真的执行过，导致 3.4 / 3.3 误报、
任务边界错位。命令类判断改为**命令段首**匹配（先剥 heredoc 与引号内容，再按 `&&`/`;`/`|`/换行切段）；
`--step` / `task create` / `task start` 的既有判断同样收紧。真实日志复验后误报消失。

## 第 1 步：子代理信号

- [x] `workflowSteps.ts` 新增 `subagentActive(query, sessionId, windowMs = 2min)`：`traceSession` descendants → 每个子会话 `readSession` → 最近 `tool/call` 的 `time` → 窗口内返回 true。
- [x] 失败/无 descendants → false；子会话读取失败跳过。

## 第 1.5 步：派发记录信号

- [x] `workflowSteps.ts`：扫主会话 `tool/call`（`data.name`）——`specrune_implement→2.1`、`specrune_check→2.2`、`specrune_research→1.2`；按 `task create` 边界过滤；并入 `TriggeredStep[]`（`via: 'subagent'`）。
- [x] 测试：派 check 后触发集合含 2.2；边界前的旧派发不并入。

## 第 1.6 步：命令信号

- [x] `workflowSteps.ts`：扫主会话命令类 tool/call（按 `task create` 边界过滤）——`specrune task create`→1.0、`specrune task start`→1.4、`specrune task finish`/`task archive`→3.4、`git commit`→3.3；并入触发集合。
- [x] 测试：各命令后对应步骤出现；边界前旧命令不并入。

## 第 1.7 步：只画有证据的步骤（用户反馈）

- [x] `shownSteps`：触发集合非空 → 只画触发集合（去掉 `completedSteps` 补全）；空 → 只画 phase 第一步。
- [x] 标记：`via === 'subagent'` 的步骤始终加「[子代理] 」（不再只在 active 时）；`active` 只给当前步骤追加「执行中」。
- [x] UI：步骤状态文字按 `state.nodes[id].status`（done/running/pending）显示，与图标一致；查 `HubRuns`/画布的渲染代码。
- [x] 测试：任务 F 场景只画 1.0/1.4/2.1/2.2；标记常驻；状态文字断言。

### 2.2 的根因（排查结论）

真实会话（任务 F 边界 @1796143137188）跑 `readTriggeredSteps` 返回
`1.0(main, signal), 1.4(main, signal), 2.1(subagent, signal), 2.2(subagent, signal)`——
**派发信号没有丢**，`shownSteps` 也没有过滤它。用户截图里「1.0–1.5 + 2.1、无 2.2」是
`shownSteps` 按阶段补全的结果：**触发集合被补全覆盖**，而 `run/latest` / `graph/load` 的现场生成
用**空触发集合**（`shownSteps(task.steps, [], phase)`）→ 补 1.0–2.1，永远没有 2.2。

修复：`shownSteps` 只画有证据的步骤（空触发只画 phase 第一步），`run/latest` / `graph/load` 的
现场生成走同一个函数；实例由 `ensure` 建（含 2.2）时图里就有 2.2。补「任务 F 场景」回归测试。

## 第 1.8 步：现场生成带会话

- [x] `rpc/graph.ts` 的 `graph/load` 派生分支：接受可选 `session`，有则 `readTriggeredSteps` + `shownSteps`，无则空集合。
- [x] `rpc/run.ts` 的 `run/latest` 派生分支：同上。
- [x] 客户端：`useWorkflow`（graph/load）传 `props.session`；`useCanvasDisplay`/`useDisplayStats`（run/latest）传 session。
- [x] 测试：带 session 的现场生成返回 1.0/1.4/2.1/2.2；无 session 回退 2.1。

## 第 2 步：标记

- [x] `specruneTask.ensure` 取 `subagentActive`；`deriveDocument` 接收 `subagentActive`。
- [x] 当前步骤（主会话 `--step` > 派发记录 > phase 推断）的节点：`via` 常驻「[子代理] 」、`active` 追加「（执行中）」；主会话 `--step` 命中的步骤一律不标。

## 第 3 步：实例状态修复

- [x] 按第 0 步根因修复（`tracked` 签名按「图名 + patch」、`apply` 只更新图内节点、`run/latest` 初始进度、`ensure` 同步 state 节点、`HubRuns` 刷新）。
- [x] 测试：端到端（ensure → advance → `run/list` 的 done/total、`run/load` 的 done/running、`graph/list` 的 nodeCount）。

## 第 4 步：测试

- [x] `subagentActive`：窗口内/外、无 descendants、读取失败。
- [x] 标记：子代理活跃 → 当前步骤带标记；不活跃 → 无；主会话步骤不误标。
- [x] 实例状态：ensure 后 `graph/list`/`run/load` 的 state 有 done/running。

## 第 5 步：验证

```bash
cd /Users/Dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- revert 两处改动；标记是展示层，状态修复可独立回退。
