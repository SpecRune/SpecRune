# Review ledger

## Findings

### R1-1 · major · src/client/ui/shell/Launch.tsx:78,110,122
Evidence: 顶栏暂停 / 继续的**渲染绑定**没有测试钉住，只有 `followControls.ts` 的纯函数测试。
- `tests/client/followControls.spec.ts` 只断言 `followModeOn` / `followButtonEnabled` 的返回值，不渲染 `Launch`。
- 变异验证：删掉 `Launch.tsx` 两个 `disabled={!followButtons.pause|resume}` 后，`tests/client/followControls.spec.ts`、`workflowRow.spec.ts`、`launchProps.spec.ts`、`launchBlocked.spec.ts` 共 4 文件 15 测试**全绿**（`/tmp/mut-c2.log`）。
- 同样，把 `const followMode = followModeOn(props.blocked, props.follow)` 改成忽略 `completed` 的等价判断，上述 4 文件仍全绿（`/tmp/mut-c3.log`）。
- 这直接对应 prd 验收「画布按钮：运行中会话暂停可点、继续禁用（灰）；空闲会话继续可点、暂停禁用；完成态都不显示」：绑定写错/删掉不会被测试发现。项目已有 `workflowRow.spec.ts` 的 SSR 先例，`Launch` 可同样用 `renderToStaticMarkup` 断言 `wl-follow-pause` / `wl-follow-resume` 的 `disabled` 属性（running true / false / undefined、completed true / false）。
- 另外 `src/client/ui/shell/workflowView/useLaunch.ts:229-230` 的 `running` / `completed` 映射（catalog entry → `FollowControl`）也没有测试；`launchProps.spec.ts` 只测整组透传，删掉映射同样不会有测试红。
- R1 open: 需要 fix pass 补 `Launch` 的渲染测试（或等价的接线测试），本轮不修代码（review 轮只写 ledger）。

### R1-2 · minor · tests/client/workflowRow.spec.ts:48-54
Evidence: 用例名写「名字、步数、标签、时间照旧」，实际只断言名称 `>跟随图<`、步数 `>ver.steps<`、跟随小标 `>hub.wfFollow<`，没有标签 / 时间断言。`WorkflowRow.tsx` 的 diff 未触及 `facts` / `tags` / `when` / `end`，所以不是行为缺陷，只是测试名与断言不一致、覆盖面弱于名字。
- R1 deferred: 非验收项，代码路径未变；建议后续补标签 / 时间断言或收窄用例名，不阻塞本轮。

### R1-3 · minor · .specrune/tasks/12-02-derived-graph-completed-guard-subagent-mark/prd.md:19 / src/host/rpc/graph.ts:104
Evidence: prd Requirement 4 写「`WorkflowEntry`/`graph/load` 带 `running`」，实现只在 `graph/list` 的派生分支带 `running`（`graph.ts:88-101`）；`graph/load` 的 `GraphLoadResponse` 没有该字段。design.md:19 与 implement.md:21 都明确写 `graph/list`，画布按钮也从 catalog（`graph/list` 的 entry）取 `running`，验收 5 的功能行为满足。差异属于任务文档与定案设计不一致，不是功能缺口。
- R1 deferred: 建议 fix pass 把 prd 的 `graph/load` 改为 `graph/list`（或确认 `graph/load` 也要带），不改代码；不阻塞本轮。

## Rounds

### Round 1 — 2026-12-02
Diff: `dsh-workflow-lite` 工作区 vs `HEAD`（`be3c3d5`，未提交）：22 个修改文件 + 3 个未跟踪文件（`src/client/ui/shell/followControls.ts`、`tests/client/followControls.spec.ts`、`tests/client/workflowRow.spec.ts`）。SpecRune 仓库无代码改动，只有本任务目录未跟踪。
Reviewer: specrune-check（guard-mark-check-1）
Candidate: red
Verdict: 未记录（由主会话确认）
New: R1-1, R1-2, R1-3
Verified: none

核查范围：
- `prd.md`、`design.md`、`implement.md`、`implement.jsonl`、`check.jsonl`，以及 `check.jsonl` 指定的 `.specrune/spec/guides/quality-guidelines.md`、`.specrune/spec/plugins/workflow-lite-bridge.md`。
- 全量 `git diff`（host、client、shared types、tests），重点 `rpc/follow.ts`、`followTasks.ts`、`rpc/graph.ts`、`triggers/sessions.ts`、`workflowSteps.ts`、`deriveGraph.ts`、`WorkflowRow.tsx`、`WorkflowList.tsx`、`HubWorkflows.tsx`、`Launch.tsx`、`useLaunch.ts`、`followControls.ts`。

命令结果：
- `pnpm --config.verify-deps-before-run=false test` 连续两次：均 `Test Files 2 failed | 144 passed (146)`、`Tests 3 failed | 2017 passed (2020)`。失败恰为基线 `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条（`/tmp/wl-test-2.log`）；新增与修改测试全绿。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1079 files in 273ms. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- `git status --porcelain core/`（SpecRune 仓库）：空。
- `git status --porcelain`（workflow-lite）：与初始一致；变异目标 6 个文件恢复后 `sha256sum -c` 全部 OK，无残留改动。

变异验证（至少 4 处，实际 7 处）：
| 变异 | 目标 | 结果 |
|---|---|---|
| 去掉完成态拒绝（`status === 'completed' \|\| phase === 'finish'`） | `src/host/rpc/follow.ts` | `graphDerived.spec.ts` 2 条红（完成态、phase finish） |
| 恢复行上的暂停按钮 | `src/client/ui/hub/workflows/WorkflowRow.tsx` | `workflowRow.spec.ts` 1 条红 |
| `followButtonEnabled` 恒返回 `{pause:true,resume:true}` | `src/client/ui/shell/followControls.ts` | `followControls.spec.ts` 3 条红 |
| 删除 `Launch` 的 `disabled={!followButtons.*}` 绑定 | `src/client/ui/shell/Launch.tsx` | 4 文件 15 测试全绿 → R1-1 |
| `Launch` 忽略 `follow.completed` 强制显示按钮 | `src/client/ui/shell/Launch.tsx` | 4 文件 15 测试全绿 → R1-1 |
| 去掉「[子代理] 」description 前缀 | `src/host/deriveGraph.ts` | `deriveGraph.spec.ts` 1 条红 |
| 子代理覆盖主会话的 `via`（main 优先失效） | `src/host/workflowSteps.ts` | `workflowSteps.spec.ts` 1 条红 |

验收逐条：
1. 工作流中心行上不再有暂停 / 继续按钮 — **PASS**：`WorkflowRow` 删除按钮、`onFollow`、`Icon` 与相关 CSS；`WorkflowList` / `HubWorkflows` 清理；i18n 删除 `hub.followNoSession`；SSR 测试断言行上没有按钮、名称/步数/跟随小标仍在。
2. 已完成 / 归档任务：画布暂停 / 继续不显示；`follow/control` 返回 `blocked` — **host PASS**：完成态与 `phase === 'finish'` 都返回 `blocked`（「任务已完成/已归档，无需继续」），pause/resume 都拒绝，且测试断言 `stops` / `sends` 为空（不落动作）。**UI 隐藏逻辑 PASS**（`followModeOn` + `useLaunch` 的 `completed`），但 UI 渲染绑定无测试（R1-1）。
3. 画布按钮：运行中暂停可点、继续禁用；空闲继续可点、暂停禁用 — **纯函数 PASS**（`followButtonEnabled(true/false)`）；**Launch 绑定代码 PASS**，但无渲染测试（R1-1）。
4. 无实例会话：两个都禁用 — **PASS（逻辑）**：`running: undefined` → `followButtonEnabled` 两者 false；`graph/list` 在 `sessionOf` 为空或 `sessions.running` 抛错时不带 `running`，测试覆盖；Launch 绑定无渲染测试（R1-1）。
5. 子代理执行的步骤带「[子代理]」+ `data.via`；主会话无标记；同一步 main 优先 — **PASS**：`readTriggeredSteps` 返回 `{id, via}`、主会话先收集、子会话只补缺；`shownSteps` 传播 `via`；`deriveDocument` 加前缀与 `data.via`；对应测试与变异均通过。
6. 进行中任务行为不变 — **PASS**：原有 `follow/control` pause/resume 测试仍绿；全量测试除基线外无新增失败。
7. 既有测试 + 新增测试通过（基线失败除外）— **PASS**：两次运行均为基线 3 条失败、2017 通过。

未验证项：
- 真实 DSH 宿主中 `agent.status` 的实际取值与生命周期：单测只覆盖 `running` / `idle` / 缺省（缺省按空闲），未在真实会话里点按钮。
- `graph/load` 不带 `running`（R1-3）：UI 从 `graph/list` 的 catalog 取，功能验收满足；未在 catalog 过期 / 未加载的时序下做人工验证。
- 未做浏览器 / 画布人工点击验证（本轮只有宿主单测、纯函数测试与 SSR 测试）。
- 归档任务的真实 `task.json` 与 `follow.index()` 集成只在单测夹具验证。

Candidate: red

## Fix pass — Round 1（2026-12-02）

### R1-1（major）· 已修复

- 新增 `tests/client/launchFollow.spec.ts`（5 条）：用 `react-dom/server` 的 `renderToStaticMarkup` 渲染真实的 `Launch`（`blocked: 'launch.followOnly'` + `follow`），断言渲染绑定：
  - running：暂停按钮的开标签没有 `disabled`、继续按钮有；
  - idle：继续按钮没有 `disabled`、暂停按钮有；
  - `running: undefined`（无实例会话）：两个按钮都有 `disabled`；
  - `completed: true`：不渲染 `wl-follow-controls` / `wl-follow-pause` / `wl-follow-resume`，执行按钮 `wl-run-start` 仍在（只读提示）。
- 同文件补 `useLaunch` 的 catalog → `FollowControl` 映射测试（SSR 探针组件跑一次 `useLaunch`）：`running: true / false / undefined` 与 `status: 'completed'` 都映射到 `follow.running` / `follow.completed`，覆盖 review 里提到的映射未测。
- 变异验证（每次恢复后 `sha256sum -c` OK）：

| 变异 | 目标 | 结果 |
|---|---|---|
| 删掉两处 `disabled={!followButtons.pause\|resume}` | `src/client/ui/shell/Launch.tsx` | `launchFollow.spec.ts` **3 条红**（运行中 / 空闲 / 无会话） |
| `Launch` 忽略 `follow.completed`（改回只看 `blocked`） | `src/client/ui/shell/Launch.tsx` | `launchFollow.spec.ts` **1 条红**（完成态） |
| 删掉 `running: followEntry?.running` 映射 | `src/client/ui/shell/workflowView/useLaunch.ts` | `launchFollow.spec.ts` **1 条红**（映射） |

- `Launch.tsx` 变异前后 sha256 `24138602ee8cdbff4b79b495b1dd27b8b34391faf69a0f2abdd3a99d3bff1d78`；`useLaunch.ts` 变异前后 sha256 `c762f568792f4bd3251b940b24e634a0d6bf59dcf0e3add7638d9edc8d96fab8`；恢复后均 OK。

### R1-2（minor）· 已修复

- `tests/client/workflowRow.spec.ts`：用例名收窄为「名字、步数、跟随小标照旧」；另加「按修改时间排时行尾写时间（when）」断言 `>刚刚<`。紧凑行不渲染标签文字（标签只在标准行高的第二行），所以标签断言不适合放在 SSR 行测试里。

### R1-3（minor）· 已修复

- `prd.md` Requirement 4 改为「`graph/list` 的派生 `WorkflowEntry` 带 `running`，画布顶栏从 catalog 取」；验收条目未改，design.md / implement.md 原本就是 `graph/list`。

### 命令结果（fix pass）

- `pnpm --config.verify-deps-before-run=false test`：`Test Files 2 failed | 145 passed (147)`、`Tests 3 failed | 2023 passed (2026)`；失败仍是基线 `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条，无新增失败。新增 26 条测试全绿（基线 2000 条 → 2026 条）。
- 聚焦 5 个相关文件（`launchFollow` / `workflowRow` / `followControls` / `launchProps` / `launchBlocked`）：`Tests 21 passed (21)`。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1080 files in 277ms. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- 未 commit / push；SpecRune 仓库只有本任务目录（未跟踪）与 `prd.md` 的文字对齐。

### Round 2 — 2026-12-02

Diff: `dsh-workflow-lite` 工作区 vs `HEAD`（`be3c3d5`，未提交）：22 个修改文件 + 4 个未跟踪文件（`followControls.ts`、`followControls.spec.ts`、`workflowRow.spec.ts`、`launchFollow.spec.ts`）。SpecRune 仓库无代码改动（`git status --porcelain core/` 为空），只有本任务目录未跟踪。
Reviewer: specrune-check（guard-mark-check-2）
Candidate: green
New: R2-1（nit，deferred）
Verified: R1-1、R1-2、R1-3
Notes: 本轮未改任何代码 / 规格 / 任务工件（只写本 ledger）；变异均临时施加并恢复，恢复后 6 个文件的 sha256 与变异前一致，`git status --porcelain` / `git diff --stat` 与初始完全一致。

核查范围：
- 任务工件：`prd.md`、`design.md`、`implement.md`、`implement.jsonl`、`check.jsonl`、`review.md`（R1 findings 与 fix record）。
- `check.jsonl` 指定 `.specrune/spec/guides/quality-guidelines.md`；`implement.jsonl` 指定 `.specrune/spec/plugins/workflow-lite-bridge.md`。
- 全量 `git diff HEAD`（22 文件）与 4 个未跟踪文件；重点 `Launch.tsx`、`useLaunch.ts`、`followControls.ts`、`WorkflowRow.tsx`、`WorkflowList.tsx`、`HubWorkflows.tsx`、`rpc/follow.ts`、`followTasks.ts`、`rpc/graph.ts`、`triggers/sessions.ts`、`workflowSteps.ts`、`deriveGraph.ts`、`shared/types.ts`、`launchFollow.spec.ts`、`workflowRow.spec.ts`、`followControls.spec.ts`、host 测试 diff。

命令结果（本轮）：
- `pnpm --config.verify-deps-before-run=false test` 连续两次：两次均 `Test Files 2 failed | 145 passed (147)`、`Tests 3 failed | 2023 passed (2026)`；失败恰为基线 `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条（`/tmp/wl-check2-test-run2.log`），无新增失败。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1080 files in 399ms. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- `git diff --check`：无输出（exit 0）。
- `git status --porcelain core/`（SpecRune 仓库）：空（exit 0）。
- 聚焦 5 文件（`launchFollow` / `workflowRow` / `followControls` / `launchProps` / `launchBlocked`）：`Tests 21 passed (21)`（exit 0）。
- 聚焦 6 文件（另加 `graphDerived` / `workflowSteps` / `deriveGraph`）：`Tests 117 passed (117)`（exit 0）。

R1-1（major）复核 — **verified**：
- `tests/client/launchFollow.spec.ts` 用 `renderToStaticMarkup(createElement(Launch, …))` 渲染真实 `Launch`（`blocked: 'launch.followOnly'` + `follow`），4 条渲染用例覆盖 running / idle / running undefined / completed：断言 `wl-follow-pause` / `wl-follow-resume` 开标签上的 `disabled`；completed 断言 `wl-follow-controls` 与两个按钮都不出现、`wl-run-start` 仍在。
- 同文件用 SSR 探针组件跑真实 `useLaunch`，断言 catalog 条目 `running: true / false / undefined` → `follow.running`，`status: 'completed'` → `follow.completed`。
- 独立变异（每次改完立即恢复，sha256 复核）：

| 变异 | 目标 | 结果 |
|---|---|---|
| 删掉两处 `disabled={!followButtons.pause\|resume}` | `src/client/ui/shell/Launch.tsx` | `launchFollow.spec.ts` 3 条红（运行中 / 空闲 / 无会话） |
| `Launch` 忽略 `follow.completed`（改回只看 `blocked`） | `src/client/ui/shell/Launch.tsx` | 1 条红（完成态） |
| 删掉 `running: followEntry?.running` 映射 | `src/client/ui/shell/workflowView/useLaunch.ts` | 1 条红（映射） |
| 删掉 `completed: followEntry?.status === 'completed'` 映射（追加） | `src/client/ui/shell/workflowView/useLaunch.ts` | 1 条红（映射） |

恢复后 `Launch.tsx` sha256 `24138602ee8cdbff4b79b495b1dd27b8b34391faf69a0f2abdd3a99d3bff1d78`、`useLaunch.ts` sha256 `c762f568792f4bd3251b940b24e634a0d6bf59dcf0e3add7638d9edc8d96fab8`，与 fix record 及变异前一致；`git status` / `git diff --stat` 无变化。R1-1 关闭（verified）。

R1-2（minor）复核 — **verified**：
- `tests/client/workflowRow.spec.ts` 用例名已收窄为「名字、步数、跟随小标照旧」，断言恰为名称 `>跟随图<`、步数 `>ver.steps<`、跟随小标 `>hub.wfFollow<`；新增「按修改时间排时行尾写时间（when）」断言 `>刚刚<`。
- 默认行高是 compact（`src/client/app/listDensity.ts` 的 `DEFAULT = 'compact'`），`HubRow` 在 compact 下不渲染 `meta`（标签 / 事实），标签文字确实不在 SSR 行里；fix record 的取舍说明成立。
- 变异：`WorkflowRow` 的 `end` 不再取 `when` → 该用例 1 条红；恢复后 sha256 一致。

R1-3（minor）复核 — **verified**：
- `prd.md` Requirement 4 已写「`graph/list` 的派生 `WorkflowEntry` 带 `running`，画布顶栏从 catalog 取」；`design.md` / `implement.md` 原本一致；实现 `src/host/rpc/graph.ts:69-101` 只在 `graph/list` 的派生分支带 `running`，`graph/load` 不带，与定案一致。
- 验收 6 个 checkbox 与 R1 记录的功能条目一一对应，未见 `graph/load` 表述；任务目录无版本历史，无法做文本 diff，但当前文字与实现一致。

逐条验收（7 条，按 R1 的拆分）：
1. 工作流中心行上不再有暂停 / 继续按钮 — **PASS**：`WorkflowRow` 删除按钮、`onFollow`、`Icon` 与 `wfRow.module.css` 的 `.followRow / .followActions / .followButton`；`WorkflowList` / `HubWorkflows` 清理；SSR 用例断言行上无按钮、名称 / 步数 / 跟随小标仍在；变异 E 红。
2. 已完成 / 归档任务：画布暂停 / 继续不显示；`follow/control` 返回 `blocked` — **PASS**：`src/host/rpc/follow.ts:45-48` 在找 session 之前对 `status === 'completed' || phase === 'finish'` 返回 `blocked` +「任务已完成/已归档，无需继续」，pause / resume 都拒绝且不落 `stop` / `send`；`followEntry` 带 `status`，`useLaunch` 映射 `completed`，`followModeOn` 完成态不显示；变异 D 红（2 条）、变异 B 红。
3. 画布按钮：运行中暂停可点、继续禁用；空闲继续可点、暂停禁用 — **PASS**：`followButtonEnabled` + `Launch` 的 `disabled` 绑定有 SSR 渲染测试；变异 A 红（3 条）。
4. 无实例会话：两个都禁用 — **PASS**：`graph/list` 在 `sessionOf` 空 / `sessions.running` 抛错时不带 `running`，`followButtonEnabled(undefined)` 两者 false，`Launch` 渲染测试断言两个 `disabled`。
5. 子代理步骤带「[子代理]」+ `data.via`；主会话无标记；同一步 main 优先 — **PASS**：`readTriggeredSteps` 返回 `{ id, via }`（主会话先收集、子会话只补缺），`shownSteps` 传播 via，`deriveDocument` 加前缀与 `data.via`；`readNodeData` 不读 `via`，types 里「落盘时丢弃」的注释属实；变异 F 红、变异 G 红。
6. 进行中任务行为不变 — **PASS**：原 `follow/control` pause / resume 测试仍绿；全量除基线外无新增失败。
7. 既有测试 + 新增测试通过（基线失败除外）— **PASS**：两次全量均为基线 3 条失败、2023 通过；新增 / 修改测试全绿。

新 finding：
### R2-1 · nit · src/client/ui/shell/followControls.ts:4
Evidence: 模块注释仍写「测试直接调（项目没有 React 渲染测试）」，但本任务已有 `tests/client/workflowRow.spec.ts` 与 `tests/client/launchFollow.spec.ts` 两个 SSR 渲染测试，括号里的说明已过时；不影响行为。
- R2 deferred: 纯注释措辞，非验收项；建议后续顺手删掉括号（本轮只写 ledger，不改代码）。

未验证项：
- 真实 DSH 宿主中 `agent.status` 的实际取值与生命周期（`idle` / `running` / 其他）只由单测假对象覆盖；未在真实会话里点过暂停 / 继续。
- 任务在画布打开期间完成时，客户端 catalog 不会主动轮询 `graph/list`（`useWorkflow` 只在挂载 / 显式动作时 `refreshCatalog`；`useFreshRun` 轮询的是 `run/list`），顶栏按钮可能要等下一次 catalog 刷新才消失；host 会返回 `blocked`，不会真的继续。该时序未在真实宿主 / 浏览器验证，不构成本轮 finding。
- 未做浏览器 / 画布人工点击验证：按钮禁用样式（灰色）、「[子代理]」在 StepCard 上的实际呈现、完成态只读提示的视觉效果均未人工确认。
- 归档任务的真实 `task.json` 与 `follow.index()` 集成只在单测夹具验证；基线 3 条失败沿用 `implement.md` 的记录，未在 clean HEAD 上复跑。
- `graph/load` 不带 `running`（R1-3 定案）；catalog 过期 / 未加载时顶栏按钮的时序未人工验证。

Candidate: green

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-02）。R1-1 verified（Launch SSR 渲染测试 + 变异全红）；R1-2/R1-3 verified；R2-1 nit deferred；无新 blocker/major。真机验证（行按钮消失、画布按钮状态、子代理标记）待宿主重启。
