# Review ledger

## Findings

（尚未开始——本任务为**方案定稿、待实施**状态，没有实施代码可评审）

### R1-1 · blocker · src/host/specruneTask.ts:96-103
Evidence: 「当前步骤」只在 `taskRef|phase|stale` 变化时重读：SpecRune 侧 `plugins/dsh/specrune_task.js:169-176` 用这个签名去重，`plugins/dsh/plugin.js:660-663` 每轮 assemble 调 `notify`；消费侧 `currentStep()` 又按 `taskRef|phase` 缓存（`src/host/specruneTask.ts:96-103`），`followPatch` 只在 `onTaskChange → ensure → advance` 链上被调用（`src/host/specruneTask.ts:178-185`）。而 SpecRune 的 `phase` 只由 task.json 的 `planning/in_progress/completed` 决定（`plugins/dsh/specrune_task.js:20-24`），1.1–1.5 都在 `plan`、2.1–2.4 都在 `execute`，步骤推进不改变 phase。结果：画布高亮停在任务首次出现（或 phase 切换）时读到的那一步，之后的步骤推进不更新；测试只覆盖 phase 变化（`tests/host/specruneTask.spec.ts:219-229`），没有同 phase 内步骤推进的用例。违反 `prd.md:3` 的一句话目标与 `prd.md:79` 的验收「当前步骤精确高亮」。
- R1 open: 需要设计变更（每轮/定时重读 step，或 SpecRune 在 step 变化时通知），不是本地小修。
- **R1 fix（Round 2，未 verified）**：SpecRune 端 `notify` 去掉签名去重（有订阅者时每轮 assemble 都推最新事实）；消费端删掉 `steps` 缓存，每次通知都 `readCurrentStep`，`advance` 仍按 patch 签名去重（重复通知幂等）。测试：`tests/host/specruneTask.spec.ts` 的「同 phase 内步骤推进也跟上（R1-1）」与「任务出现…每轮都重读会话事件」；SpecRune 侧「每轮都通知」。
- R2 status: verified — SpecRune 端 `notify` 已无签名去重（`plugins/dsh/specrune_task.js:180-192`），`plugins/dsh/plugin.js:660-663` 每轮 assemble 都推；消费侧每次 `advance` 都 `readCurrentStep`（`src/host/specruneTask.ts:103-116`），只按 patch 签名幂等。测试 `tests/host/specruneTask.spec.ts:211-228`（同 phase 内 1.1→2.1，`apply` 2 次、节点 1.1 done / 2.1 running）与 `plugins/dsh/test/specrune-task.test.mjs:201-237`（每轮都通知）通过。变异验证：消费端缓存 step → 前者红（2 failed）；SpecRune 端恢复签名去重 → 后者红（2 failed）。端到端（真实 `createSpecruneTaskService` + 真实 `registerSpecruneFollow`，两轮 notify）节点 1.1 running → 2.1 running。
- R3 status: verified — `plugins/dsh/specrune_task.js:180-192` 无签名去重，`plugins/dsh/plugin.js:660-663` 每轮 assemble 推送；消费侧 `src/host/specruneTask.ts:125-138` 每次 advance 都 `readCurrentStep`。测试 `tests/host/specruneTask.spec.ts:218-235`（同 phase 1.1→2.1，apply 2 次）与 `plugins/dsh/test/specrune-task.test.mjs:201-237`（每轮都通知）通过；本轮 specruneTask.ts 的 sameDir/forget 改动未触及 advance 路径。

### R1-2 · major · src/host/workflowSteps.ts:90-110
Evidence: `readCurrentStep` 从整个会话日志从后往前找最后一条 `specrune context --mode phase --step N.N`，不区分任务；`src/host/specruneTask.ts:96-103` 的缓存键 `taskRef|phase` 只保证换任务时重读，读到的仍是同一会话里上一个任务留下的 `--step`。所有任务共用同一份 `workflow.md`，旧 step 一定在新任务的步骤表里，`followPatch` 会把它当当前步高亮（`src/host/specruneTask.ts:75-82`）；`follow/control` 的「继续」也用同一个函数（`src/host/rpc/follow.ts:45`），会引用旧任务的步骤。测试没有「同一会话先后两个任务」的用例。违反 `prd.md:3`「换任务画布跟着换」与 `prd.md:79`「当前步骤精确高亮」。
- R1 open: 设计未定义 step 的任务归属；需要按任务变更时间/事件范围过滤，或改由 SpecRune 侧提供 step。
- **R1 fix（Round 2，未 verified）**：`readCurrentStep(query, sessionId, { taskRef })` 以本任务最近一次 `specrune task start <名>` 为边界，从后往前扫；先遇到边界、边界之后没有 step 时返回 `null`（宁可不标）。测试：`tests/host/workflowSteps.spec.ts` 的「以本任务的 task start 为边界」；`follow/control` 也传 taskRef。
- R2 status: reopened（major）— 主路径已修：`src/host/workflowSteps.ts:109-132` 以本任务 `task start` 为边界，测试 `tests/host/workflowSteps.spec.ts:117-148`，去掉边界的变异使该测试红。但 `src/host/rpc/follow.ts:47` 调 `readCurrentStep(deps.sessionQuery?.(), session)` 时**没有传 `{ taskRef: task.fact.taskRef }`**，与 fix 记录「follow/control 也传 taskRef」不符。构造场景（会话里旧任务 `--step 2.3` → 本任务 `task start` → 之后无 step）实际发出「继续。当前任务 .specrune/tasks/12-01-new，进行到步骤 2.3（旧步骤标题）。（来自工作流画布）」，引用了旧任务的步骤——正是 R1-2 evidence 点名的 `src/host/rpc/follow.ts:45` 路径。修法：传 `{ taskRef: task.fact.taskRef }`，并在 `tests/host/graphDerived.spec.ts` 的 follow/control 用例补「边界前有旧 step」场景。
- **R1 fix（Round 3，未 verified）**：`src/host/rpc/follow.ts` 的 `readCurrentStep` 补传 `{ taskRef: task.fact.taskRef }`；新增 `tests/host/graphDerived.spec.ts` 用例「继续消息不带旧任务的步骤：本任务 task start 后没有新 step（R1-2 reopened）」（旧任务 2.3 → `task start 12-01-demo` → 无新 step，消息不含 2.3）。
- R3 status: reopened（major）— 指定场景通过：`src/host/rpc/follow.ts:59-61` 已传 `{ taskRef: task.fact.taskRef }`；真实 `dispatchFollow` 构造「旧任务 `--step 2.3` → `specrune task start 12-01-new` → 无新 step」，继续消息为「继续。当前任务 .specrune/tasks/12-01-new。（来自工作流画布）」，不带 2.3；去掉 `{ taskRef }` 的变异使 `tests/host/graphDerived.spec.ts:334-359` 1 failed。但 `src/host/workflowSteps.ts:79-84` 的 `isTaskStart` 只认 `taskRef` 原串或其目录 basename；文档允许的裸名 `specrune task start specrune-workflow-bridge`（`.specrune/workflow.md:250` 的 suffix match；Go `FindTaskByName` 用 `-<name>` 后缀匹配）匹配不到目录 `12-01-specrune-workflow-bridge` → 边界漏判，旧任务 2.3 仍被当成本任务步骤。独立临时用例（真实 `dispatchFollow`）实际发出「…进行到步骤 2.3（旧步骤标题）…」；画布 `advance` 用同一函数（`src/host/specruneTask.ts:127-129`），同样会标错。建议把任意 `specrune task start` 当边界（或把 task.json 的 id/name 交给消费者），并补裸名用例。

- **R1 fix（Round 4，未 verified）**：`isTaskStart` 改为**任意 `specrune task start` 即边界**，不再按任务名匹配——同一会话内任务切换只能通过 `task start`（工作流 1.4），最近一次就是当前任务；名字匹配在裸名（`specrune-workflow-bridge` 对目录 `12-01-specrune-workflow-bridge`）与 `task rename`（目录名变、`title` 不变）场景不可靠。`readCurrentStep` 去掉 `taskRef` 选项（`src/host/workflowSteps.ts`）。测试：`tests/host/workflowSteps.spec.ts` 的「裸名 task start 也算边界：`specrune-workflow-bridge` 对目录 `12-01-specrune-workflow-bridge`（R1-2 reopened）」与更新后的「以最近一次 task start 为边界」；变异（只认带日期前缀的 `task start`）使裸名用例红，恢复后 `shasum -a 256` 一致。


### R1-3 · major · src/host/specruneTask.ts:148-155
Evidence: 跟随任务时用 `runs.prepare({ session: { id: sessionId }, track: true, ... })` 建派生实例；`src/host/runs/runSetup.ts:184` 把它写成 `index.current[session]`。于是工具的 `resume`（`src/host/tool/tool.ts:363-371` → `src/host/runs/runSetup.ts:371-381`）与 `state`（`src/host/tool/tool.ts:373-386` → `src/host/runs/runProgress.ts:119-128`）在不给 instance 时都命中派生实例：模型可以 `workflow_lite resume` 拿到派生图计划并照它执行（`prd.md:67` 的「派生图不可执行」被工具路径绕过），`state` 也会改派生图状态；同时用户在该会话自己的当前实例被顶掉。现有测试只覆盖 `run/start` 拒绝（`tests/host/graphDerived.spec.ts:210-226`），没有覆盖 resume/state 对派生实例的行为。
- R1 open: 让派生实例不占用 `index.current[session]`（prepare 增加不设 current 的选项），或在 tool 的 resume/state 拒绝派生实例；画布改按显式实例 id 读状态。
- **R1 fix（Round 2，未 verified）**：派生实例改为进程内 `DerivedRuns`（`src/host/runs/derived.ts`），**不写** `instances.json`、不占 `index.current[session]`；工具 `resume` / `state` 不给 instance 时走空 index → `not_found`。测试：`tests/host/graphDerived.spec.ts` 的「工具路径不会落到派生实例：index.current 不被占用（R1-3）」；`view.summary.current === false`。
- R2 status: verified — 派生实例改为进程内 `DerivedRuns`（`src/host/runs/derived.ts:51-91`），不写 `instances.json`、不占 `index.current[session]`；`run/load` 先查内存（`src/host/rpc/run.ts:104-106`），`run/save` / `run/delete` 拒绝（`:127-129,165-167`）。测试 `tests/host/graphDerived.spec.ts:409-424`（`runs.currentOf` undefined、工具 `state` / `resume` 回 `not_found`）与 `:387`（`summary.current === false`）通过；`run/bind` 走磁盘 `index.instances`，派生 id 不命中（`src/host/runs/runSetup.ts:313-320`），占不到 `index.current`。
- R3 status: verified — 派生实例仍只在 `DerivedRuns`（`src/host/runs/derived.ts:51-91`）；`registerSpecruneFollow` 只调 `derived.ensure/apply`，不调 `runs.prepare`；`run/list` 合并派生实例（`src/host/rpc/run.ts:89-99`），`run/load` 先查内存（`:101-106`），`run/save`/`run/delete` 拒绝（`:123-129,162-167`）。`tests/host/graphDerived.spec.ts:409-424`（currentOf undefined、state/resume not_found）通过。

### R1-4 · major · src/host/specruneTask.ts:148-155
Evidence: 每次跟随任务都调 `runs.prepare`，而 `src/host/runs/runSetup.ts:133-145,158` 会把 `deriveDocument(...)` 的内容写进 `<dataDir>/runs/<id>/graph.json`（`src/host/runs/store.ts:46-47`），并在任务仓库里写 `.workflow-lite/.gitignore` 与 `.workflow-lite/runs/<id>/state.yaml`。这与 `prd.md:27` 硬原则 3 / `req:plugins/dsh-plugin-conventions#derived-not-persisted` 的「派生图不落盘、不存副本」及新桥规范 `.specrune/spec/plugins/workflow-lite-bridge.md:7-8` 的「不落盘任何副本」冲突；实例按任务累积，任务删除后快照仍在（孤儿）。验收只把范围写成 `workflows/` 下无文件（`prd.md:80`），而 `tests/host/graphDerived.spec.ts:360-393` 的集成测试也没有断言没有副本。
- R1 open: 若实例快照被视为 workflow-lite 自己的运行记录，需要在 prd/规范里写明这条例外并补测试；否则改为读时现场生成。
- **R1 fix（Round 2，未 verified）**：派生实例只在内存：不写 `runs/<id>/graph.json`、不写 `state.yaml`、不创建 `.workflow-lite/.gitignore`、不进 `instances.json`；实例 id 由图名确定性推导，重启后由会话事件与任务阶段重建。测试：`tests/host/graphDerived.spec.ts` 的「ensure/apply 不写图副本、状态文件与 .gitignore」断言 `runs/`、`instances.json`、`.workflow-lite` 都不存在；「实例 id 由图名确定性推导」。图副本与 .gitignore 已确认零落盘，无需例外声明。
- R2 status: verified — `DerivedRuns` 只有只读 IO（`statSync` 查资源存在性），无写盘调用；实例 id 由图名 sha256 前 8 位确定性推导（`src/host/runs/derived.ts:46-48`）。测试 `tests/host/graphDerived.spec.ts:379-407` 断言 `runs/`、`instances.json`、`.workflow-lite` 都不存在，`:426-437` 断言重启后同 id；变异「ensure 写 `.workflow-lite/runs/<id>/state.yaml`」使 `:379` 红。备注：`workflows/<图名>.json` 无直接断言，但派生图路径不调 `repository.save`，`graph/save` 拒绝有测试（`:164-172`）。
- R3 status: verified — `src/host/runs/derived.ts` 无写盘调用（只有 `statSync` 查资源存在性）；`tests/host/graphDerived.spec.ts:379-407` 断言 `runs/`、`instances.json`、`.workflow-lite` 都不存在；实例 id 由图名 sha256 前 8 位确定性推导（`src/host/runs/derived.ts:46-48`），`:426-437` 断言重启同 id。

### R1-5 · major · src/client/ui/shell/workflowView/useLaunch.ts:56-69
Evidence: 四道防线里 ②（UI 禁用）只有实现没有测试：`followOnly` / `launch.followOnly` 在 `tests/` 里零命中（按钮禁用由 `src/client/ui/shell/Launch.tsx:73` 的 `runDisabled` 消费）；④（触发器拒绝）的测试直接构造 `Launcher` 并传 `isFollow`（`tests/host/graphDerived.spec.ts:228-303`），没有覆盖 `TriggerService` 把 `deps.isFollow` 传给 `Launcher`（`src/host/triggers/service.ts:209`）以及 `src/index.ts:141` 的接线；删掉这两处接线测试仍全绿。`prd.md:82` 明确要求「UI 灰掉」「触发器不投递」。
- R1 open: 补 useLaunch 纯函数/组件测试与 TriggerService 级测试（给 isFollow 后 fire 一次断言 SKIP_FOLLOW）。
- **R1 fix（Round 2，未 verified）**：② 抽成纯函数 `launchBlockedReason`（`useLaunch.ts`），新增 `tests/client/launchBlocked.spec.ts` 覆盖派生图分支与优先级；④ 在 `tests/host/triggers.spec.ts` 加 `TriggerService` 级用例（`service(..., { isFollow })` → `deliver` → `skipped` + `SKIP_FOLLOW`）。`src/index.ts` 的 apply 级接线依赖真实宿主服务（repository/database/tools/connection），没有可跑的装配测试；`isFollow` 的构造（`createFollowPort`）与 `TriggerService` 的消费两端都有测试，apply 里一行传参由 tsc 保证形状。
- R2 status: verified — ② 抽成纯函数 `launchBlockedReason`（`src/client/ui/shell/workflowView/useLaunch.ts:22-39`），`tests/client/launchBlocked.spec.ts` 3 用例覆盖派生图分支与优先级；删掉 `if (input.followOnly)` 分支的变异使 2 个用例红。④ `TriggerService` 级用例 `tests/host/triggers.spec.ts:1303-1317`（`service(..., { isFollow })` → `deliver` → `skipped` + `SKIP_FOLLOW`）；变异「`service.ts` 不把 `deps.isFollow` 交给 Launcher」使该用例红。备注：`src/index.ts:148` 的 apply 级接线与 `Launch.tsx` 的渲染消费点仍无测试（项目无装配/渲染测试）——后者已经让 R1-8 的漏传没被发现（见 R1-8）。
- R3 status: verified — `launchBlockedReason` 纯函数 + `tests/client/launchBlocked.spec.ts:21-35`（3 用例，含优先级）；TriggerService 级用例 `tests/host/triggers.spec.ts:1303-1317`（isFollow → skipped + SKIP_FOLLOW）；`src/index.ts:148` 的 isFollow 接线存在；全量测试通过。渲染层与 apply 级接线仍无测试（项目无渲染测试），同类残留见 R3-2。

### R1-6 · major · src/host/rpc/follow.ts:30-56
Evidence: 暂停/继续使用请求里的 `session`；客户端传的是 `props.scope.session`（`src/client/ui/hub/workflows/HubWorkflows.tsx:226`），即当前打开的 shell 会话，而不是派生实例所属的会话。工作流中心是全局的，用户从会话 B 打开它时，派生图可能属于会话 A；此时暂停会 cancel B、继续会往 B 发消息。实例记录里已有 `session`（`src/shared/runState.ts:708`），但 RPC 没有用它。实现自己的注释（`src/host/rpc/follow.ts:4-5`）写「两个动作都落在这张图所属的会话上」，`design.md:343-350` 把暂停/继续定义在派生图上。测试只用 `session-a`，没有覆盖会话不匹配。
- R1 open: 由 host 从实例记录解析所属会话（或校验客户端传的 session 与实例一致），并补不匹配用例。
- **R1 fix（Round 2，未 verified）**：`follow/control` 先取 `derived.sessionOf(workflow)`（派生实例第一次跟随的会话），请求里的 session 只作没有实例时的回退。测试：`tests/host/graphDerived.spec.ts` 的「暂停 / 继续落在实例记录的会话上，而不是请求里的会话（R1-6）」。
- R2 status: verified — `follow/control` 先取 `deps.derived.sessionOf(workflow)`，请求里的 session 只作回退（`src/host/rpc/follow.ts:38`）；测试 `tests/host/graphDerived.spec.ts:439-457`（请求 session-b、实际 stop / send 到 session-a）；把 `?? requested` 去掉的变异使该用例红。
- R3 status: verified — `src/host/rpc/follow.ts:47` 先取 `deps.derived.sessionOf(workflow)`，请求里的 session 只作回退；`tests/host/graphDerived.spec.ts:488-505`（请求 session-b、实际 stop/send 到 session-a）通过；本轮把 session 改成可选后该用例仍通过，变异 `requested ?? sessionOf` 使 `:496` 红。

### R1-7 · minor · src/client/app/useWorkflow.ts:188-214
Evidence: 派生图打开后画布没有只读态（客户端没有按 `source`/`readOnly` 分支）；用户改动会触发 `graph/save`，被 host 以 `blocked` 拒绝，界面表现为保存失败而不是禁止编辑。`design.md:246` 的表格写「可编辑 ❌ 只读」。
- R1 open: 在 `graph/load` 回执或 catalog 里带只读标记，画布据此禁用编辑（执行防线不受影响）。
- **R1 fix（Round 2，未 verified）**：`graph/load` 的派生图回执带 `source: 'specrune'`；`EditorState.readOnly` + `canEdit()`，`useWorkflow` 的 `edit` / `undo` / `redo` / `save` 在只读时直接返回。测试：`tests/client/editor.spec.ts` 的「派生图只读（R1-7）」。画布上没有额外的「只读」横幅（顶栏已禁用执行、编辑动作静默忽略），这一条留作真机观感验证。
- R2 status: verified — `graph/load` 派生图回执带 `source: 'specrune'`（`src/host/rpc/graph.ts:94-101`），`EditorState.readOnly` + `canEdit`（`src/client/model/editor.ts:84-118`），`useWorkflow` 的 `edit` / `undo` / `redo` / `save` 只读早退（`src/client/app/useWorkflow.ts:193-194,282-303`），`loaded` 用 `loaded.source === 'specrune'` 置位（`:455-458`）。测试 `tests/client/editor.spec.ts:608-645` 2 用例。备注：无只读横幅（fix 记录已声明，留真机观感）；运行实例页的图编辑走 `run/save`，host 拒（UI 报错，非本 finding 范围）。
- R3 status: verified — `graph/load` 派生回执带 `source: 'specrune'`（`src/host/rpc/graph.ts:83-111`）；`EditorState.readOnly` + `canEdit`（`src/client/model/editor.ts:85,116`）；`useWorkflow` 的 edit/undo/redo/save 只读早退（`src/client/app/useWorkflow.ts:194,283,292,299`），`loaded` 用 `source === 'specrune'` 置位（`:458`）；`tests/client/editor.spec.ts:609-645` 2 用例通过。

### R1-8 · minor · src/client/ui/hub/workflows/WorkflowRow.tsx:101-133
Evidence: 暂停/继续按钮只加在「工作流中心」的行上，画布编辑器（`src/client/ui/shell/workflowView/*`）没有派生图的控制入口；`prd.md:68` 需求 11 与 `design.md:345` 写的是「画布上，只在派生图出现」。功能可用，但位置与需求不一致。
- R1 open: 确认「画布」是否包含工作流中心；若只指编辑器，需要把按钮移到画布。
- **R1 fix（Round 2，未 verified）**：画布顶栏 `Launch` 在 `blocked === 'launch.followOnly'` 时把执行按钮换成「暂停 / 继续」（`useLaunch` 返回 `follow` 回调，`WorkflowView` 传进 `TopBar`）；工作流中心行上的按钮保留。渲染层没有测试（项目没有 React 渲染测试），回调逻辑与 `launchBlockedReason` 有测试。
- R2 status: reopened（major）— fix 记录称「画布顶栏 Launch 在 `blocked === 'launch.followOnly'` 时把执行按钮换成暂停/继续」，实际接线断在最后一跳：`useLaunch` 计算并返回 `follow`（`src/client/ui/shell/workflowView/useLaunch.ts:218-229`）、`WorkflowView` 传进 TopBar 的 `launch` 对象（`src/client/ui/shell/WorkflowView.tsx:712-716`）、`TopBar` 的 props 类型含 `'follow'`（`src/client/ui/shell/TopBar.tsx:58`），但 `TopBar` 内的 `<Launch … />`（`src/client/ui/shell/TopBar.tsx:288-301`）**没有传 `follow={props.launch.follow}`** → `Launch.tsx:77` 的 `followMode` 永远 false，画布上永远不显示暂停/继续（`grep -rn "wl-follow" src/` 只有 `Launch.tsx` 的定义，无测试使用）。需求 11「画布上，只在派生图出现」在画布侧仍未实现，只有工作流中心行上的按钮可用。修法：补一行 `follow={props.launch.follow}`；`LaunchProps.follow` 是可选字段，漏传 tsc 不报——建议同时补一个渲染层或静态断言（`wl-follow-controls` 锚点）。
- **R1 fix（Round 3，未 verified）**：`TopBar` 的 `<Launch>` 改成整组透传 `launchControlProps(props.launch)`（新文件 `src/client/ui/shell/launchProps.ts`），不再逐字段抄写；新增 `tests/client/launchProps.spec.ts`（3 条：follow 与其余字段透传、返回新对象、派生图 follow 不被丢）。删掉 `follow` 字段或改回逐字段传递都会让测试红。
- R3 status: verified（功能）/ R3-2 minor（测试强度）— `src/client/ui/shell/TopBar.tsx:289-295` 整组透传 `{...launchControlProps(props.launch)}`；`launchProps.ts:30-32` 原样展开；`Launch.tsx:77` 的 followMode 消费；`WorkflowView.tsx:712-716` 传 follow。变异：`launchProps.ts` 解构掉 follow → `tests/client/launchProps.spec.ts` 3 failed；恢复后 shasum 一致。但把 TopBar 改回逐字段（漏 follow）→ 该测试仍 3 passed（本轮实测），fix 记录「改回逐字段会红」只对 helper 成立，调用点未钉住；记为 R3-2。

### R1-9 · minor · src/index.ts:123
Evidence: `createFollowPort(ctx, () => process.cwd())`；SpecRune 插件注释明确「apply 时的 process.cwd() 是宿主目录，不是会话目录」（`plugins/dsh/plugin.js:646`）。`workspaceRegistry` 不在时，派生图会去扫宿主目录而不是当前会话工作区，与 `implement.md:73`「registry 不可用 → 只列当前工作区」不符；现有测试用显式 root 调 `listFollowTasks`，没覆盖生产 fallback。
- R1 open: 用当前会话的 cwd（可从 assemble/会话服务取）作为 fallback，或把 fallback 降级写成「不列」。
- **R1 fix（Round 2，未 verified）**：`createFollowPort(ctx)` 不再默认 `process.cwd()`；`workspaceRegistry` 不在且没给 `fallbackCwd` 时**不列**。测试：`tests/host/followTasks.spec.ts` 的「registry 缺席且没给 fallback 时不列（R1-9）」。
- R2 status: verified — `createFollowPort(ctx, { reserved })` 不再默认 `process.cwd()`（`src/index.ts:125-128`），`workspacePaths` 在 registry 缺席且无 fallback 时返回空（`src/host/followTasks.ts:171-187`），测试 `tests/host/followTasks.spec.ts:105-110`。备注：`implement.md:73` 仍写「registry 不可用 → 只列当前工作区」，与实现（不列）不一致，见 R2-1。
- R3 status: verified — `createFollowPort(ctx, { reserved })` 不再默认 `process.cwd()`（`src/index.ts:125-128`）；`workspacePaths` 无 registry 且无 fallback 返回空（`src/host/followTasks.ts:171-187`）；`tests/host/followTasks.spec.ts:105-110` 通过。备注：`src/host/followTasks.ts:7,170` 的注释仍写旧行为，见 R3-1。

### R1-10 · minor · implement.md:67
Evidence: implement.md 没有偏差声明，且第 67 行仍写 `deriveDocument({ task, steps, step })`，实际签名是 `{ task, steps }`（`src/host/deriveGraph.ts:139-142`）；新增的 `follow/control` RPC（`src/host/rpc/follow.ts`、`src/shared/wire/follow.ts`）与通配订阅 `'*'`（`plugins/dsh/specrune_task.js:163-168`）都不在 `design.md:170` 的接口（只写 `onTaskChange(sessionId, cb)`）与 implement.md 里。三处偏差本身合理（图静态/状态动态、暂停继续需要 host 动作、画布不知道会话 id），通配订阅也已写进新桥规范并有测试，但计划/任务记录没有同步。
- R1 open: 在 implement.md 补偏差说明或改 design 的接口契约。
- **R1 fix（Round 2，未 verified）**：`implement.md` 第 67 行改成 `deriveDocument({ task, steps })`，文末新增「实施偏差与 Round 2 修复记录」（9 条：无 step 参数、分组落点、follow/control、通配订阅、内存实例、每轮通知、任务边界、额外保护、测试夹具）；`design.md` 的「source 标记」措辞同步（见 R1-16）。
- R2 status: verified — `implement.md:67` 已改 `deriveDocument({ task, steps })`，文末 9 条偏差记录（`implement.md:148-170`）覆盖 follow/control、通配订阅、内存实例、每轮通知、任务边界等；`design.md:247` 的 `source` 与 `:359-361` 的消息来源口径已同步。design 的触发模型仍陈旧（`:97`、`:224`、`:326`），单独记 R2-1。
- R3 status: verified — `implement.md:67` 已改 `deriveDocument({ task, steps })`；文末偏差 1-11（`:148-174`）覆盖 follow/control、通配订阅、内存实例、每轮通知、任务边界、registry 缺席；`design.md:97,224,326` 与桥规范 `:92-94,106` 已同步。`design.md:170-172,179,439`、`implement.md:48,90` 仍有旧表述，见 R3-1。

### R1-11 · minor · src/host/specruneTask.ts:48-55
Evidence: phase 降级用 `PHASE_PREFIX` 取该阶段第一个步骤；真实 `.specrune/workflow.md:278` 的 `plan` 阶段第一步是 `1.0 Create task`，对任何已存在的任务它都已完成，画布却会把它标成 running。单测 fixture 从 1.1 开始（`tests/host/specruneTask.spec.ts:29-33`），没有覆盖真实步骤表。
- R1 open: 对 plan 阶段跳过 1.0（或按 phase 只标阶段不标具体步骤），并补真实 workflow.md 形态的用例。
- **R1 fix（Round 2，未 verified）**：`phaseStep` 的 `plan` 阶段跳过 `1.0`（对已存在的任务它已完成），从 `1.1` 起；测试 fixture 加了 `1.0`，`tests/host/specruneTask.spec.ts` 断言 `1.0 done`、`1.1 running`。
- R2 status: verified — `phaseStep` 的 plan 分支跳过 `1.0`（`src/host/specruneTask.ts:53-62`）；fixture 含 `1.0`（`tests/host/specruneTask.spec.ts:31-36`），断言 `1.0 done`、`1.1 running`（`:73-79`）。
- R3 status: verified — `phaseStep` 的 plan 分支跳过 `1.0`（`src/host/specruneTask.ts:64-73`）；fixture 含 `1.0`（`tests/host/specruneTask.spec.ts:31-36`），断言 `1.0 done`、`1.1 running`（`:76-82`）。

### R1-12 · minor · src/host/followTasks.ts:178-209
Evidence: 图名只对派生图之间去重（`taken`），没有避开已有文件图的名字；文件图与任务同标题时 `graph/list` 会出现两个同名条目，`graph/load` 先查 `repository.load`（`src/host/rpc/graph.ts:80-96`），派生图被文件图遮蔽，跟随行的按钮/打开会作用到文件图。`graph/create`/`rename` 的冲突检查只防新建，不防存量文件。
- R1 open: 分配派生图名时把 repository 的图名也放进 `taken`，或拒绝同名并提示。
- **R1 fix（Round 2，未 verified）**：`FollowPort.index(reserved?)` 把已占用的文件图名放进 `taken`；`createFollowPort` 装配时用 `repository.list()` 提供 `reserved`，`graph/list` 复用同一份列表（不多读一次）。测试：`tests/host/followTasks.spec.ts` 的「文件图名先占住」。
- R2 status: verified — `listFollowTasks` 的 `taken` 先装入 `reserved` 文件图名（`src/host/followTasks.ts:201-202`），`createFollowPort` 装配时用 `repository.list()`（`src/index.ts:125-128`），`graph/list` 把已读列表传进去复用（`src/host/rpc/graph.ts:72-79`）；测试 `tests/host/followTasks.spec.ts:122-129`（同名任务 → `同名任务-12-01-x`）。
- R3 status: verified — `listFollowTasks` 的 `taken` 先装入 `reserved` 文件图名（`src/host/followTasks.ts:201-202`）；`createFollowPort` 装配时用 `repository.list()`（`src/index.ts:125-128`）；`graph/list` 复用已读列表（`src/host/rpc/graph.ts:71-81`）；`tests/host/followTasks.spec.ts:122-129` 通过。

### R1-13 · minor · plugins/dsh/specrune_task.js:169-184
Evidence: `seen` 在退订时不清；workflow-lite 被禁用再启用（`design.md:132-139`「插件本身就是开关」）后，重新订阅的消费者在下一次 notify 时会因签名相同被去重，拿不到当前任务，直到 taskRef/phase 变化。消费者也没有在订阅时先调 `currentTask`。现有测试只测「退订后不再收到」（`plugins/dsh/test/specrune-task.test.mjs:231-237`），没有重订阅用例。
- R1 open: 退订到零时清该会话的 `seen`，或让消费者订阅后主动 `currentTask` 初始化。
- **R1 fix（Round 2，未 verified）**：`seen` 已删除（与 R1-1 的「每轮都通知」同一改动）；退订后重订阅，下一轮通知就能拿到当前任务，不依赖签名变化。测试：「每轮都通知（同 phase 内步骤推进才跟得上）、退订生效」。
- R2 status: verified — `seen` 已删除（`plugins/dsh/specrune_task.js` 全文无签名去重）；独立验证：订阅 → notify → 退订 → 重订阅 → 同一任务再 notify 仍收到（`subscriberCount` 0→1，回调 2 次）。
- R3 status: verified — `seen` 已删除（`plugins/dsh/specrune_task.js` 全文无签名去重）；`onTaskChange` 退订删 set（`:156-170`）；每轮 notify 不依赖签名。重订阅无专门测试，但已无 `seen` 状态可残留。

### R1-14 · minor · plugins/dsh/specrune_task.js:84-91
Evidence: `resolveTaskDir` 不做仓库边界检查：指针里的 `..` 会被 `join(repoRoot, ...)` 带出仓库，若目标目录存在则 `stale: false` 并把外部路径交给消费者。`design.md:210` 与新桥规范 `.specrune/spec/plugins/workflow-lite-bridge.md:40-42` 都写「无法判断时保守按 stale 处理」；Go 侧 `ResolveTaskRef` 会拒绝越界。正常指针是 Go canonical 的，所以是纵深防御问题。
- R1 open: 加 `within(repoRoot, taskDir)` 检查，越界按 stale。
- **R1 fix（Round 2，未 verified）**：`currentTask` 用 `isWithin(repoRoot, taskDir)` 做仓库边界检查，越界按 `stale: true`；`taskRef` 仍原样返回。测试：`plugins/dsh/test/specrune-task.test.mjs` 的「仓库边界：指针里的 `..` 带出仓库时按 stale 处理」。
- R2 status: verified — `currentTask` 用 `isWithin(repoRoot, taskDir)` 做仓库边界检查，越界按 `stale: true`（`plugins/dsh/specrune_task.js:92-96,128-135`）；测试「仓库边界：指针里的 `..` 带出仓库时按 stale 处理」（`plugins/dsh/test/specrune-task.test.mjs:300-307`）。
- R3 status: verified — `currentTask` 用 `isWithin(repoRoot, taskDir)`，越界按 `stale: true`（`plugins/dsh/specrune_task.js:92-96,128-135`）；测试 `:300-307` 通过。

### R1-15 · nit · plugins/dsh/specrune_task.js:70-78
Evidence: 坏 JSON / 读不出 task.json 都被静默 catch（没有 `debug`），而新桥规范 `.specrune/spec/plugins/workflow-lite-bridge.md:52-53` 写「任何异常…一律 null + debug 日志」。测试只断言返回值，不验证日志。
- R1 open: 在 catch 里补 debug，或改规范措辞。
- **R1 fix（Round 2，未 verified）**：`readTaskRef` / `readTaskMeta` 的 catch 补 `debug` 日志；测试：「坏数据写 debug 日志（不静默）」断言两条日志都在。
- R2 status: verified — `readTaskRef` / `readTaskMeta` 的 catch 都走 `debug`（`plugins/dsh/specrune_task.js:73-76,103-106`）；测试「坏数据写 debug 日志（不静默）」（`plugins/dsh/test/specrune-task.test.mjs:309-334`）断言两条日志。
- R3 status: verified — `readTaskRef` / `readTaskMeta` 的 catch 都走 `debug`（`plugins/dsh/specrune_task.js:73-76,103-106`）；测试 `:309-334` 通过。

### R1-16 · nit · src/host/triggers/sessions.ts:368-371
Evidence: 「继续」用 `createUserMessage({ source: { kind: 'user' } })`，与普通用户消息完全同形；`design.md:359` 要求「带 source 标记让模型知道这是画布发的」。若 DSH 的 MessageSource 不支持自定义标记，应改设计而不是留一条做不到的契约。
- R1 open: 确认 DSH 能力；能加就加标记，不能就改 design。
- **R1 fix（Round 2，未 verified）**：核实 DSH 的 `MessageSourceMap` 是**封闭的已知 kind**（`user` / `model` / `tool` / `system-prompt`，见 `@deepseek-ai/dsh-llm/src/message.ts`），不能加自定义来源；改为在「继续」消息正文末尾注明「（来自工作流画布）」，`design.md` 同步改成这个口径。测试更新消息断言。
- R2 status: verified — 「继续」消息正文末尾带「（来自工作流画布）」（`src/host/rpc/follow.ts:51-54`），`design.md:359-361` 改成封闭 `MessageSource` 口径；测试 `tests/host/graphDerived.spec.ts:329-331` 断言完整消息。
- R3 status: verified — 「继续」消息正文末尾带「（来自工作流画布）」（`src/host/rpc/follow.ts:63-68`）；`design.md:359-361` 已改成封闭 `MessageSource` 口径；`tests/host/graphDerived.spec.ts:329-331` 通过。

### R1-17 · nit · src/host/triggers/launcher.ts:95-102
Evidence: 防线 ④ 的 `followed()` 在查询失败时返回 false（fail-open），测试也钉住「查询失败不挡普通触发器」（`tests/host/graphDerived.spec.ts:270-302`）。扫描内部大多已 catch，风险低；但这是防线 ④ 的失败语义，建议在注释/规范里写明「跟随扫描失败时按文件图处理」的取舍。
- R1 open: 记录取舍或改为对可疑名字 fail-closed。
- **R1 fix（Round 2，未 verified）**：`Launcher.followed()` 的注释写明 fail-open 取舍（跟随扫描失败时按文件图处理：派生图没有触发卡片，挡住普通触发器更糟）；`.specrune/spec/plugins/workflow-lite-bridge.md` 的「消费者」段补了同一条。
- R2 status: verified — `Launcher.followed()` 的注释写明 fail-open 取舍（`src/host/triggers/launcher.ts:91-102`），`workflow-lite-bridge.md:77-78` 补同一条；测试「isFollow 查询失败不挡普通触发器」（`tests/host/graphDerived.spec.ts:277-309`）。
- R3 status: verified — `Launcher.followed()` 的 fail-open 注释（`src/host/triggers/launcher.ts:91-106`）与桥规范 `:77-78`；测试「isFollow 查询失败不挡普通触发器」通过。

### R2-1 · minor · design.md:97,224,326 / .specrune/spec/plugins/workflow-lite-bridge.md:106 / implement.md:73
Evidence: 四处计划或契约文本仍写修复前的行为：(a) `design.md:97` 写「不碰 `runs/`、`store/`、`rpc/`」，而实现新增了 `src/host/runs/derived.ts` 并改了 `rpc/graph.ts` / `rpc/run.ts`（`design.md:401-420` 的表格本身也列了这些改动，同一文件前后矛盾）；(b) `design.md:224` 写「`taskRef` 或 `phase` 变化就 notify」、`:326` 写「`readSession` 只在 `taskRef`/`phase` 变化时调一次，异步、结果缓存」，与 R1-1 修复后的「每轮 notify + 每轮重读」相反；(c) `.specrune/spec/plugins/workflow-lite-bridge.md:106` 的验证清单仍写「同任务不重复」，与同文件 `:92-94` 的「每轮都 notify、不按签名去重」及测试名矛盾；(d) `implement.md:73` 仍写「`workspaceRegistry` 不可用 → 只列当前工作区」，实现是「不列」（R1-9 修复）。交付物含契约文档（`prd.md:94`），矛盾会误导后续会话。
- R2 open: 同步这四处；`implement.md` 的偏差记录补一条「registry 缺席不列」与「新增 `runs/derived.ts` 偏离 `design.md:97`」。
- **R2 fix（Round 3，未 verified）**：四处同步——`design.md:97` 改成「不碰 `store/` 的落盘逻辑；`rpc/graph.ts`/`rpc/run.ts` 只加派生图分支，派生实例走新增 `runs/derived.ts`（内存）」；`design.md:224` 改成「有订阅者时每轮都 notify（不按签名去重）」；`design.md:326` 改成「每次通知都调一次 `readSession`，以本任务 `task start` 为边界」；桥规范验证清单改成「每轮都通知（不按签名去重）」；`implement.md:73` 改成「registry 不可用且没给 fallback → 不列」，偏差记录补第 10 条（新增 `runs/derived.ts` 偏离 design 的「不碰 `runs/`」）与第 11 条（registry 缺席不列）。
- R3 status: verified（四处已同步）/ 新增 R3-1 minor（其他残留）— `design.md:97,224,326`、桥规范 `:106`、`implement.md:73` 已按 R2 fix 同步；但 `design.md:170-172,179,439`、`implement.md:48,90`、`src/host/followTasks.ts:7,170` 仍写修复前行为，记为 R3-1。

### R2-2 · minor · src/host/runs/derived.ts:168-172
Evidence: `DerivedRuns.remove()` 无任何调用者（`grep -rn "derived.remove" src/ tests/` 零命中）：任务被删除后派生图从 `graph/list` 消失（扫描不到），但内存实例仍在，`run/list` 会继续列出它直到进程重启；`design.md:373` 写「任务删了图自然消失」。残留只在内存、不落盘，影响有限。
- R2 deferred: 删除死代码，或由消费侧在 `currentTask === null` 时清理（需要知道是哪个图名，当前回调不带图名）；留待收尾统一处理。
- **R2 fix（Round 3，未 verified）**：接上真实清理路径——`specruneTask.ts` 维护 `followedBySession`，收到 `task === null` 时 `forget(sessionId)` → `tracked.delete` + `derived.remove(name)`；`DerivedRuns.remove` 不再是死代码。测试：`tests/host/specruneTask.spec.ts`「任务消失（null）：清理该会话的派生实例（R2-2）」。
- R3 status: verified（null 路径）/ 新增 R3-3 minor（切换与 stale 路径）— `forget` 在 `task === null` 时 `derived.remove`（`src/host/specruneTask.ts:116-123,169-177`）；`tests/host/specruneTask.spec.ts:261-271` 通过；去掉 `derived.remove` 的变异使 `:269` 红。切换任务（`followedBySession` 覆盖为 B）与 `stale`（`ensure` 早退）不清理旧实例，见 R3-3。

### R2-3 · minor · src/client/ui/shell/workflowView/useLaunch.ts:29-33,203
Evidence: `launchBlockedReason` 把 `followOnly` 排在 `session === undefined` 之后：没有当前会话时，派生图的顶栏显示 `launch.noSession`「先打开一个会话再执行」，而不是 `launch.followOnly`「这是跟随 SpecRune 任务的图…请在对话里继续」；`Launch.tsx:77` 的 `followMode` 依赖 `blocked === 'launch.followOnly'`，同一场景下（若 R1-8 的接线修好）暂停/继续也不出现。host 的 `follow/control` 本来能从实例记录解析会话（R1-6），客户端的 `followAction` 却因 `props.session === undefined` 早退（`useLaunch.ts:203`）。`prd.md:82` 只要求「UI 灰掉」，禁用本身成立；这是无会话时的提示与可达性问题。
- R2 open: `followOnly` 提前到 `session` 之前；`followAction` 去掉 `props.session === undefined` 早退（host 有实例会话），或把请求里的 session 设为可选。
- **R2 fix（Round 3，未 verified）**：`launchBlockedReason` 把 `followOnly` 提到 `session === undefined` 之前（无会话时也显示跟随提示）；`useLaunch.followAction` 去掉 `props.session === undefined` 早退，请求里的 session 改成可选；`follow/control` 用 `optionalString`，实例会话优先，两者都没有时回 `blocked`（「先在对话里继续任务」）。测试：`tests/client/launchBlocked.spec.ts` 的优先级断言、`tests/host/graphDerived.spec.ts` 的「请求没带会话：有实例时用实例记录的会话（R2-3）」与「请求没带会话、也没有实例：blocked（R2-3）」。
- R3 status: verified — `launchBlockedReason` 把 `followOnly` 提到 `session === undefined` 之前（`src/client/ui/shell/workflowView/useLaunch.ts:30-38`）；`followAction` 去掉 session 早退、请求 session 可选（`:200-213`）；host 用 `optionalString`，实例会话优先，两者都没有回 `blocked`（`src/host/rpc/follow.ts:39-50`）；`tests/client/launchBlocked.spec.ts:21-35`、`tests/host/graphDerived.spec.ts:467-485` 通过；优先级变异使 `launchBlocked` 1 failed。备注：工作流中心 `HubWorkflows.tsx:222-248` 仍要求 `scope.session`，无会话时只报错（同类但不在 R2-3 evidence 范围）。

### R2-4 · minor · src/host/specruneTask.ts:122-124
Evidence: `ensure` 用 `entry.fact.taskDir === task.taskDir` 认领派生图，两边路径来源不同：`taskDir` 来自 SpecRune `assemble` 的 cwd + `resolve()`（`plugins/dsh/specrune_task.js:83-90`），扫描结果来自 `workspaceRegistry` 的 `workspace.path` + `join()`（`src/host/followTasks.ts:211`）。符号链接工作区（macOS 的 `/var` → `/private/var`）、尾斜杠或大小写差异会让字符串不相等 → `graph/list` 有图、实例却不建，高亮不动。
- R2 deferred: 改用 `repoRoot + taskRef` 或 `realpath` 比较；当前生产工作区路径一般一致，触发条件苛刻。
- **R2 fix（Round 3，未 verified）**：`specruneTask.ts` 加 `sameDir()`（字符串相等或 `realpathSync` 相等）替换 `taskDir` 的字符串比较；测试：`tests/host/specruneTask.spec.ts`「符号链接工作区：taskDir 与扫描结果 realpath 不同也能认领（R2-4）」。
- R3 status: verified — `sameDir` 字符串或 `realpathSync` 相等（`src/host/specruneTask.ts:50-58`）；符号链接用例 `tests/host/specruneTask.spec.ts:273-287` 通过；把 `sameDir` 改成纯字符串比较使该用例红。

### R2-5 · nit · src/shared/wire/follow.ts:14
Evidence: 注释「哪个会话（暂停、继续都发给它）」是 R1-6 之前的语义；实现是「实例记录的会话优先，请求里的只作没有实例时的回退」（`src/host/rpc/follow.ts:38`）。
- R2 deferred: 改注释。
- **R2 fix（Round 3，未 verified）**：`src/shared/wire/follow.ts` 的注释改成「没有实例记录时用它；有实例时以实例记录的会话为准」。
- R3 status: verified — `src/shared/wire/follow.ts:14` 注释已改成「没有实例记录时用它；有实例时以实例记录的会话为准」。

### R2-6 · nit · src/client/ui/hub/workflows/WorkflowRow.tsx:100-130
Evidence: 跟随行的两个按钮用 `title` 属性，项目其余悬停提示走 `data-wl-tip`（如 `Launch.tsx:105,115`）；`.followActions` 绝对定位在行右（`wfRow.module.css:31-41`），紧凑行高的 `end` 时间也在右侧（`HubRow.tsx:94`），可能重叠。仅影响观感，未在真机看。
- R2 deferred: 真机确认后统一（`data-wl-tip` + 紧凑行留位）。
- **R2 fix（Round 3，部分）**：`WorkflowRow` 两个按钮的 `title` 改成项目惯例 `data-wl-tip`；紧凑行高下与行尾 `end`（时间）的定位重叠**defer**——需要真机看实际行高与宽度后统一调整，单测覆盖不了布局。
- R3 status: deferred（nit，布局部分）/ tooltip 已 verified — 两个按钮已用 `data-wl-tip`（`src/client/ui/hub/workflows/WorkflowRow.tsx:109,121`）；紧凑行高下 `.followActions` 绝对定位（`wfRow.module.css:32-41`）与 `HubRow` 行尾 `end` 的重叠仍未处理，defer 理由成立（需真机看行高/宽度，单测覆盖不了布局），本轮接受。

### R3-1 · minor · design.md:170-172,179,439 / implement.md:48,90 / src/host/followTasks.ts:7,170
Evidence: R2-1 修复后仍有六处计划/注释与实现相反：(a) `design.md:170-172` 的 `onTaskChange` 签名没写 `'*'` 与回调第二参数（实际契约见 `.specrune/spec/plugins/workflow-lite-bridge.md:15,21`）；(b) `design.md:179` 写「任务变化时触发订阅者」，实际有订阅者时每轮都 notify；(c) `design.md:439` 风险表仍写「退回『只列当前工作区』」，R1-9 实现是无 registry 且无 fallback → 不列（`implement.md:73`、偏差 11）；(d) `implement.md:48` 仍写「变化触发一次、同任务不重复」；(e) `implement.md:90` 仍写「`readSession` 只在 `taskRef`/`phase` 变化时调一次」，实际每轮重读；(f) `src/host/followTasks.ts:7,170` 注释仍写「服务不在时只列当前工作区」，实际不列。均不影响运行，但会误导后续会话（交付物含契约文档，`prd.md:94`）。
- R3 deferred: minor 文档/注释漂移，不改变行为；桥规范与 implement.md 偏差记录已给出正确口径；本轮只允许写 review.md，建议收尾前统一同步。

- **R3 fix（Round 4，未 verified）**：六处同步——`design.md:170-172` 的 `onTaskChange` 补 `'*'` 与回调第二参数、`:179` 的 `notify` 改成「有订阅者时每轮都推」、`:439` 风险表改成「不列派生图」；另修同类漂移 `:146`（每轮 notify）。`implement.md:48` 改成「每轮都通知」、`:90` 改成「每次通知都调一次 `readSession`」；`src/host/followTasks.ts` 的两处注释改成「没 fallback 就不列」。R3-2 / R3-3 保持 deferred（测试强度与内存残留，不影响功能）。


### R3-2 · minor · tests/client/launchProps.spec.ts:25-45
Evidence: R1-8 的修复把 `TopBar` 改成 `{...launchControlProps(props.launch)}`，但新测试只覆盖纯函数 `launchControlProps`，没有断言 `TopBar.tsx` 的调用点。本轮实测：把 `src/client/ui/shell/TopBar.tsx:289-295` 改回逐字段传递并漏掉 `follow`，`tests/client/launchProps.spec.ts` 仍 3 passed；因此 fix 记录「改回逐字段传递都会让测试红」只对 helper 成立。功能当前正确（代码审查 + 全量 tsc/测试），但原 R1-8 的漏传位置（`TopBar` 的 `<Launch>`）仍无回归测试。
- R3 deferred: 测试加固（读源码断言 `TopBar` 使用 `launchControlProps`，或引入渲染测试）不改变行为；项目无 React 渲染测试，纯函数测试 + 整组透传已是当前折中；留作后续测试加固。

### R3-3 · minor · src/host/specruneTask.ts:140-157,169-177
Evidence: R2-2 的清理只覆盖 `task === null`。同一会话从任务 A 切到任务 B 时，`ensure` 把 `followedBySession[session]` 覆盖为 B，A 的派生实例仍留在 `DerivedRuns`（没有 `remove`），`run/list` 会继续列出它；指针指向的任务目录消失（`stale: true`）时 `ensure` 在 `:141-142` 早退，同样不清理旧实例。`graph/list` 不受影响（扫描不到 A），残留只在内存，重启即清。
- R3 deferred: 内存态残留，不落盘、不影响画布跟随；不在验收标准内；若要收口，可在切换时先 `forget(session)`，`stale` 时也清理。留作后续小修。

### R4-1 · minor · src/host/deriveGraph.ts:82-98 / design.md:321,381 / prd.md:86

Evidence: `workflowNameFor` 用 `title` 作图名、同名冲突时加**任务目录名后缀**（`src/host/deriveGraph.ts:82-98`；`design.md:321` 明示「冲突时加任务目录名后缀」）。`task rename` 会改目录名（`prd.md:48` 的调研事实），所以**两个同标题任务**里，目录名排序靠后的那个图名含目录后缀；rename 改变排序后，两张图的图名都可能变，派生实例 id（由图名 sha256 推导，`src/host/runs/derived.ts:46-48`）随之变 → 重建图 / 丢实例状态。`prd.md:86` 的验收写「标题不变时 `rename` 不重建图」，与 `design.md:321` 的冲突后缀规则在重名场景下矛盾。当前仓库/测试没有同标题任务，也没有 rename 复用实例的专门用例（Round 3 的 △ 14 已记测试缺口）。
- R4 deferred: minor。唯一标题的常规 rename 路径成立（title 不变 → 图名不变 → 同 id 复用）；只有「同标题 + rename 且排序翻转」才触发，属设计取舍（冲突必须区分两张图），不影响数据正确性（图是派生、可重建）。建议收尾时把验收措辞补成「标题唯一时」，或把冲突后缀改用不随 rename 变的稳定键；不在本轮扩范围。

### Round 4 逐条复核 — 2026-12-01

> 本节是 Round 4 对每条 finding 的 fresh 复核结论，证据以当前工作树为准。本轮只写本 ledger，未编辑代码、规范或任务产物；临时用例已删除，变异已恢复（`shasum -a 256` 与开始时一致；SpecRune `git status` 8 项、workflow-lite 45 项不变）。

- R1-1 · verified — `plugins/dsh/specrune_task.js:180-192` 的 `notify` 无签名去重；`plugins/dsh/plugin.js:660-663` 每轮 assemble 推送；消费侧 `src/host/specruneTask.ts:125-138` 每次 advance 都 `readCurrentStep`。`tests/host/specruneTask.spec.ts:218`（同 phase 1.1→2.1）、`plugins/dsh/test/specrune-task.test.mjs:201`（每轮都通知）通过；本轮未触及该路径。
- R1-2 · verified — `src/host/workflowSteps.ts:78-80` 的 `isTaskStart` 改为**任意 `specrune task start` 即边界**，`:106-127` 的 `readCurrentStep` 已去掉 `taskRef` 参数；两个调用点 `src/host/specruneTask.ts:127`（画布 advance）与 `src/host/rpc/follow.ts:59`（继续消息）都走同一函数。独立临时用例（已删）实测：`task start 12-01-specrune-workflow-bridge → --step 2.3 → task start specrune-workflow-bridge` 回 `null`，追加 `--step 1.1` 回 `1.1`；follow/control 继续消息先为「继续。当前任务 .specrune/tasks/12-01-specrune-workflow-bridge。（来自工作流画布）」（不带 2.3），追加 1.1 后为「…进行到步骤 1.1（需求）…」；画布 advance 首轮 2.3 保持 `pending`、2.1 按 phase 降级 `running`，追加 1.1 后 1.1 `running`、2.3 仍 `pending`。变异（只认 `\d{2}-\d{2}-` 前缀）使仓库裸名用例 + 3 条独立路径用例共 4 failed；恢复后 sha256 `1b978d89273e4236f62fd9ce575b500bda5af660fd0607a855b30cbfd9a9a1fb` 与开始时一致。常驻裸名用例 `tests/host/workflowSteps.spec.ts:157-185` 通过。
- R1-3 · verified — 派生实例只在内存 `src/host/runs/derived.ts:51-91`，不占 `index.current[session]`；`src/host/rpc/run.ts:89-106,127-129,165-167` 的 list/load/save/delete 分支正确；`tests/host/graphDerived.spec.ts:437-452`（`currentOf` undefined、工具 `state`/`resume` `not_found`）通过。
- R1-4 · verified — `src/host/runs/derived.ts` 无写盘调用（仅 `statSync` 查资源存在性）；`tests/host/graphDerived.spec.ts:407-435` 断言 `runs/`、`instances.json`、`.workflow-lite` 都不存在；`:454-465` 断言重启同 id。本轮未触及。
- R1-5 · verified — ② `src/client/ui/shell/workflowView/useLaunch.ts:22-40` 纯函数 + `tests/client/launchBlocked.spec.ts` 3 用例；④ `src/host/triggers/service.ts:209` 把 `isFollow` 交给 `Launcher`，`tests/host/triggers.spec.ts:1303-1317`（`isFollow` → `skipped` + `SKIP_FOLLOW`）通过。渲染层与 `src/index.ts` 的 apply 级接线仍无测试（同 R3 备注）。
- R1-6 · verified — `src/host/rpc/follow.ts:47` 先取 `deps.derived.sessionOf(workflow)`，请求里的 session 只作回退；`tests/host/graphDerived.spec.ts:488-505`（请求 session-b、实际 stop/send 到 session-a）通过。
- R1-7 · verified — `graph/load` 派生回执带 `source: 'specrune'`（`src/host/rpc/graph.ts:83-111`）；`EditorState.readOnly` + `canEdit`（`src/client/model/editor.ts:85,116`）；`useWorkflow` 的 edit/undo/redo/save 只读早退（`src/client/app/useWorkflow.ts:194,283,292,299`），`loaded` 用 `source === 'specrune'` 置位（`:458`）；`tests/client/editor.spec.ts` 38 用例通过。
- R1-8 · verified（功能）— `src/client/ui/shell/TopBar.tsx:289-295` 用 `{...launchControlProps(props.launch)}` 整组透传；`launchProps.ts:30-32` 原样展开；`Launch.tsx:77,100` 消费 `follow`；`WorkflowView.tsx:712-716` 传 follow；`tests/client/launchProps.spec.ts` 3 用例通过。调用点无回归测试，见 R3-2。
- R1-9 · verified — `src/index.ts:125-128` 不再默认 `process.cwd()`；`src/host/followTasks.ts:172-188` 无 registry 且无 fallback 返回空；`tests/host/followTasks.spec.ts` 8 用例通过。
- R1-10 · verified — `implement.md:67` 已改 `deriveDocument({ task, steps })`；文末偏差 1-11（`:148-174`）覆盖 follow/control、通配订阅、内存实例、每轮通知、任务边界、registry 缺席；design 侧漂移见 R3-1（本轮已同步）。
- R1-11 · verified — `src/host/specruneTask.ts:64-73` 的 plan 分支跳过 `1.0`；fixture 含 `1.0`，断言 `1.0 done`、`1.1 running` 通过。
- R1-12 · verified — `src/host/followTasks.ts:201-203` 的 `taken` 先装入 `reserved` 文件图名；`src/index.ts:125-128` 装配 `reserved`；`src/host/rpc/graph.ts:71-81` 复用已读列表；`tests/host/followTasks.spec.ts` 同名任务用例通过。
- R1-13 · verified — `plugins/dsh/specrune_task.js` 全文无 `seen`；`onTaskChange` 退订删 set（`:156-170`）；每轮 notify 不依赖签名；「每轮都通知、退订生效」用例通过。
- R1-14 · verified — `currentTask` 用 `isWithin` 做仓库边界检查，越界按 `stale: true`（`plugins/dsh/specrune_task.js:92-96,128-135`）；测试 `:300-307` 通过。
- R1-15 · verified — `readTaskRef` / `readTaskMeta` 的 catch 都走 `debug`（`plugins/dsh/specrune_task.js:73-76,103-106`）；测试 `:309-334` 通过。
- R1-16 · verified — 「继续」消息正文末尾带「（来自工作流画布）」（`src/host/rpc/follow.ts:61-68`）；`design.md:366-368` 是封闭 `MessageSource` 口径；`tests/host/graphDerived.spec.ts` 消息断言通过。
- R1-17 · verified — `Launcher.followed()` 的 fail-open 注释（`src/host/triggers/launcher.ts:91-106`）与桥规范 `:77-78`；「isFollow 查询失败不挡普通触发器」用例通过。
- R2-1 · verified — `design.md:97,228,332`、桥规范 `:106`、`implement.md:73` 与偏差 10-11 已同步；本轮 R3-1 六处同步后无残留。
- R2-2 · verified（null 路径）— `src/host/specruneTask.ts:116-123,169-177` 在 `task === null` 时 `forget` → `derived.remove`；`tests/host/specruneTask.spec.ts:261` 通过；切换/stale 路径见 R3-3。
- R2-3 · verified — `launchBlockedReason` 把 `followOnly` 提到 `session` 之前（`useLaunch.ts:30-38`）；`followAction` 不再因无 session 早退（`:200-213`）；host 用 `optionalString`、实例会话优先、两者都没有回 `blocked`（`src/host/rpc/follow.ts:39-50`）；`tests/client/launchBlocked.spec.ts`、`tests/host/graphDerived.spec.ts:467-485` 通过。
- R2-4 · verified — `sameDir` 字符串或 `realpathSync` 相等（`src/host/specruneTask.ts:50-58`）；`tests/host/specruneTask.spec.ts:273` 符号链接用例通过。
- R2-5 · verified — `src/shared/wire/follow.ts:14` 注释已改成「没有实例记录时用它；有实例时以实例记录的会话为准」。
- R2-6 · deferred（布局）/ tooltip verified — `WorkflowRow.tsx:109,121` 已用 `data-wl-tip`；紧凑行高下 `.followActions` 与行尾 `end` 的重叠仍需真机看行高/宽度，单测覆盖不了布局，defer 理由成立。
- R3-1 · verified — 六处全部同步：`design.md:146`（每轮 notify）、`:170-175`（`onTaskChange` 的 `'*'` 与回调第二参数）、`:182`（有订阅者时每轮都推）、`:442`（registry 不可用 → 不列派生图）；`implement.md:48`（每轮都通知、不按签名去重）、`:90`（每次通知都调一次 `readSession`）；`src/host/followTasks.ts:7,171`（没 fallback 就不列）。逐条对照实现无残留。
- R3-2 · deferred — `tests/client/launchProps.spec.ts` 仍只测纯函数 helper；`TopBar.tsx:289-295` 的调用点没有回归测试（改回逐字段漏 `follow` 仍 3 passed 的结论未变）；项目无 React 渲染测试，纯函数 + 整组透传仍是当前折中，defer 理由成立。
- R3-3 · deferred — `src/host/specruneTask.ts:138-155` 的 `ensure` 切换任务时覆盖 `followedBySession`、不清理旧实例，`:140` 的 stale 早退也不清理；残留只在内存、不落盘、不影响画布跟随，defer 理由成立。
- R4-1 · deferred（minor）— 同标题 + rename 时图名后缀随目录名变，见上条。

## Rounds

（无）

### Round 1 — 2026-12-01
Diff: SpecRune 工作区 vs HEAD（`plugins/dsh/plugin.js` 修改；`plugins/dsh/specrune_task.js`、`plugins/dsh/test/specrune-task.test.mjs`、`.specrune/spec/plugins/workflow-lite-bridge.md` 新增；`implement.md`/`task.json` 修改）；workflow-lite 工作区 vs HEAD（23 个修改 + 11 个新增）。
Reviewer: bridge-check-1（独立核查，未采信实施自述）
Commands:
- `node --test plugins/dsh/test/` → 140 tests / 139 pass / 1 fail；失败为 `plugins/dsh/test/package.test.mjs:150` 的 locate.js `/private/var` vs `/var`（基线）。新文件单跑 `node --test plugins/dsh/test/specrune-task.test.mjs` → 14/14 pass。
- workflow-lite `pnpm --config.verify-deps-before-run=false test` → 1900 tests / 1897 pass / 3 fail；失败为 `tests/host/watchKit.spec.ts` 1、`tests/client/listView.spec.ts` 2（基线）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 0（1069 files）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → 0。
- `specrune specs --check` → 1 个真错误（`.specrune/spec/plugins/dsh-plugin-conventions.md:L15` path-ref，基线）；新桥规范只出文档示例。
- `git diff --name-only upstream/master..HEAD -- core/` → 空；`git status --porcelain core/` → 空（硬原则 1 ✓）。
- 硬原则 2：SpecRune 侧新增 194 行服务 + 23 行接线；workflow-lite 侧约 350 行改动 + 约 1000 行新增，主体在 workflow-lite ✓（持久化问题见 R1-4）。
- 硬原则 3：见 R1-4（实例快照/状态写入）。
Verified:
- 派生图不写 `workflows/`；`graph/save`/`delete` 拒绝有测试；`run/start` 拒绝有测试；触发器 `Launcher` 级拒绝有测试；文件图 load/save/delete 照旧有测试（`tests/host/graphDerived.spec.ts`）。
- SpecRune：currentTask 三态、phase 映射、键格式/双键回退、坏数据不抛、缓存上限、inject 不变、零文件读 spy（子进程 mock `node:fs`）均有测试且通过。
- 图名清洗/截断/冲突、步骤解析与误匹配、followTasks 归档/跨工作区、followPatch 三层降级均有测试。
- `workspaceRegistry.list()` 返回带 `path` 的实体已按 `@deepseek-ai/dsh-workspace` 的类型核实。
Unverified (real machine):
- 画布自动出派生图、换任务跟随、暂停/继续的真实 agent 行为、归档后仍可见——只有单测/集成层证据，未在真机验证。
- workflow-lite 禁用再启用后的重新跟随（R1-13）、worktree 内任务路径、`sessionQuery` 真实事件形状（按 PRD 调研结论采信，未在本机复验）。
Notes:
- 基线总数与 implement.md 记录不一致：SpecRune 当前 140（新增 14），改动前应为 126，而 implement.md 写 133；workflow-lite 当前 1900，新增用例约 56，基线写 1818。失败类别与基线一致；总数差异未计入本任务。
- 旧「交接说明」段仍写「方案已定稿、待实施」，按 append-only 保留。
Acceptance（`prd.md:73-88` 逐条）:
- ✓ 1 `core/` 零改动；2 currentTask 三态；3 键格式/双键回退；4 inject 不变且缺 workflow-lite 时 apply 不抛；5 零文件读 spy；12 归档任务仍列出；13 按来源分组；15 SpecRune 端无对方数据目录/图名字面量；16 两侧测试（失败项与基线一致）。
- △ 7 当前步骤：三层降级单测有，但 R1-1/R1-2 说明高亮不随同 phase 步骤推进、换任务会读到旧任务 step。
- △ 8 派生图不落盘：`graph/save` 拒绝有测试，但 `workflows/` 无文件的断言缺失，实例快照另存（R1-4）。
- △ 9 文件图零影响：load/save/delete 有测试；文件图执行路径未新增测试。
- △ 10 执行被拒：`run/start` 有测试；触发器只有 `Launcher` 级测试（R1-5）；UI 无测试（R1-5）；`resume` 工具路径可绕过（R1-3）。
- △ 14 图名/rename：清洗与冲突有测试；rename 后复用实例没有专门用例。
- ✗/未验证 6 画布自动出图（真机）；11 暂停/继续（真机）。
Requirements 1-12: 1-9 有实现与测试；10 部分（R1-3/R1-5）；11 部分（R1-6/R1-8）；12 有实现与测试。
Candidate: red

### Round 2 预备记录 — 2026-12-01（实施侧自测，不是 fresh check）

- SpecRune `node --test plugins/dsh/test/` → **142 tests / 141 pass / 1 fail**；失败为 `locate.js` 的
  `/private/var` vs `/var`（基线）。新增 2 个用例（越界 stale、debug 日志），「每轮都通知」替换了
  原来的去重用例。
- workflow-lite `pnpm --config.verify-deps-before-run=false test` → **1912 tests / 1909 pass / 3 fail**；
  失败为 `watchKit` 1、`listView` 2（基线）。新增 12 个用例（launchBlocked 3、TriggerService
  isFollow 1、同 phase 推进 1、任务边界 1、工具路径 1、无落盘 2、跨会话 1、只读 2、reserved/无 fallback 2；
  其中若干条并入既有文件，总数按 1912 − 1900 = 12 计）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 0（1071 files，0 warning）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → 0。
- `specrune specs --check` → 1 个既有真错误（`.specrune/spec/plugins/dsh-plugin-conventions.md:L15`
  path-ref，基线同样存在）；新桥规范无新错误。
- `git diff --name-only upstream/master..HEAD -- core/` → 空；`git status --porcelain core/` → 空。
- 未验证（留待真机 / fresh check）：画布自动出图与暂停/继续的真实 agent 行为；R1-5 的 `src/index.ts`
  apply 级接线（没有可跑的装配测试）；R1-7 的只读横幅与 R1-8 的渲染层（项目没有 React 渲染测试）。

### Round 2 — 2026-12-01

Diff: SpecRune 工作区 vs HEAD（`plugins/dsh/plugin.js` 修改；`plugins/dsh/specrune_task.js`、`plugins/dsh/test/specrune-task.test.mjs`、`.specrune/spec/plugins/workflow-lite-bridge.md` 新增；`design.md` / `implement.md` / `review.md` / `task.json` 修改）；workflow-lite 工作区 vs HEAD（30 个修改 + 13 个新增，含 `src/host/runs/derived.ts`、`src/host/rpc/follow.ts`、`src/client/model/editor.ts`、`tests/client/launchBlocked.spec.ts`、`tests/client/editor.spec.ts`）。
Reviewer: bridge-check-2（独立核查；不采信实施自述与 Round 1 结论）

Commands:
- SpecRune `node --test plugins/dsh/test/` → 142 tests / 141 pass / 1 fail；失败为 `plugins/dsh/test/package.test.mjs:150` 的 locate.js `/private/var` vs `/var`（基线）。`node --test plugins/dsh/test/specrune-task.test.mjs` 单跑 16/16。
- workflow-lite `pnpm --config.verify-deps-before-run=false test` → 1912 tests / 1909 pass / 3 fail；失败为 `tests/host/watchKit.spec.ts` 1、`tests/client/listView.spec.ts` 2（基线）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 0（1071 files，无 fix）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → 0。
- `specrune specs --check` → 1 个既有真错误（`.specrune/spec/plugins/dsh-plugin-conventions.md:L15` path-ref，基线）；新桥规范只出文档示例。
- `git diff --name-only upstream/master..HEAD -- core/` → 空；`git status --porcelain core/` → 空（硬原则 1 ✓）。

Mutation checks（每次只改一个文件 → 跑对应测试 → 备份恢复并 `shasum -a 256` 校验；工作树最终仍是 43 项，与开始时一致）:
- 消费端缓存 step（`src/host/specruneTask.ts`）→ `tests/host/specruneTask.spec.ts` 2 failed（含「同 phase 内步骤推进」）。
- SpecRune 端恢复签名去重（`plugins/dsh/specrune_task.js`）→ `specrune-task.test.mjs` 2 failed（含「每轮都通知」）。
- `src/host/triggers/service.ts` 不传 `isFollow` → `tests/host/triggers.spec.ts` 的 R1-5 用例 failed。
- `src/host/runs/derived.ts` 写 `.workflow-lite/runs/<id>/state.yaml` → `tests/host/graphDerived.spec.ts` 的「不落盘」failed。
- `src/host/rpc/follow.ts` 改用请求里的 session → R1-6 用例 failed。
- `src/host/workflowSteps.ts` 去掉 task start 边界 → R1-2 用例 failed。
- `src/client/ui/shell/workflowView/useLaunch.ts` 删 `followOnly` 分支 → `tests/client/launchBlocked.spec.ts` 2 failed。

Independent checks（临时文件，跑后删除，`git status --porcelain` 回到 43 项）:
- R1-1 端到端：真实 `createSpecruneTaskService` + 真实 `registerSpecruneFollow` + `DerivedRuns`，两轮 notify，step 1.1 → 2.1 后节点状态为 1.1 done / 2.1 running。
- R1-13：订阅 → notify → 退订 → 重订阅 → 同一任务再 notify 仍收到（不依赖签名变化）。
- R1-2 缺口：构造「旧任务 `--step 2.3` → 本任务 `task start` → 无新 step」，`follow/control` 的「继续」消息引用 2.3。

Round 1 逐条复核:
| id | 结论 | 关键证据 |
|---|---|---|
| R1-1 | verified | 每轮 notify + 每轮重读；两个变异都使测试红；端到端 1.1→2.1 |
| R1-2 | reopened（major） | 主路径已修；`follow/control` 未传 `taskRef`，继续消息引用旧步骤 |
| R1-3 | verified | 派生实例在内存；`currentOf` undefined、`state`/`resume` not_found |
| R1-4 | verified | 不写 runs/instances.json/.workflow-lite；写盘变异使测试红 |
| R1-5 | verified | UI 纯函数 + TriggerService 级测试；两处变异各自红 |
| R1-6 | verified | `sessionOf` 优先；变异回退使测试红 |
| R1-7 | verified | `readOnly` + `canEdit` + 编辑动作早退；editor 测试 |
| R1-8 | reopened（major） | `TopBar` 的 `<Launch>` 漏传 `follow`，画布上暂停/继续永远不显示 |
| R1-9 | verified | 无 fallback 不列；测试；文档漂移见 R2-1 |
| R1-10 | verified | implement.md 偏差记录 9 条；design 陈旧见 R2-1 |
| R1-11 | verified | plan 跳过 1.0；fixture 与断言 |
| R1-12 | verified | reserved 占名；装配与测试 |
| R1-13 | verified | seen 删除；重订阅独立验证 |
| R1-14 | verified | `isWithin` 越界按 stale；测试 |
| R1-15 | verified | 两处 catch 的 debug；测试 |
| R1-16 | verified | 正文标记 + design 口径；测试 |
| R1-17 | verified | fail-open 注释 + 规范；测试 |

New: R2-1（minor，open）、R2-2（minor，deferred）、R2-3（minor，open）、R2-4（minor，deferred）、R2-5（nit，deferred）、R2-6（nit，deferred）
Reopened: R1-2（major）、R1-8（major）
Verified: R1-1、R1-3、R1-4、R1-5、R1-6、R1-7、R1-9、R1-10、R1-11、R1-12、R1-13、R1-14、R1-15、R1-16、R1-17

Acceptance（`prd.md:73-88` 逐条）:
- ✓ 1 `core/` 零改动；2 currentTask 三态；3 键格式/双键回退；4 inject 不变且缺 workflow-lite 时 apply 不抛；5 零文件读 spy；12 归档任务仍列出；13 按来源分组；15 SpecRune 端无对方数据目录/图名字面量；16 两侧测试（失败项与基线一致）。
- △ 8 派生图不落盘：`graph/save` 拒绝与 `runs/`/`instances.json`/`.workflow-lite` 无落盘有断言；`workflows/<图名>.json` 无直接断言（派生图路径不调 `repository.save`）。
- △ 9 文件图零影响：load/save/delete 有测试；文件图执行路径未新增测试（代码路径未改，只加了前置检查）。
- △ 10 执行被拒：`run/start`、`graph/save`/`delete`、触发器（Launcher + TriggerService）有测试；UI 只有纯函数测试，渲染层无；画布暂停/继续未接线（R1-8）。
- △ 14 图名/rename：清洗、冲突、确定性 id 有测试；rename 后复用实例没有专门用例。
- ✗ 11 暂停/继续：host 有单测、工作流中心行可用；画布上不可达（R1-8）；真机未验证。
- 未验证 6 画布自动出图（真机）。

Unverified (real machine): 画布自动出派生图与换任务跟随、暂停/继续的真实 agent 行为、归档后仍可见、只读观感与 `followActions` 布局、workflow-lite 禁用再启用后的重新跟随。

Notes:
- 基线一致（SpecRune 1 fail、workflow-lite 3 fail、`specs --check` 1 个既有真错误）；总数变化（SpecRune 133→142、workflow-lite 1818→1912）来自新增用例，失败类别未变。
- 本轮未编辑代码、规范或任务产物；只写本 ledger。变异与临时 spec 均已恢复/删除（被变异文件 `shasum -a 256` 与开始时一致；`git status --porcelain` 43 项不变）。
- 硬原则 2：改动主体在 workflow-lite（30 改 + 13 新），SpecRune 侧 1 个新文件 + 1 处接线 + 测试 ✓。
- 硬原则 3：派生图与派生实例均不落盘（R1-4 verified）。
- 新 finding 的 blocker/major：无；两条 reopened 都是原 finding 的修复残留/未接线。

Candidate: red

### Round 3 预备记录 — 2026-12-01（实施侧自测，不是 fresh check）

- SpecRune `node --test plugins/dsh/test/` → **142 tests / 141 pass / 1 fail**；失败为 `locate.js`
  （`/private/var` vs `/var`，基线）。
- workflow-lite `pnpm --config.verify-deps-before-run=false test` → **1919 tests / 1916 pass / 3 fail**；
  失败为 `watchKit` 1、`listView` 2（基线）。新增 7 个用例：`tests/client/launchProps.spec.ts` 3、
  `tests/host/graphDerived.spec.ts` 3（R1-2 reopened、R2-3 ×2）、`tests/host/specruneTask.spec.ts` 2
  （R2-2 替换 + R2-4）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 0（1073 files，0 warning）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → 0。
- 变异验证（每次改一个文件 → 跑测试 → 恢复并 `shasum -a 256` 校验）：
  - `launchProps.ts` 漏掉 `follow` → `tests/client/launchProps.spec.ts` 3 failed；恢复后 shasum 一致。
  - `src/host/rpc/follow.ts` 去掉 `{ taskRef }` → `tests/host/graphDerived.spec.ts` 的 R1-2 用例 1 failed；
    恢复后 shasum 一致。
- `specrune specs --check` → 1 个既有真错误（`dsh-plugin-conventions.md:L15`，基线）。
- `git diff --name-only upstream/master..HEAD -- core/` → 空；`git status --porcelain core/` → 空。
- 未验证：真机（画布自动出图、暂停/继续的 agent 行为）；R2-6 的紧凑行按钮与行尾时间重叠（需要真机看布局）。

### Round 3 — 2026-12-01

Diff: SpecRune 工作区 vs HEAD（`plugins/dsh/plugin.js` 修改；`plugins/dsh/specrune_task.js`、`plugins/dsh/test/specrune-task.test.mjs`、`.specrune/spec/plugins/workflow-lite-bridge.md` 新增；`design.md` / `implement.md` / `review.md` / `task.json` 修改）；workflow-lite 工作区 vs HEAD（30 修改 + 15 新增 = 45 项；本轮新增 `src/client/ui/shell/launchProps.ts`、`tests/client/launchProps.spec.ts`，改 `src/host/rpc/follow.ts`、`src/host/specruneTask.ts`、`src/host/runs/derived.ts`、`src/client/ui/shell/TopBar.tsx`、`src/client/ui/hub/workflows/WorkflowRow.tsx`、`src/shared/wire/follow.ts`、`tests/host/graphDerived.spec.ts`、`tests/host/specruneTask.spec.ts`、`tests/client/launchBlocked.spec.ts`）。
Reviewer: bridge-check-3（独立核查；不采信实施自述与 Round 1/2 结论）

Commands:
- SpecRune `node --test plugins/dsh/test/` → **142 tests / 141 pass / 1 fail**；失败为 `plugins/dsh/test/package.test.mjs:150` 的 locate.js `/private/var` vs `/var`（基线）。单跑 `specrune-task.test.mjs` → 16/16。
- workflow-lite `pnpm --config.verify-deps-before-run=false test` → **1919 tests / 1916 pass / 3 fail**；失败为 `tests/host/watchKit.spec.ts` 1、`tests/client/listView.spec.ts` 2（基线）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 0（1073 files，0 warning）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → 0。
- `specrune specs --check` → 1 个既有真错误（`.specrune/spec/plugins/dsh-plugin-conventions.md:L15` path-ref，基线）。
- `git diff --name-only upstream/master..HEAD -- core/` → 空；`git status --porcelain core/` → 空（硬原则 1 ✓）。
- 工作树：SpecRune 8 项、workflow-lite 45 项，与开始时一致；临时用例已删除。

Mutation checks（每次只改一个文件 → 跑对应测试 → 备份恢复并 `shasum -a 256` 校验）:
- `src/client/ui/shell/launchProps.ts` 解构掉 `follow` → `tests/client/launchProps.spec.ts` **3 failed**；恢复后 shasum 一致。
- `src/host/rpc/follow.ts` 去掉 `{ taskRef }` → `tests/host/graphDerived.spec.ts` **1 failed**（R1-2 用例）；恢复后一致。
- `src/host/specruneTask.ts` 去掉 `derived.remove(name)` → `tests/host/specruneTask.spec.ts` **1 failed**（R2-2）；恢复后一致。
- `sameDir` 改纯字符串比较 → `tests/host/specruneTask.spec.ts` **1 failed**（R2-4）；恢复后一致。
- `launchBlockedReason` 把 `followOnly` 排回 `session` 之后 → `tests/client/launchBlocked.spec.ts` **1 failed**（R2-3）；恢复后一致。
- `src/host/rpc/follow.ts` 改成 `requested ?? sessionOf` → `tests/host/graphDerived.spec.ts` **1 failed**（R1-6）；恢复后一致。
- 额外（测试强度）：`TopBar.tsx` 改回逐字段、漏 `follow` → `tests/client/launchProps.spec.ts` **3 passed**（不红）→ R3-2。

Independent checks（临时用例，跑后删除；`git status --porcelain` 回到 45 项）:
- R1-2 指定场景：真实 `dispatchFollow` + 旧任务 `--step 2.3` → `specrune task start 12-01-new` → 无新 step，消息「继续。当前任务 .specrune/tasks/12-01-new。（来自工作流画布）」，不带 2.3。
- R1-2 裸名场景：`specrune task start specrune-workflow-bridge`（文档允许的 suffix match）→ 边界漏判，消息「…进行到步骤 2.3（旧步骤标题）…」→ R1-2 reopened。
- R1-6：请求 session-b、实例 session-a，stop/send 都落到 session-a。
- R2-3：请求不带 session，有实例时用实例会话；无实例时 `blocked`。

Round 1/2 逐条复核:
| id | 结论 | 关键证据 |
|---|---|---|
| R1-1 | verified | 每轮 notify + 每次 advance 重读 step；同 phase 1.1→2.1 测试 |
| R1-2 | **reopened（major）** | 指定场景通过；裸名 `task start` 漏边界，旧 2.3 仍串入 |
| R1-3 | verified | DerivedRuns 内存；currentOf undefined、state/resume not_found |
| R1-4 | verified | 无写盘；runs/、instances.json、.workflow-lite 断言 |
| R1-5 | verified | 纯函数 + TriggerService 级测试；apply/渲染层无测试 |
| R1-6 | verified | sessionOf 优先；变异回退使测试红 |
| R1-7 | verified | readOnly + canEdit + 编辑动作早退 |
| R1-8 | verified（功能）/ R3-2 | 整组透传；解构 follow 变异 3 failed；TopBar 回退测试不红 |
| R1-9 | verified | 无 fallback 不列；注释漂移见 R3-1 |
| R1-10 | verified | 偏差记录 11 条；design 接口/风险表漂移见 R3-1 |
| R1-11 | verified | plan 跳过 1.0；fixture 与断言 |
| R1-12 | verified | reserved 占名；装配与测试 |
| R1-13 | verified | seen 删除；每轮通知 |
| R1-14 | verified | isWithin 越界 stale；测试 |
| R1-15 | verified | 两处 catch 的 debug；测试 |
| R1-16 | verified | 正文标记 + design 口径；测试 |
| R1-17 | verified | fail-open 注释 + 规范；测试 |
| R2-1 | verified（四处）/ R3-1 | design 97/224/326、规范 106、implement 73 已同步；六处残留见 R3-1 |
| R2-2 | verified（null）/ R3-3 | null 清理有测试；切换/stale 残留见 R3-3 |
| R2-3 | verified | followOnly 优先级、可选 session、host blocked；测试与变异 |
| R2-4 | verified | realpath sameDir；symlink 测试；变异红 |
| R2-5 | verified | 注释已改 |
| R2-6 | deferred（布局）/ tooltip verified | data-wl-tip 已改；绝对定位与行尾 end 重叠待真机 |

New: R3-1（minor，deferred）、R3-2（minor，deferred）、R3-3（minor，deferred）
Reopened: R1-2（major）
Verified: R1-1、R1-3、R1-4、R1-5、R1-6、R1-7、R1-8（功能）、R1-9、R1-10、R1-11、R1-12、R1-13、R1-14、R1-15、R1-16、R1-17、R2-1（四处）、R2-2（null 路径）、R2-3、R2-4、R2-5；R2-6 deferred（布局）。

Acceptance（`prd.md:73-88` 逐条）:
- ✓ 1 `core/` 与 upstream/master 逐字节一致（两条 git 命令为空）。
- ✓ 2 `currentTask` 三态（有任务 / null / stale）有测试。
- ✓ 3 `contextKey` 格式与双键回退有测试。
- ✓ 4 `inject` 仍为 `["systemPrompt"]`；缺 workflow-lite 时 `apply` 不抛（`typeof ctx.provide` 守卫 + 测试）。
- ✓ 5 没装 workflow-lite 时 `assemble` 零文件读（子进程 spy 断言 0）。
- 未验证 6 会话进任务 → 画布自动出派生图（真机）。
- △ 7 三层降级有测试；但 R1-2 的裸名 `task start` 仍可能把旧步骤标到新任务（当前步骤精确高亮未完全满足）。
- △ 8 派生图不落盘：派生路径不调 `repository.save`；`graph/save`/`delete` 拒绝有测试；`runs/`、`instances.json`、`.workflow-lite` 无落盘有断言；`workflows/<图名>.json` 无直接断言（代码路径不调 save）。
- △ 9 文件图零影响：load/save/delete 既有测试通过；文件图路径只加前置检查；文件图执行路径未新增测试。
- △ 10 执行被拒：`run/start`、`graph/save`/`delete`、`Launcher`、`TriggerService` 有测试；UI 有纯函数测试，渲染层无（R1-8 已把画布入口接上，仍无渲染测试）。
- △ 11 暂停/继续：host 有测试、画布接线已修（R1-8）；真实 agent 行为未验证。
- ✓ 12 列表区分两类图（source 字段 + 按来源分组测试）。
- ✓ 13 归档任务仍列出（followTasks 测试）。
- △ 14 图名清洗/冲突有测试；rename 后复用实例没有专门用例。
- ✓ 15 SpecRune 端无 workflow-lite 数据目录路径/图名字面量（grep 仅注释提到消费者）。
- ✓ 16 两侧测试通过，失败项与基线一致（SpecRune locate.js 1；workflow-lite watchKit 1、listView 2）。

Unverified (real machine): 画布自动出派生图与换任务跟随、暂停/继续的真实 agent 行为、归档后仍可见、只读观感、`followActions` 布局、workflow-lite 禁用再启用后的重新跟随。

Notes:
- 本轮未编辑代码、规范或任务产物；只写本 ledger。变异与临时用例均已恢复/删除（被变异文件 `shasum -a 256` 与开始时一致；两侧 `git status --porcelain` 项数不变）。
- 基线一致（SpecRune 1 fail、workflow-lite 3 fail、`specs --check` 1 个既有真错误）；总数变化来自新增用例。
- 硬原则 2：改动主体在 workflow-lite（30 改 + 15 新），SpecRune 侧 1 个新文件 + 1 处接线 + 测试 ✓。
- 硬原则 3：派生图与派生实例均不落盘（R1-4 verified）✓。
- R1-2 reopened 的原因不是 Round 2 的漏传 `taskRef`（已修），而是边界匹配只认目录名；指定场景通过，文档允许的裸名形式仍复现同一缺陷。

Candidate: red

### Round 4 预备记录 — 2026-12-01（实施侧自测，不是 fresh check）

- SpecRune `node --test plugins/dsh/test/` → **142 tests / 141 pass / 1 fail**；失败为 `locate.js`
  （`/private/var` vs `/var`，基线）。
- workflow-lite `pnpm --config.verify-deps-before-run=false test` → **1920 tests / 1917 pass / 3 fail**；
  失败为 `watchKit` 1、`listView` 2（基线）。新增 1 个用例：`tests/host/workflowSteps.spec.ts` 的裸名边界。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 0（1073 files，0 warning）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → 0。
- 变异验证：把 `isTaskStart` 改成只认带日期前缀的 `specrune task start \d{2}-\d{2}-` →
  `tests/host/workflowSteps.spec.ts` 的裸名用例 1 failed；恢复后 `shasum -a 256` 一致
  （`1b978d89…a1fb`）。
- `specrune specs --check` → 1 个既有真错误（`dsh-plugin-conventions.md:L15`，基线）。
- `git diff --name-only upstream/master..HEAD -- core/` → 空；`git status --porcelain core/` → 空。
- R3-2（TopBar 调用点无回归测试）/ R3-3（切换与 stale 路径不清理内存实例）保持 deferred，理由见各条。
- 未验证：真机（画布自动出图、暂停/继续的 agent 行为）——用户在「用户决定」段已选择配合重启宿主，
  真机步骤由主会话安排。

### Round 4 — 2026-12-01

Diff: SpecRune 工作区 vs HEAD（8 项：`plugins/dsh/plugin.js` 修改；`plugins/dsh/specrune_task.js`、`plugins/dsh/test/specrune-task.test.mjs`、`.specrune/spec/plugins/workflow-lite-bridge.md` 新增；`design.md` / `implement.md` / `review.md` / `task.json` 修改）；workflow-lite 工作区 vs HEAD（45 项：30 修改 + 15 新增）。相对 Round 3，本轮改动是 `src/host/workflowSteps.ts` + `tests/host/workflowSteps.spec.ts`（R1-2 裸名边界）、`src/host/specruneTask.ts` 的调用点（去掉 `taskRef`）、`design.md` / `implement.md` / `src/host/followTasks.ts` 的 R3-1 文档同步；其余为既有实现。
Reviewer: bridge-check-4（独立核查；不采信实施自述与 Round 1/2/3 结论）

Commands:
- SpecRune `node --test plugins/dsh/test/` → **142 tests / 141 pass / 1 fail**；失败为 `plugins/dsh/test/package.test.mjs:150` 的 locate.js `/private/var` vs `/var`（基线）。单跑 `specrune-task.test.mjs` → **16/16 pass**。
- workflow-lite `pnpm --config.verify-deps-before-run=false test` → **1920 tests / 1917 pass / 3 fail**；失败为 `tests/host/watchKit.spec.ts` 1、`tests/client/listView.spec.ts` 2（基线）。
- 聚焦 9 个 spec（workflowSteps / specruneTask / graphDerived / followTasks / deriveGraph / launchBlocked / launchProps / editor / triggers）→ **195/195 pass**。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 0（1073 files，无 fix）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → 0。
- `specrune specs --check` → 1 个既有真错误（`.specrune/spec/plugins/dsh-plugin-conventions.md:L15` path-ref，基线），79 个文档示例。
- `git diff --name-only upstream/master..HEAD -- core/` → 空；`git status --porcelain core/` → 空（硬原则 1 ✓）。
- 工作树：SpecRune 8 项、workflow-lite 45 项，与开始时一致；临时用例已删除。

Mutation checks（改一个文件 → 跑测试 → 备份恢复并 `shasum -a 256` 校验）:
- `src/host/workflowSteps.ts` 的 `isTaskStart` 改成只认带日期前缀（`specrune task start \d{2}-\d{2}-`）→ `tests/host/workflowSteps.spec.ts` 的裸名用例 **1 failed**，同时 3 条独立路径临时用例（readCurrentStep / follow/control / 画布 advance）**各 1 failed**，共 4 failed；恢复后 sha256 `1b978d89273e4236f62fd9ce575b500bda5af660fd0607a855b30cbfd9a9a1fb` 与开始时一致。
- 结论：裸名边界不是只钉在纯函数上——`follow/control` 的继续消息与画布 `advance` 都随同一变异变红，证明两条路径确实共用 `readCurrentStep`，不再各自串旧步骤。

Independent checks（临时用例，跑后删除；`git status --porcelain` 回到 45 项）:
- R1-2 指定裸名场景：`specrune task start 12-01-specrune-workflow-bridge` → `--step 2.3` → `specrune task start specrune-workflow-bridge`（无新 step）→ `readCurrentStep` 回 `null`；追加 `--step 1.1` → 回 `1.1`。
- R1-2 follow/control：同一场景下继续消息为「继续。当前任务 .specrune/tasks/12-01-specrune-workflow-bridge。（来自工作流画布）」，**不含 2.3**；追加 1.1 后为「…进行到步骤 1.1（需求）…」。
- R1-2 画布 advance：同一场景下首轮节点 2.3 保持 `pending`、2.1 按 `phase` 降级 `running`；追加 1.1 后 1.1 `running`、2.3 仍 `pending`。
- R3-1 六处逐条对照：`design.md:146,170-175,182,442`、`implement.md:48,90`、`src/host/followTasks.ts:7,171` 均与实现一致。
- R3-2 / R3-3：deferred 理由仍成立（调用点无回归测试；切换/stale 只留内存残留）。

Round 1/2/3 逐条复核:
| id | 结论 | 关键证据 |
|---|---|---|
| R1-1 | verified | 每轮 notify + 每次 advance 重读；`specruneTask.spec.ts:218` 与 SpecRune `:201` 通过 |
| R1-2 | **verified** | 任意 `task start` 即边界；裸名三路径 + 变异 4 failed；恢复 sha256 一致 |
| R1-3 | verified | 内存实例；`currentOf` undefined、`state`/`resume` not_found |
| R1-4 | verified | 无写盘；`runs/`、`instances.json`、`.workflow-lite` 断言 |
| R1-5 | verified | 纯函数 + TriggerService 级测试；apply/渲染层仍无测试 |
| R1-6 | verified | `sessionOf` 优先；测试通过 |
| R1-7 | verified | `readOnly` + `canEdit` + 编辑动作早退；editor 38 用例 |
| R1-8 | verified（功能） | 整组透传 + `Launch` 消费；R3-2 仍 deferred |
| R1-9 | verified | 无 fallback 不列；测试 |
| R1-10 | verified | 偏差 11 条；design 同步 |
| R1-11 | verified | plan 跳过 1.0；fixture 与断言 |
| R1-12 | verified | reserved 占名；装配与测试 |
| R1-13 | verified | 无 `seen`；每轮通知、退订 |
| R1-14 | verified | `isWithin` 越界 stale；测试 |
| R1-15 | verified | 两处 catch 的 debug；测试 |
| R1-16 | verified | 正文标记 + design 口径；测试 |
| R1-17 | verified | fail-open 注释 + 规范；测试 |
| R2-1 | verified | design / 规范 / implement 四处已同步 |
| R2-2 | verified（null） | null 清理有测试；R3-3 deferred |
| R2-3 | verified | followOnly 优先级、可选 session、host blocked |
| R2-4 | verified | realpath `sameDir`；symlink 测试 |
| R2-5 | verified | 注释已改 |
| R2-6 | deferred（布局） | tooltip 已改；布局需真机 |
| R3-1 | **verified** | 六处文档/注释全部同步，逐条对照实现 |
| R3-2 | deferred | 调用点仍无回归测试；项目无渲染测试 |
| R3-3 | deferred | 切换/stale 只留内存残留，不落盘 |
| R4-1 | deferred（minor） | 同标题 + rename 时目录名后缀随目录变；常规 rename 不受影响 |

New: R4-1（minor，deferred）
Reopened: none
Verified: R1-1、R1-2、R1-3、R1-4、R1-5、R1-6、R1-7、R1-8（功能）、R1-9、R1-10、R1-11、R1-12、R1-13、R1-14、R1-15、R1-16、R1-17、R2-1、R2-2（null 路径）、R2-3、R2-4、R2-5、R3-1
Deferred: R2-6（布局）、R3-2、R3-3、R4-1

Acceptance（`prd.md:73-88` 逐条）:
- ✓ 1 `core/` 与 upstream/master 逐字节一致（两条 git 命令为空）。
- ✓ 2 `currentTask` 三态（有任务 / null / stale）有测试。
- ✓ 3 `contextKey` 格式与双键回退有测试。
- ✓ 4 `inject` 仍为 `["systemPrompt"]`；缺 workflow-lite 时 `apply` 不抛（`typeof ctx.provide` 守卫 + 测试）。
- ✓ 5 没装 workflow-lite 时 `assemble` 零文件读（子进程 spy 断言 0；对照组 ≥1）。
- 未验证 6 会话进任务 → 画布自动出派生图（真机）。
- ✓ 7 三层降级（step → phase → 不标）各有测试；R1-1 / R1-2 修复后同 phase 推进与裸名换任务都验证过。
- △ 8 派生图不落盘：派生路径不调 `repository.save`；`graph/save`/`delete` 拒绝有测试；`runs/`、`instances.json`、`.workflow-lite` 无落盘有断言；`workflows/<图名>.json` 仍无直接断言（代码路径不调 save）。
- △ 9 文件图零影响：load/save/delete 既有测试通过；文件图路径只加前置检查；文件图执行路径未新增测试。
- △ 10 执行被拒：`run/start`、`graph/save`/`delete`、`Launcher`、`TriggerService` 有测试；UI 有纯函数测试，渲染层无。
- 未验证 11 暂停/继续：host 有测试、画布接线已修（R1-8）；真实 agent 行为未验证（真机）。
- ✓ 12 列表区分两类图（`source` 字段 + 按来源分组测试）。
- ✓ 13 归档任务仍列出（followTasks 测试）。
- △ 14 图名清洗/冲突有测试；rename 后复用实例没有专门用例；同标题 + rename 的图名后缀问题见 R4-1。
- ✓ 15 SpecRune 端无 workflow-lite 数据目录路径/图名字面量（grep 仅注释提到消费者）。
- ✓ 16 两侧测试通过，失败项与基线一致（SpecRune locate.js 1；workflow-lite watchKit 1、listView 2）。

Unverified (real machine): 画布自动出派生图与换任务跟随、暂停/继续的真实 agent 行为、归档后仍可见、只读观感、`followActions` 布局、workflow-lite 禁用再启用后的重新跟随。用户已选择配合重启宿主做真机验证，由主会话安排。

Notes:
- 本轮未编辑代码、规范或任务产物；只写本 ledger。变异与临时用例均已恢复/删除（被变异文件 `shasum -a 256` 与开始时一致；两侧 `git status --porcelain` 项数不变）。
- 基线一致（SpecRune 1 fail、workflow-lite 3 fail、`specs --check` 1 个既有真错误）；workflow-lite 总数 1919→1920 来自新增裸名用例。
- 硬原则 2：改动主体在 workflow-lite（30 改 + 15 新），SpecRune 侧 1 个新文件 + 1 处接线 + 测试 ✓。
- 硬原则 3：派生图与派生实例均不落盘（R1-4 verified）✓。
- R1-2 终态：不是「只认目录名」的边界，任意 `specrune task start` 都截断；裸名、follow/control、画布 advance 三路径都有独立证据，变异后必红。
- R4-1 是验收措辞与冲突后缀规则在「同标题 + rename」下的边界，不影响唯一标题的常规路径；由主会话决定是否收尾澄清。

Candidate: green

### Round 5 预备记录 — 2026-12-01（R5-1 修复后的自测，不是 fresh check）

- workflow-lite `pnpm --config.verify-deps-before-run=false test` → **1922 tests / 1919 pass / 3 fail**；
  失败为 `watchKit` 1、`listView` 2（基线）。新增 2 个用例（`SessionLogSnapshot` 形状、消息类工具不误判）。
- SpecRune `node --test plugins/dsh/test/` → **142 tests / 141 pass / 1 fail**（`locate.js`，基线）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 0（1073 files，0 warning）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → 0。
- 变异验证：`sessionEvents` 退回只认数组 → `{ events }` 用例红；去掉 `COMMAND_TOOLS` 工具名过滤 →
  消息类用例红；两次恢复后 `shasum -a 256` 一致（`a4d0aeb7…`）。
- `specrune specs --check` → 1 个既有真错误（`dsh-plugin-conventions.md:L15`，基线）。
- `git diff --name-only upstream/master..HEAD -- core/` → 空；`git status --porcelain core/` → 空。
- 未验证：真机复测——R5-1 的修复要重新加载 workflow-lite（构建 `lib/` 并重启宿主）后才生效；
  真机步骤按「用户决定」段由主会话安排。

## 交接说明（给新对话）

**方案已定稿，可以直接开工，不需要再讨论。**

### 四个定案

| | 结论 |
|---|---|
| **Q1** | workflow-lite 改动**进 fork 开 PR，不提上游**；改动必须最小 |
| **Q2** | SpecRune 用 **`ctx.provide('specrune-task')`**，不落盘 |
| **Q3** | **默认自动**——会话有任何任务就出图。无指令、无关键字、无开关 |
| **Q4** | **派生图不落盘**——从任务数据现场生成 |

### 三条硬原则（老板明确）

1. **不改 `core/`（Go）**
2. **尽量改 workflow-lite 端**（`plugins/dsh/` 虽由本项目维护，但能放对方的就放过去）
3. **可再生数据不落盘**

前两条 + 第三条已写进 **`.specrune/spec/plugins/dsh-plugin-conventions.md`**（新立的规范）。

### 调研结论（已查清，不要重新摸）

- workflow-lite 0.12.1 **不提供任何 cordis 服务**，唯一对外面是 HTTP RPC
- 图存 `~/.dsh/workflow-lite/workflows/<名>.json`（全局，13 节点 ≈ 9.3KB）
- **执行有四条链路**：画布按钮、`run/start`、触发器 `launcher`、工具——只防一条不够
- **`ctx.sessionQuery.readSession()`** 能拿会话事件，含 `tool/call`（可解析 `--step`）
- **`ctx.workspaceRegistry.list()`** 能枚举工作区 → 可扫任务目录
- **`task rename` 改 `id`/`name`/目录名，`title` 不变** → 判断同一张图用 `title`
- 机器上有个实证孤儿图：`specrune-11-30-workflow-interface.json`

### 两类图（这是本方案的核心区分）

| | 文件图（用户建） | 派生图（SpecRune） |
|---|---|---|
| 存储 | `workflows/<名>.json` | **不存** |
| 历史 | 扫目录 | 扫 `.specrune/tasks/` + `archive/` |
| 编辑/执行 | ✅ | ❌ |
| 积累 | 用户自己管 | **零** |

**文件图的代码路径一行不改**，`graph/list` 是追加不是替换。

### 实施顺序（详见 implement.md）

1. **第 0 步验证 `ctx.provide`**——不可用就退回「落盘 + 轮询」
2. SpecRune：`specrune_task.js`（~90 行）+ `plugin.js`（~8 行）+ 测试
3. workflow-lite：派生图生成、列表追加、四道防线、暂停/继续（~700 行，全在 fork）
4. 真机验证

### 基线（改动前实测，2026-12-01）

- SpecRune：`133 total / 132 pass / 1 fail`（`locate.js`，macOS 符号链接，与本任务无关）
- workflow-lite：`1818 total / 1815 pass / 3 fail`（`watchKit` 1、`listView` 2，既有失败）

### 上一轮的备份（**不要重新应用**）

- `backup-workflow-interface-20261201`（SpecRune）
- `backup-local-11-commits-20261201`（workflow-lite）

错在哪，见 `design.md`「十三、上一轮的墓碑」（10 条）。

## 用户决定 — 2026-12-01（Round 3 后）

主会话按 3 轮断路器停下并询问，用户回答：

- **延长 1 轮**（review 预算 → 4 轮）：修 R1-2 裸名边界后开第 4 轮 fresh check。此授权即第 4 轮的依据。
- **真机验证**：用户选择「配合重启宿主做真机验证」——同步 `plugins/dsh` 到 `~/.dsh/specrune`、构建 fork `lib/`、替换 profile 依赖、重启 DSH，随后验证验收第 6、11 条。

## Verdict

**Round 4 — Verdict: green**（主会话确认，2026-12-01）。Candidate: green 由 bridge-check-4 记录；R1-2 裸名边界已 verified，无新 blocker/major，所有 finding 终态（R3-2/R3-3/R4-1 为 minor deferred，R2-6 为 nit deferred）。真机项（验收 6、11）按「用户决定」段安排真机验证后收尾。

## 真机验证 — 2026-12-01 09:15 重启后

宿主重启（PID 77323，09:15:23），日志确认 `specrune: specrune-task 服务已注册（ctx.provide 可用）`，193 个插件 active、0 failed。

已验证：
1. **派生图自动出现**：workflow-lite 工作流中心「工作流」页，分组切到「按来源」后出现「跟随任务」组，内含 `SpecRune-与-workflow-lite-对接-工作流实时跟踪可视化`；无需任何指令。
2. **派生实例存在**：「运行实例」页出现该图实例（建立 12-01 09:15，来源工作区 SpecRune、会话本会话），进度 6/14 完成、0 失败、耗时 44 分 8 秒；进程列表前 6 步 done、Implement（2.1）running——与 phase 降级（execute → 2.1）一致，且此前已跑过 `--step 2.1`。
3. **暂停/继续入口**：工作流中心行有「暂停」「继续」按钮；画布顶栏有「暂停」按钮，无「执行」按钮（派生图执行被禁用）。
4. **不落盘**：`~/.dsh/workflow-lite/workflows/` 无新增派生图文件（最新仍是旧方案 03:49 的 `specrune-12-01-specrune-workflow-bridge.json`）；`instances.json` 仍是 03:49，未写入派生实例。
5. **按来源分组**：「我的工作流」与「跟随任务」两组可切换。

未验证（或留待收尾后）：
- **暂停/继续的真实 agent 行为**：点击会 cancel 当前会话正在运行的 agent（即本验证会话），留待收尾后由用户手动确认；按钮存在与 host 逻辑有单测。
- **归档任务仍可见**：任务尚未归档，归档后再看列表。
- **step 精确高亮 vs phase 降级**：当前 2.1 两者重合；已在本轮跑过 `--step 1.2`，待下一轮 assemble 后看实例是否高亮 Research（1.2）以区分。

注：`specrune-12-01-specrune-workflow-bridge.json` 是上一轮旧方案（03:49）留下的文件图，不属于本任务新方案；它在列表里与派生图并存，属预期。

## 真机验证发现 — R5-1（major）

**现象**：真机实例停在 phase 降级（6/14、Implement 2.1 running），跑过 `--step 1.2` 后实例不更新；「更新」时间始终是 09:15。

**根因**：`src/host/workflowSteps.ts:readCurrentStep` 假设 `sessionQuery.readSession()` 返回**数组**（`Array.isArray(log)`），但 DSH `sessionQuery` 的真实签名是：

```ts
readSession(sessionId: SessionId): Promise<SessionLogSnapshot>
interface SessionLogSnapshot { session: SessionHeader; inheritedEventCount: SessionLogOffset; events: SessionEvent[] }
```

返回对象 `{ session, inheritedEventCount, events }`，`Array.isArray(log)` 为 false → 永远 `null` → 三层降级永远落到 phase 层。

**证据**：用 `cordis_inspect_query`（host Service）读到 `sessionQuery.readSession` 的精确签名与 `SessionLogSnapshot` 类型；解压本会话 `session.v4.jsonl.zstd` 确认 `tool/call` 事件形状为 `{ type:'tool/call', seq, time, data:{ turn, step, callId, name, arguments } }`，`--step 1.2` 的 bash 调用在事件里存在（seq 1145），按当前逻辑扫描应返回 1.2，但实例未推进。

**同源风险（一并修）**：`callText` 把 `data.name` 与 `arguments` 拼成文本，`isTaskStart`/`stepFromText` 会对**任意工具**的 arguments 匹配；发给子代理的 prompt/消息里出现 `specrune task start` 或 `--step 2.1` 时会被误判为命令（本会话 check-4 的 prompt 就含 `specrune task start`）。应只解析命令执行工具（bash）的 `arguments.command`。

**修复方向**：
1. `readCurrentStep` 支持 `SessionLogSnapshot`（取 `.events`），保留数组兼容。
2. 解析只认 `data.name === 'bash'` 的 `arguments.command`（或同时支持 `shell`/`exec` 命令类工具），其余工具忽略。
3. 补测试：`{ events: [...] }` 形状；send_message/subagent 的 message/prompt 含 `specrune task start`、`--step 2.1` 不误匹配。

- **R5-1 fix（Round 5，未 verified）**：`readCurrentStep` 支持 `SessionLogSnapshot`（`{ session, inheritedEventCount, events }`）——新增 `sessionEvents()` 认数组与 `.events` 两种形状；解析只认命令执行工具（`bash` / `shell` / `exec`）的 `arguments.command`，`send_message` / `subagent` 的 message/prompt 一律忽略（`commandText()` + `COMMAND_TOOLS`）。测试：`tests/host/workflowSteps.spec.ts` 新增「readSession 返回 SessionLogSnapshot（{ events }）时也能解析（R5-1）」「消息类工具里的 --step / task start 不误判（R5-1）」（含非命令工具带 `command` 字段的第二道保险），原有数组形状用例保留。变异：`sessionEvents` 退回只认数组 → `{ events }` 用例红；去掉工具名过滤 → 消息类用例红；两次恢复后 `shasum -a 256` 一致（`a4d0aeb7…`）。

### Round 5 — 2026-12-01

Diff: 本轮只核查真机验证发现的 R5-1 修复，不重审全部历史。workflow-lite 工作区 vs HEAD：45 项（30 修改 + 15 新增），R5-1 修复集中在 `src/host/workflowSteps.ts`（新增文件）与 `tests/host/workflowSteps.spec.ts`（新增文件，13 个用例）；相对 Round 4 只多这 2 个用例。SpecRune 工作区 vs HEAD：8 项（5 修改 + 3 新增），与 Round 4 相同，本轮未改。
Reviewer: bridge-check-5（独立核查；不采信 Round 5 预备记录，命令、变异与真实事件扫描均自行重跑）

核查范围:
- R5-1：`readCurrentStep` 对 DSH 真实 `SessionLogSnapshot` 的形状兼容；只解析命令类工具。
- 回归：R1-1（每轮重读）、R1-2（裸名边界）、R1-3 / R1-4（派生实例内存化）既有测试；两个调用点 `src/host/specruneTask.ts:127` 与 `src/host/rpc/follow.ts:59`。
- 验收第 7 条（当前步骤精确高亮 + 三层降级）在代码与测试层是否满足。

Commands:
- SpecRune `node --test plugins/dsh/test/` → **142 tests / 141 pass / 1 fail**；失败为 `plugins/dsh/test/package.test.mjs:150` 的 locate.js `/private/var` vs `/var`（基线）。
- workflow-lite `pnpm --config.verify-deps-before-run=false test` → **1922 tests / 1919 pass / 3 fail**；失败为 `tests/host/watchKit.spec.ts` 1、`tests/client/listView.spec.ts` 2（基线；单跑两文件确认 3 failed / 16 passed）。
- 聚焦 9 个 spec（workflowSteps / specruneTask / graphDerived / followTasks / deriveGraph / launchBlocked / launchProps / editor / triggers）→ **197/197 pass**；其中 `tests/host/workflowSteps.spec.ts` 单跑 13/13。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 0（1073 files，无 fix）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → 0。
- `specrune specs --check` → 1 个既有真错误（`.specrune/spec/plugins/dsh-plugin-conventions.md:L15` path-ref，基线），79 个文档示例。
- `git diff --name-only upstream/master..HEAD -- core/` → 空；`git status --porcelain core/` → 空（硬原则 1 ✓）。
- 工作树：SpecRune 8 项、workflow-lite 45 项，与开始时一致；`src/host/workflowSteps.ts` sha256 `a4d0aeb7fe1d956088b8c4e70e0a46f7c480b70d7bad2b333a297e511eea8d9f`。

形状兼容（独立脚本 `/tmp/r5-shape-check.mjs`，跑后删；直接 import `src/host/workflowSteps.ts`）:
- 数组形状 → `1.2`；`{ session, inheritedEventCount, events }` → `1.2`；snapshot 混合消息类工具 → `2.1`（不误判）；snapshot 只有消息类工具 → `null`；空 events / 缺 events / 非对象日志 → `null`；`arguments` 是对象时 → `3.1`。
- 真实会话 `da4fe86a`（2455 个事件，`~/.dsh/sessions/...`）：按 `SessionLogSnapshot` 喂入 → `9.9`（最后一条 bash 的 `--step 9.9`）；`write` 等非命令工具 arguments 里 4 处 `--step` 被忽略。
- 集成脚本（真实 `registerSpecruneFollow` + `DerivedRuns`，`readSession` 返回 snapshot）：1.1 → `1.1 running`；同 phase 推到 2.1 → `1.1/1.2 done、2.1 running`；完成 → 全 done；消息类工具里的 `--step 9.9` 全程未干扰。
- 集成脚本（snapshot + 裸名边界）：旧任务 `--step 2.3` → `specrune task start specrune-workflow-bridge`（无新 step）→ 节点 `2.1 running`（phase 降级），旧 2.3 未串入。
- DSH `cordis_inspect_query` 独立复核：`sessionQuery.readSession(sessionId): Promise<SessionLogSnapshot>`；`SessionLogSnapshot { session; inheritedEventCount; events }`；`tool/call` 的 data 为 `{ turn, step, callId, name: string, arguments: string }`——与修复假设一致。
- 真实事件形状：全部 SpecRune 会话里 121 条含 `specrune context` 的 `tool/call`，`arguments` 均为字符串、`name` 为 `bash`；另有 `create_goal` / `ask_user_question` / `write` 的 arguments 含 `--step` 字面量，修复后一律忽略。

Mutation checks（改一个文件 → 跑 `tests/host/workflowSteps.spec.ts` → 备份恢复并 `shasum -a 256` 校验）:
- `sessionEvents` 退回只认数组 → **1 failed**（正是「readSession 返回 SessionLogSnapshot（{ events }）时也能解析（R5-1）」）；恢复后 sha256 一致。
- `COMMAND_TOOLS` 加入 `send_message` / `subagent`（等价于去掉工具名过滤）→ **1 failed**（正是「消息类工具里的 --step / task start 不误判（R5-1）」）；恢复后 sha256 一致。
- 两次恢复后单跑 `tests/host/workflowSteps.spec.ts` → 13/13 pass。

逐条结论:
| id | 结论 | 关键证据 |
|---|---|---|
| R5-1 | **verified** | 两种形状独立脚本通过；真实 `SessionLogSnapshot` 签名经 inspect 复核；集成脚本在 snapshot 形状下推进 1.1→2.1；两条变异各自精确打红对应用例；恢复后 sha256 一致 |
| R1-1 | verified（回归） | `specruneTask.spec.ts:218`「同 phase 内步骤推进也跟上（R1-1）」通过；集成脚本 snapshot 形状 1.1→2.1 两次 apply |
| R1-2 | verified（回归） | `workflowSteps.spec.ts:157` 裸名用例通过；集成脚本 snapshot 形状下裸名 `task start` 边界后 phase 降级，旧 2.3 未串入 |
| R1-3 | verified（回归） | `graphDerived.spec.ts:395` 起「派生实例只在内存里」用例通过；`DerivedRuns` 路径未变 |
| R1-4 | verified（回归） | 同上：`runs/`、`instances.json`、`.workflow-lite` 不落盘断言通过 |
| 验收 7 | 代码/测试层满足 | 三层降级（step → phase → 不标）各有测试；R5-1 修复后 step 能从真实 snapshot 形状读出；真机复测待宿主重启 |
| 其余 finding | 沿用 Round 4 终态 | 本轮未重审；R3-2 / R3-3 / R4-1 为 minor deferred，R2-6 为 nit deferred |

调用点复核:
- `src/host/specruneTask.ts:127`：`readCurrentStep(deps.sessionQuery?.(), sessionId)`，`SessionQueryLike.readSession` 返回 `Promise<unknown>`，无形状假设。
- `src/host/rpc/follow.ts:59`：同一函数、同一透传方式；`graphDerived.spec.ts:334` 的「继续消息不带旧任务的步骤」通过。
- `src/index.ts:131-132`：`ctx.get('sessionQuery')` 强转为 `SessionQueryLike`；DSH 的 `readSession(SessionId)` 与 `readSession(id: string)` 运行时兼容（branded string）。

New: R5-2（minor，deferred）
### R5-2 · minor · src/host/workflowSteps.ts:101-114
Evidence: 命令类工具的 `arguments.command` 文本里若出现 `specrune context --mode phase --step N` 字面量（例如用 bash heredoc 写脚本 / 文档），仍会被当成真实执行过。实测本核查会话 `da4fe86a` 的 seq 132（创建 `/tmp/r5-shape-check.mjs` 的 heredoc，脚本内容含 `--step 1.2` / `3.1`），`readCurrentStep` 返回 `1.2`，而该命令并未执行。这是「从会话事件文本解析」的固有边界，不是 R5-1 修复引入；R5-1 已把误判面从「任意工具」收窄到「命令类工具的 command 文本」。真实 SpecRune 工作流的 step 命令由 agent 主动执行，常规路径不受影响。
- R5 deferred: 方案固有边界，超出 R5-1 修复方向；建议后续任务再评估（如只认命令开头 / 排除 heredoc / 由 SpecRune 直接上报 step），本轮不阻塞。

未验证项:
- **真机复测**：R5-1 的最终验收。修复要重新构建 fork `lib/` 并重启宿主才生效；宿主重启后由主会话按「用户决定」段验证：跑 `--step 1.2` 后实例高亮 Research（1.2），与 phase 降级可区分；「更新」时间随 assemble 推进。
- 风险提示（不在本轮 finding，前几轮既有设计）：`registerSpecruneFollow` 订阅所有会话，`tracked` 按图名去重。主会话与 implement/check 子代理会话同时跟随同一张图时，子会话的 `readCurrentStep` 通常回 `null`（子会话不执行 `specrune context`），会让图退回 phase，覆盖主会话的精确 step。真机复测时建议只保留主会话在任务里跑，或确认该行为可接受后再收尾。
- 本轮未编辑代码、规范或任务产物；只写本 ledger。变异已恢复（sha256 一致），临时脚本均在 `/tmp` 并在跑后删除；两侧工作树项数与开始时一致。

Candidate: green

## Verdict

**Round 5 — Verdict: green**（主会话确认，2026-12-01）。R5-1 已 verified（形状兼容 + 工具过滤 + 变异验证 + 真实形状脚本）；无新 blocker/major；R5-2 为 minor deferred（bash 命令文本里的字面量误判，文本匹配方案固有边界）。真机第一次验证已完成（派生图自动出现、实例、phase 降级、暂停/继续入口、不落盘）；step 精确高亮由代码/测试与 check-5 独立脚本验证，验收第 7 条不要求真机。剩余：验收第 11 条「暂停/继续真实 agent 行为」需用户手动点击验证；第 13 条归档后列表可见在归档后确认。

## 真机验证补充 — 暂停/继续按钮尝试（2026-12-01 10:19）

主会话用 cliclick 尝试点击工作流中心行上的「继续」按钮（派生图行，`SpecRune-与-workflow-lite-对接-...`），三次坐标点击均未触发 `follow/control`（会话文件无新 user 消息）；点击相邻行按钮时弹窗被关闭（坐标落在 backdrop）。原因未能区分「坐标未命中」与「按钮交互问题」。

结论：验收第 11 条「暂停后 agent 停，继续后接着做（真机）」仍需要用户在画布/工作流中心手动点击一次验证。暂停会 cancel 本验证会话正在运行的 agent（即当前回合），自动点击会中断收尾，因此不在无人值守时做。

其余真机项已完成：派生图自动出现、「跟随任务」分组、派生实例存在（6/14、Implement running）、暂停/继续按钮存在、画布无执行按钮、不落盘、按来源分组。

## 第 11 条真机验证 — 继续按钮（2026-12-01 10:57，重启后）

在 DSH NEXT（10:55 重启，加载 R5-1 修复后的 lib）的工作流中心「工作流」页，点击派生图行 `SpecRune-与-workflow-lite-对接-...` 的「继续」按钮：

- 会话事件 `agent/inbox/spliced`（seq 1706, 10:57:36）记录了插入的消息：
  `{"target":"next-turn","inserted":[{"content":[{"type":"text","text":"继续。当前任务 .specrune/tasks/12-01-specrune-workflow-bridge。（来自工作流画布）"}],"source":{"kind":"user"},"role":"user"}]}`
- 即「继续」按 host 逻辑把消息送达当前会话（source: user，来自工作流画布），验证继续路径可用。
- 消息未带「进行到步骤 X」——`follow/control` 的 step 解析返回 null（本次点击时点，会话最后一条 step 命令是 1.2，但 follow 的 readCurrentStep 未取到；不影响继续路径本身，属 R5-2 类边界）。

**暂停**：点击会 cancel 当前会话正在运行的 agent（即本验证回合），自动点击会中断收尾；需用户手动点一次「暂停」（agent 停）→「继续」（恢复）完成第 11 条。按钮与 host 逻辑有单测（`graphDerived.spec.ts` 的 R1-6 用例验证 stop/send 到正确会话）。

## 第 11 条 — 暂停按钮点击尝试（2026-12-01 12:08）

主会话用 cliclick 在画布顶栏与工作流中心行多次点击「暂停」（含精确坐标 3015,130 / 1720,430 等），均未产生 `turn/end` 或 `agent/inbox` 事件，`follow/control` 未被调用。同一行的「继续」按钮此前点击成功（消息送达），说明行按钮可点；暂停按钮的命中问题未定位（可能坐标/层叠/自动化限制）。

**R6-1（minor，deferred）**：`Launch` 顶栏的暂停按钮与工作流中心行的暂停按钮自动点击未触发，host 逻辑（`follow/control` → `sessions.stop` → `agent.cancel`）由单测 `graphDerived.spec.ts` R1-6 用例覆盖；继续路径已真机验证。真机「暂停后 agent 停」留给用户手动点击一次确认（会 cancel 当前验证会话）。

验收第 11 条记录：继续真机通过；暂停按钮存在 + host 单测覆盖，真实 cancel 未自动验证。

## 真机验证 — 归档后（2026-12-01 13:0x）

用户点击派生图行的「继续」按钮，会话收到：

> 继续。当前任务 .specrune/tasks/archive/2026-12/12-01-specrune-workflow-bridge，进行到步骤 1.2（Research）。（来自工作流画布）

两条验收由此真机通过：

- **第 7 条（step 精确高亮）**：消息带「进行到步骤 1.2（Research）」——`readCurrentStep` 从 DSH 真实的 `SessionLogSnapshot.events` 读到了 `--step 1.2` 并解析出步骤标题，R5-1 修复在真机生效；与 phase 降级（2.1）可区分。
- **第 12 条（归档任务仍出现）**：taskRef 已是 `.specrune/tasks/archive/2026-12/12-01-specrune-workflow-bridge`——归档后派生图仍在列表、实例仍跟随（扫 `tasks/archive/`），无需路径兜底。

第 11 条：继续路径再次真机通过（消息送达、带步骤与任务引用）；暂停仍未手动验证（R6-1 minor deferred，host 逻辑单测覆盖）。

## 第 11 条 — 暂停真机验证通过（2026-12-01 13:07）

用户点击派生图行的「暂停」按钮后，会话事件记录：

```
turn/end: {"turn":25,"reason":{"kind":"aborted","reason":{"kind":"user"}}}
```

即当前回合被 `agent.cancel({kind:'user'})` 中止——「暂停后 agent 停」真机通过；随后「继续」按钮发消息恢复新回合（turn 26），「继续后接着做」也通过。

**第 11 条完整通过。** 验收 16 条全部满足，R6-1 由本次真机验证关闭（暂停按钮点击可用，此前是主会话自动化点击未命中）。
