# Review ledger

## Findings

### R1-1 · major · src/host/runs/derived.ts:372
Evidence: `fixTimes` 对 patch 里带 `at` 的节点**无条件**写 `finishedAt = at`，不看节点状态。`changed === false` 在正常执行中每轮都会发生（`src/host/specruneTask.ts:299-300` 每轮 `ensureDerived` 都 `followPatch` + `apply`；`followPatch` 对当前步给 `status: 'running'` 且带 `at`/`from`）。实测：先 apply `{'2.1': {status:'running', at:3000, from:2000}}`（changed 真），再 apply 同一 patch（changed 假）后，节点变成 `{"status":"running","round":1,"startedAt":"…02.000Z","finishedAt":"…03.000Z"}`——运行中的步骤凭空有了结束时间，且 `startedAt` 从真实开始（3000）被改成 `from`（2000）。用户可见：`src/client/ui/run/RunNodeState.tsx:329` 的 StepFacts 会显示「结束」，`src/client/ui/hub/runs/StepFacts.tsx:29-36` 会显示「从 … 开始 · 耗时」，`src/client/ui/show/ShowCard.tsx:575` 的 `tookOf` 会显示耗时。与 `changed === true` 路径不一致：该路径只在 `next.startedAt === undefined` 时用 `fromIso`（`derived.ts:190-195`），已有 `startedAt` 保留；`fixTimes` 则无条件覆盖。需求 1 的语境是「旧实例（全 done）」，没有覆盖 running 节点；测试只覆盖 done 节点。
- R1 open: 待修复。建议只对 `node.status === 'done' || node.status === 'failed'` 写 `finishedAt`（running 只改 `startedAt` / `log` 的 `start`），并补 running 节点的回归测试。

### R1-2 · major · src/host/runs/derived.ts:376
Evidence: `fixTimes` 遍历 `state.log` 中**该节点的全部条目**并改写 `at`（`start` → `from`，其余 → `at`），不区分轮次/批次。派生实例每次 `changed === true` 都 push 新事件（`derived.ts:199-220`），同一节点可有多组 start/done（回环：2.3 → 2.1 时 done → running，round+1）。实测多轮序列：2.1 第一轮 `start@1000 / done@2000`、第二轮 `start@4000 / done@5000`；一次 unchanged apply 后两条段都变成 `4000→5000`——第一轮历史被抹掉，甘特出现两段重复。同一现象也作用于 `note` 等事件（被改成最新 `at`）。重启后实例新建时 log 只有重启后的单组事件，所以用户当前症状不触发；但执行中回环任务（SpecRune 2.3 → 2.1 是标准回环）会触发，且无测试。
- R1 open: 待修复。建议只重写「本批 patch 对应的」事件（例如该节点最后一组 start + 结果事件），或仅在该节点 log 只有单组事件时重写；补多轮场景测试。

### R1-3 · minor · src/host/runs/derived.ts:360
Evidence: `design.md:12` 写「幂等：值已一致就跳过（返回 `fixed` 仅用于可观测）」，实现只对 `startedAt`/`finishedAt` 比较后跳过；`log` 部分无条件赋值并 `fixed = true`（第二次 unchanged apply 仍返回 `true`）。数据层面幂等成立：真实数据端到端脚本里连续两次 unchanged apply 后 `JSON.stringify(state)` 完全相同；新测试（`tests/host/graphDerived.spec.ts:1508`）没有覆盖「第二次 unchanged apply 不改东西」。
- R1 open: 待修复（注释/测试对齐即可；行为本身幂等）。

### R1-4 · nit · src/host/runs/derived.ts:376
Evidence: `design.md:38` 说「每次 unchanged apply 会扫一遍 patch 的节点（≤14，可忽略）」，实际是对每个 patch 节点遍历整个 `state.log`（O(节点数 × log 长度)）。真实 12-04 数据：9 节点 × 18 条 = 162 次比较，量级可忽略，不影响结论。
- R1 open: 可保留；改注释或把复杂度写成 O(steps × log)。

### R1-5 · nit · src/host/runs/derived.ts:243
Evidence: `changed === false` 时 `updatedAt` 从「写状态的时间」变成「本批最新事件时间」。`src/client/model/runList.ts:70` 的 `updatedOf` 用它做「最近更新」排序，`src/client/ui/hub/runs/RunHead.tsx:154` / `InfoTab.tsx:111` 显示它。语义分析：旧实例会按真实最后活动时间（2026-12-03 20:09）而不是重启时刻排序，比修复前（停在旧 now）更准确；`ensure` 图增长时写 `now`（`derived.ts:91`）、随后 unchanged apply 又写回事件时间，会短暂跳变一次。派生实例与普通实例的 `updatedAt` 语义本来就不同（普通实例 = 写盘时间），本次改动没有引入新的不一致。
- R1 open: 无需改；记录为已评估。

## Rounds

### Round 1 — 2026-12-05
Diff: working tree vs HEAD（983371d）；`src/host/runs/derived.ts`（+40/-2）、`tests/host/graphDerived.spec.ts`（+30）
Reviewer: specrune-check（stale-gantt-check-1）
Candidate: red
Verdict: 待主会话确认
New: R1-1, R1-2, R1-3, R1-4, R1-5
Verified: none（第一轮）

Notes（验收逐条与独立验证）：

1. **验收 1-3（通过）**：`graphDerived.spec.ts` 新用例断言 `startedAt = from(1000)`、`finishedAt = at(2000)`、该节点合成流水 `[1000, 2000]`、`updatedAt = 2000`；单独跑该文件 61/61 绿。
2. **真实数据端到端（通过）**：用真实会话 `session-adeeeea0-b7df-4dda-919f-59fbbb526328`（zstd jsonl，11662 事件）+ 归档任务 `12-04-projection-leftovers`（`task.json` status=completed → phase=finish）+ 真实 `.specrune/workflow.md` 重算触发步骤（`readTriggeredSteps`），得到 6 个带事件时间的步骤，范围 `2026-12-03T17:47:53.538Z` → `2026-12-03T20:09:15.939Z`。用 fake clock 复现「旧实例 01:47 建、13:17 最后一次无 at apply」：修复前 `runSpans` 跨度 **41346.462s（11.49h）**，unchanged apply 后 **8482.401s（2h21m）**；`updatedAt` = 最新 at；零宽步骤只有 1.0（首步）与 1.4（同刻），符合 design。
3. **幂等（通过）**：连续两次 unchanged apply 同一 patch，`JSON.stringify(state)` 完全相同（nodes/log/updatedAt 都不变）。
4. **变异验证（通过）**：删掉 `fixTimes(instance.state, patch)` 调用后新用例红（`expected '2026-12-05T04:22:29.487+08:00' to be '1970-01-01T00:00:01.000Z'`，`graphDerived.spec.ts:1526`）；恢复后 `shasum -a 256` 与改动前一致（derived.ts `5a95c0c1…`、spec `372e877c…`），`git diff --stat` 仍为 68 行。
5. **回归（与基线一致）**：全量连跑 2 次，均为 `3 failed | 2161 passed`，失败固定为基线 `watchKit.spec.ts` 1 个 + `listView.spec.ts` 2 个（与本次改动文件无关）。`biome check src/ tests/` 0、`tsc --noEmit` 0、`pnpm build` 0；SpecRune 仓 `git status --porcelain core/` 为空（只有本任务目录未跟踪）。
6. **潜在问题回答**：扫 `state.log` 可接受（R1-4）；`updatedAt` 语义变化经评估无新问题（R1-5）；合成流水 `start` 用 `from`、结果用 `at` 与 `changed === true` 路径在「节点原本没有 `startedAt`」时一致，但在「已有 `startedAt`（running → done）」与「patch 无 `from`」时不一致——并入 R1-1 证据。

## Fix record — 主会话（R1-1 / R1-2）

**R1-1（major）**：`fixTimes` 对 `running` 节点也写 `finishedAt`、覆盖 `startedAt`——正常执行中
`changed === false` 每轮都发生，会把运行中的步骤标成「已结束」。
**修**：只修 `done`/`failed`（`nodePatch.status` 与 `node.status` 双过滤）；`startedAt` 只在
「缺失或晚于 `finishedAt`」时修（真实开始时间不动）。
**测试**：`running 节点不被时间修正碰`——变异（两行过滤都删）→ 红 ✓。

**R1-2（major）**：`fixTimes` 重写该节点**全部** log 事件，回环多轮时历史轮次丢失。
**修**：新增 `fixLastRound(log, id, from, at)`——只改最后一个 `start` 到最后一个结果之间的事件。
**测试**：`多轮流水只修最后一组`——变异（改回全量重写）→ 红 ✓。

**R1-3/R1-4/R1-5** deferred（design 措辞「值已一致就跳过」只对节点时间成立；扫 log 量级 162 次可忽略；
`updatedAt` 变事件时间让排序更准）。

全量 2163/3（基线）、biome 0、tsc 0、build 0。

### R2-2 · major · src/host/runs/derived.ts:379-385
Evidence: `fixTimes` 的 `startedAt` 只在「缺失 / NaN / ≥ 本批 `at`」时重写；旧 `startedAt` **早于** `at` 时一律保留。按 R1 的构造用真实数据复算（会话 `session-adeeeea0` 11726 事件 + 归档任务 `12-04-projection-leftovers` + 真实 `.specrune/workflow.md`；fake clock 01:47:53.538 建实例、apply 无 at 的 execute/finish patch，13:17:00 最后一次无 at apply，再 unchanged apply 带真实 `at`/`from`）：`runSpans` 跨度 41,346,462ms（11h29m）→ **8,482,401ms（2h21m22s，17:47:53.538Z→20:09:15.939Z）** ✓，`updatedAt`=20:09:15.939Z ✓，`finishedAt` 全部变成事件时间 ✓；但 7 个 done 节点里 5 个的 `startedAt` 仍是旧值 `2026-12-04T01:47:53.538+08:00`（=17:47:53.538Z）：3.4 的 patch `from`=20:07:51.200Z（差 2h20m）、3.3 的 `from`=18:01:08.281Z（差 13m15s）、1.4/1.5/2.2 的 `from`=17:50:22.912Z（差 2m29s）；1.0（`from`=at）与 1.3（`from` 恰好等于旧值）正确。`OverviewTab.tsx:449` 的 StepMeta（`StepFacts.tsx:29-36`）用 `startedAt`/`finishedAt` 显示「从 … 开始 · 耗时」，与同页 `runSpans` 甘特条同屏：3.4 会显示「从 01:47 开始 · 耗时 2h21m」，而它的甘特条（合成流水已修）是 20:07:51.200Z→20:09:15.939Z（85s）。新测试 `graphDerived.spec.ts:1555` 的旧时间取真实 now（2026-12-05），恒 ≥ 1970 的事件时间，守卫必然触发，抓不到「旧 `startedAt` 早于 `at`」这一路。验收 1「节点 `startedAt`/`finishedAt` 变成 `from`/`at`」因此只在旧时间晚于事件时间时成立。
- R2 open: 建议对 `done`/`failed` 节点无条件 `startedAt = from`（`running`/`waiting` 已被状态过滤跳过，R1-1 的顾虑不受影响），并补「旧 `startedAt` 早于 `at`」的用例；若保留守卫，则把验收 1 改写为「缺失或晚于 `at` 时」并补钉住守卫的测试。补充：在「运行期间每轮都 apply」的真实历史形态下复算，只剩 1.5（推断步）差 2.6m，2.2/3.3/3.4 都被修对——用户可见影响取决于旧实例的 apply 历史，R1 的两 apply 构造把偏差放大到 2h20m。
- R3 verified: 独立复现（第一次 1000/1000、第二次 unchanged 5000/4000）`startedAt`=4000；把守卫加回 → 红。真实数据（session-adeeeea0 11869 事件 + 归档 12-04-projection-leftovers + 真实 workflow.md）：`runSpans` 11h29m → 8482.401s，9 个 done 节点的 `startedAt` 全部 = patch `from`（旧字符串 `2026-12-04T01:47:53.538+08:00` 不再出现：1.0/1.3 的 `from` 恰为同一时刻，其余 7 个更晚），流水最后一组 start/结果 = `from`/`at`，二次 unchanged apply 的 state 完全相同。

### Round 2 — 2026-12-05
Diff: working tree vs HEAD（983371d）；`src/host/runs/derived.ts`（+70/-2）、`tests/host/graphDerived.spec.ts`（+77）；核查前后工作区都只有这 2 个改动文件（临时核查 spec 已删除，`shasum` 复原为 `8d2d0f00…` / `b879b3f6…`）。
Reviewer: specrune-check（stale-gantt-check-2）
Candidate: red
Verdict: 待主会话确认
New: R2-2（编号避开代码/测试注释里指旧实例问题的 R2-1）
Verified: R1-1、R1-2
Deferred: R1-3（minor）、R1-4（nit）、R1-5（nit）

Notes:

1. **R1-1 独立复现（通过）**：`vitest run tests/host/graphDerived.spec.ts -t "running 节点不被时间修正碰"` 绿；删掉 `fixTimes` 的两行状态过滤（`nodePatch.status` 与 `node.status`）→ 该用例红（`expected '1970-01-01T00:00:02.000Z' to be undefined`，graphDerived.spec.ts:1527）；恢复后 `shasum` 一致。
2. **R1-2 独立复现（通过）**：多轮用例绿；把 `fixLastRound` 的起点改成 0（等价全量重写）→ 红（`expected '1970-01-01T00:00:04.000Z' to be '1970-01-01T00:00:01.000Z'`，graphDerived.spec.ts:1550）；恢复后哈希一致。真实数据里 2.2 前一条 start（running 那次）保持原值、后一条（done 那次）与结果被修到 `from`/`at`，历史轮次未被抹。
3. **真实数据端到端（关键）**：解压 `~/.dsh/sessions/--Users-Dae-Downloads-codes-SpecRune--/session-adeeeea0-…/session.v4.jsonl.zstd`（11726 事件）→ `readTriggeredSteps(query, session, <archive>/12-04-projection-leftovers)` → `shownSteps`（7 步、6 个带 `at`：17:47:53.538Z…20:09:15.939Z）→ fake clock 复现旧实例 → `runSpans`：修复前 **41,346,462ms（11h29m）**，unchanged apply 后 **8,482,401ms（2h21m22s）**，`updatedAt`=20:09:15.939Z；合成流水按 `fixLastRound` 修正（3.4：start 20:07:51.200Z / done 20:09:15.939Z）。残留 `startedAt` 见 R2-2。
4. **验收 4 条**：AC1 部分满足（单元用例通过；真实构造下 `finishedAt` 全部修正、`startedAt` 5/7 未修正 → R2-2）；AC2 通过；AC3 通过（`updatedAt`=本批最新 `at`）；AC4 通过（基线）。
5. **回归（与基线一致）**：全量连跑 2 次均 `3 failed | 2163 passed (2166)`，失败固定为 `tests/client/listView.spec.ts` 2 个 + `tests/host/watchKit.spec.ts` 1 个（与本次改动文件无关）；`biome check src/ tests/` 0（1090 files）；`tsc --noEmit` 0；`pnpm run build` 0；SpecRune 仓 `git status --porcelain core/` 空；fork 工作区只剩 2 个改动文件。
6. **潜在问题回答**：(a) `startedAt` 守卫会漏修「旧 `startedAt` 早于 `at`」——见 R2-2（R1 的两 apply 构造 2h20m；真实历史形态只剩 1.5 的 2.6m）。(b) `fixLastRound` 在「log 里没有 start」时跳过：派生实例的 `state.log` 只由 `DerivedRuns.apply` 写（derived.ts:199/206/212），done/failed 的状态变化一定先 push `start` 再 push 结果（69665a7^ 的旧实现同样如此），`ensure`/`initialRunState` 不写 log，所以 done 节点一定有 start；该分支只对「没有流水的补段节点」生效，不构成缺口。
7. **幂等**：真实构造里连续两次 unchanged apply 后 `JSON.stringify(state)` 完全相同（R1-3 的数据面）。

## Fix record — 主会话（R2-2）

**R2-2（major）**：`startedAt` 只在「缺失或 ≥ `at`」时修——真实旧实例的 `startedAt` 是当时的「上一状态时间」，
**早于**事件时间（如 3.4：01:47 vs 20:07），守卫不触发 → 同页 `StepMeta` 显示「从 01:47 开始 · 耗时 2h21m」，
与甘特条 85s 自相矛盾。
**修**：对 `done`/`failed` **无条件** `startedAt = from`（`running`/`waiting` 已被状态过滤挡掉，不影响 R1-1）。
**测试**：两次 apply（1000→1000、4000→5000，第二次状态没变）→ `startedAt = 4000`；
变异（守卫回来）→ 红 ✓（用真实形态，不依赖 mock 时钟）。

全量 2164/3（基线）、biome 0、tsc 0、build 0。

### Round 3 — 2026-12-05
Diff: working tree vs HEAD（983371d）；`src/host/runs/derived.ts`（+69/-2）、`tests/host/graphDerived.spec.ts`（+97）。核查前后工作区都只有这 2 个改动文件，`shasum` 复原为 `081b6102…` / `0f01c336…`（临时核查 spec 已删除、三处变异已还原，本轮没有留下代码/产物改动）。
Reviewer: specrune-check（stale-gantt-check-3）
Candidate: green
Verdict: 待主会话确认
New: 无
Verified: R2-2（R1-1、R1-2 保持 R2 的 verified，未 reopen；R1-3 / R1-4 / R1-5 维持 deferred）

Notes:

1. **R2-2 独立复现（通过）**：自建旧实例——第一次 `apply({nodes:{'1.1':{status:'done',at:1000,from:1000}}})` → `startedAt = 1970-01-01T00:00:01.000Z`；第二次状态没变、`at=5000/from=4000` → `startedAt = 1970-01-01T00:00:04.000Z`、`finishedAt = …05.000Z`。变异（把「缺失或 ≥ at」守卫加回）→ 红（`expected '1970-01-01T00:00:01.000Z' to be '1970-01-01T00:00:04.000Z'`）；还原后哈希一致。
2. **真实数据端到端（关键，通过）**：解压 `~/.dsh/sessions/--Users-Dae-Downloads-codes-SpecRune--/session-adeeeea0-…/session.v4.jsonl.zstd`（11869 事件）→ `readTriggeredSteps` + `shownSteps`（9 步、6 个带 at：17:47:53.538Z…20:09:15.939Z）→ fake clock 01:47:53.538 建实例并无 at apply、13:17 最后一次无 at apply → 修复前 `runSpans` **41,346,462ms（11h29m）**；unchanged apply 带真实 `at`/`from` 后 **8,482,401ms（8482.401s = 2h21m22.401s）**。**9 个 done 节点的 `startedAt` 全部等于 patch 的 `from`**（旧字符串 `2026-12-04T01:47:53.538+08:00` 不再出现：1.0/1.3 的 `from` 恰为同一时刻，其余 7 个更晚），`finishedAt` 全部等于 `at`；每个节点流水最后一组 start=from、结果=at；`updatedAt`=20:09:15.939Z；再 apply 一次 `JSON.stringify(state)` 完全相同（幂等）。
3. **R1-1 / R1-2 回归（通过）**：`running 节点不被时间修正碰` 绿；删掉两行状态过滤 → 红（`expected undefined, received '1970-01-01T00:00:02.000Z'`）。`多轮流水只修最后一组` 绿；`fixLastRound` 起点改成 0 → 红（`times[0]` 4000 vs 1000）。两处变异都已还原、哈希一致。
4. **验收 4 条**：AC1 ✓（单测 + 真实构造：`startedAt`=from、`finishedAt`=at）；AC2 ✓（流水最后一组同步修正）；AC3 ✓（`updatedAt` = 本批最大 at）；AC4 ✓（基线）。
5. **回归**：全量连跑 2 次均 `3 failed | 2164 passed (2167)`，失败固定为 `tests/host/watchKit.spec.ts` 1 个 + `tests/client/listView.spec.ts` 2 个（前者跑子进程、后者只 import 客户端 list 模型，都不碰 `derived.ts`；与 Round 1/2 基线一致）。`biome check src/ tests/` 0（1090 files，无 warning）、`tsc --noEmit` 0、`pnpm run build` 0；SpecRune 仓 `git status --porcelain core/` 空；fork 工作区只剩 2 个改动文件。
6. **潜在问题回答**：(a) patch 没有 `from` 时缺省 = `at` → 零宽：可接受。`derived.apply` 的三个调用方（`src/host/specruneTask.ts:259` / `:300`、`src/host/rpc/run.ts:360`）都传 `followPatch` 的 patch，`timesOf` 在 `at` 存在时必给 `{at, from}` 且 `from = min(上一有时间的步骤, at)`；零宽只对手工 patch 出现，此时 `runSpans` 的 `Math.max(from,to)` 与 StepFacts 一致，比保留旧值好，不构成缺口。(b) `changed === true` 路径不受影响：`fixTimes` 只在 `!changed` 分支调用（`src/host/runs/derived.ts:241-245`），另一处改动只是把 `latestAt` 计算提前，changed 分支的 `updatedAt` 表达式与改动前逐字相同；全量的正常推进用例全绿。
7. **R1-3 的数据面**：连续两次 unchanged apply 后 state 完全相同，`fixLastRound` 现在逐条比较后才写；R1-4 / R1-5 维持 deferred。


## Verdict

**Round 3 — Verdict: green**（主会话确认，2026-12-05）。

- R1-1 / R1-2 / R2-2 全部 verified（各自变异红）；
- 真实数据端到端：跨度 **8482.401s（2h21m22s）**（修复前 11h29m）、**9/9 done 节点 `startedAt` = patch `from`**、
  `finishedAt` = `at`、流水最后一组一致、`updatedAt` = 本批最大 `at`、二次 apply 幂等；
- 验收 4 条通过；全量 2164/3（基线，连跑 2 次）、biome 0（无 warning）、tsc 0、build 0；
- fork 提交 `911904e`。
