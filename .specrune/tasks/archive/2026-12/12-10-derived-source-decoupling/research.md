# 调研：workflow-lite 核心与 SpecRune 的耦合面

> 1.2 的产出。**结论在前，证据在后**。工作目录 `dsh-workflow-lite`，HEAD `feat/specrune-derived-graph`（774186a）。

## 结论（三句话）

1. **推荐方案 A**（核心只认「只读图 + 事件流」，三路都做来源），但**分两阶段**：先纯搬迁（零行为变化），再抽接口——一次性抽完会与上游一次大冲突。
2. **现状耦合面**：31 个文件（`src/host` 13 / `src/client` 13 / `src/shared` 5），`src/host` 里 123 行出现 `specrune` 字样；核心**没有**「图来源」概念，靠 `source === 'specrune'` 与 `deps.derived` / `deps.follow` 的分支判断；三路（文件图 / 触发器 / 派生图）各自 if 判断，**没有**统一入口。
3. **最大风险**：接口覆盖不全。`ReadonlyGraph` 只覆盖「图」，覆盖不了**实例**（`DerivedRuns` 的状态、暂停/继续）、**投影缓存**（`projections/`）与**触发器取图**（`triggers/graphs.ts` 直接 `stat` 文件）。抽得太薄会退化成方案 B（核心仍懂「派生」），抽得太厚会一次大改核心。

## 一、现状：核心现在怎么管一张图

### 1.1 图从哪来

| 来源 | 入口 | 证据 |
|---|---|---|
| 文件图 | `graphs/<name>.json` → `repository.load` | `src/host/store/repository.ts`；`graph/load` 第一分支 `src/host/rpc/graph.ts:161` |
| 派生图 | `deps.follow.index()` 现场扫 `.specrune/tasks` + `deps.derived.documentOf` | `src/host/rpc/graph.ts:164-244`、`src/host/followTasks.ts:133,164,171` |

**「图 = 一个 JSON 文件」是核心的隐含假设**：`graph/load` 先 `repository.load`，`exists` 为 false 才去查跟随（`rpc/graph.ts:161-166`）；`graph/save` 先走仓储、`!(await repository.load(name)).exists` 才认派生图（`rpc/graph.ts:270-283`）；`triggers/graphs.ts` 直接 `stat(workflowFile(...))`（`triggers/graphs.ts:117-129`）——**派生图在触发器眼里就是 `missing`**。

### 1.2 校验 / 渲染 / 运行态

- **校验**：`normalizeDocument`（形状，`src/shared/model.ts`）→ `validate`（文档级，`DocumentValidator`，`rpc/shared.ts:59-64` 的 `pack.validate` 与仓储注入）→ `assertGraphShape`（**仅派生图**，`src/host/deriveGraph.ts:287-315`）。
- **渲染**：客户端拿 `GraphLoadResponse.document` 直接画；只读判断在 `src/client/app/useWorkflow.ts:493`（`readOnly: loaded.source === 'specrune'`）。
- **运行态**：**两套**实例。磁盘实例 `runs/`（`RunService`，状态文件 + 历史），内存实例 `runs/derived.ts`（`DerivedRuns`，`DerivedInstance` 见 `runs/derived.ts:36-50`）；`run/load` 先查 `deps.derived.view`（`rpc/run.ts:121-122`）。
- **「来源」概念**：**没有**。`source?: 'specrune'` 是线格式上的唯一字段（`src/shared/wire/graph.ts:66-67`、`src/shared/types.ts:836-837`），判断散落在 13 个 client 文件。

## 二、依赖：三路在哪分叉

### 2.1 三路各自的取图与判断

| 路径 | 取图 | 判断点 |
|---|---|---|
| 文件图 | `repository.load`（`rpc/graph.ts:161`） | 无（默认路径） |
| 触发器 | `stat(workflowFile(...))`（`triggers/graphs.ts:117-129`） | 派生图 → `{kind:'missing'}`；`Launcher.isFollow` 再拦一次（`triggers/launcher.ts:79,40`；接线 `src/index.ts:155`） |
| 派生图 | `followTasks` + `ensureDerived`（`src/host/specruneTask.ts:221-360`） | `deps.follow.byName`（`rpc/graph.ts:165`）、`deps.derived.*`（`rpc/run.ts` 15 处）、`deps.derived.documentOf`（`rpc/plan.ts:36`） |

### 2.2 共用与绕过的代码

- **共用**：`graph/load` 的「文件优先、找不到才查跟随」；`run/load` 的「先查派生实例、再查磁盘实例」（`rpc/run.ts:121-122`）；`plan/build` 的「先 `compileWorkflow`（仓储），失败才 `derivedDocument`」（`rpc/plan.ts:74-84`）。
- **各自绕过**：`graph/save` 的「保存布局 + 设置」（`rpc/graph.ts:270-283`）只对派生图；`triggers/graphs.ts` 完全不知道派生图（只 stat 文件）；`follow/control` 是**独立端点**（`rpc/follow.ts:31-85`），只有 SpecRune 用。

### 2.3 核心层的 SpecRune 依赖面（`RpcDeps`）

`src/host/rpc/shared.ts:32-38` 三个 SpecRune 专属依赖：`derived: DerivedRuns`、`follow: FollowPort`、`sessionQuery?: () => SessionQueryLike`。**这 3 个字段是「核心只认只读图」的直接障碍**：适配器抽走后，RpcDeps 不该再有它们。

## 三、可抽性：哪些是业务、哪些是机制（逐文件判断）

| 文件 | 业务（搬去适配器） | 机制（留核心 / 变通用） |
|---|---|---|
| `deriveGraph.ts`（703 行） | `TaskFact`（38-52）、`FOLLOW_SOURCE`（55）、`ARTIFACTS`（58-63）、`SPECRUNE_STEP_PRESETS`（93-108）、`firstStep`（117-128）、`shownSteps` 的阶段规则（169-198）、`stepPrompt`（404-411）、`stepNode`（421-443）、`artifactNodes`（458-493）、`STEP_X/STEP_Y/STEP_GAP`（66-68）、`workflowNameFor`/`cleanWorkflowName`（366-401）、`STEP_BRANCHES`/`BRANCH_STEPS`/`STEP_SUBSTITUTE`/`RESOURCE_EDGES`（337-360, 538-540）、`deriveDocument`（542-657） | `assertGraphShape`（287-315）、`withDerivedSettings`（515-520）、`stepsFromDocument`（670-678）、`mergeSteps`（687-703）——**图形状规则**与**合并**是通用机制 |
| `specruneTask.ts`（434 行） | `followPatch`（125-192）、`phaseStep`（86-96）、`latestEvidence`（98-110）、`lastDelegatedStep`（111-124）、`ensureDerived`（221-360，含投影/游标/实例推进的**来源实现模板**）、`registerSpecruneFollow`（369-434） | `ensureDerived` 里「投影 + 游标 + 实例 + 状态」的**流程**可提炼成核心的「来源实例」约定；具体信号解析是业务 |
| `workflowSteps.ts`（717 行） | 全部（`parseWorkflowSteps`、`stepFromText`、`delegationStep`、`taskBoundary`、`readSessionCursor`、`readCurrentStep`、`readTriggeredSteps`） | `eventTime` / `effectiveCwd` / `runsCommand` 是 DSH 事件解析，**通用**，可留 shared |
| `stepSignals.ts`（655 行） | `fileStepOf`（215-249）、`skillStepOf`（375-384）、`slashStepOf`（386-396）、`commandStepOf`（398-414）、`rollbackCommandOf`（424-443）、`collectStepSignals`（462-639）、`inferCompletionCriteria`（640-655） | `eventTime`（44-49）、`toolName`（80-85）、`commandText`（107-119）、`effectiveCwd`（121-135）、`commandSegments`（192-198）、`runsCommand`（200-203）、`writtenPaths`（355-367）**通用**（DSH 事件） |
| `projections.ts`（162 行） | `projectionSlug` 的 `.specrune/tasks/` 解析（75-80）、`DerivedProjection` 的 `task` 字段（48-69） | 文件格式 / 版本 / 原子写（35-45, 152-162）**通用**；核心改提供 `graph-cache/<key>.json` |
| `runs/derived.ts`（440 行） | `DerivedRuns` 全部（实例、状态、`sessionOf`/`restoredOf`/`sourceOf`） | 核心需提供**实例来源**抽象（见方案 A 的 `GraphInstance`） |
| `followTasks.ts`（304 行） | 全部（扫 `.specrune/tasks`、`PHASES` 映射 108 行） | 无 |
| `store/derivedSettings.ts`（71 行） | 路径 `derived-settings/` 与 SpecRune 图名 | 设置存储**通用**（任何来源都可能有设置） |
| `rpc/graph.ts` / `rpc/run.ts` / `rpc/plan.ts` / `rpc/follow.ts` | 分支判断（`deps.follow` / `deps.derived` / `source: 'specrune'`） | 改为经**注册表**取图 / 取实例；`follow/control` 变成适配器的可选能力 |
| `client`（13 文件） | `source === 'specrune'` 的只读 / 跟随标 / 分组 / 文案（`useWorkflow.ts:493`、`workflowList.ts:79,110`、`WorkflowRow.tsx:45`、`HubWorkflows.tsx:589`、`useLaunch.ts:83`、`Launch.tsx:51`、`model/editor.ts:85`、`Library.tsx:35-37`、`StepPanel.tsx:4`、`i18n/*`） | 改为通用字段 `readonly` + `sourceLabel`（来源自己给展示名） |
| `shared`（5 文件） | `source?: 'specrune'`（`wire/graph.ts:66-67`、`types.ts:836-837`）、`runState.ts:714` 的「派生实例无状态文件」、`appearance.ts:76,88` 的 SpecRune 预设、`wire/follow.ts` 端点注释 | `ReadonlyGraph` 接口、`graph-cache` 格式、`sourceId` 字符串 |

**判据**：能说清「这张图从哪来、怎么算、怎么变」的是**来源**（业务）；能说清「一张图怎么存、怎么校验、怎么画、怎么跑」的是**核心**（机制）。

## 四、代价

### 4.1 受影响文件

- **31 个文件**命中 `specrune|SpecRune`（`grep -rln`）：`src/host` 13、`src/client` 13、`src/shared` 5。
- `src/host` 里 **123 行**出现该字样（`grep -rc` 汇总：`stepSignals` 38、`workflowSteps` 25、`deriveGraph` 17、`specruneTask` 11、`rpc/graph` 10、`followTasks` 7、`rpc/run` 4、`projections` 3、`triggers/launcher` 2、`runs/derived` 2、`rpc/shared` 2、`triggers/service` 1、`rpc/follow` 1）。
- 适配器搬迁量：`deriveGraph` 703 + `specruneTask` 434 + `workflowSteps` 717 + `stepSignals` 655 + `followTasks` 304 + `runs/derived` 440 + `projections` 162 + `store/derivedSettings` 71 ≈ **3 486 行**（其中通用部分约 1 000 行留核心，适配器净增约 2 500 行）。

### 4.2 现有测试

**15 个测试文件**涉及（`grep -rln`）：`tests/host/specruneTask.spec.ts`、`graphDerived.spec.ts`、`derivedInvariants.spec.ts`、`stepSignals.spec.ts`、`followTasks.spec.ts`、`deriveGraph.spec.ts`、`workflowSteps.spec.ts`、`projections.spec.ts`、`store/derivedSettings.spec.ts`、`tests/client/workflowRow.spec.ts`、`libraryRender.spec.ts`、`switcherFace.spec.ts`、`launchFollow.spec.ts`、`launchBlocked.spec.ts`、`hubWorkflowsDetail.spec.ts`。全量 **160 个**测试文件。

**会破坏的**：上述 9 个 host 测试因 **import 路径**（`src/host/deriveGraph.ts` → `src/sources/specrune/...`）与**接口形状**（`DerivedRuns`、`RpcDeps` 字段）需要改；6 个 client 测试因 `source: 'specrune'` → `readonly`/`sourceLabel` 的断言需要改。

### 4.3 与上游 `main` 的冲突面

- 实测 `git diff --name-status upstream/main...HEAD`：**80 个 M**（改上游文件）+ **37 个 A**（新增文件），`117 files changed, 15543 insertions(+), 466 deletions(-)`。
- 80 个 M 里，**约 20 个**是 SpecRune 专属改动（client 的 `source` 判断 / 文案 / 跟随标），抽接口后这些 M 可变为**适配器文件（A）**或**核心 1-2 处通用字段**，合并面显著缩小。
- prd 预判的「19 个冲突文件」**需按两次 merge 的解决记录复核**（`148c218` 66 提交、`fcc1c84` 13 提交）；本次用 diff 面（80 M / 37 A）作合并成本的上界。

## 五、方案对比与推荐

### 方案 A（推荐）：核心只认只读图 + 事件流，三路都做来源

- **结构**：`src/shared/graphSource.ts`（`ReadonlyGraph` / `GraphEvent` / `GraphSource` / `GraphSourceRegistry`）→ `src/host/sources/registry.ts`（`ctx.provide('readonly-graph-source', registry)`）→ 内置文件图来源 + SpecRune 适配器 `src/sources/specrune/`。
- **三路接法**：`graph/load` 先问 registry（再 fallback 仓储）；`triggers/graphs.ts` 改成向 registry 要图（不再 `stat` 文件）；`plan/build` 用 registry 的 document；`run/load` / `run/latest` 用 registry 的**实例**（来源可选实现）；`graph/save` 的布局 / 设置变成核心的**来源数据**（`graph-cache` / `layouts` / 设置）。
- **改动面**：核心 13 host + 5 shared + 13 client 文件；适配器新目录约 2 500 行；`RpcDeps` 去掉 `derived` / `follow` / `sessionQuery` 三个字段。
- **风险**：接口覆盖不全（实例 / 投影 / 暂停继续 / 触发器取图）。**缓解**：分两阶段（1 搬迁 + 2 抽接口），每阶段独立提交、全量测试、真实 merge 验证；接口标 `@experimental` + `apiVersion`。
- **对上游合并**：核心改动集中到「注册表 + 三路收敛 + RpcDeps 瘦身」几个点；适配器新文件是 A（不冲突）。**这是 A 与 B 的真正差别**：B 的 `rpc/run.ts` 15 处 `deps.derived` 与 `RpcDeps` 3 字段会一直与上游冲突。

### 方案 B：只把 SpecRune 逻辑搬出核心（目录搬迁 + 适配器，核心仍懂「派生」）

- **结构**：`specruneTask` / `workflowSteps` / `stepSignals` / `deriveGraph` 搬到 `src/specrune/`；核心 `rpc/*` 仍 import 它，`RpcDeps` 仍带 `derived` / `follow`，线格式仍有 `source: 'specrune'`。
- **改动面**：约 15 个文件的 import + 5 处 RpcDeps 使用；**最小**。
- **风险**：上游建议 1 前半句（核心只认只读图）**未满足**；核心仍懂 SpecRune，`rpc/run.ts` 的 15 处分支与 `RpcDeps` 3 字段**继续与上游冲突**；「对外扩展点」也不存在，Linear / Jira 接不进来。
- **何时选**：只求短期合并成本、不接其他任务系统。

### 方案 C：维持现状

- **风险**：每次合并 5-19 冲突（prd 预判，待复核）；SpecRune 与核心越缠越深，后续抽取代价递增。

### 推荐

**A**。理由：上游建议 1 明确要求「核心只认只读图」**且**「现有行为也走该扩展点」；A 同时满足两条，B 只满足「搬走」不满足「核心只认只读图」；C 是已证代价。**分两阶段**落地（阶段 1 纯搬迁、阶段 2 抽接口）是 A 能承受的关键。

## 六、回答 1.1 的六个待回答问题

1. **上游 DSH 是否已有等价扩展点**：**没有**。`grep -rl "readonly-graph\|graphSource\|GraphSource" node_modules/@deepseek-ai` 零命中；DSH 0.2.1-rc.2 的包只有 session / tools / settings / skill 等服务。扩展点由 workflow-lite 自建，用 cordis 的 `ctx.provide` / `ctx.inject`（与 `specrune-task` 同一机制）。
2. **核心掺入清单与行数**：**31 个文件**（host 13 / client 13 / shared 5），host 123 行字样；`feat/specrune-derived-graph` 分支**存在**（HEAD 774186a），prd 现状表的 6 个文件**都命中**，但**表不全**（漏了 `rpc/*` 的分支面、`triggers` 的取图、`client` 的 13 个文件）。
3. **三路入口与依赖方向**：见「二」。能收敛的是**取图**（`graph/load` / 触发器 / 计划）与**只读判断**（`source` → `readonly`）；**实例**与**暂停/继续**需单独设计（方案 A 的实例抽象），不能只靠 `ReadonlyGraph`。
4. **19 个冲突文件**：两次 merge 是 `148c218`（66 提交）与 `fcc1c84`（13 提交）；**19 这个数需按解决记录复核**（本次实测 diff 面 80 M / 37 A 是上界）。**核心文件边界**：`src/host/**`、`src/client/**`、`src/shared/**`（适配器 `src/sources/specrune/` 之外）。
5. **适配器放哪**：**同仓子目录** `src/sources/specrune/`。DSH 插件是**单 package**（`package.json` 的 `files` 只发 `lib/index.mjs` + `lib/client.js` + 类型 + 配置），独立 package 要单独发版、单独装、单独对齐 peer 依赖（`@deepseek-ai/dsh-*` 0.2.1-rc.2 范围），而适配器与核心共享 `WorkflowDocument` 类型与 RPC 端点。**先子目录验证接口**，稳定后再考虑拆包（prd 已定）。
6. **ReadonlyGraph 版本兼容**：接口标 `@experimental` + `apiVersion: 1`；字段**只增不删**（`key` / `title` / `document` / `readonly` 是 v1 最小集，`at` 可选）；核心**不解析** document 内容（只做形状校验）；来源可回 `undefined` 快照（= 暂时没有图）；未知 `apiVersion` 降级为「只读展示、不订阅」。用一次真实上游 merge 验证稳定性（方案 A 的风险缓解已写）。

## 七、调研推翻了什么

1. **prd 现状表只列 6 个文件** → 实测 **31 个**（含 client 13 与 shared 5），且漏了 `RpcDeps` 的 3 个依赖、`triggers/graphs.ts` 直接 `stat` 文件、`rpc/run.ts` 的 15 处派生分支。**prd 已按此修正**。
2. **design 的三概念**（`ReadonlyGraph` / `GraphEvent` / `GraphSourceRegistry`）**覆盖不了实例**（`DerivedRuns` 状态、暂停/继续）与**投影缓存**（`projections/`）。**design 已补** `GraphInstance` 与 `graph-cache`。
3. **「19 个冲突文件」** 待复核（本次用 80 M / 37 A 上界）。**review.md 已记**。
