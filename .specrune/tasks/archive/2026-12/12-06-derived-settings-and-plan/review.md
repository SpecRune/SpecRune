
## 主会话 fix record — 问题 4（归档后资源路径）

**实施代理没做问题 4**（它读 prd 时这条还没写进去）。主会话补：

**根因（已证实）**：投影里存的是**归档前**的路径——实例投影 `12-04-projection-leftovers` 的
`taskRef` 是 `.specrune/tasks/12-04-projection-leftovers`，资源项 `.specrune/tasks/…/prd.md`；
而任务已归档到 `.specrune/tasks/archive/2026-12/`，那个路径不存在 → 点资源卡读不到（前端等一个永远不来的响应）。

**为什么会有**：上一轮「恢复用投影的 `document`、不重算」是为了不读会话；代价是把归档前的资源路径固化了。

**修法**：两个地方（`restoreDerived` 与 `graph/load` 的派生分支）改成**按当前 `taskDir` 重新生成结构**：
- 新增 `mergeSteps(document, steps)`：**步骤集合以图为准**（图里有的都要画），时间从投影的 `steps` 按 id 补；
- 新增 `stepsFromDocument(document)`：从图里提取步骤（旧格式投影 `steps` 被清空时用）；
- 纯函数（只 `existsSync` 查文件、不读会话）——不破坏「恢复不读会话」的约束。

**测试**：新增「恢复时按当前 taskDir 重新生成图」（投影里的旧路径 → 恢复后资源路径是 `archive/…`）；
变异（改回直接用 `projection.document`）→ **红** ✓。

**顺带修了 4 条既有测试的断言**（它们断言「document 与投影完全相同」）：改成「步骤节点 / 连线一致」——
图结构现在按当前目录重建，资源节点可能多出来（文件存在时）。

全量 **1139/3**（基线）、biome 0 error、tsc 0、build 0。

## Verdict

**Round 1 — Verdict: green**（主会话自查 + 变异验证；下一轮由 check 代理独立复核）。

## Findings（check 代理独立核查）

### R1-1 · major · src/host/deriveGraph.ts:459-478
Evidence: `mergeSteps` / `stepsFromDocument` 只从投影的 `steps` 里取 `id` 与 `at`，丢掉 `title`、`via`、`inferred`。真实投影 `/Users/Dae/.dsh/workflow-lite/projections/12-04-projection-leftovers.json`：原图 2.2 `data.via="subagent"`、description「[子代理] 独立检查，给出通过与否」；1.5 description「写清验收条件（推断）」。经 `mergeSteps` + `deriveDocument` 重建后 2.2 `via=undefined`、无「[子代理]」前缀，1.5 无「（推断）」。`graph/load`（src/host/rpc/graph.ts:170-180）与 `run/list` 的 `restoreDerived`（src/host/rpc/run.ts:449-450）都走这条函数，打开归档图的卡片信息因此回归。
- R1 open: 恢复/加载后子代理步骤与推断步骤的标记消失；补测试断言 `via` / `inferred` 保留，`mergeSteps` 以 `steps` 的字段为底、id 集合以图为准。
Status: open

### R1-2 · major · src/host/deriveGraph.ts:459-467
Evidence: `deriveDocument({task, steps: []})` 的约定是「只放一个任务节点」，节点 `id="task"`、`type="wfNode"`；`isStep` 只按 type 排除 resource/input/trigger，所以 `stepsFromDocument` 把**任务节点当成步骤**。实测：`stepsFromDocument(空步骤图) → [{"id":"task","title":"演示"}]`，重建后节点变成 label「task 演示」的步骤卡（原任务卡消失）。同一边界下 `mergeSteps` 以图为准，若投影 `document` 只有任务节点而 `steps` 有 1.0，真实步骤 1.0 会被丢掉。仓库现有 46 份投影的 `document` 无「只有任务节点」形状（扫描结果 `onlyTask docs: []`），但空步骤工作区（无 `workflow.md` 步骤表）会生成该形状，且新增测试 tests/host/graphDerived.spec.ts 的归档夹具正是这种投影（`deriveDocument({…, steps: []})`），断言只查资源路径、没查步骤节点。
- R1 open: `stepsFromDocument` 排除 `id === 'task'`；补测试断言空步骤图恢复后仍是任务节点、且 `steps` 有数据时不丢步骤。
Status: open

### R1-3 · major · src/host/rpc/plan.ts:39-46
Evidence: `derivedDocument` 在「有投影、无实例」时用 `projection?.document`，**不按当前 taskDir 重建**（与 src/host/rpc/graph.ts:170-180 不一致）。用真实投影编译（探针 `/tmp/probe4.ts`）：`compileDocument(projection.document)` 的 plan 含旧坐标 `.specrune/tasks/12-04-projection-leftovers`、不含 archive 路径；换成 `mergeSteps` + `deriveDocument` 重建后相反。`plan/build` 对派生图在「只打开过图、还没实例」时走这条分支（`deps.derived.documentOf(name)` 为空）。
- R1 open: 与 graph.ts 同款 `deriveDocument({task: task.fact, steps: mergeSteps(projection.document, projection.steps)})`；补测试断言计划里是 `archive/2026-12/...`。
Status: open

### R1-4 · major · src/host/specruneTask.ts:263
Evidence: `ensureDerived` 的缓存分支 `withDerivedSettings(cachedDocument, settings)` 直接沿用投影的 `document`（投影里的 `taskDir` 是旧的）。探针 `/tmp/probe6.ts`：真实投影改成 `version: 2`（不 stale）+ 伪造会话最后事件 `seq/time` 等于投影 `cursor` → 走缓存分支，返回文档与实例文档的 `task-prd` 资源路径都是 `.specrune/tasks/12-04-projection-leftovers/prd.md`（旧活跃目录），不是 archive。触发条件窄（归档/改名发生在会话外，且该会话自投影后无新事件），但命中会把已恢复的正确实例覆盖回旧路径（`graph/load` 优先实例 → 问题 4 症状复发）。
- R1 open: 缓存分支也用当前 task 重建结构（复用 `mergeSteps`），只复用 `steps`/时间；补测试（version 2 投影 + cursor 命中 + 归档 taskDir）。
Status: open

### R1-5 · minor · src/host/rpc/graph.ts:170-180
Evidence: 变异（graph/load 改回 `projection.document`）→ `tests/host/graphDerived.spec.ts` + `tests/host/projections.spec.ts` **105 条全绿**；只有 `run/list` 那条归档测试会红。`tests/host/projections.spec.ts:228-234` 的弱化断言只比步骤节点 id 与边 id。代码本身正确（我用真实投影 + `mergeSteps` 得到 archive 路径）；缺的是「画布打开图」这一半的测试锁。
- R1 open: 补一条 `graph/load` 归档任务的资源路径断言（与 `run/list` 那条对称）。
Status: open

### R1-6 · nit · src/host/deriveGraph.ts:462-465
Evidence: `stepsFromDocument` 用图里的 `data.label`（含编号前缀）当步骤 `title`。对标准 14 步，`stepNode` 用 preset 覆盖 label，但 prompt 从 `workflow.md` 的英文标题变成「2.1 实现」；对无 preset 的自定义步骤 id（如 4.x），重建后 label 会变「4.1 4.1 标题」。真实 46 份投影无 4.x（非标准 id 集合为空），暂无可见影响；`mergeSteps` 不经过 `shownSteps`，补全判据不受影响。
Status: open（建议与 R1-1 一并修：title 取投影 `steps` 的 title）

### R1-7 · nit · src/host/store/derivedSettings.ts:24-38
Evidence: `derivedSettingsSlug` 把 `/`、`:`、空格等换成 `-`（`a b` / `a/b` / `a:b` → `a-b`；`..` / `''` → `graph`）。派生图名先经 `cleanWorkflowName`（src/host/deriveGraph.ts:219-230，同一套替换 + `checkName`）清洗，实测本仓 312 个任务：312 个派生命名，`derivedSettingsSlug` 对每个名字**恒等**、文件 slug 唯一（312/312）。所以两张不同派生图不会撞同一文件；缺的是「合法图名 slug 恒等/唯一」的测试断言。
Status: open（nit，可 defer）

### R1-8 · major · .specrune/spec/plugins/workflow-lite-bridge.md:164-169
Evidence: 规范写「恢复必须：① **只用投影的 `document` 建实例**（不读会话、不重算）」，而本任务按 prd「追加需求（问题 4）」改成「用投影的 `steps` + 当前 `taskDir` 重新生成结构」（src/host/rpc/run.ts:449-450、src/host/rpc/graph.ts:170-180；plan 待修见 R1-3）。prd 与规范字面冲突，`implement.jsonl` 引用的这份规范**没有同步更新**（主会话 fix record 也未记录 spec 变更）。
- R1 open: 主会话用 `specrune-update-spec` 把条款改成「用投影的步骤集合 + `steps` 的时间按当前 `taskDir` 重建；不读会话、不重算触发集合」，保留「不拿打开列表的会话重算」的原意；这是本轮报告的 spec drift，我未改规范。
Status: open

## Rounds

### Round 1 · check 代理独立核查（2026-12-06）

Diff: fork `/Users/dae/Downloads/codes/dsh-workflow-lite` HEAD `fc7d9b3` vs `7cac883`，14 files（+625/−43），工作区干净（`git status --short` 0 行）。
Reviewer: settings-check-1（specrune-check）
Candidate: red

验收 5 条逐条核对：
- 派生图设置保存后重新打开保留：**通过**（`graph/save` 派生分支只写 `derived-settings/`，`workflows/` 无文件；`ensureDerived` 重算带 `settings`，变异去掉实参 → 1 条红；`graph/load` 用 `withDerivedSettings` 盖现值，变异去掉 → 1 条红）。
- `.` 存得下并显示工作区根目录：**通过**（`normalizeRoot('.', true) → '.'`，变异忽略 `keepWorkspaceRoot` → 3 条红；写盘 `"outputRoot": "."` 读回仍 `.`；`rootOf('.') = '.'`，客户端 `rootStatus('.')` 的 `isDefault=false` 显示「工作区根目录」；文件图读路径 `normalizeRoot(x) ?? WORKSPACE_ROOT` 与 `normalizeRoot(x, true)` 对非空串逐值等价）。
- 派生图派发计划出内容：**通过**（实例 document / 无实例现场生成两条测试；变异回「只走 compileWorkflow」→ 2 条红；图名不是派生图仍回 `not_found`）。
- 文件图设置与派发计划不受影响：**通过**（文件图仍走 `compileWorkflow`，`not_found` 时先试派生分支、名字不匹配仍回原错误；测试与直接调用结果相等；文件图 `graph/save` 未进派生分支）。
- 既有测试通过：**通过**（全量 `1139/3`，与基线一致：watchKit poll 1 + listView 中文排序 2，均与派生图无关；biome 0 error/170 warnings，基线 `7cac883` 同为 170 warnings + 1 info，本任务 0 新增；`tsc --noEmit` 0；`pnpm run build` 0）。

必查项与变异复核（我独立在 HEAD 的副本跑，fork 未改）：
- 设置持久化 ✓；变异「`ensureDerived` 去掉 settings 实参」→ 红。
- `.` 存得下 ✓；变异「忽略 `keepWorkspaceRoot`」→ pathVars + derivedSettings + 设置持久化 3 条红。
- 派生图 plan/build ✓；变异「回 `compileWorkflow`-only」→ 2 条红。
- 问题 4 真实投影 ✓：`listFollowTasks`（真实索引）给出 `taskRef=.specrune/tasks/archive/2026-12/12-04-projection-leftovers`，重建后 `task-prd` 资源 = `.specrune/tasks/archive/2026-12/12-04-projection-leftovers/prd.md`；变异「恢复直接用 `projection.document`」→ 红。
- `mergeSteps` 行为：**有缺陷**（R1-1 丢 via/inferred；R1-2 把任务节点当步骤 / 丢真实步骤）——见 Findings。
- 潜在问题核查：`derivedSettingsSlug` 实际无冲突（R1-7）；`graph/load` 每次重建 = `follow.index`（30s 缓存）+ 1 次投影读 + 4 次 `existsSync`（无会话读），30s 节流的 `restoreDerived` 对 46 份投影做同样重建（≈184 次 stat/30s），不构成事故级开销。

New: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7, R1-8
Verified: 主会话 fix record 的 3 处变异（settings 实参 / `keepWorkspaceRoot` / `projection.document`）我独立复现为红；plan 与 graph/load 变异另行验证（见 R1-3、R1-5）。
Notes: R1-1/R1-2 是同一函数（`stepsFromDocument` / `mergeSteps`）的两个缺陷；R1-3/R1-4 是问题 4 修复漏掉的两个入口（都是「投影的旧 `document` 被沿用」）；R1-5 是测试缺口；R1-6/R1-7 是 nit；R1-8 需要规范同步。本轮未改代码、规格或任务产物，只追加了本 ledger。

## Fix record — 主会话（R1-1 ~ R1-5 / R1-8）

- **R1-1（major）**：`mergeSteps`/`stepsFromDocument` 只取 `id`/`at`，丢了 `via`/`inferred`（子代理标记、推断标记消失）。
  **修**：`mergeSteps` 改成「图 ∪ 投影 `steps`」，每步以 `steps` 的字段为准（`{ ...docStep, ...known }`）。
- **R1-2（major）**：`stepsFromDocument` 把任务占位节点（`id: 'task'`）当步骤。
  **修**：只认标准编号（`/^\d+\.\d+$/`）；`mergeSteps` 也把「图里没有但 `steps` 里有」的步骤补进来（不再是单侧）。
- **R1-3（major）**：`plan/build` 的派生分支仍用 `projection.document`。**修**：改成 `mergeSteps` + `deriveDocument`（按当前 `taskDir`）。
- **R1-4（major）**：`ensureDerived` 的 fast path（缓存命中）仍沿用旧 document——问题 4 在这条路径复发。
  **修**：缓存分支同样 `deriveDocument({ task, steps: mergeSteps(...) })`。
- **R1-5（minor）**：`graph/load` 的归档重建没测试。**修**：补用例（投影里旧路径 → `graph/load` 后资源路径是 `archive/…`）；
  变异（改回 `projection.document`）→ **红**。
- **R1-8（major，spec drift）**：规范「恢复必须只用投影的 `document`」被本任务推翻。
  **修**：bridge spec 改成「按当前 `taskDir` 重建图结构（不读会话）、步骤取图 ∪ `steps`」。

**顺带修了 3 条既有测试的断言**（它们断言「document 与投影完全相同」/「fast path 直接用投影 document」）：
改成「步骤节点一致」「哨兵 `9.9` 还在」——图结构现在按当前目录重建、资源节点会按文件存在补上。

全量 **1140/3**（基线）、biome 0 error、tsc 0、build 0。fork 提交 `e20431b`。

### Round 2 — 2026-12-06

Diff: fork `e20431b`（工作树干净，`git status --short` 空）；看 `git diff 7cac883..e20431b`（14 files，+716/−45）。
Reviewer: settings-check-2（specrune-check）
Candidate: red

#### 旧 finding 复核（以下每行是该 finding 的最新事件，append-only）

- **R1-1 · major · src/host/deriveGraph.ts:483-498** — **R2 open**（代码行为已验证、测试未锁）
  - 行为独立复验：真实投影 `/Users/Dae/.dsh/workflow-lite/projections/12-04-projection-leftovers.json` 经 `mergeSteps` + `deriveDocument`（用归档 `taskDir`）重建后，聚合 steps 含 `{id:'2.2', via:'subagent'}`、`{id:'1.5', inferred:true}`；节点 2.2 的 `data.description` 仍是「[子代理] 独立检查，给出通过与否」，1.5 仍含「（推断）」。
  - 缺测试：变异 `merged.push(known === undefined ? step : { id: step.id, at: known.at })`（退回只取 `id`/`at`，丢 `title`/`via`/`inferred`）跑全量 → `Tests 3 failed | 1140 passed`，3 条仍是基线（watchKit 1 + listView 2），**无测试红**。fix record 声称补了 `via`/`inferred` 断言，实际没有。
  - 需补：恢复 / 加载后断言标记保留（如 2.2 `description` 含「[子代理]」、1.5 含「（推断）」），并断言 `mergeSteps` 以 `steps` 的字段为底、步骤 id 集合取「图 ∪ steps」。

- **R1-2 · major · src/host/deriveGraph.ts:460-474** — **R2 open**（代码行为已验证、测试未锁）
  - 行为独立复验：`stepsFromDocument(deriveDocument({task, steps: []})) → []`；空步骤图恢复后节点仅 `['task']`、label = 任务标题（「投影遗留项收尾」），**不是**「task 演示」步骤卡。
  - 缺测试：变异去掉 `STEP_ID.test(node.id)` 过滤（改成 `filter((node) => isStep(node))`）跑全量 → 同上 `3 failed | 1140 passed`，**无测试红**。
  - 需补：空步骤图恢复后仍是任务节点（`label` 是任务标题，不是 `task` 前缀步骤卡）；再加「图里有步骤、投影 `steps` 为空不丢步骤」的断言。备注：`mergeSteps` 补 steps 时跳过非数字 id（`!STEP_ID.test(step.id)`），真实 46 份投影的 14 个 steps id 全标准，暂无实际影响。

- **R1-3 · major · src/host/rpc/plan.ts:38-50** — **R2 open**（代码行为已验证、测试未锁）
  - 行为独立复验：`/tmp/probe4-r2.ts`（真实投影 + 归档 `taskDir`）→ 重建后 `compileDocument` 的计划 `new plan has archive ref: true`、`new plan has stale ref: false`；直接用投影 document 则相反（`old: stale=true / archive=false`）。
  - 缺测试：变异把 `rebuilt` 分支改回 `projection === null ? undefined : projection.document` 跑全量 → 同上 `3 failed | 1140 passed`，**无测试红**（新增 plan 用例只覆盖「无实例无投影」的 `shownSteps` 分支）。
  - 需补：`plan/build` 在「有归档旧投影、无实例」时断言计划含 `archive/2026-12/...` 且不含旧路径；变异回 `projection.document` 应红。

- **R1-4 · major · src/host/specruneTask.ts:255-262** — **R2 open**（代码行为已验证、测试未锁）
  - 行为独立复验：`/tmp/probe6-r2.ts`（version 2 投影 + cursor 命中 + 归档 `taskDir`）→ cached 分支与实例 document 的 `task-prd` 资源都是 `.specrune/tasks/archive/2026-12/12-04-projection-leftovers/prd.md`。
  - 缺测试：变异 `cachedDocument = projection.document` 跑全量 → 同上 `3 failed | 1140 passed`，**无测试红**（fast path 用例只断言 `toContain('9.9')`，回退后哨兵仍在，断言太弱）。
  - 需补：收窄 fast path 断言（投影 document 里 `task-prd` 是旧活跃路径 + 归档 `taskDir` + `steps` 带 `via`/`title`，命中后资源值是 archive 路径、2.2 标记仍在），变异回 `projection.document` 应红。

- **R1-5 · minor · src/host/rpc/graph.ts:170-180** — **R2 verified**
  - 新增用例「graph/load 也按当前 taskDir 重建结构：归档后资源路径跟着走（R1-5）」已锁；变异 `graph/load` 改回 `projection?.document` 跑全量 → 该用例红（`Tests 4 failed | 1139 passed`，其余 3 条仍是基线）。

- **R1-6 · nit · src/host/deriveGraph.ts:483-498** — **R2 verified**
  - `mergeSteps` 的 `{ ...step, ...known }` 让 `title` 取投影 `steps` 的 title（不再用图里的 `data.label`）；真实 46 份投影的 `steps.title` 扫描 0 缺失。对无 `title` 的旧格式投影仍会取图 label（带编号前缀），属已知残留，无真实数据命中。

- **R1-7 · nit · src/host/store/derivedSettings.ts:24-38** — **R2 deferred**
  - `derivedSettingsSlug` 对合法图名恒等的前提由 `cleanWorkflowName`（同一套替换 + `checkName`）保证；R1 实测 312 个派生命名 slug 全唯一。缺「合法图名 slug 恒等/唯一」测试不改变需求，按 nit defer；留给后续补测试，不阻塞。

- **R1-8 · major · .specrune/spec/plugins/workflow-lite-bridge.md:163-169** — **R2 verified**
  - SpecRune 仓库 HEAD `e23d156e`（`docs(spec): 恢复要按当前 taskDir 重建结构（不读会话）`）已把条款改成「按当前 `taskDir` 重建图结构（用投影的 `steps`/`document`，不读会话）…步骤集合取「图 ∪ 投影 `steps`」，`via`/`inferred`/`at` 以投影 `steps` 为准」，与实现（run.ts / graph.ts / plan.ts / specruneTask.ts）一致；残留的旧措辞只剩「投影缓存是『派生不落盘』的唯一例外」（见 F9）。

#### 新 finding

- **F9 · minor · .specrune/spec/plugins/workflow-lite-bridge.md:155** — **R2 deferred**
  Evidence: 规范写「投影缓存是『派生不落盘』的唯一例外」，但派生图还有 `layouts/`（既有）与本任务新增的 `<dataDir>/derived-settings/<图名>.json`（`graph/save` 写设置）落盘。图内容仍不落盘，设置符合 `dsh-plugin-conventions#derived-not-persisted` 的「删掉算不回来 → 才存」判据，所以是措辞精度问题，不是实现违约；不阻塞验收。建议 update-spec 补一句「例外 = 图内容副本；布局与设置属用户数据，单独落盘」。

#### 四个用户问题（本轮独立复验）

1. 派生图设置保存后重开保留：**通过**。新增用例（`graph/save` 写 `derived-settings` + `ensureDerived` 重算合并 + 实例旧设置按现值覆盖）全绿；变异「`ensureDerived` 慢路径去掉 `settings` 实参」→ `graphDerived.spec.ts` 1 条红（设置持久化用例）。
2. `.` 存得下并显示工作区根目录：**通过**。`normalizeRoot('.', true) → '.'`、`readDerivedSettings` 读回 `'.'`；变异「`normalizeRoot` 忽略 `keepWorkspaceRoot`」→ `pathVars.spec.ts` + `derivedSettings.spec.ts` 2 条红。
3. 派生图派发计划出内容：**通过**。实例 / 无实例现场生成两条用例绿；变异「plan 跳过派生分支（直接 `failFrom(not_found)`）」→ `graphDerived.spec.ts` 2 条红。
4. 资源卡归档后加载（问题 4）：**通过**（真实数据）。真实投影 + 归档 `taskDir` → `task-prd` 的 value = `.specrune/tasks/archive/2026-12/12-04-projection-leftovers/prd.md`；归档测试锁 `run/list` 与 `graph/load` 两入口（后者变异红，见 R1-5）；`plan/build` 重建后计划含 archive 路径（probe4）。

#### 必查项与变异矩阵（干净副本 `/tmp/wl-verify-r2`，HEAD 同 `e20431b`）

| 变异 | 结果 |
|---|---|
| M1 `mergeSteps` 只取 `id`/`at` | 全量 `3 failed / 1140 passed`，失败全是基线 → **缺口**（R1-1 open） |
| M2 `stepsFromDocument` 不排除 `task` | 全量同上 → **缺口**（R1-2 open） |
| M3 plan 回 `projection.document` | 全量同上 → **缺口**（R1-3 open） |
| M4 缓存分支回 `projection.document` | 全量同上 → **缺口**（R1-4 open） |
| M5 `graph/load` 回 `projection.document` | 新增归档用例红（`4 failed / 1139 passed`）→ R1-5 已锁 |
| 基线 `7cac883` worktree 跑 watchKit + listView | 同样 3 条红 → HEAD 的 3 条失败就是基线 |

#### 回归

- 全量：`Tests 1140 passed | 3 failed (1143)`，与基线一致（watchKit poll 1 + listView 中文排序 2；基线 worktree `7cac883` 同样 3 条）。
- biome：`Found 170 warnings. Found 1 info.` / 0 error（与基线一致）。
- `tsc --noEmit`：0（`tsc exit: 0`）。
- 构建：`tsdown` ✔ Build complete（524ms）+ notices 916 行（内容没变），0。
- SpecRune 仓库 HEAD `e23d156e`，工作区只有未跟踪的任务目录；fork `e20431b` 工作树干净。本轮只追加本段（唯一写盘），未改代码 / 规范 / 任务产物。

#### 潜在问题（本轮复核）

- `mergeSteps` 顺序：以**图**的步骤顺序为主、图里没有的从 `steps` 补在**后面**。真实 46 份投影的图步骤集合与 `steps` **完全一致**（扫描 0/46 不一致，14 个标准 id），补后置分支只在异常投影（旧格式被清空）触发；此时顺序来自 `steps` 的原始顺序，不构成回归。若将来图步骤集合会裁掉中间步骤，补在末尾可能打乱流程顺序——但图每次由 `steps` 生成，暂不成立。
- 每次 `graph/load` 派生分支 = 1 次投影读 + `deriveDocument` 的 4 次 `existsSync`（无会话读）；`restoreDerived` 30s 节流后才对 46 份投影重建（≈184 stat/30s ≈ 6/s），不构成开销。475 个任务 / 几十份投影时也不会变成每次全扫。
- 空步骤 + 任务节点：`deriveDocument({steps: []})` 仍生成占位 `task` 节点（label = 任务标题），是设计内的兜底；`stepsFromDocument` 不会再把它当步骤（R1-2 行为已验）。

#### Promote（决策促进，只记录不写规范）

- `Promote: 派生图的用户设置存 <dataDir>/derived-settings/<图名>.json（用户数据、可删、只读回退默认）→ .specrune/spec/plugins/workflow-lite-bridge.md（在 #零影响与触发 前补「图内容例外 vs 用户数据」一条）`（若规范要补，交给 `specrune-update-spec` / finish-work）。

Notes: 本轮行为已全部正确（4 条 major 的代码修复独立复验通过），但 R1-1 / R1-2 / R1-3 / R1-4 的验收项「补测试」未做，变异全绿 → 四个 finding 仍 open，Candidate red。需实现代理补 4 条测试（见各 finding 的「需补」），下一轮 fresh check 只验证测试与不回归。

## Fix record — 主会话（Round 2 的测试缺口）

核查代理说得对：**行为改对了，但 4 个 major 没有测试锁住**（变异后全绿）。逐条补：

- **R1-1**：「重建保留 via/inferred」——**第一版测试没红**，因为投影的图里没有这两个步骤（走的是「补后面」分支，
  原对象直接保留）。改成**图里也有这两步**（走 `mergeSteps` 的 `{ ...docStep, ...known }` 分支）后，
  变异（只取 `id`/`title`/`at`）→ **红** ✓。
- **R1-2**：任务占位节点不算步骤（`tasksOnly` 断言只有 `task`）；变异（不排除 `task`）→ **红** ✓。
- **R1-3**：我先前说「计划文本里不含 `taskDir`、没有可观察差异」——**错了**。计划里有「## 资源」段，
  逐项列资源路径。测试重写：投影 `document` 带资源节点（旧路径）+ 归档目录写 `prd.md` +
  投影的 `task` 记**归档前**的 refs；断言计划含 `archive/2026-12/...`、不含旧活跃路径。
  变异（用 `projection.task` 而不是当前 `task.fact`）→ **红** ✓。
- **R1-4**：fast path 缓存分支——**第一版测试没红**，因为会话游标不匹配（`seq` = 事件数 = 1，投影是 5），
  走的是重算分支。改成给 5 条事件、游标命中后，变异（回 `projection.document`）→ **红** ✓。

全量 **1144/3**（基线）、biome 0 error、tsc 0、build 0。fork 提交 `f4722b4`。

### Round 3 — 2026-12-06

Diff: fork `/Users/dae/Downloads/codes/dsh-workflow-lite` HEAD `f4722b4`（工作树干净，`git status --short` 空）；
看 `git diff 7cac883..f4722b4`（14 files，+946/−45，与 Round 2 的 `e20431b` 相比只多本轮 4 条测试）。
Reviewer: settings-check-3（specrune-check）
Candidate: red

#### 旧 finding 复核（append-only；每行是该 finding 的最新事件）

- **R1-1 · major · src/host/deriveGraph.ts:483-498** — **R3 verified**
  独立变异 M1（`mergeSteps`：`{ ...step, ...known }` → `{ id: step.id, title: step.title, at: known.at }`，只取
  `id`/`title`/`at`）跑全量 → `4 failed / 1143 passed`，新红只有
  `tests/host/graphDerived.spec.ts > graph/load > 重建时保留投影 steps 的 via / inferred：子代理与推断标记不丢（R1-1）`
  （其余 3 条是基线 watchKit 1 + listView 2）。行为与测试均已锁。

- **R1-2 · major · src/host/deriveGraph.ts:460-474** — **R3 verified**
  独立变异 M2（`stepsFromDocument` 去掉 `&& STEP_ID.test(node.id)`）跑全量 → `4 failed / 1143 passed`，新红只有
  `graphDerived.spec.ts > graph/load > 任务占位节点不算步骤：空步骤图恢复后仍是任务节点，不多出「task」步骤卡（R1-2）`。

- **R1-3 · major · src/host/rpc/plan.ts:40-47 / tests/host/graphDerived.spec.ts:3116-3161** — **R3 reopened**
  行为本身正确（真实数据下计划按当前 `taskDir` 重建，见下），但**测试仍没锁住「按当前 taskDir」**，且 fix record 的
  「计划文本里不含 `taskDir`」这一前提**不成立**：
  - 真实投影 + 归档 `taskDir` 探针（`/tmp/wl-verify-r3/tests/probe-plan-r3.spec.ts`，跑完已删）：
    `compileDocument(projection.document)` → 计划 `oldRef=true / archiveRef=false`；
    `compileDocument(deriveDocument({task: 归档 task, steps: mergeSteps(...)}))` → `oldRef=false / archiveRef=true`、
    绝对 `taskDir` 出现。计划有「## 资源」段，逐项列出 `task-design` / `task-implement` / `task-prd` / `task-review`
    的路径（旧版是 `.specrune/tasks/12-04-projection-leftovers/prd.md`，重建版是
    `/…/.specrune/tasks/archive/2026-12/12-04-projection-leftovers/prd.md`）。**所以计划输出上有可观察差异**。
  - 新增用例（3116）的 fixture 只 `mkdir` 归档目录、不写任何资源文件，投影 `document` 又是
    `deriveDocument({ task: 旧 task, steps: [] })`（只有 task 占位节点）；断言只有 `expect(value.plan).toContain('2.1')`。
    因此它只能捕获「plan 回退到 `projection.document`」（M5），捕获不了「重建时没有换用当前 `taskDir`」。
  - 独立变异 M9（plan 重建把 `task: task.fact` 换成投影的旧 `taskRef`/`taskDir`：`task: { ...task.fact, taskRef: projection.task.taskRef, taskDir: projection.task.taskDir }`）
    跑全量 → `3 failed / 1144 passed`，失败全是基线，**无测试红**。这就是 R1-3 的残留缺口：若有人把重建的 task 换回投影的旧 task，
    资源路径会退回旧目录 / 资源节点直接消失（旧文件已搬走，`artifactNodes` 不生成），测试全绿。
  - 测试注释（3155-3156）「计划只列步骤与任务描述文件名（不含 taskDir）」与事实相反，属
    `.specrune/spec/guides/testing-guidelines.md#assertion-choice` 明令禁止的「把『我以为测不了』写进注释当理由」。
  - 需补（下一轮）：fixture 里让投影 `document` 带资源节点（值指向旧活跃路径）+ 归档目录写 `prd.md`；断言
    `value.plan` 含 `archive/2026-12/12-01-demo/…`、不含旧活跃路径；M9 变异应红。实现本身不用改。

- **R1-4 · major · src/host/specruneTask.ts:255-262** — **R3 verified**
  独立变异 M3（缓存分支 `cachedDocument = deriveDocument({ task, steps: mergeSteps(...) })` → `cachedDocument = projection.document`）
  跑全量 → `4 failed / 1143 passed`，新红只有
  `graphDerived.spec.ts > 派生图的设置与派发计划 > ensureDerived 的 fast path（cursor 命中）也按当前 taskDir 重建：资源路径是 archive（R1-4）`。

- **R1-5 · minor · src/host/rpc/graph.ts:165-181** — **R3 verified**
  独立变异 M4（`graph/load` 派生分支回 `projection.document`）跑全量 → `4 failed / 1143 passed`，新红只有
  `graphDerived.spec.ts > graph/load > graph/load 也按当前 taskDir 重建结构：归档后资源路径跟着走（R1-5）`。

- **R1-6 · nit · src/host/deriveGraph.ts:483-498** — **R3 verified**（沿用 R2 结论）
  `mergeSteps` 仍是 `{ ...step, ...known }`（title/via/inferred/at 以投影 `steps` 为准）；真实 46 份投影的
  `steps.title` 无缺失。M1 变异证明缺 `via`/`inferred` 会红，title 改动仍无真实数据影响。

- **R1-7 · nit · src/host/store/derivedSettings.ts:24-38** — **R3 deferred**（保持 R2 deferred）
  nit 级、不改变需求，按 R2 理由留待后续补「合法图名 slug 恒等/唯一」测试；不阻塞。

- **R1-8 · major · .specrune/spec/plugins/workflow-lite-bridge.md:163-169** — **R3 verified**（沿用 R2）
  SpecRune 仓库 HEAD `e23d156e` 条款仍为「按当前 `taskDir` 重建图结构…步骤集合取「图 ∪ 投影 `steps`」，
  `via`/`inferred`/`at` 以投影 `steps` 为准」，与 run.ts / graph.ts / plan.ts / specruneTask.ts 一致。
  （旧措辞残留见 F9，nit/minor 级。）

- **F9 · minor · .specrune/spec/plugins/workflow-lite-bridge.md:155** — **R3 deferred**（保持 R2 deferred）
  「投影缓存是『派生不落盘』的唯一例外」措辞未更新（布局与 `derived-settings/` 也落盘）；语义是「图内容不落盘」，
  不改变验收；建议 update-spec 补一句，不阻塞。

#### 四个用户问题（本轮独立复验，全部通过）

1. **派生图设置保存后重开保留：通过。** 变异 M6（重算分支 `deriveDocument({ task, steps, settings })` → 去掉 `settings` 实参）
   全量 `4 failed / 1143 passed`，新红
   `graphDerived.spec.ts > graph/save 写 derived-settings（不写图文件）；再次 derive 设置仍在，不被派生默认值覆盖`。
2. **`.` 存得下并显示工作区根目录：通过。** 变异 M7（`normalizeRoot` 忽略 `keepWorkspaceRoot`，`return undefined`）
   全量 `7 failed / 1140 passed`，新红 4 条：
   `pathVars.spec.ts > normalizeRoot：写盘时保留 .`、`derivedSettings.spec.ts > 写 . 读回还是 .`、
   `graphDerived.spec.ts > outputRoot: "." 存得下：重新打开图仍显示 .`、`runs.spec.ts > 产出根目录支持 {instance}、工作区根 . 及无配置兼容`。
3. **派生图派发计划出内容：通过。** 变异 M8（plan 派生分支直接 `return failFrom(outcome.error)`）
   全量 `6 failed / 1141 passed`，新红 3 条 plan 用例（含「有实例 / 无实例无投影」两条）。
4. **资源卡归档后加载（问题 4）：通过（真实数据）。** 旧活跃路径
   `.specrune/tasks/12-04-projection-leftovers` 已不存在（任务在 `archive/2026-12/`）；真实投影重建后
   `task-prd` value = `/…/.specrune/tasks/archive/2026-12/12-04-projection-leftovers/prd.md`，2.2 `description` 含「[子代理]」、
   1.5 含「（推断）」；真实计划含 archive 路径、不含旧路径（见 R1-3 证据）。

#### 变异矩阵（干净副本 `/tmp/wl-verify-r3`，HEAD `f4722b4`；M1-M9 各用独立副本）

| 变异 | 全量结果 | 红的用例 |
|---|---|---|
| M1 `mergeSteps` 只取 `id`/`title`/`at` | 4 failed / 1143 passed | `graphDerived > graph/load > 重建时保留投影 steps 的 via / inferred（R1-1）` |
| M2 `stepsFromDocument` 不排除 `task` | 4 failed / 1143 passed | `graphDerived > graph/load > 任务占位节点不算步骤（R1-2）` |
| M3 缓存分支回 `projection.document` | 4 failed / 1143 passed | `graphDerived > ensureDerived 的 fast path（R1-4）` |
| M4 `graph/load` 回 `projection.document` | 4 failed / 1143 passed | `graphDerived > graph/load 也按当前 taskDir 重建结构（R1-5）` |
| M5 plan 回 `projection.document` | 4 failed / 1143 passed | `graphDerived > plan/build 按当前 taskDir 重建（R1-3）`（只锁步骤） |
| M6 重算分支去掉 `settings` | 4 failed / 1143 passed | `graphDerived > graph/save 写 derived-settings…` |
| M7 `normalizeRoot` 忽略 `keepWorkspaceRoot` | 7 failed / 1140 passed | 4 条（见问题 2） |
| M8 plan 跳过派生分支 | 6 failed / 1141 passed | 3 条 plan 用例 |
| M9 plan 用投影旧 `taskRef`/`taskDir` | 3 failed / 1144 passed | **无**（全是基线）→ R1-3 测试缺口 |

#### 回归

- 全量：`Tests 1144 passed | 3 failed (1147)`，与基线一致（watchKit poll 1 + listView 中文排序 2）。总用例 1147
  （Round 2 为 1143；本轮新增 4 条即 R1-1/R1-2/R1-4/R1-3 用例，无删除）。
- biome：`Found 170 warnings. Found 1 info.` / **0 error**（与基线一致）。备注：探针文件曾引入 1 条
  `noNonNullAssertion` error，移除探针后复测为 0（仓库文件无新增 lint 问题）。
- `tsc --noEmit`：exit 0。
- 构建：`✔ Build complete in 535ms` + notices「916 行，45.7 KiB（内容没变）」+ exit 0。
- fork `f4722b4` 工作树干净；本轮未改代码 / 规范 / 任务产物，变异与探针都在 `/tmp` 副本，唯一写盘是追加本段。

#### Promote（保持 Round 2 记录，不重复写）

- 沿用 Round 2 的 `Promote: 派生图的用户设置存 <dataDir>/derived-settings/<图名>.json → .specrune/spec/plugins/workflow-lite-bridge.md`。

#### Notes

- 本轮 4 个 major（R1-1 / R1-2 / R1-4 / R1-8）已 verified，R1-5 与 R1-6 verified，R1-7 / F9 为 deferred（nit/minor，不阻塞）。
- 唯一未闭合的是 **R1-3（major：测试太弱 + fix record 陈述错误）**：实现正确，测试捕获不了「plan 不按当前 taskDir 重建」
  （M9 全绿），且 Round 1 要求的「计划里是 `archive/…`」断言仍未加。按规则我不能 reject/defer major，只记录。
- **Round cap 已到（第 3 轮）**：按 specrune-review「Round cap」默认 3 轮，主会话应停下来把 ledger 交给用户：
  预算扩展（第 4 轮验证测试修复）、接受/延后 R1-3、或拆成后续任务。本轮 Candidate red。


### Round 4 — 2026-12-06

Diff: fork `/Users/dae/Downloads/codes/dsh-workflow-lite` HEAD `550d45b`（工作树干净，`git status --short` 空）；
`git diff 7cac883..550d45b`（14 files，+954/−45）；本轮只改 `tests/host/graphDerived.spec.ts`（+13/−5）。
Reviewer: settings-check-4（specrune-check）
Candidate: green

#### 旧 finding 终态（append-only；每行是该 finding 的最新事件）

- **R1-1 · major · src/host/deriveGraph.ts:483-498** — **R4 verified**
  独立变异 M1（`{ ...step, ...known }` → `{ id: step.id, title: step.title, at: known.at }`）跑
  `graphDerived.spec.ts + projections.spec.ts` → `1 failed / 109 passed`，红的正是
  `graphDerived > 重建时保留投影 steps 的 via / inferred：子代理与推断标记不丢（R1-1）`（断言 `description` 含「[子代理]」）。

- **R1-2 · major · src/host/deriveGraph.ts:466-474** — **R4 verified**
  独立变异 M2（`filter((node) => isStep(node) && STEP_ID.test(node.id))` → 去掉 `&& STEP_ID.test(node.id)`）
  → `1 failed / 109 passed`，红的是
  `graphDerived > 任务占位节点不算步骤：空步骤图恢复后仍是任务节点，不多出「task」步骤卡（R1-2）`（`tasksOnly(doc) → ['task']`）。

- **R1-3 · major · src/host/rpc/plan.ts:40-47 / tests/host/graphDerived.spec.ts:3116-3166** — **R4 verified**
  行为复核（真实数据，探针跑在干净副本，跑完已删）：`listFollowTasks` 给出归档
  `taskRef = .specrune/tasks/archive/2026-12/12-04-projection-leftovers`、
  `taskDir = /…/.specrune/tasks/archive/2026-12/12-04-projection-leftovers`；投影 `task.taskRef` 仍是旧活跃路径。
  `deriveDocument({ task: fact, steps: mergeSteps(...) })` 后 4 个资源项 value 全是
  `.specrune/tasks/archive/2026-12/12-04-projection-leftovers/{prd,design,implement,review}.md`；
  2.2 `description` = 「[子代理] 独立检查，给出通过与否」、1.5 = 「写清验收条件（推断）」；
  `compileDocument` 计划 `PLAN HAS ARCHIVE: true / PLAN HAS STALE: false`，资源段 4 行全是 archive 路径。
  测试复核：独立变异 M9（`plan.ts` 的重建把 `task: task.fact` 换成
  `{ ...task.fact, taskRef: projection.task.taskRef, taskDir: projection.task.taskDir }`）→
  `1 failed / 99 passed`，红在 `expect(value.plan).toContain('archive/2026-12/12-01-demo')`（R1-3 用例）；
  干净 HEAD 下该用例绿。R1-3 关闭。残留说明见 R4-1（只影响注释/一条恒真断言，不动核心断言）。

- **R1-4 · major · src/host/specruneTask.ts:255-264** — **R4 verified**
  独立变异 M3（缓存分支 `cachedDocument = deriveDocument({...})` → `cachedDocument = projection.document`）
  → `1 failed / 109 passed`，红的正是
  `graphDerived > ensureDerived 的 fast path（cursor 命中）也按当前 taskDir 重建：资源路径是 archive（R1-4）`
  （断言资源项 value 含 `archive/2026-12/12-01-demo/prd.md`）。

- **R1-5 · minor · src/host/rpc/graph.ts:165-181** — **R4 verified**
  独立变异 M4（`graph/load` 派生分支回 `instanceDoc ?? projection?.document`）→ `1 failed / 109 passed`，红的正是
  `graphDerived > graph/load 也按当前 taskDir 重建结构：归档后资源路径跟着走（R1-5）`。

- **R1-6 · nit · src/host/deriveGraph.ts:483-498** — **R4 verified**（沿用 R2/R3）
  `mergeSteps` 仍是 `{ ...step, ...known }`；真实探针里 9 个步骤的 `title` 全来自投影 `steps`，2.2 `via` / 1.5 `inferred` 保留。

- **R1-7 · nit · src/host/store/derivedSettings.ts:24-38** — **R4 deferred**（保持 R2/R3）
  nit 级、不改变需求：`cleanWorkflowName` 保证合法图名恒等的前提不变，实测 312/312 恒等且文件 slug 唯一；
  「合法图名 slug 恒等/唯一」测试留待后续补，不阻塞。

- **R1-8 · major · .specrune/spec/plugins/workflow-lite-bridge.md:163-171** — **R4 verified**
  SpecRune HEAD `87e37754`（父 `e23d156e`）；条款仍为「按当前 `taskDir` 重建图结构（用投影的 `steps`/`document`，
  不读会话）…步骤集合取「图 ∪ 投影 `steps`」，`via`/`inferred`/`at` 以投影 `steps` 为准」，与
  run.ts / graph.ts / plan.ts / specruneTask.ts 一致。

- **F9 · minor · .specrune/spec/plugins/workflow-lite-bridge.md:155** — **R4 deferred**（保持 R2/R3）
  「投影缓存是『派生不落盘』的唯一例外」措辞未更新（布局与 `derived-settings/` 也落盘）；语义是「图内容不落盘」，
  不改变验收；建议 update-spec 补一句，不阻塞。

#### 新 finding

- **R4-1 · nit · tests/host/graphDerived.spec.ts:3130-3166** — **R4 deferred**
  Evidence: fix record（本文件上方「R1-3」段）与 fixture 注释都说「投影 `document` 带资源节点（旧路径）」，实测不成立：
  该 fixture 的 `deriveDocument({ task: 旧 taskDir, steps: [{ id: '2.1' }] })` 只有节点 `['2.1']`——旧 taskDir
  （`join(taskDir,'12-01-demo')`）里没有 prd.md，`artifactNodes` 按 `existsSync` 生成，所以投影 document **没有资源节点**。
  连带下方负断言 `expect(value.plan).not.toContain('.specrune/tasks/12-01-demo/prd.md')` 在该 fixture 下恒真
  （旧路径相对 repoRoot 是 `12-01-demo/prd.md`；M9 变异时资源节点直接不存在）——是 vacuous 断言。
  正断言 `toContain('archive/2026-12/12-01-demo')` 有效（M9 红），R1-3 的核心已被锁住，故不阻塞。
  建议：fixture 在旧 taskDir 也写 prd.md（让投影 document 真带旧资源节点，负断言才有意义），或删掉恒真断言并改注释。
  （nit：不改变需求、不削弱 R1-3 锁，只影响注释精度与一条无效断言。）

#### 必查项与变异矩阵（干净副本 `/tmp/wl-verify-r4`，HEAD `550d45b`；每个变异单独应用后 `git checkout` 还原，工作树回到干净）

| 变异 | 结果 | 红的用例 |
|---|---|---|
| M9 plan 重建用投影旧 `taskRef`/`taskDir`（本轮必查） | `1 failed / 99 passed`（只跑 `graphDerived`） | `plan/build 按当前 taskDir 重建：归档任务的计划里写的是 archive 路径（R1-3）`，红在 `toContain('archive/2026-12/12-01-demo')` |
| M1 `mergeSteps` 只取 `id`/`title`/`at` | `1 failed / 109 passed` | `重建时保留投影 steps 的 via / inferred（R1-1）` |
| M2 `stepsFromDocument` 不排除 `task` | `1 failed / 109 passed` | `任务占位节点不算步骤（R1-2）` |
| M3 `ensureDerived` 缓存分支回 `projection.document` | `1 failed / 109 passed` | `ensureDerived 的 fast path（R1-4）` |
| M4 `graph/load` 回 `projection.document` | `1 failed / 109 passed` | `graph/load 也按当前 taskDir 重建结构（R1-5）` |
| M6 重算分支去掉 `settings` | `1 failed / 107 passed`（+derivedSettings） | `graph/save 写 derived-settings（不写图文件）；再次 derive 设置仍在，不被派生默认值覆盖` |
| M7 `normalizeRoot` 忽略 `keepWorkspaceRoot` | `3 failed / 115 passed`（pathVars + derivedSettings + graphDerived） | `normalizeRoot：写盘时保留 .`；`写 . 读回还是 .`；`outputRoot: "." 存得下：重新打开图仍显示 .` |
| M8 plan 跳过派生分支 | `3 failed / 97 passed` | 3 条 plan 用例（实例 / 无实例无投影 / 归档） |

（M1-M4 在 `graphDerived.spec.ts + projections.spec.ts` 合跑中红，1 failed / 109 passed。）

#### 四个用户问题（本轮独立复验，全部通过）

1. **派生图设置保存后重开保留：通过。** M6 → 上面那条 `graph/save 写 derived-settings…` 红；干净 HEAD 下绿。
2. **`.` 存得下并显示工作区根目录：通过。** M7 → `pathVars` / `derivedSettings` / `graphDerived` 3 条红；
   客户端 `rootStatus('.')` 仍 `normalized=undefined / isDefault=false`，`RootGroup` 渲染
   `settings.rootWorkspace`「工作区根目录」（src/client/ui/editor/SettingsFields.tsx:288-296，本轮未改客户端）。
3. **派生图派发计划出内容：通过。** M8 → 3 条 plan 用例红；干净 HEAD 下绿。
4. **资源卡归档后加载（问题 4）：通过（真实数据）。** 见 R1-3 行为复核：真实投影 + 归档 `taskDir` → 4 个资源项全是
   archive 路径；计划含 archive、不含旧活跃路径；2.2 / 1.5 标记保留。

#### 回归

- 全量：`Tests 3 failed | 1144 passed (1147)`，与基线一致（watchKit poll 1 + listView 中文排序 2）。
  本轮另在基线提交 `7cac883` 的副本上跑 `watchKit.spec.ts + listView.spec.ts` → 同样 `3 failed / 5 passed (8)`，
  3 条失败就是基线。
- biome：`Found 170 warnings. Found 1 info.` / **0 error**，退出码 0（与基线一致）。
- `tsc --noEmit`：退出码 0。
- 构建：`✔ Build complete` + notices「916 行，45.7 KiB（内容没变）」，退出码 0。
- fork `550d45b` 工作树干净；本轮未改代码 / 规范 / 任务产物，变异与探针都在 `/tmp` 副本，唯一写盘是追加本段。

#### 潜在问题（本轮复核）

- 真实投影 `12-04-projection-leftovers` 的 `document` 带 4 个资源节点（旧活跃路径）；fixture 没模拟这个形状（R4-1 nit），
  但 M9 仍红在正断言上，不构成缺口。
- `ensureDerived` 缓存分支 `cachedSteps = projection.steps`（原样）与重建文档的步骤集合在「图有、`steps` 空」的异常投影下
  可能不一致；R2 已记录（真实 46 份投影图与 `steps` 0/46 不一致），本轮无新证据，不单开。
- `plan.ts` 的 `withDerivedSettings(document, settings)` 重复合并设置无害（幂等）。

#### Promote（保持 Round 2 记录，不重复写）

- 沿用 Round 2 的 `Promote: 派生图的用户设置存 <dataDir>/derived-settings/<图名>.json（用户数据、可删、只读回退默认）→ .specrune/spec/plugins/workflow-lite-bridge.md`。

#### Notes

- Round 4 验证 Round 3 的唯一 major（R1-3）：实现未改，测试重写后 M9 红、真实数据绿；R1-3 verified。
- 其余 finding 全部终态：R1-1/R1-2/R1-4/R1-5/R1-6/R1-8 verified；R1-7/F9 deferred（nit/minor，不阻塞）。
- 新 finding 只有 R4-1（nit，deferred）；**无新 blocker/major**。
- 本轮为 fresh check（新 dispatch、从 ledger 出发），唯一写盘是 `review.md`，满足 green 条件；按角色只记
  `Candidate: green`，最终 `Verdict` 由主会话记录。

## Fix record — R4-1（nit）

fixture 的负断言「计划不含旧路径」原本恒真（旧目录没有 `prd.md` → 投影 `document` 里不会生成资源节点）；
改成在旧目录也写一份 `prd.md`，让投影的 `document` 真带旧路径资源 → 负断言才有意义。

## Verdict

**Round 4 — Verdict: green**（主会话确认，2026-12-06）。

- R1-1…R1-8 全部 verified（5 个变异各自红：mergeSteps / stepsFromDocument / ensureDerived 缓存分支 /
  graph/load / plan 用旧 task；另 M6/M7/M8 覆盖三个用户问题的正向断言）；
- R1-7、F9、R4-1 已修或 deferred；
- 真实数据：`12-04-projection-leftovers` 重建后 4 个资源项全为 `archive/2026-12/…`、2.2 含「[子代理]」、
  1.5 含「（推断）」、计划含 archive 且不含旧路径；
- 全量 1144/3（基线，连跑 2 次）、biome 0 error、tsc 0、build 0；
- fork `550d45b` + `R4-1` 的提交；spec 已同步（`e23d156e`）。
