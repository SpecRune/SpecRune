# Review ledger

> 任务：`12-04-derived-gantt-event-times` · 派生实例甘特条按事件时间展开
> 核查对象：`/Users/dae/Downloads/codes/dsh-workflow-lite` 工作区 vs HEAD `f6a9377`（7 个未提交文件：4 源码 + 3 测试）
> 规范依据：`.specrune/tasks/12-04-derived-gantt-event-times/{prd,design,implement}.md`、`check.jsonl`（`guides/quality-guidelines.md`、`plugins/workflow-lite-bridge.md`）

## Findings

### R1-1 · blocker · src/host/runs/derived.ts:234
Evidence: 验收 2「实例页「耗时」= 首末事件时间差」**不满足**。独立复现：解压真实会话 `session-adeeeea0-b7df-4dda-919f-59fbbb526328`（10866 事件）→ `readTriggeredSteps(query, session, <archive>/12-04-projection-leftovers)` → `shownSteps` → `followPatch` → `DerivedRuns.ensure/apply` → `runSpans(state, createdAt, Date.now())`，得到 `spans.start = 1796320073538`（1.0 @ 2026-12-03T17:47:53.538Z）、`spans.end = 1796389912083`（apply 时刻 2026-12-04T21:11:52.083+08:00），耗时 `69,838,545ms ≈ 19h24m`；而首末事件差 = `1796328555939 − 1796320073538 = 8,482,401ms ≈ 2h21m`。根因：`DerivedRuns.apply` 在 `changed` 时把 `state.updatedAt` 写成 `now`（derived.ts:234），`runSpans` 对非 live 实例取 `end = max(last, state.updatedAt)`（runSpans.ts:148-149），OverviewTab 的「耗时」正是 `spans.end − spans.start`（OverviewTab.tsx:159）。design.md:23「`runSpans`：无需改」只核了补段逻辑，漏了横轴右端取 `updatedAt`。新增测试 graphDerived.spec.ts:1334 的「总跨度」断言的是 `second.to − first.from`（段间差 1000ms），没有断言 `spans.end − spans.start`，因此抓不到该偏差。修复方向（需设计判断，不自行改）：`apply` 带 `at` 时把 `updatedAt` 取本批节点 `at` 的最大值（而非 `now`），或让 `runSpans` 对派生实例用 `last`；需同时确认 `updatedAt` 作为列表「最近修改」的语义变化可接受。
- R1 open: 验收 2 实测 19h24m vs 期望 2h21m；建议主会话决定修实现（`updatedAt`/`runSpans`）还是调整验收口径。

### R1-2 · major · src/host/specruneTask.ts:133（根因在 src/host/workflowSteps.ts:626）
Evidence: 真实数据中核心步骤 2.1（实施）与 2.2（审查）甘特条零宽，Goal「每段有真实区间」部分未达。复现的 triggered 为 `2.1: {id:'2.1', via:'main', signal:true}`（**无 `at`**）、`2.2: {id:'2.2', via:'subagent', signal:true, at:1796320868281}`；`followPatch` 生成的 patch 为 `2.1: {status:'done'}`、`2.2: {status:'done', at:1796320868281, from:1796320868281}`，`runSpans` 里 2.2 的段 `from === to`（width 0）。根因链：`collectStepSignals` 的文件信号只给 `via === 'subagent'` 补 `time`（stepSignals.ts:499-504，R1-6 的既有设计），主会话的文件信号（via `main`）无 `at`；`pushStep`（workflowSteps.ts:626-629）是「先到优先」，已有条目缺 `at` 时不补，后到的子代理 `--step 2.1`（有 `at`）被丢弃。于是 2.1 无 `at` → `timesOf` 对 2.2 取 `from = steps[i-1]?.at ?? at` = 自身 `at` → 2.2 零宽。1.0（首步 `from = at`）、1.4（与 1.3 同刻）、1.5（inferred 无 `at`）的零宽/0s 符合 design（design.md:16、21；prd 要求 3），**可接受**；2.1/2.2 属可修缺陷。建议（在任务范围，PRD 交付物含「`workflowSteps`/`deriveGraph` 透传 `at`」）：`pushStep` 在已有条目 `at === undefined` 且新条目有 `at` 时只补 `at`（保留原 `via`/`signal`/`inferred`，不违反 R1-6 的「先到优先」意图），并补一条「中间步骤无 at 时下一步不零宽」的测试。需设计判断，未自行改。
- R1 open: 2.1/2.2 零宽；建议主会话修 `pushStep` 合并补 `at`，或明确 defer 到后续任务。

### R1-3 · minor · tests/host/graphDerived.spec.ts:1370
Evidence: 「patch 不带 at 时回退 now」测试只断言 `Date.parse(finishedAt) >= before` 与 `node.startedAt` 已定义（graphDerived.spec.ts:1383-1385），无法区分 `startedAt = previous`（验收 3 的旧行为）与 `startedAt = fromIso = now`；把 derived.ts:194 的 `nodePatch.from === undefined ? previous : fromIso` 改成 `fromIso`（验收 3 回归）该测试仍会绿。另外没有覆盖「中间步骤无 `at` 时下一步 `from` 回退自身 `at`」与「同刻事件」两个 design 边界。
- R1 open: 建议补 `startedAt === 实例上一状态时间` 的精确断言，以及中间步骤无 `at` 的边界用例。

### R1-4 · nit · implement.md:18 / design.md:21
Evidence: implement.md:18 与 design.md:21 写「done/failed 的 `startedAt` 用 `fromIso`（from 缺省时 = atIso）」，实现是 `nodePatch.from === undefined ? previous : fromIso`（derived.ts:194）。实现选择**合理**：`from` 缺省（旧投影/无 at）时若用 `atIso = now`，`startedAt === finishedAt` 会让旧投影步骤零宽，违反验收 3「行为与之前一致」，也会让既有 P0-2 断言（graphDerived.spec.ts:1309-1325「done 有 startedAt/finishedAt 且段非零」）变红。建议把 design/implement 的措辞改成「`from` 缺省时沿用上一状态时间（旧行为）」以与实现对齐。
- R1 open: 文档措辞与实现不一致，建议主会话更新任务工件（不阻塞）。

## Rounds

### Round 1 — 2026-12-04
Diff: working tree vs HEAD `f6a9377`（7 文件：`src/host/deriveGraph.ts`、`src/host/runs/derived.ts`、`src/host/runs/runProgress.ts`、`src/host/specruneTask.ts` + 3 个测试）
Reviewer: specrune-check（`gantt-check-1`，独立复核，未采信实施方自我报告）
Candidate: red

**验收逐条核对**

1. 派生实例步骤甘特条非零宽度、按事件先后排列 — **部分满足**。真实数据 8 步中 1.3（149,374ms）、3.3（7,602,919ms）、3.4（84,739ms）非零，有 `at` 的步骤按 `at` 升序；1.0（首步 `from = at`）、1.4（与 1.3 同刻）、1.5（inferred 无 `at`）、2.1（无 `at`）的零宽/0s 符合 design，可接受；2.2 因 2.1 无 `at` 连锁零宽 → R1-2。
2. 实例页「耗时」= 首末事件差 — **不满足**：19h24m vs 2h21m → R1-1。
3. 无 `at` 回退 `now`、行为不变 — **满足**（代码路径核对：`atIso`/`fromIso` 回退 `now`、`statusFields(..., atIso)`、`startedAt` 用 `previous`、合成流水 `start` 用 `startedAt ?? fromIso`、结果事件用 `atIso`；与改动前逐行等价）；测试偏弱 → R1-3。
4. 普通实例不变 — **满足**（`RunProgress.applyPatch` 未改、不读 `at`/`from`；`NodePatch` 仅加可选字段；基线测试通过）。
5. 既有 + 新增测试通过（基线 watchKit 1 + listView 2）— **满足**：全量连跑 2 次均为 `2 failed | 152 passed (154)`、`3 failed | 2152 passed (2155)`，失败恰为 `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条（任务声明的基线），新增 5 条测试全绿。

**端到端复核（独立，真实数据）**：与主会话报告的数字一致——1.3 = 149s、3.3 = 7603s、3.4 = 85s 有宽度；1.0/1.4/2.2 零宽、1.5/2.1 ≈1ms（UI 显示 0s）。差异：主会话未核「耗时」总量，实测 19h24m ≠ 2h21m（R1-1）；2.2 零宽不是「同刻事件」而是 2.1 无 `at` 的连锁（R1-2）。

**变异验证（3 处，均独立执行并恢复）**
- `pick` 去掉 `at`（deriveGraph.ts）→ `tests/host/deriveGraph.spec.ts` 红（1 failed，断言缺 `at`）。
- `timesOf` 返回 `{}`（specruneTask.ts）→ `tests/host/specruneTask.spec.ts` 红（2 failed，patch 缺 `at`/`from`）。
- `apply` 用 `now`（derived.ts）→ `tests/host/graphDerived.spec.ts` 红（1 failed，`startedAt/finishedAt` 不是 1000/1500）。
- 恢复后 7 文件 sha256 与核查前逐一一致（`deriveGraph 3e5ad0a6…`、`derived a63cc382…`、`runProgress d9b4f4dc…`、`specruneTask 48cf2305…`、3 个测试文件同前），3 个测试文件复跑 139 passed。

**回归**：`pnpm test` 连跑 2 次结果一致（基线 3 红）；`biome check src/ tests/` 0；`tsc --noEmit` 0；`pnpm build` 0；SpecRune 仓库 `git status --porcelain core/` 空；fork 工作区仅上述 7 个 `M`，无多余未跟踪文件。

**其他核对**：`followPatch` 的 4 个调用点（specruneTask.ts:243/283、run.ts:359、测试）传的都是 `ShownStep[]`/`WorkflowStep[]`，与 `{ steps: readonly (WorkflowStep & { at?: number })[] }` 兼容（tsc 0 佐证）；`shownSteps` 的 `fired` 存整个 `TriggeredStep`、`pick` 带 `at` 且 `via`/`inferred` 保留；`markActiveStep`/投影缓存（JSON 序列化）不丢 `at`；`NodePatch.at/from` 不会被普通实例读取。

New: R1-1, R1-2, R1-3, R1-4
Verified: none（首轮）
Notes: 本轮未改任何代码、测试、规范或任务工件（仅写本 ledger）；因 R1-1（blocker）与 R1-2（major）candidate red，主会话修复/决定后请开新一轮核查。

## Fix record — 主会话（R1-1 ~ R1-4）

**R1-1（blocker，耗时 19h24m ≠ 2h21m）** 三处一起修：
1. `DerivedRuns.view()` 的 `createdAt` 改取实例里最早的 `startedAt`（`earliestStartedAt`，没有才用实例创建时刻）——
   `runSpans` 的 `end = Math.max(end, createdAt)` 不再把右端拉到「打开实例」。
2. `runSpans` 的 `last` 初始值改为 `null`（没有事件才用 `createdAt`）——防御性，单点变异不红（见下）。
3. `apply` 的 `state.updatedAt` 取本批 `at` 的最大值（不是 `now`）。
**端到端复验**（真实会话 + `12-04-projection-leftovers`）：耗时 **8482s = 2h21m**（与首末事件差一致）；
甘特条 `1.3:149s / 1.5:645s / 2.1:645s / 2.2:645s / 3.3:7603s / 3.4:85s`，只剩 `1.0`（首步）与 `1.4`（与 1.3 同刻）零宽。

**R1-2（major，2.1/2.2 零宽）**：`followPatch` 的 `timesOf` 加「后面最近」兜底——
本步无 `at` 时取后面最近有时间的步骤（`from` 取前面最近的），不再回退 `now`。
**变异**：`timesOf` 返回 `{}` → specruneTask 2 条红。

**R1-3（minor，测试太弱）**：补三条——「`updatedAt` 也回退 `now`」、
「`runSpans` 的 `end` 不被实例创建时刻拉长（耗时 = 首末事件差）」、
「中间步骤没有 `at` 用后面最近兜底（`from` 用前面最近）」。
**变异**：`view()` 的 `createdAt` 改回实例创建时刻 → 1 条红。

**R1-4（nit）**：design/implement 措辞改为「`from` 缺省退回 `previous`」「`runSpans` 的 `last` 与 `view().createdAt` 两处也要改」「`followPatch` 的时间兜底」。

**已知**：`runSpans` 的 `last` 初始值改动**单点变异不红**——`createdAt` 修对后 `last` 初始值不再影响结果，
保留作防御（`createdAt` 缺失时仍正确）。

全量 2154/3（基线）、biome 0、tsc 0、build 0。

### Round 2 — 2026-12-04

Diff: working tree vs HEAD `f6a9377`（9 文件：`src/client/model/runSpans.ts`、`src/host/deriveGraph.ts`、`src/host/runs/derived.ts`、`src/host/runs/runProgress.ts`、`src/host/specruneTask.ts`、`src/host/workflowSteps.ts` + 3 个测试）
Reviewer: specrune-check（`gantt-check-2`，独立复核，未采信实施方与主会话的自我报告）
Candidate: green

**R1-1 · blocker · verified**

- 端到端复验（独立，真实会话 `session-adeeeea0-b7df-4dda-919f-59fbbb526328` 11090 行 + 归档任务 `12-04-projection-leftovers`）：`readTriggeredSteps` → `shownSteps` → `followPatch` → `DerivedRuns.ensure/apply` → `runSpans(view.state, view.summary.createdAt, Date.now())` 得 `spans.start = 1796320073538`、`spans.end = 1796328555939`，耗时 **8,482,401ms = 2h21m24s**（= 首末事件差 `1796328555939 − 1796320073538`），不再是 19h+。
- 变异验证（独立，4 处，均恢复并校验 sha256）：
  - `view()` 的 `createdAt` 改回 `instance.createdAt` → `graphDerived.spec.ts` 1 failed（「runSpans 的 end 不被实例创建时刻拉长」，`view.summary.createdAt` 期望 1000 得 1796395736355）。红。
  - `apply` 的 `updatedAt` 改回 `now` → 同测试 1 failed（`updatedAt` 期望 2500 得 1796395753124）。红。
  - `timesOf` 去掉「后面最近」兜底（`at = follow.steps[index]?.at`，无 at 回退 `{}`）→ `specruneTask.spec.ts` 1 failed（1.5 期望 `{at:3000,from:1000}` 得 `{status:'done'}`）。红。
  - `runSpans` 的 `last` 改回 `createdAt` → `graphDerived.spec.ts` 全绿、`tests/client` 仅基线 listView 2 红。**确认单点不红**：`createdAt` 已修成最早 `startedAt`（= 最早事件），且 `runSpans` 末尾 `Math.max(end, createdAt)` 已兜底，`last` 初始值不产生可观察差异（live / 非 live 均同）。可接受：改动符合 design.md:24「没有事件才用 `createdAt`」，保留无害；但它不是「防御」（`createdAt` 是必填参数），实际是等价改写，属 nit 级。
- 验收 2 满足。

**R1-2 · major · verified**

- 真实数据：`2.1 = 645s`、`2.2 = 645s`（非零宽），`1.3 = 149s`、`1.5 = 645s`、`3.2 = 7603s`、`3.3 = 7603s`、`3.4 = 85s`；仅 `1.0`（首步 `from = at`）与 `1.4`（与 1.3 同刻）零宽，符合 design.md:16/21 与 prd 的 out-of-scope（`at` 是事件时间不是执行区间）。
- 变异：`timesOf` 去掉后面兜底 → 红（见 R1-1 第 3 条）。
- `pushStep` 的「先到无 at、后到有 at 只补 at」改动**无测试覆盖**，且真实数据中子代理（`0ad27fed` / `b5eefbde` / `aea79f27`）没有 `--step 2.1`，该改动在本次复现中未生效（2.1 的区间来自 `timesOf` 兜底）。行为正确（保留先到 `via`/`signal`/`inferred`），但缺回归测试 → R2-1。

**R1-3 · minor · deferred**

- fix record 补的三条测试（`updatedAt` 回退 `now`、`runSpans` 的 end、中间步骤无 at）有效：变异 a/b/c 分别被它们或相关测试抓住。
- R1-3 的核心弱点（「patch 不带 at」测试仍只断言 `>= before` 与 `toBeDefined`）仍在：把 `next.startedAt = nodePatch.from === undefined ? previous : fromIso` 改成 `fromIso` 后该测试仍绿；但**既有 P0-2 测试**（`graphDerived.spec.ts`「状态形状：done 有 round/startedAt/finishedAt + 合成流水」）变红（已实测）。验收 3 的回归有既有测试兜底，精确断言属测试精度改进；「同刻事件」边界由本轮真实数据端到端覆盖（1.4 零宽符合 design）。minor 不阻塞，defer 并建议后续补精确断言。

**R1-4 · nit · deferred**

- design.md:21/24-29 已与实现对齐（`from` 缺省退回 `previous`、`runSpans` 的 `last` 与 `view().createdAt`、`followPatch` 兜底）。
- 但 design.md:16 仍写「只给有 `at` 的步骤带（`undefined` 不写）」、implement.md:13 仍写 `from = steps[i-1]?.at ?? at`（`undefined` 不写）、implement.md:18 仍写「`done/failed` 的 `startedAt` 用 `fromIso`」——三处与实现（无 at 也带、`from` 缺省退回 `previous`）矛盾。nit，defer，建议归档前顺手改。

**R2-1 · minor · src/host/workflowSteps.ts:626**

Evidence: `pushStep` 的「已有条目缺 `at`、新条目有 `at` 时只补 `at`」是 R1-2 修复的一部分，但 `tests/host/workflowSteps.spec.ts` 没有覆盖：现有 `readTriggeredSteps` 用例的事件都不带 `time`（`call()` / `write()` 无 `time`），「主会话已有同一步时 main 优先」用例的主/子条目都无 `at`；真实数据中三个 12-04 子代理也没有 `--step 2.1`。改动行为正确（`{ ...known, at: step.at }` 保留先到的 `via`/`signal`/`inferred`），但缺回归测试，回退后无测试会红。

- R2 open: 建议补一条「主会话 1.1 无 at + 子代理 1.1 有 at → 结果 `{id:'1.1', via:'main', at: 子代理时间}`」的 `readTriggeredSteps` 用例。
- R2 deferred: minor，不改变验收（`timesOf` 兜底已满足 R1-2），真实数据未触发；不阻塞本轮 green，建议归档前补。

**潜在问题（必查项 5）**

- `earliestStartedAt` 每次 `view()` 遍历 `state.nodes`（实际 = 已触发步骤数，真实数据 9、上限约 14）：O(14) 与 `view()` 里已有的 `progressOf` / `files()` 相比可忽略，性能可接受；`list()` 每个实例调用一次 `view()`，实例数少，无热点。
- `nearestAt` 对「全部步骤都没有 at」返回 `{}` → `apply` 回退 `now`：正确，正是验收 3「旧投影 / 无时间戳仍用 `now`，行为不变」；真实旧投影路径（投影缓存无 at）走此分支。
- `1.0` 首步零宽、`1.4` 同刻零宽：符合 design.md:16（`from = steps[i-1]?.at ?? at`，首步 from=at）与 out-of-scope（`at` 是事件时间不是执行区间）；真实数据 1.3/1.4 的 `at` 同为 `1796320222912`（task start 事件），零宽是客观结果，可接受。
- 补充：`ensure` 的图变化分支（derived.ts:90-92）仍把 `state.updatedAt` 设为 `isoNow()`；本轮验证其在真实调用路径不可达——`run/latest` 先查 `sourceOfWorkflow`，实例存在时直接读、不 ensure（run.ts:339-342），owner 路径的 shownSteps 只增不减，随后 `apply` 的 `changed` 必为真并覆盖 `updatedAt`。不构成 finding，记录以免下轮误判。

**回归**

- `pnpm test` 连跑 2 次：`2 failed | 152 passed (154)`、`3 failed | 2154 passed (2157)`，失败恰为基线 `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条；两次一致。
- `biome check src/ tests/` exit 0（1090 文件，无改动）；`tsc --noEmit` exit 0；`pnpm build` exit 0（仅既有 `@xyflow/react` 的 "use client" 警告）；SpecRune 仓库 `git status --porcelain core/` 空。
- fork 工作区：9 个 `M`（6 源码 + 3 测试），无未跟踪文件；变异/探针全部恢复，9 文件 sha256 与核查前逐一一致（`runSpans 4fa066aa…`、`deriveGraph 3e5ad0a6…`、`derived 607096ec…`、`runProgress d9b4f4dc…`、`specruneTask 45d20eec…`、`workflowSteps 7f5f45c6…`、3 个测试同前）。
- 相关测试复跑：`graphDerived + specruneTask + deriveGraph + workflowSteps + tests/client/model` → 200 passed。

**验收逐条（第 2 轮）**

1. 非零宽度 + 按事件先后排列 — **满足**（除 1.0 首步、1.4 同刻，design 允许；区间按 workflow 顺序 `from` 非降）。
2. 耗时 = 首末事件差 — **满足**（8,482,401ms = 2h21m24s）。
3. 无 at 回退 now、行为不变 — **满足**（代码路径核对：`atIso`/`fromIso` 回退 `now`、`statusFields(..., atIso)`、`startedAt` 无 `from` 用 `previous`、合成流水 `start` 用 `startedAt ?? fromIso`、结果事件用 `atIso`、`updatedAt` 用 `now`；`apply` 的调用点只产生 done/running，skipped/waiting 的 `previous → fromIso` 差异不可达）。
4. 普通实例不变 — **满足**（`RunProgress.applyPatch` 不读 `at`/`from`，`NodePatch` 仅加可选字段；基线测试通过）。
5. 既有 + 新增测试通过 — **满足**（基线 3 红，新增 7 条全绿；连跑 2 次一致）。

本轮未改任何代码/测试/规范/任务工件（仅写本 ledger）；探针与变异均已清理/恢复（sha256 一致）。

New: R2-1
Verified: R1-1, R1-2
Deferred: R1-3（minor）、R1-4（nit）、R2-1（minor）
Notes: R1-1/R1-2 修复经独立端到端与变异验证；R1-3/R1-4 为测试精度/文档措辞，minor/nit 可 defer；R2-1 为 `pushStep` 补 `at` 缺回归测试。无新 blocker/major。

## 归档前收尾（R1-3 / R1-4 / R2-1 建议项）

- **R2-1（补测试）**：`workflowSteps.spec` 新增「主会话先命中（无 at）、子代理后到（有 at）：补上 at，
  来源仍是 main」——变异（`pushStep` 不补 at）→ 该用例红 ✓。
- **R1-4（文档对齐）**：`design.md` 的 `followPatch` 段改为「本步无 `at` 取后面最近，`from` 取前面最近，
  全无则整条不写」；`implement.md` 第 2/3 步同步（`startedAt` 有 `from` 用 `fromIso`、没有退回 `previous`）。
- **R1-3** 维持 deferred（「patch 不带 at」的精确断言属测试精度改进；既有 P0-2 断言已兜底）。

全量 2155/3（基线）、biome 0、tsc 0、build 0。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-04）。R1-1（blocker）/R1-2（major）verified；
R1-3/R1-4/R2-1 已按 check 建议收尾（R2-1 补测试 + 变异红、R1-4 文档对齐）；`runSpans` 的 `last`
初始值属等价防御改写（`createdAt` 修对后无行为差异，已记录）。
