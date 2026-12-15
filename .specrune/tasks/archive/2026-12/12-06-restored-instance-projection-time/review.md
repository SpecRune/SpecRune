# Review ledger

## Findings

### R1-1 · major · src/client/ui/hub/runs/OverviewTab.tsx:124
Evidence: PRD 验收 2 依赖 `span` 下限 1000（零跨度实例每段 ≤1%）。把这一行改回 `Math.max(1, …)`
（对照副本 /tmp/wl-mut，仓库测试不变）后全量 vitest 仍只有基线 3 个失败（watchKit 1 + listView 2，
2189 项中 2177 passed + 9 skipped + 3 失败），**没有任何仓库测试因这个值变红**。另在修复前代码
（/tmp/wl-base，95c25b1 的 run.ts + `Math.max(1, …)`）上用真实投影 `11-28-autoupdate-cross-version-dedupe`
+ 空会话复跑：每段 from/to 差 1 ms、`maxPct = 100`；修复后 `maxPct = 0`——修复有效，但没有一条断言锁住它。
- R1 open: 1 秒下限无回归测试；变异（1000→1）全量不红，只发现基线失败。

### R1-2 · major · tests/host/graphDerived.spec.ts:1040
Evidence: 新测试把 `cursor.time` 设成 `Date.parse(savedAt)`（两者同值），因此无法区分「`savedAt` 优先」
与「直接用 `cursor.time`」。在副本里把兜底改成 `const fallback = projection.cursor.time`（忽略 savedAt）
后 `graphDerived.spec.ts` **84/84 全绿**（变异 3）。另：`savedAt` 无效 → `cursor.time`、两者都无效 →
保持无 `at`（回退 now）这两个分支仓库无测试；我用 /tmp/ptime-fallback.mjs 独立探针验证了实现正确
（三种场景全部 PASS），但探针不入库。旧测试注释也仍写「认不出本任务 → 不贴时间（回退 now）」
（同文件 1154、1195 行），与新行为（回退 savedAt）不符。
- R1 open: 兜底测试弱（优先级不可区分）+ 两个回退分支无测试 + 过时注释。

### R1-3 · minor · .specrune/spec/plugins/workflow-lite-bridge.md:107
Evidence: 该条款仍写「会话里认不出任务就**回退 `now`/放弃回填**，宁可没有时间也不要贴别的任务的时间」；
实现（src/host/rpc/run.ts:485-491）改为用投影 `savedAt` 兜底。意图兼容（兜底的是本任务投影的时间，
不是别的任务的事件时间），但条款字面已不成立。按 review 规则不由 check 代理改 spec，报给主会话决定是否
`specrune-update-spec`。另 `tests/host/graphDerived.spec.ts:1154/1195` 的注释同步过时（见 R1-2）。
- R1 deferred: spec 与测试注释更新由主会话处理（不属于本轮代码修复）。

### R1-4 · minor · src/host/rpc/run.ts:485-491
Evidence: 兜底 at 对所有步骤同一值；若恢复实例的任务 `phase = execute`（进行中），`followPatch` 会把当前
步骤标 `running`，`runSpans` 的 live 段从 `savedAt` 拉到 `now` → 该段仍满宽、耗时 = savedAt 到打开 app。
我在真实 12-04 投影上把 phase 设为 execute 复跑（/tmp/ptime-probe.mjs）：HEAD 复核 `span = 200811089ms`、
`maxPct = 99.6`（2.1 running，from 18:01 到 now）。真实数据当前无此实例（唯一 in_progress 任务没有投影，
其余恢复投影对应任务都已完成），属潜在场景；design.md 未讨论 live 恢复。
- R1 deferred: 潜在设计取舍，留给后续（例如 live 时把右端停在 updatedAt，或显示「时间未知」）。

### R1-5 · minor · （任务产物）
Evidence: 核查期间 fork HEAD 从 7ea28eb 前进到 784c1cf（`fix: 推断步骤用前一步时刻，不摊出假区间`，
改 `src/host/specruneTask.ts:143-149`，新增 `tests/host/specruneTask.spec.ts:139-153`）。该修复真实有效
（真实 12-04 的 1.5 段从 17:50→18:01 的 11 分钟假区间变成零宽，跨度仍 139.96 分钟），变异删 inferred 分支
后新测试红在断言（1 failed / 39 passed），但 **prd.md / design.md / implement.md 完全没有记录这次修复**
（交付物只列兜底时间、横轴下限、测试）。
- R1 deferred: 主会话补任务产物记录（traceability），不是代码问题。

## Rounds

### Round 1 — 2026-12-06
Diff: fork `dsh-workflow-lite` 工作区干净；核查 `95c25b1..784c1cf`（7ea28eb 兜底 + 横轴下限，以及核查期间
新增的 784c1cf 推断步骤时间），共 5 文件 +90/-3。
Reviewer: specrune-check（ptime-check-1）
Candidate: red
New: R1-1, R1-2, R1-3, R1-4, R1-5
Verified: none

**验收逐条（真实数据独立探针，/tmp/ptime-probe.mjs 走 `dispatchRun('run/list')` + `restoreDerived`）**
- 验收 1 ✅：真实 `11-28-autoupdate-cross-version-dedupe`（`savedAt = 2026-12-03T17:16:17.395Z`）+ 空主会话
  → `createdAt = updatedAt = 1796318177395 = 12-03T17:16:17.395Z`（本地 12-04 01:16），不再是打开 app 的时刻。
- 验收 2 ✅（数据上，但无测试锁，见 R1-1）：同一实例 `span = 1000`、`maxPct = 0`（每段 from/to 完全同刻）；
  修复前代码同一数据为 `span = 1`、`maxPct = 100`。
- 验收 3 ✅：真实 `12-04-projection-leftovers` + 真实主会话（session-adeeeea0…，13533 事件，归档任务 → phase
  finish）→ `createdAt = 12-03T17:47:53.538Z`、`updatedAt = 20:07:51.200Z`、`span = 8397662ms = 139.96 分钟`，
  兜底未触发（若触发则全部时间为 savedAt 20:08:06.658Z）。784c1cf 让 1.5 段零宽（17:50:22↔17:50:22），
  总跨度不变。
- 验收 4 ✅：全量连跑 2 次均为 3 failed / 2187 passed（2190 项），失败固定为 watchKit 1 + listView 2；
  在修复前代码（/tmp/wl-base，95c25b1）复跑同样 3 个失败，确认与本次改动无关。

**必查项 4（兜底优先级，独立探针 /tmp/ptime-fallback.mjs，临时投影）**：savedAt 有效 → savedAt（PASS）；
savedAt 无效/缺失 → `cursor.time`（PASS）；两者都无效（cursor.time = 0）→ 保持无 at、回退 now（PASS）。
实现与 design 一致；缺口只是无仓库测试（R1-2）。

**变异验证（独立在 /tmp 副本做，未触碰 fork 工作区）**
- 删兜底块 → `graphDerived.spec.ts` 新测试红在断言（`expected 1796520163253 to be 1796318177395`），
  83 passed / 1 failed。✅
- `span` 下限 1000→1 → 全量仍只有基线 3 个失败，**无新红**。→ 测试缺口（R1-1）。⚠️
- 兜底只用 `cursor.time`（忽略 savedAt）→ `graphDerived.spec.ts` 84/84 全绿。→ 新测试弱（R1-2）。⚠️
- 784c1cf：删 inferred 分支 → `specruneTask.spec.ts` 1 failed / 39 passed（红在断言）。✅

**回归**：全量 2 次（见上）；`tsc --noEmit` exit 0；`biome check .`（1092 文件）exit 0；
`pnpm run build` exit 0（notices 内容未变）；`git status --porcelain` 空（fork 无 `core/` 目录）。

**必查项 7 评估（Notes）**
- 兜底 at 全同刻 → 全部零宽：比「无时间/回退 now」好（时间戳是真实投影时刻，不再伪装成刚跑过）；
  零宽表达「耗时未知」，是本任务有意取舍（design.md 二、四部分已写明）。
- `savedAt` 可能晚于任务实际结束：真实 12-04 晚 13 分钟（最后事件 19:47:51 / 3.4 19:55:56 vs savedAt
  20:08:06），11-28 恰好等于最后事件；作为「比 now 好」的兜底可接受，但不应被当成精确结束时刻。
- 1 秒下限对真实短任务：`durationText` 用真实 `end-start`（OverviewTab.tsx:160），显示耗时不受影响；
  仅甘特比例会按 1 秒归一（<1 s 的真实跨度会被放大最多 1000 倍比例，但绝对条宽仍很小）。真实数据中
  无 <1 秒任务，接受。
- 特殊发现：`run/list` 的恢复路径对**进行中**任务的当前 running 步骤仍会拉到 now（R1-4），非本次验收
  覆盖，真实数据暂不存在。

## Fix record — 主会话（R1-1 / R1-2 / R1-3 / R1-4 / R1-5）

**R1-1（major，横轴下限无测试）**：把 `Math.max(1000, end - start)` 抽成导出的
`ganttSpan(start, end)`（`src/client/model/runSpans.ts`），`OverviewTab` 改用；补两条测试
（零跨度 → 1 秒、1ms 段 = 0.100%；真实 140 分钟不受影响）。变异（下限回 1ms）→ 红 ✓。

**R1-2（major，savedAt/cursor.time 优先级无测试）**：兜底测试的 `cursor.time` 改成**与 `savedAt` 不同**
（`2026-12-01`），并断言 `updatedAt`/`createdAt` = `savedAt` **不是** `cursor.time`。
变异（只用 `cursor.time`）→ 红 ✓。

**R1-4（minor，但真 bug）**：`phase=execute` 的恢复实例，`running` 段拉到「现在」（跨度 200 万 ms、满宽）。
恢复实例是**历史快照**，不该 live。修：
- `runSpans(state, createdAt, now, { finishedOnly })`——`finishedOnly` 时 `live = false`；
- `InstanceSummary` 加 `restored?: true`（`DerivedRuns.view()` 的 summary 带上）；
- `OverviewTab` 传 `finishedOnly: item.restored === true`。
测试：`runSpans` 的 `finishedOnly` —— live 右端 = `now`、frozen 右端 < live（`tests/client/runSpans.spec.ts`）。

**R1-3（minor）**：bridge spec 的「认不出回退 now/放弃回填」改为「用 `savedAt` 兜底（回退 `cursor.time`），
实在没有才回退 `now`」。

**R1-5（minor）**：本 fix record 记录 `784c1cf`（推断步骤用前一步时刻）——1.5 的 11-17 分钟假区间消失。

全量 2190/3（基线）、biome 0（1090 文件）、tsc 0、build 0。

### Round 2 — 2026-12-06

Diff: fork `dsh-workflow-lite` 工作区干净、HEAD `2d30604`；核查 `95c25b1..2d30604`（7ea28eb 兜底 +
784c1cf 推断步骤 + 2d30604 快照/下限/测试），9 文件 +174/-8。本轮未改代码、spec 或任务产物，只追加本 ledger。
Reviewer: specrune-check（ptime-check-2）
Candidate: green
New: R2-1（minor）、R2-2（minor）、R2-3（nit）
Verified: R1-1、R1-2、R1-3、R1-4、R1-5

**旧 finding 终态**

- **R1-1 verified**：`ganttSpan` 已抽出（`src/client/model/runSpans.ts:202`），两条测试在
  `tests/client/runSpans.spec.ts:256-266`（零跨度 → 1000；1ms 段 = 0.100%；140 分钟不受影响）。
  变异（`Math.max(1000, …)` → `Math.max(1, …)`）→ `runSpans.spec.ts:259` 红（expected 1000 / got 1，
  1 failed / 13 passed）。真实数据同轴：11-28 `ganttSpan = 1000`、`maxPct = 0`。
- **R1-2 verified**：兜底测试改为 `cursor.time = 2026-12-01`（与 `savedAt = 2026-12-03T17:16:17.395Z`
  不同，`tests/host/graphDerived.spec.ts:1045`），并断言 `updatedAt`/`createdAt` = `savedAt`
  且 `updatedAt` ≠ `cursor.time`（同文件 1091-1094）。变异（兜底改成只取
  `projection.cursor.time`）→ `graphDerived.spec.ts:1092` 红（expected 1796318177395 / got
  1796083200000）。**残留**（不阻塞，见 R2-2）：另外两个回退分支仍无仓库测试、旧注释仍写「回退 now」。
- **R1-3 verified**：`workflow-lite-bridge.md:107-111` 已改成「用投影自己记的 `savedAt` 兜底（回退
  `cursor.time`），实在没有才回退 `now`」；与 `src/host/rpc/run.ts:486-487` 的实现一致（savedAt 优先，
  解析失败才用 cursor.time）。spec 文字不再与行为冲突。
- **R1-4 verified**（原证据场景）：`runSpans(..., { finishedOnly })`（`runSpans.ts:54-63`）、
  `InstanceSummary.restored`（`shared/runState.ts:726`）、`DerivedRuns.view()` 传播
  （`derived.ts:281`）、`OverviewTab` 调用（`OverviewTab.tsx:129-131`，`span = ganttSpan(...)` 在 132）。
  单测 `tests/client/runSpans.spec.ts:269-297`；变异（`finishedOnly` 恒不起作用，退化回 `live =
  status === 'running' || 'waiting'`）→ 同文件 :295 红（frozen.end 与 live.end 同为 now）。
  真实数据（探针 C，12-04 旧投影 + 空会话 + phase=execute，兜底全部贴 `savedAt = 20:08:06.658Z`）：
  live 版右端拉到 now、`span = 193,383,656ms ≈ 3223 分钟`、`maxPct = 100`；OverviewTab 用法
  （`finishedOnly: true`）右端 = `updatedAt`、`span = 0`、`maxPct = 0`、widest 为 null——原「running
  段满宽」消失。11-28 / 12-04 两个真实恢复实例的 `summary.restored` 均为 `true`（探针 A/B）。
  **接线缺口**见 R2-1；owner 会话投影的取舍见 Notes。
- **R1-5 verified**：`784c1cf` 的 inferred 分支仍在（`src/host/specruneTask.ts:143-149`，
  `followPatch.timesOf` 对 `inferred` 取前一步时刻、零宽）；测试在
  `tests/host/specruneTask.spec.ts:139-153`。变异（删掉该分支）→ `specruneTask.spec.ts:149` 红
  （1 failed / 39 passed；1.5 拿到 5000 而不是 1000）。真实 12-04：1.5 的 `startedAt =
  finishedAt = 17:50:22.912Z`（零宽），2.1 仍为 17:50:22.912→18:01:08.281（真实 10.76 分钟），
  总跨度仍 139.96 分钟。`784c1cf` 已记录在本 ledger 的 fix record。任务产物未同步见 R2-3。

**新 finding（均为 minor/nit，deferred，不阻塞 green）**

#### R2-1 · minor · src/client/ui/hub/runs/OverviewTab.tsx:129-131
Evidence: R1-4 的**调用点/跨层接线**没有测试。变异 1（OverviewTab 不传 `finishedOnly`，退回
`runSpans(state, createdAt, now)`）→ `runStatusText.spec.ts` 2/2 全绿；全量 2193 项仍只有基线
3 失败（2181 passed + 9 skipped，`/tmp/pt2-work` 未变异基线同样是 3 failed / 2181 passed / 9 skipped）。
变异 2（删掉 `DerivedRuns.view()` 的 `restored` 传播，`derived.ts:281`）→ 全量同样只有基线 3 失败。
模型层变异（runSpans 忽略 `finishedOnly`）是红的（见 R1-4），所以缺口只在「host summary → client
props」这一跳。
- R2 deferred: minor。模型层已由单测锁住、本轮真实探针确认 `summary.restored === true` 且
  OverviewTab 语义正确、调用点是读得到的一行；补端点断言需要给 `runStatusText.spec.ts` 造
  `restored: true` + running 状态并断言耗时/右端，留后续任务，不阻塞本次收口。

#### R2-2 · minor · tests/host/graphDerived.spec.ts:1040,1158,1163,1199
Evidence: 新测试只锁住「savedAt 优先于 cursor.time」。另外两条兜底分支（savedAt 无效/缺失 →
`cursor.time`；两者都无效 → 保持无 `at`、回退 now）仓库仍无测试；我在 `/tmp/ptime-fallback.mjs`
（不入库）复跑四种场景全部 PASS。旧测试注释仍写「认不出本任务 → 不贴时间（回退 now）」
（`graphDerived.spec.ts:1158`）、「`apply` 回退 now」（1163）、「时间回退 now」（1199），与新行为
（回退 savedAt/cursor.time）不符；`tests/client/runSpans.spec.ts:270` 的注释说右端是 `updatedAt`，
实际 frozen.end 是最后一步事件时间（now-2h；updatedAt 是 now-3h），断言只写了 `< live.end`。
- R2 deferred: minor。行为已由真实探针与单测锁住主路径；注释/补充分支测试属维护项，留后续。

#### R2-3 · nit · .specrune/tasks/12-06-restored-instance-projection-time/implement.md:18
Evidence: 任务产物仍停在修复前：implement.md 第 3 步写「横轴下限无既有测试（记录缺口）：探针验证」
（现在已有 `ganttSpan` 两条测试）；design.md 第二节仍写 `Math.max(1, …)` → `Math.max(1000, …)`
（实现已抽成 `ganttSpan`）；design/implement 均未记录 `finishedOnly`/`restored` 与 `784c1cf`。
代码/spec/测试本身一致，仅任务文档过期。
- R2 deferred: nit。R1-5 的修复选择用本 ledger 记录 `784c1cf`；任务产物的补写归主会话，不影响代码。

**验收逐条（本轮独立真实数据探针 /tmp/pt2-real.mjs，走 `dispatchRun('run/list')` → `restoreDerived`）**

- 验收 1 ✅：真实 `11-28-autoupdate-cross-version-dedupe`（`savedAt = 2026-12-03T17:16:17.395Z`，旧投影、
  `cursor.time` 同值）+ 空会话 → `createdAt = updatedAt = 1796318177395 = 2026-12-03T17:16:17.395Z`
  （本地 12-04 01:16），`restored = true`，status `done`；不是打开 app 的时刻。
- 验收 2 ✅：同一实例 `ganttSpan = 1000`、每段 from/to 同刻、`maxPct = 0`（未满宽）。修复前同数据
  为 `span = 1`、`maxPct = 100`（Round 1 已测），本轮 live/OverviewTab 用法一致。
- 验收 3 ✅：真实 `12-04-projection-leftovers`（旧投影 `steps` 全无 `at`）+ 真实主会话
  `session-adeeeea0…`（13,735 事件）→ `createdAt = 2026-12-03T17:47:53.538Z`、
  `updatedAt = 20:07:51.200Z`、`span = 8,397,662ms = 139.96 分钟`。兜底**未触发**：若触发，全部时间会
  是 `savedAt = 20:08:06.658Z`。1.5 为 17:50:22.912↔17:50:22.912（零宽），2.1 为
  17:50:22.912→18:01:08.281（真实区间），与 784c1cf 记录一致。
- 验收 4 ✅：全量连跑 2 次均 `3 failed | 2190 passed (2193)`（单次耗时 37.48s），失败固定为
  `tests/host/watchKit.spec.ts:218`（1）+ `tests/client/listView.spec.ts:90`（2），与 Round 1 基线
  （watchKit 1 + listView 2）逐条相同。

**变异验证（独立在 `/tmp/pt2-work`：`git archive HEAD` 拷贝 + `node_modules` 软链；未触碰 fork 工作区）**

| 变异 | 结果 |
|---|---|
| `ganttSpan` 下限 1000→1 | ❌ 红：`tests/client/runSpans.spec.ts:259`，1 failed / 13 passed |
| 兜底只用 `cursor.time`（忽略 savedAt） | ❌ 红：`tests/host/graphDerived.spec.ts:1092`，1 failed / 83 passed |
| `runSpans` 忽略 `finishedOnly`（恒 live） | ❌ 红：`tests/client/runSpans.spec.ts:295`，1 failed / 13 passed |
| `OverviewTab` 不传 `finishedOnly`（调用点） | ⚠️ 不红：全量仅基线 3 失败 → 缺口 R2-1 |
| 删 `DerivedRuns.view()` 的 `restored` 传播 | ⚠️ 不红：全量仅基线 3 失败 → 缺口 R2-1 |
| 删 `specruneTask` 的 inferred 分支 | ❌ 红：`tests/host/specruneTask.spec.ts:149`，1 failed / 39 passed |

**回归**：全量 2 次见上；`biome check .` exit 0（1092 文件，无 fix）；`tsc --noEmit` exit 0（无输出）；
`npm run build` exit 0（`✔ Build complete in 493ms`，notices 内容未变）；`git status --porcelain`
为空（fork 无 `core/` 目录，`git status --porcelain core/` 同样为空）；HEAD 仍是 `2d30604`。

**Notes**

- R1-4 的 owner 会话边界：`restoreDerived` 只对 `projection.session === undefined` 的旧投影标
  `restored`（`run.ts:451-453`；R12 需要保留暂停目标）。探针 D 用新格式投影
  `12-06-restored-instance-projection-time`（`session = session-adeeeea0…`，phase=execute）恢复 →
  `restored = false`，running 段拉到 now（`span ≈ 41 分钟`、`maxPct = 77.8%`）。该投影的 owner 正是
  当前主会话、任务仍 in_progress，所以 live 是合理的；其余 20 份带 owner 的投影对应任务均已 completed
  （phase=finish 不 live）。不构成新缺陷，属 R12 的既有取舍；若日后出现「owner 会话已结束但任务仍
  in_progress」才需再议（不阻塞）。
- 1 秒下限对真实短任务：`时长` 仍用真实 `end-start` 显示（OverviewTab.tsx 的 `durationText`），只影响
  甘特比例；真实数据无 <1 秒任务，接受。
- `savedAt` 可能晚于任务结束（12-04 晚约 13 分钟）；作为「比 now 好」的兜底可接受，不应被当成精确结束
  时刻（Round 1 已记录）。
- 本轮没有需要提升到 spec 的新决策：`savedAt` 兜底条款已在 `workflow-lite-bridge.md` 同步；其余是
  workflow-lite 产品内部行为。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-06）。

- R1-1…R1-5 全部 verified；R2-1/R2-2/R2-3 已按 check 建议补测试与工件（变异 2 处红）。
- 真实数据：跨会话实例 `createdAt = 2026-12-03T17:16:17.395Z`（投影 `savedAt`，非打开时刻）、`ganttSpan = 1000`、`maxPct = 0`；
  同会话实例 `12-04` 跨度 **139.96 分钟**、兜底未触发；1.5 零宽、2.1 真实 10.76 分钟。
- `phase=execute` 的恢复实例（R1-4）：live 版 span 3223 分钟 / maxPct 100 → `finishedOnly` 版 span 0 / maxPct 0。
- 全量 2192/3（基线，连跑 2 次）、biome 0（1090 文件）、tsc 0、build 0。
- fork 提交：`7ea28eb`（savedAt 兜底 + 横轴下限）、`784c1cf`（推断步骤零宽）、`2d30604`（finishedOnly + ganttSpan）、`b6d20d9`（补测试）。
