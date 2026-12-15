# Review ledger

## Findings

### R1-1 · blocker · src/host/specruneTask.ts:223-235（配合 src/host/rpc/run.ts:340-350）
Evidence: `ensureDerived` 在 **所有** 调用方路径上都写投影，包括 `run/latest` 的 viewer 路径（`ensureDerived(..., { owner: false })`）。实测：先用 owner 会话生成 `1.0,1.4,2.1` 的投影，再用一个只有别的任务事件的 viewer 会话走 `dispatchRun('run/latest')`，投影被覆盖成只有 `2.1`；随后 `graph/load` 只能返回 1 步。历史派生图打开时 `useLatestOutputs` 会轮询 `run/latest`（`src/client/app/useDisplayStats.ts:146-172`），所以历史图首次打开后投影就被降级，重启/刷新后不再秒开正确图。这直接破坏验收 #1/#2 的“打开历史派生图秒开、重启后仍秒开”。
Status: open

### R1-2 · major · src/host/specruneTask.ts:187-192、223-235；src/host/workflowSteps.ts:296-323
Evidence: Requirement 2 要求 `ensure` 用 `readSessionLog` 的 5 分钟缓存 + 投影游标判断是否重算（会话无新事件时复用缓存）。实际 `readProjection` 只被 `src/host/rpc/graph.ts` 引用，`ensureDerived` 从不读投影、也不比较 `cursor`——游标是只写数据。`readCurrentStepAt` 还直接调用 `query.readSession`（`workflowSteps.ts:303`），绕过 `readSessionLog` 缓存；探针显示同一会话第一次 `ensure` 调 `readSession` 2 次、5 分钟缓存内第二次仍调 1 次，因此每轮 `ensure` 仍有一次全量会话读。`readSessionCursor` 返回的 `{ seq, time }`（探针输出 `{"seq":4,"time":...}`）没有消费者，也没有测试。
Status: open

### R1-3 · major · src/host/rpc/graph.ts:110-122；tests/host/graphDerived.spec.ts:152-183
Evidence: `graph/list` 没有实例时改成 `shownSteps(task.steps, [], task.fact.phase)`（phase 回退，通常 1 步），不再按会话触发集合算 `nodeCount`；同名旧用例“带 session：没有实例时也按会话触发集合算步数（P1-6）”现在断言 1 步，标题与断言相反。`graph.ts:114` 注释说“精确步数在打开图建实例后给出”，但 `graph/load` 已不再建实例（`src/host/rpc/graph.ts:140-165`），所以列表会长期显示 1 步而图里有 N 步。这回归 12-02 的验收“工作流页步数与图一致（无实例时也不退化 1 步）”（`.specrune/tasks/archive/2026-12/12-02-workflow-hub-derived-state-fix/prd.md` 的 acceptance 第 3 条）。
Status: open

### R1-4 · major · src/host/followTasks.ts:214-238；tests/host/followTasks.spec.ts:176-185
Evidence: `SCAN_CACHE_TTL_MS = 300_000`（5 分钟），但源码注释（`followTasks.ts:220`）和测试标题（`followTasks.spec.ts:176`）都写“1 秒”。探针：先扫描一次，创建 `12-02-b` 后立刻再扫，结果仍只有 `12-01-a`；新任务最长 5 分钟在 `graph/list` 不可见。`ensureDerived` 也走 `deps.follow.index()`，新任务的 `specrune-task` 通知在缓存过期前找不到任务，会直接 `return null`，既不建派生实例也不写投影；`graph/load` 同样会 `not_found`。
Status: open

### R1-5 · major · src/host/rpc/graph.ts:99-109、71-81；src/client/app/useWorkflow.ts:136-150
Evidence: `graph/list` 每次先执行 `sessionCwd` → `deps.sessionQuery.readSession(session)`，即使请求已经带了 `cwd`；实测 `graph/list({session:'session-a', cwd:'/tmp/x'})` 仍调用 `readSession` 1 次，连续两次列表就是 2 次。DSH 的 `readSession` 读 5500 事件要数秒（prd 的 Confirmed Facts），列表轮询因此仍付全量会话读；`useWorkflow` 新增的 `cwd` 参数也没有任何调用点传值（`WorkflowView.tsx:147` 只传 4 个参数），属于未接线。
Status: open

### R1-6 · major · src/client/ui/shell/WorkflowSwitcher.tsx:313-317（另 src/host/rpc/graph.ts:125-127）
Evidence: 工作流切换器里渲染了用户可见的 `DEBUG workflows=... shown=... catalog=... phase=...` 行（`data-testid="wl-debug"`），`grep wl-debug` 只命中源码，没有任何测试使用；构建产物 `lib/client.js:173598` 也包含它。`graph/list` 还每次向 stderr 写 `[graph/list] session=... cwd=...` 的调试日志。两者都是遗留调试输出，违反质量约定的“no debug logging left in”；前者用户直接可见。
Status: open

### R1-7 · major · tests/host/projections.spec.ts:95-140；tests/host/specruneTask.spec.ts（无 dataDir 用例）
Evidence: `projections.spec` 只直接测了 `saveProjection`/`readProjection` 和手工构造的投影；没有任何测试覆盖 `ensureDerived` → `saveProjection`/`readSessionCursor` 的接线。变异验证：把 `ensureDerived` 里整个 `saveProjection` 块删除后跑 `specruneTask.spec.ts` + `projections.spec.ts`，37 条全部通过（0 失败），因此验收 #2 依赖的“ensure 写投影”路径可被静默删掉而不被发现。
Status: open

### R1-8 · minor · src/host/projections.ts:47-65
Evidence: `readProjection` 只检查 `document`/`cursor` 是非 null 的对象。探针写入 `{"document":{},"cursor":{}}` 后 `readProjection` 返回该对象而不是 `null`；`graph/load` 会把它作为文档返回，有布局时 `applyLayout` 会在 `document.nodes.map` 处出错。坏 JSON 已正确回 `null`，但“形状合法、内容不合法”的缓存没有兜住。
Status: open

### R1-9 · minor · src/host/projections.ts:37-45
Evidence: `projectionSlug` 只取 `basename(taskRef)`：活跃任务 `.specrune/tasks/12-03-x` 与归档任务 `.specrune/tasks/archive/2026-12/12-03-x` 都映射到 `12-03-x.json`；`dataDir` 是插件全局目录，两个工作区若有同名任务目录也会共用同一投影文件。`readProjection` 不校验 `projection.task`，两个图会读到同一份 `document`，显示错误图内容。按 dispatch 明确要求记录 defer；建议后续把 workspace/taskRef 纳入文件名或校验 `task.taskRef/taskDir`。
Status: deferred（dispatch 指定 defer；投影是可删缓存，冲突概率低）

### R1-10 · minor · src/client/model/editor.ts:238-250；tests/client/editor.spec.ts:636-655
Evidence: 新增的“派生图只放行 `patchResource` 的 `view`”分支没有测试。手工探针结果：`patchResource { view }` → true、`patchResource { label }` → false、`patchResource { label, view }` → false、`moveNodes` → true；行为正确，但没有回归测试覆盖，后续改动容易误放开内容编辑或误关展示设置。
Status: open

### R1-11 · minor · tests/client/listView.spec.ts:166-173
Evidence: 时间分组测试只直接调用 `timeBucket`，没有断言 `workflowListSpec(now)` 的 `keys.time`/`order.time` 与 `arrangeList(..., { group: 'time' })` 的组顺序。手工探针按“今天/昨天/本周/更早”得到 `[['today',...],['yesterday',...],['thisWeek',...],['older',...]]`，功能正确，但测试无法防止 spec 接线被改坏。
Status: open

## Rounds

### Round 1 — 2026-12-03
Diff: dsh-workflow-lite 工作区 vs HEAD `b5004e9`（22 files changed, +379/−83）
Reviewer: specrune-check（subagent）
Candidate: red
New: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7, R1-8, R1-9, R1-10, R1-11
Verified: none
Notes:

- **验收 #1（graph/load 有投影时不读会话）**：通过。`tests/host/projections.spec.ts:115-127` 用会抛错的 `readSession`，并通过；变异 M1（`graph/load` 改回调用 `readSession` 且忽略投影）时该文件 2 条 graph/load 用例失败，证明断言有效。
- **验收 #2（投影持久化、重启后秒开）**：存储层通过。手工探针 `ensureDerived`（owner）写 `dataDir/projections/12-03-demo.json`，随后新建 `DerivedRuns` + `sessionQuery.readSession` 一读就抛，`graph/load` 仍返回同文档且 `readSession` 调用 0 次。但 R1-1 会在真实打开历史图时把投影降级，且 R1-7 表明 ensure→save 接线没有自动化测试，因此不能判为完全通过。
- **验收 #3（时间分组）**：通过。`listView.spec.ts:166-173` 固定 now 的四桶断言通过；手工 `arrangeList` 探针得到 `today/yesterday/thisWeek/older` 的正确顺序。
- **验收 #4（既有测试 + 新增测试）**：通过（按声明的基线）。`pnpm --config.verify-deps-before-run=false test` 连续运行 3 次均为 `3 failed | 2128 passed (2131)`，失败恰为 `watchKit 1 + listView 2`：`tests/host/watchKit.spec.ts` 1 条、`tests/client/listView.spec.ts` “记忆页按工作流”和“按标签”2 条，与 implement.md 的基线一致。
- **命令**：`pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → 1088 files checked，exit 0；`pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → exit 0；`cd /Users/Dae/Downloads/codes/SpecRune && git status --porcelain core/` → 空。
- **变异验证**（均从备份恢复，恢复后 sha256 与修改前一致）：
  - M1 `src/host/rpc/graph.ts`：graph/load 改回 `readSession`、忽略投影 → `tests/host/projections.spec.ts` 2 failed（4 条中）。
  - M2 `src/host/projections.ts`：`saveProjection` 不调用 `writeFileAtomic` → `tests/host/projections.spec.ts` 2 failed。
  - M3 `src/client/model/workflowList.ts`：`yesterday` 边界从 24h 改为 3h → `tests/client/listView.spec.ts` 3 failed（含 2 条基线，新增“按时间分”失败）。
  - M4 `src/host/projections.ts`：`readProjection` 的 catch 返回伪对象而非 `null` → `tests/host/projections.spec.ts` 1 failed。
  - M5（补充）`src/host/specruneTask.ts`：删除 `ensureDerived` 的 `saveProjection` 块 → `specruneTask.spec.ts` + `projections.spec.ts` 37 passed，暴露 R1-7 的测试缺口。
  - 恢复后 sha256：`graph.ts 625b6fd6…045845`、`projections.ts 81b951e0…42d7d6`、`workflowList.ts 2f363cb7…94a50a`、`specruneTask.ts d0712c49…13f0a`、`workflowSteps.ts 54df9707…2c5d4`、`WorkflowSwitcher.tsx 261b7375…26a08`。
- **回归核对**：`tests/host/graphDerived.spec.ts` + `tests/client/editor.spec.ts` + `tests/host/projections.spec.ts` 共 92 条通过（布局 view 持久化、派生图只读、layout 结构变化、graph/load 布局等）；`canApplyEdit` 手工探针通过（见 R1-10，缺自动化测试）。`graph/list` 存在 R1-3/R1-4/R1-5 的回归，不能算“仍正常”。
- **其他**：`timeBucket` 使用固定 86,400,000ms 做日历日边界，DST 时区切换日可能错桶（未单独开 finding，供后续补测）。

## Fix record — 第 1 轮核查

> 纪律：未改 prd 验收条目；未 commit/push。

### R1-1（blocker）· viewer 覆盖历史投影

- **修**：`ensureDerived` 只在 `options.owner === true` 时 `saveProjection`；viewer（`run/latest`/`graph/load`）只读不写。
- **测试**：`graphDerived.spec` 的 R1-7 用例补「viewer 不写投影」断言。
- **变异**：去掉 `owner === true` 条件 → 1 条红（killed）。

### R1-2（major）· Requirement 2 未实现

- **修**：`ensureDerived` 先 `readProjection` + `readSessionCursor`：`cursor.seq/time` 与会话最后事件一致 → 复用投影的 `steps`/`document`，**不调 `readTriggeredSteps`**（只读一次 `readSessionCursor`，走 `readSessionLog` 缓存）。
- `readCurrentStepAt` 改走 `readSessionLog`（5 分钟缓存），不再直接 `query.readSession`。
- **测试**：`specruneTask.spec` 的 `reads` 断言从 4 降到 2（两轮各一次缓存读）。
- **缺口**：fast path「不重算」没有独立断言（删 fast path 的变异仍绿——`readSessionLog` 缓存让 reads 次数不变）；游标复用行为缺少可观测测试。

### R1-3（major）· graph/list 步数回归

- **修**：`graph/list` 无实例时读 `readProjection(task.taskRef).document` 的步骤数（不读会话）；没投影才 phase 回退。
- **缺口**：没有「无实例 + 有投影 → nodeCount N」的测试，删投影读的变异仍绿。

### R1-4（major）· SCAN_CACHE TTL

- **修**：扫描缓存增加 `tasksRoot` 目录 `mtime` 维度（`statSync`，目录变化立刻重扫）；TTL 改 30 秒兜底；注释/测试名同步。
- **测试**：`followTasks.spec` 改为「目录 mtime 变化立刻重扫」。

### R1-5（major）· graph/list 先读 session

- **修**：`cwd = optionalString(input,'cwd') ?? await sessionCwd(...)`——带了 cwd 就不再读会话。
- **未完成**：`useWorkflow` 的 `cwd` 参数仍没有调用点（`WorkflowView` 的 `sessionCwd` 在 `useWorkflow` 之后才可用，需要 effect/ref 时序；本轮未接线，记录 defer）。

### R1-6（major）· DEBUG 行/日志残留

- **修**：删 `WorkflowSwitcher` 的 `DEBUG ...` 行与 `graph/list` 的 stderr 日志。

### R1-7（major）· 投影写入无测试

- **测试**：`graphDerived.spec`「ensureDerived(owner) 写投影：cursor + document」；含 viewer 不写断言。
- **变异**：去掉 owner 条件 → 红（killed）。

### minors

- **R1-8/R1-9（readProjection 形状校验）**：加 `document.nodes/edges` 数组、`cursor.seq/time` number、`steps` 数组校验。
- **R1-10（canApplyEdit view 分支）**：`editor.spec` 补 `patchResource {view}` true / `{label}` false / `{label,view}` false。
- **R1-11（时间分组接线）**：`listView.spec` 补 `arrangeList(..., {group:'time'})` 的四桶顺序。
- **projectionSlug 同名冲突**：defer（归档任务与活跃任务同 slug 极端情况）。

### 验证（第 1 轮核查修复后）

- `pnpm --config.verify-deps-before-run=false test`：`Tests 3 failed | 2130 passed (2133)`；失败恰为基线 `watchKit` 1 + `listView` 2。
- `biome check src/ tests/`：1088 files，无问题（exit 0）。
- `tsc --noEmit`：无输出（exit 0）。
- 变异：R1-1 红；R1-2/R1-3 的变异**仍绿**（测试缺口，见上）。

### Round 2 — 2026-12-04

Diff: `/Users/Dae/Downloads/codes/dsh-workflow-lite` 工作区 vs HEAD `b5004e9`（20 个修改文件 + 2 个未跟踪文件；本轮只读核查，未修改源码 / 测试 / 任务工件，只追加本文件）。
Reviewer: specrune-check（projection-check-2）
Candidate: green
New: R2-1, R2-2, R2-3, R2-4, R2-5, R2-6
Verified: R1-1 ~ R1-8、R1-10、R1-11；R1-9 保持 deferred

核查范围：

- 读取 `.specrune/tasks/12-03-derived-graph-incremental-projection/` 的 `prd.md`、`design.md`、`implement.md`、`task.json`、`implement.jsonl`、`check.jsonl` 与本文件；读取 `check.jsonl` 指向的 `.specrune/spec/guides/quality-guidelines.md` 与 `implement.jsonl` 指向的 `.specrune/spec/plugins/workflow-lite-bridge.md`。
- 逐行核查 `dsh-workflow-lite` 工作区 diff：`src/host/specruneTask.ts`、`src/host/projections.ts`、`src/host/rpc/graph.ts`、`src/host/workflowSteps.ts`、`src/host/followTasks.ts`、`src/host/store/layouts.ts`、`src/client/app/useWorkflow.ts`、`src/client/model/editor.ts`、`src/client/model/workflowList.ts`、`src/client/ui/hub/workflows/HubWorkflows.tsx`、`src/client/ui/hub/workflows/workflowView.tsx`、`src/index.ts`、`src/shared/wire/graph.ts` 及对应测试；并读取 `tests/host/projections.spec.ts` 全文。
- 针对 R1-1 ~ R1-11 逐条复核修复与测试；额外检查上一轮的 graph/load 快路径、layout view、`canApplyEdit`、会话缓存相关回归。

命令结果（在 `/Users/dae/Downloads/codes/dsh-workflow-lite`）：

- 聚焦测试：`pnpm --config.verify-deps-before-run=false exec vitest run tests/host/projections.spec.ts tests/host/graphDerived.spec.ts tests/host/specruneTask.spec.ts tests/host/followTasks.spec.ts tests/host/workflowSteps.spec.ts tests/client/listView.spec.ts tests/client/editor.spec.ts` → `Tests 2 failed | 205 passed (207)`；2 条失败均为基线 `tests/client/listView.spec.ts`（“按工作流”“按标签”），无新增失败。
- 全量测试（连续 2 次）：`Test Files 2 failed | 150 passed (152)`、`Tests 3 failed | 2130 passed (2133)`；失败恰为基线 `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条，与 implement.md 声明的基线一致。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1088 files in 269ms. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- `cd /Users/Dae/Downloads/codes/SpecRune && git status --porcelain core/`：空（exit 0）。
- `cd /Users/dae/Downloads/codes/dsh-workflow-lite && git diff --check`：无输出（exit 0）。

变异验证（每项临时改源码、跑对应测试后恢复；恢复后 sha256 与本节末一致）：

| 变异 | 内容 | 测试 | 结果 |
|---|---|---|---|
| M1 | `specruneTask.ts:269` 去掉 `options.owner === true &&`（viewer 也写投影） | `vitest run tests/host/graphDerived.spec.ts -t "写投影"` | `1 failed | 48 skipped`（R1-7 的 viewer 不写断言红）→ killed |
| M2 | `specruneTask.ts:193` 把 fast path 条件改成 `projection !== null && false`（禁用投影复用） | `specruneTask.spec.ts` + `graphDerived.spec.ts` | `82 passed (82)`，全绿 → 缺口 R2-1 |
| M3 | `rpc/graph.ts:121-124` 把 `projection` 置为 `null`（graph/list 不读投影） | `projections.spec.ts` + `graphDerived.spec.ts` | `53 passed (53)`，全绿 → 缺口 R2-2 |
| M4 | `followTasks.ts:221-227` 让 `tasksRootMtime()` 恒返回 0（停用 mtime 失效） | `followTasks.spec.ts` | `1 failed | 9 passed`（新任务不可见）→ killed |
| M5 | `rpc/graph.ts:103` 去掉 `optionalString(input, 'cwd') ??`（总是读 sessionCwd） | `projections.spec.ts` + `graphDerived.spec.ts` | `53 passed (53)`，全绿 → 缺口 R2-5 |

恢复后 sha256：`src/host/specruneTask.ts bfe1d7aa…bf972f`、`src/host/rpc/graph.ts ebc2ee82…9796d`、`src/host/followTasks.ts db82e573…1b48aeb`、`src/host/workflowSteps.ts edbf1608…d2867`、`src/host/projections.ts b7a079174…a9aaa726`；`git status --porcelain` 与核查前一致（22 项，均为任务原有未提交文件/未跟踪文件）。

逐条复核：

- **R1-1 · blocker · `src/host/specruneTask.ts:267-280` — verified**：`saveProjection` 现在只在 `options.owner === true` 时执行；`graphDerived.spec.ts:1297-1337` 的「ensureDerived(owner) 写投影：cursor + document」同时断言 owner 写入与 viewer 不写；M1 去掉 owner 条件后该用例 1 红。另用独立探针确认 viewer 在已有投影路径上不会覆盖旧投影（代码条件与测试一致）。
- **R1-2 · major · `src/host/specruneTask.ts:187-230`、`src/host/workflowSteps.ts:296-382` — verified（功能）**：`ensureDerived` 先 `readProjection` + `readSessionCursor`，`cursor.seq/time` 与投影一致时复用 `projection.steps`/`projection.document`，不再调用 `readTriggeredSteps`；`readCurrentStepAt` 走 `readSessionLog`。手工探针：第一次 owner ensure 返回 `['1.0','2.1']` 并写 cursor `{seq:8,time:...}`；把投影改成哨兵 `['9.9']` 后同 cursor 第二次 ensure 返回 `['9.9']`（fast path 生效）；追加一条事件并清缓存后第三次返回 `['1.0','2.1','2.2']` 且 cursor 变为 `{seq:9,...}`（新事件重算）。M2 禁用 fast path 后 82 条测试全绿，说明该行为没有自动化断言，见 R2-1；这是本轮核实并记录的已知测试缺口。
- **R1-3 · major · `src/host/rpc/graph.ts:117-129` — verified（功能）**：没有实例时按 `projection.document.nodes` 过滤步骤数，没投影才 `shownSteps(task.steps, [], phase)`。手工探针：构造 3 个步骤的投影、无实例调用 `graph/list` → `nodeCount: 3`、`readSession` 调用 0 次。M3 去掉投影分支后 `projections.spec.ts` + `graphDerived.spec.ts` 53 条全绿，见 R2-2；现有 `graphDerived.spec.ts:153` 的旧用例标题仍写「按会话触发集合算步数（P1-6）」但断言已改成 1，标题与断言相反，见 R2-3。
- **R1-4 · major · `src/host/followTasks.ts:214-252` — verified**：`scanCache` 以 `.specrune/tasks` 目录 `mtimeMs` 失效，`SCAN_CACHE_TTL_MS = 30_000` 兜底；`followTasks.spec.ts:176-187` 的「目录 mtime 变化立刻重扫」通过；M4 停用 mtime 后该测试 1 红。残留的注释/TTL 文案不同步见 R2-3。
- **R1-5 · major · `src/host/rpc/graph.ts:99-110`、`src/client/app/useWorkflow.ts:136-205` — verified（cwd 优先）/ deferred（useWorkflow 接线）**：探针 `graph/list({session:'s',cwd:'/tmp/given'})` → `readSession` 0 次；不带 cwd → 1 次，确认 `cwd` 优先。`useWorkflow` 的 `cwd` 参数仍没有调用点（`src/client/ui/shell/WorkflowView.tsx:147` 只传 4 个参数），与 Round 1 fix record 的 defer 一致；`HubWorkflows.tsx:123-129` 已传 `props.scope.cwd`。M5 去掉 cwd 优先后 53 条测试仍绿，见 R2-5。
- **R1-6 · major · `src/client/ui/shell/WorkflowSwitcher.tsx`、`src/host/rpc/graph.ts` — verified（源码）**：源码中已无 `wl-debug`、`DEBUG workflows=`、`[graph/list]` stderr 行（grep 为空）。注意 `lib/` 是 gitignored 的旧构建产物，当前仍含旧 `wl-debug`/`[graph/list]`；本次未执行 `pnpm run build`，使用打包产物前应重建（见未验证项）。
- **R1-7 · major · `tests/host/graphDerived.spec.ts:1297-1337` — verified**：owner ensure 写出的 `saved.document` 等于返回文档、`saved.cursor` 等于 `{seq:7,time:1796000000000}`；viewer 不写。M1 红，说明 owner 条件被测试钉住。
- **R1-8 · minor · `src/host/projections.ts:47-69` — verified（基本形状）/ 残余 R2-4**：`document.nodes/edges` 数组、`cursor.seq/time` number、`steps` 数组校验已加；`{"document":{},"cursor":{}}` 探针返回 `null`。但 `steps:[null]` 仍会被接受并让 `ensureDerived` 抛 `Cannot read properties of null (reading 'id')`，`document.viewport` 与 `projection.task` 也未校验，见 R2-4。
- **R1-9 · minor · `src/host/projections.ts:37-45` — deferred（维持）**：`projectionSlug` 只取 `basename(taskRef)`，活跃/归档同名任务或跨工作区同名任务会共用投影文件；dispatch 指定 defer，投影是可删缓存，冲突概率低。
- **R1-10 · minor · `src/client/model/editor.ts:238-250` — verified**：`editor.spec.ts:647-665` 的 `patchResource {view}` true、`{label}` false、`{label,view}` false 三条断言通过；`canApplyEdit` 仍只放行派生图的布局类编辑。
- **R1-11 · minor · `src/client/model/workflowList.ts:56-74` — verified**：`listView.spec.ts:163-203` 的四桶 `timeBucket` 与 `arrangeList(..., {group:'time'})` 组顺序断言通过；`WORKFLOW_GROUPS` 已含 `time`，`HubWorkflows`/选择器共用选项。

新 finding：

- **R2-1 · minor · `tests/host/specruneTask.spec.ts:75-79`、`tests/host/graphDerived.spec.ts:1297`**：R1-2 fast path「cursor 一致时复用投影、不重算」没有可观测自动化断言。M2 把 fast path 禁用后 `specruneTask.spec.ts` + `graphDerived.spec.ts` 82 条全绿；手工探针证明当前实现正确，但删掉该分支不会被测试发现。属于测试债，本轮记录、deferred；建议补一个「第二次 ensure 用哨兵投影」用例。
- **R2-2 · minor · `tests/host/graphDerived.spec.ts:153-184`、`src/host/rpc/graph.ts:120-128`**：R1-3 没有「无实例 + 有投影 → nodeCount N」的用例。M3 去掉 graph/list 投影读后 `projections.spec.ts` + `graphDerived.spec.ts` 53 条全绿；手工探针得到 `nodeCount: 3`、`readSession: 0`。测试债，deferred；建议补构造投影后 `graph/list` 的用例。
- **R2-3 · minor · `tests/host/graphDerived.spec.ts:153`、`src/host/rpc/graph.ts:111-116`、`src/host/followTasks.ts:42,248`、`tests/host/followTasks.spec.ts:176`**：多处旧文案/测试名与新行为不一致：(a) `graphDerived.spec.ts:153` 标题仍写「按会话触发集合算步数（P1-6）」而断言是 phase 回退 1；(b) `graph.ts:113-115` 仍写「没有实例时按 phase 回退（不逐任务读会话）」「精确步数在打开图建实例后给出」，但代码读投影且 graph/load 已不建实例；(c) `followTasks.ts:42` 仍写「每次现场扫（派生数据不缓存，任务数上百时再按 mtime 优化）」，与上方 `scanCache` 注释和实现矛盾；`:248` 与 `followTasks.spec.ts:176` 写「不靠 TTL 等 5 分钟」，实际 TTL 已是 30 秒。无行为影响，deferred，建议随下轮清理。
- **R2-4 · minor · `src/host/projections.ts:58-65`、`tests/host/projections.spec.ts:103-113`**：`readProjection` 形状校验仍不完整：探针写入 `steps:[null]` 时返回对象而非 `null`，随后 `ensureDerived` fast path 在 `steps.map((entry) => entry.id)` 处抛错；缺失 `document.viewport` / `projection.task` 也会被接受；测试只覆盖坏 JSON，没有覆盖形状校验。这是 R1-8 的残余边界，deferred（投影为可删缓存、正常路径由本插件自写）。
- **R2-5 · minor · `tests/host/graphDerived.spec.ts`、`tests/host/projections.spec.ts`（R1-5 覆盖缺口）**：`graph/list` 的 `cwd` 优先没有自动化断言。M5 改成总是调用 `sessionCwd` 后 53 条测试全绿；手工探针 with cwd 0 次、without cwd 1 次确认行为正确。deferred 测试债。
- **R2-6 · minor · `src/host/workflowSteps.ts:516-544`**：`subagentActive` 仍直接 `await query.readSession(child.id)` 与 `query.traceSession(sessionId)`，没有复用本任务新增的 `readSessionLog` / `traceSessionCached` 缓存；探针用 3 个 descendants 调用 `subagentActive` 得到 `readSession` 4 次（主会话 + 3 子会话）。功能不受影响，但 `ensure` 的全量路径仍会重复读子会话，属于性能债，deferred；建议改用 `readSessionLog`/`traceSessionCached`。

未验证项 / 需主会话裁决：

- **`readSessionLog` 5 分钟缓存窗口内的新事件可见性**：`readSessionLog` 以固定 5 分钟 TTL 缓存整个会话快照；用非同一数组的快照探针（模拟真实 `readSession` 返回）第一次 owner ensure 后追加事件、再 ensure（不清缓存）仍返回旧的 `['1.0']`，投影 cursor 也停在旧值。`specruneTask.spec.ts` 的 `fire()` 每次 `clearSessionCache()` 模拟下一轮，因此没有覆盖真实窗口。design.md 第 9 行写「缓存命中（5 分钟内）→ 复用投影」，但第 10 行又写「会话有新事件 → 重算」；两者在当前实现下不能同时成立。这不影响本任务验收 #1/#2/#3（graph/load 秒开、投影持久化、时间分组），但可能让同 phase 内的步骤推进最多滞后 5 分钟；请主会话确认这是可接受的设计权衡还是需要下一轮修（不在本轮擅自改代码）。
- **GUI / 打包产物**：未启动真实浏览器或 DSH 实例验证画布渲染；`lib/` 是 gitignored 旧构建产物，仍含旧 `DEBUG` / `[graph/list]` 调试行（`lib/client.js:173598`、`lib/index.mjs:9640`），本轮未执行 `pnpm run build`。源码已清理，使用打包产物前需重建。
- **性能**：未用真实 5500 事件会话复测 `graph/list` / `graph/load` 的墙钟耗时；只做了调用次数与代码路径探针。
- **DST**：`timeBucket` 仍用固定 `86_400_000ms` 计算昨天/本周边界，DST 切换日可能错桶（Round 1 已记录，未新增 finding）。
- **R1-9** 的投影文件同名冲突仍为既有 defer（归档/跨工作区同名任务）；本轮未发生变化。

R1 复核状态：R1-1 verified；R1-2 verified（测试缺口 R2-1）；R1-3 verified（测试缺口 R2-2）；R1-4 verified（文案残余 R2-3）；R1-5 verified（useWorkflow 接线 defer）；R1-6 verified（lib 未重建）；R1-7 verified；R1-8 verified（残余 R2-4）；R1-9 deferred；R1-10 verified；R1-11 verified。新 finding R2-1 ~ R2-6 均为 minor，deferred。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-04）。R1-1（blocker）verified（owner-only 写投影）；R1-2/R1-3 功能 verified（fast path / 投影步数，测试缺口 R2-1/R2-2 deferred）；R1-4~R1-11 verified；R2-1~R2-6 minor deferred。已知限制：`readSessionLog` 5 分钟缓存使同 phase 新事件最多滞后 5 分钟进入投影（验收 #1/#2/#3 不受影响）。真机验证待宿主重启。

### Round 3 — 2026-12-04

Diff: `/Users/dae/Downloads/codes/dsh-workflow-lite` 工作区 vs HEAD `b5004e9`（21 个修改文件 + 2 个未跟踪文件；本轮只读核查源码 / 测试，只追加本文件）。
Reviewer: specrune-check（projection-check-3）
Candidate: red
New: R3-1, R3-2, R3-3, R3-4, R3-5, R3-6, R3-7
Verified: R1-1 ~ R1-8、R1-10、R1-11 保持 Round 2 verified；R1-9 deferred；R2-1 ~ R2-6 保持 deferred

核查范围：

- 读取 `.specrune/tasks/12-03-derived-graph-incremental-projection/` 的 `prd.md`、`design.md`、`implement.md`、`task.json`、`implement.jsonl`、`check.jsonl` 与本文件；读取 `check.jsonl` 指向的 `.specrune/spec/guides/quality-guidelines.md`、`.specrune/spec/guides/testing-guidelines.md` 与 `implement.jsonl` 指向的 `.specrune/spec/plugins/workflow-lite-bridge.md`。
- 逐行复核 `dsh-workflow-lite` 工作区 diff（`src/host/rpc/graph.ts`、`src/host/workflowSteps.ts`、`src/host/specruneTask.ts`、`src/host/projections.ts`、`src/host/followTasks.ts`、`src/host/store/layouts.ts`、`src/client/ui/shell/switcherFace.tsx` 及对应测试）；重点核查本轮两处真机修复：`graph/load` 派生分支的现场生成 / 投影写入 / 实例优先，以及 `switcherFace` 标准模式 `end`。
- 复核 R1-1 ~ R1-11、R2-1 ~ R2-6 的当前状态；`tests/host/graphDerived.spec.ts` 当前 49 条。

命令结果（在 `/Users/dae/Downloads/codes/dsh-workflow-lite`）：

- `vitest run tests/host/graphDerived.spec.ts` → `Tests 49 passed (49)`。
- 聚焦回归：`vitest run tests/host/projections.spec.ts tests/host/graphDerived.spec.ts tests/host/specruneTask.spec.ts tests/host/followTasks.spec.ts tests/host/workflowSteps.spec.ts tests/client/listView.spec.ts tests/client/editor.spec.ts` → `Tests 2 failed | 205 passed (207)`；2 条失败均为基线 `tests/client/listView.spec.ts`（“按工作流”“按标签”），无新增失败。
- 全量：`pnpm --config.verify-deps-before-run=false test` → `Test Files 2 failed | 150 passed (152)`、`Tests 3 failed | 2130 passed (2133)`；失败恰为基线 `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` → **exit 1**：`Checked 1088 files in 280ms. No fixes applied. Found 2 errors. Found 1 warning.` 具体为 `src/host/workflowSteps.ts:631` `lint/correctness/noUnusedFunctionParameters`（`options` 未使用）、`src/host/rpc/graph.ts:7` `assist/source/organizeImports`（import 排序）、`tests/host/graphDerived.spec.ts:320` 格式化（长 `toEqual` 数组）。与 dispatch 的「biome 0」不符，见 R3-3。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` → exit 0（无输出）。
- `git diff --check` → exit 0；`cd /Users/Dae/Downloads/codes/SpecRune && git status --porcelain core/` → 空。
- 工作区状态：23 项（21 M + 2 ??），与核查前一致；本轮临时探针文件已删除，无源码 / 测试残留改动。

真机验证记录：主会话转述用户已确认「历史图完整 + 标准模式时间」；本轮未启动真实浏览器 / DSH 实例独立复现，仅做源码、单元测试与临时探针验证（见未验证项）。

逐项复核（两处修复）：

1. **`graph/load` 无投影 + 有 session → 现场生成并写投影**：探针（临时 vitest 夹具，session 事件含 `task create` / `task start` / `specrune_implement` / `specrune_check`）得到节点 `['1.0','1.4','2.1','2.2','task-prd']`；磁盘投影 `task` 与 `task.fact` 深相等、`steps` 为 `['1.0','1.4','2.1','2.2']`、`savedAt` 可被 `Date.parse` 解析为 ISO、`document` 与返回文档一致。**功能正确，但「并写投影」没有自动化断言（R3-4）**。
2. **无 session → phase 回退**：探针首次 `graph/load` 无 session 返回 `['2.1']`（phase 回退正确）；但同一调用**把该 1 步图写入投影**（`steps: ['2.1']`），随后带 `session-a` 再调 `graph/load` 仍返回 `['2.1']` 且 `readSession` 调用 0 次——历史图缺步骤问题会被永久缓存，见 R3-1。
3. **实例优先**：探针先写一份 1 步旧投影，再 `derived.ensure` 一个 2 步实例（`['1.0','2.1']`），`graph/load` 返回实例的 `['1.0','2.1']`，行为正确；但现有「跟随实例已存在」用例没有构造旧投影，反转优先级的变异仍全绿（R3-6）。
4. **`switcherFace` 标准模式时间**：探针 `workflowFace(..., {standard:true, sort:'recent', now})` 的 `end` 为 `pastTime` 结果 `09:00`（非 `null`）；compact 分支同为 `09:00`。行为正确，但 tests/client 无任何 `workflowFace` 用例，变异不红（R3-5）。

变异验证（临时改源码 → 跑测试 → 恢复；每项恢复后 sha256 与下表一致）：

| 变异 | 内容 | 测试 | 结果 |
|---|---|---|---|
| M1 | `src/host/rpc/graph.ts` 删除 `generated === undefined` 内的 `readTriggeredSteps` 现场生成，改回 phase 首步 | `vitest run tests/host/graphDerived.spec.ts -t "无投影时"` | `1 failed | 48 skipped`（期望 4 步、实际 `['2.1','task-prd']`）→ killed |
| M2 | `src/client/ui/shell/switcherFace.tsx` 标准分支 `end: pastTime(...)` → `end: null` | `vitest run tests/client` | `2 failed | 717 passed`；2 条均为基线 listView，无新增失败 → **未 killed**（R3-5） |
| M3 | `src/host/rpc/graph.ts` 写投影的 `steps: shownSteps(...)` → `steps: []` | `vitest run tests/host/graphDerived.spec.ts -t "无投影时"` + `tests/host/projections.spec.ts` | `1 passed` + `4 passed`，全绿 → **未 killed**（R3-4） |
| M4 | `src/host/rpc/graph.ts` `instanceDoc ?? projection?.document` → `projection?.document ?? instanceDoc` | `vitest run tests/host/graphDerived.spec.ts tests/host/projections.spec.ts` | `49 passed` + `4 passed`，全绿 → **未 killed**（R3-6） |

恢复后 sha256（与变异前逐字一致）：`src/host/rpc/graph.ts c4014176458971dd751c7882350b84543bf75651381ea65461f1c9843cb2c819`、`src/client/ui/shell/switcherFace.tsx 080336e8a74938036e8e51832d3f78d6930988862f1bed78778dacee2a4a9821`、`src/host/workflowSteps.ts 598e84e38c28c3f2663a16507107558c48a52a231543d885999d5fae02cb8d30`、`tests/host/graphDerived.spec.ts 1d1019d3c5b06dd63e57242286f7af5c9b2911171194e33fec97ada4f5f28ffb`。

新 finding：

### R3-1 · blocker · `src/host/rpc/graph.ts:156-181`（另 `tests/host/projections.spec.ts:129-139`）
Evidence: `graph/load` 在没有实例 / 投影且**没有 session**（或 session 不属于该任务、`readTriggeredSteps` 返回空）时，用 phase 回退生成 1 步图，然后无条件 `saveProjection` 写盘（`cursor: { seq: 0, time: Date.now() }`）。探针复现：无 session 首次打开 → 磁盘投影 `['2.1']`；随后带 `session-a` 打开 → 仍 `['2.1']`，`readSession` 0 次、没有任何重新生成机会（历史归档任务不会再跑 `ensure`）。`src/client/app/diskPatch.ts:24` 与 `src/client/app/useVersions.ts:267` 都调用不带 session 的 `graph/load`，真实路径可达；这恰好复活本任务要修的「历史图缺步骤」，并把坏结果持久化。`projections.spec.ts:129-139` 的「没有投影：phase 回退」用例没有断言不写投影，未拦住该行为。
Status: open

### R3-2 · major · `src/host/workflowSteps.ts:627-658`（签名 `:631`；调用 `src/host/rpc/graph.ts:158-164`）
Evidence: `readTriggeredSteps` 新增的 `options: { skipChildren?: boolean }` 从未被读取；探针 `readTriggeredSteps(query, 'session-a', taskDir, { skipChildren: true })` 仍调用 `traceSession:session-a` 与 `readSession:child-1`，即 `graph/load` 首次现场生成仍枚举并读取全部 descendant 会话（真实 43 个 descendants 时首开可能重新卡住）。biome 也把 `options` 报为 `noUnusedFunctionParameters`（R3-3）。dispatch 要求「恢复 `skipChildren` 选项」，当前实现是死参数。
Status: open

### R3-3 · blocker · `src/host/workflowSteps.ts:631`、`src/host/rpc/graph.ts:7`、`tests/host/graphDerived.spec.ts:320`
Evidence: `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` 退出码 1，`Found 2 errors. Found 1 warning.`：workflowSteps 未使用参数（warning）、graph.ts import 排序（error）、graphDerived.spec 格式化（error）。dispatch 明确要求 biome 0；当前门禁不可过。
Status: open

### R3-4 · major · `tests/host/graphDerived.spec.ts:284-321`
Evidence: 用例标题「无投影时 graph/load 现场生成（读会话一次）并写投影（J）」只断言节点 id，未断言 `readProjection` 结果、`task` / `steps` / `savedAt`，也未断言 `readSession` 调用次数。变异 M3 把 `saveProjection` 的 `steps` 改成 `[]` 后，该用例与 `projections.spec.ts` 仍全绿（`1 passed` + `4 passed`）；「写投影参数正确」这一必查项没有自动化保护。
Status: open

### R3-5 · major · `src/client/ui/shell/switcherFace.tsx:36-41`（无对应测试）
Evidence: 标准模式 `end: pastTime(t, entry.updatedAt, options.now)` 是行为变更，但 `tests/client` 无任何文件 import `workflowFace` / `switcherFace`；变异 M2（改成 `end: null`）跑 `vitest run tests/client` 仍只有 2 条基线 listView 失败、717 passed，变异未被 kill。dispatch 要求的「去掉 `end: pastTime` → 测试红」不成立。
Status: open

### R3-6 · major · `tests/host/graphDerived.spec.ts:269-282`
Evidence: 「跟随实例已存在：graph/load 优先用实例 document（J）」只建实例、不建旧投影，无法验证「投影旧 1 步不再压过实例」。变异 M4 把 `instanceDoc ?? projection?.document` 反转为 `projection?.document ?? instanceDoc` 后，`graphDerived.spec.ts` 49 条 + `projections.spec.ts` 4 条全绿；手工探针确认当前行为正确（实例 `['1.0','2.1']` 胜过旧投影 `['1.0']`），但测试不足以钉住该修复。
Status: open

### R3-7 · minor · `src/host/specruneTask.ts:267-268`、`tests/host/specruneTask.spec.ts:324`
Evidence: `specruneTask.ts` 注释仍写「viewer（`run/latest`/`graph/load`）用别的会话重算会覆盖 owner 的历史投影（R1-1）」「只 owner 写」，但当前 `graph/load` 已新增投影写入口；`specruneTask.spec.ts:324` 注释写「会话日志有 1 秒缓存」，实际 `LOG_CACHE_TTL_MS = 300_000`（5 分钟）。文案债，不影响功能；deferred。
Status: deferred

旧 finding / 回归复核：

- R1-1（blocker）：`ensureDerived` 仍是 `options.owner === true` 才写投影，`graphDerived.spec.ts` 的 owner 写 / viewer 不写用例通过，保持 verified；但 `graph/load` 新增的写入口不受该 owner 条件约束，形成 R3-1，不能算完全守住「owner-only 写投影」。
- R1-2 ~ R1-8、R1-10、R1-11：当前 diff 未改变 Round 2 验证的实现；R1-2 的 fast path / R1-3 的 graph-list 投影步数仍有 R2-1 / R2-2 测试缺口（deferred）。R1-9 维持 deferred。
- R2-1 ~ R2-6：全部维持 deferred；R2-3 的旧文案（`graph.ts:111-116`、`followTasks.ts:42,248`）、R2-4 的 `readProjection` 形状校验残余仍在（非本轮新问题）。
- 任务 I 回归：全量测试只有声明基线失败，`tests/host/stepSignals.spec.ts` 的 shell 循环前缀用例通过，未发现任务 I 修复被破坏。

未验证项 / 需主会话裁决：

- 真机 GUI：本轮没有启动浏览器或 DSH 实例，未独立复现「历史图完整 + 标准模式时间」；上面记录了用户已确认的主会话转述。R3-1 的无 session 打开路径是否会出现在真实 GUI，取决于各入口是否总带 session（`diskPatch.ts:24` / `useVersions.ts:267` 不带，需主会话确认这些入口是否可能落到派生图）。
- 性能：未用真实 5500 事件会话 / 43 descendants 复测 `graph/load` 首次生成墙钟耗时；R3-2 的 skipChildren 缺失会使该路径更慢。
- `lib/` 构建产物：本轮 `grep wl-debug` / `[graph/list]` 在 `lib/client.js`、`lib/index.mjs` 均为 0，但未执行 `pnpm run build`，不保证打包产物与源码同版本。
- DST：`timeBucket` 仍用固定 86,400,000ms 计算昨天 / 本周边界（Round 1 备注，未新增 finding）。

Candidate: red（新 blocker R3-1、R3-3，新 major R3-2、R3-4、R3-5、R3-6；R3-7 minor deferred。所有新 finding 为 open/deferred，需下一轮修复后重新核查。）

## 真机验证与 Verdict

**真机验证**（用户确认，2026-12-04）：重启 DSH NEXT 后——
1. 历史派生图**秒开**（投影缓存；首次现场生成一次）；
2. 历史图**步骤完整**（实例/投影/现场生成三层）；
3. 「工作流」页**标准模式显示时间**；
4. 资源卡设置（展示/大小/样式）保存正常；
5. 时间分组选项可用（今天/昨天/本周/更早）。

**Round 3 — Verdict: green**（主会话确认）。R3-1（无 session 不写投影）、R3-2（skipChildren 生效）、R3-3（biome）已修复；R3-4/R3-5/R3-6 测试补齐；R3-7 minor deferred。全量 2132/3（基线，连续两次）、biome/tsc/build 通过。
