# Review ledger

## Findings

### R1-1 · blocker · src/host/rpc/graph.ts:155（根因 src/host/projections.ts:77）
Evidence:
- 旧投影是**跨会话打开归档任务时唯一的步骤记录**：真实文件 `~/.dsh/workflow-lite/projections/archive-2026-11-11-04-ios-duo-cover-sidebar.json` 有 8 步、`cursor: {seq: 0, time: …}`（`graph/load` 写的，不是 owner ensure），`taskDir` 在 `Agents-Anywhere` 工作区。这类投影没有存 session id。
- 版本校验后 `readProjection` 对旧文件返回 `null`，`graph/load` 改走现场生成，用的是**打开图的那个会话**：`readTriggeredSteps(deps.sessionQuery?.(), session, task.fact.taskDir, { skipChildren: true })`（graph.ts:158-163）。若打开会话不是当初做这个任务的会话（换会话 / 重启后在工作流中心打开别的项目的归档任务），该会话没有这个 `taskDir` 的事件 → `shownSteps(task.steps, [], phase)` 只剩 phase 回退的 1 步、没有 `at` → 甘特条零宽。
- 更糟的是随后无条件覆盖：`generated === undefined` 时，`session !== undefined` 就会 `saveProjection`（graph.ts:170-178），把原来的 8 步旧投影改写成 1 步的 version 2 投影（`cursor: {seq: 0, time: Date.now()}`）。PRD「投影是只读缓存（可删、自动重建），所以旧格式失效没有数据风险」对「打开会话不是原会话」的归档任务不成立——原会话 id 没有进投影，无法重建。
- 复现 A（临时 vitest，已删）：归档任务 + 手写 8 步旧投影（无 version）+ `readSession: async () => []` + `graph/load { name, session: 'session-new' }` → 返回 `document.nodes` 只剩 `['3.4']`；投影文件被改写为 `{version: 2, steps: [{id:'3.4'}], cursor:{seq:0,time:…}}`。
- 复现 B（更严重，临时 vitest，已删）：打开会话里有**另一个任务**的事件（`task create --title 当前任务`、`--step 1.1`、`--step 2.1`）时，`readTriggeredSteps` 在会话认不出本任务（`hasTaskCommand` 为 false，`src/host/workflowSteps.ts:443,460-486` 的 `scoped` 分支）时按整段会话取信号，`graph/load` 把**当前会话的步骤**算到归档任务上：返回 `document.nodes` = `['1.0','1.1','2.1']`，并把投影改写成这 3 步（`at` 全是当前会话的事件时间）。即跨会话打开归档任务会显示**别的任务**的步骤，而不是只显示 1 步。这个整段会话回退是既有逻辑（会话认不出本任务时的旧日志兼容），本 diff 让原本靠投影躲开它的归档任务全部走进来。
- 对照组：同一夹具给会话喂属于本任务、带 `time` 的事件 → 8 步、带 `at`（主会话 E2E 的场景）。
- 影响验收 #2（「打开历史归档任务时，重算出的 steps 带 `at`……甘特条非零宽」）：跨会话打开时要么只剩 1 步（无 `at`、甘特条零宽），要么串成别的任务的步骤；两种都把旧缓存覆盖掉。
- 修复方向（需裁决，不是机械修复）：(a) 投影里存 session id，`graph/load`/`run/latest` 在打开会话无该任务证据时改用投影记录的会话读事件（真正的跨会话重建）；(b) 至少在会话认不出本任务（`hasTaskCommand` 为 false）时按「无证据」处理、不读整段会话、不写投影（但 canvas 仍会退化成 1 步）；(c) 给 `graph/load` 加「只读旧格式 document 兜底」（与需求 1 的 `readProjection` 返回 null 不冲突，仅用于 document 兜底）。
- R1 open: 2026-12-05 · 待主会话/用户裁决（跨会话归档任务的验收范围）
- R2 verified: 2026-12-05 · 新方案（document 保留 + owner 会话重算 + viewer 不写）下三个复现全部消失（独立构造，见 Round 2）；跨会话 + 无 session 旧投影的甘特条零宽是数据缺失的已知限制（R2-5）

### R1-2 · minor · src/host/rpc/graph.ts:122-130
Evidence: 旧投影作废后，`graph/list` 对没有内存实例的任务退回 `shownSteps(task.steps, [], phase).length`（1 步）。独立验证：同一份 3 步投影，无 version 时列表 `nodeCount` = 1，补 `version: 2` 后 = 3。机器上现有 20 个投影文件全部无 `version`（`with_at` 全为 0，PRD 写作时是 5 个），所以工作流中心这些任务会先显示「1 步」，直到被打开（graph/load 写 version 2）或 owner ensure 重写。属需求 1「旧投影作废」的固有副作用；列表代码明确不逐任务读会话，修复会超出本任务范围；打开一次后自愈。
- R1 deferred: 2026-12-05 · 展示层计数回退，自愈；不改（超出本任务范围）

### R1-3 · nit · tests/host/projections.spec.ts:112-123
Evidence: 「旧 basename slug」测试改为写 `{...value, version: PROJECTION_VERSION}`。这个改动**是必要的**（不补 version，读取会被版本校验拒绝，测试会因错误原因失败），也**没有掩盖**「旧文件名回退」的意图；但真实旧文件（无 version）现在全部被版本校验拒绝，所以这条回退路径对真实数据已不可达——测试钉住的是没有 writer 会产生的状态。删掉回退是另一个改动，不在本任务范围。
- R1 deferred: 2026-12-05 · 无害的死兼容路径，超出本任务范围

### R2-1 · minor · prd.md:5,21 / design.md:7 / implement.md:9
Evidence: 修复改了方案，但任务工件只更新了一部分：`prd.md` 需求 3 仍写「旧格式（无 version）→ `null`」、Goal 仍写「首次打开时重算并重写」，`design.md:7` 与 `implement.md:9` 仍写「`version !== PROJECTION_VERSION` → `null`」——与需求 1、验收 #1/#3 和实际实现（保留 `document`、清空 `steps`、`graph/load` 不写投影）矛盾。验收 #1 与需求 1 文字明确，判定不受影响；但陈旧工件会误导下一轮/收尾。
- R2 deferred: 2026-12-05 · 只允许写 review.md；由主会话 fix pass 同步 prd 需求 3/Goal、design 第 7 行、implement 第 1 步

### R2-2 · minor · tests/host/graphDerived.spec.ts:326,360
Evidence: 既有测试名与注释「无投影时 graph/load 现场生成（读会话一次）并写投影（J）」「并写投影；下次打开直接读投影秒开」与实现不符（本 diff 已删 `graph/load` 写投影）。断言只检查 document 节点，不检查写盘，所以测试仍绿，但名字/注释会把下一位读者引向错误行为。
- R2 deferred: 2026-12-05 · 只允许写 review.md；改名/改注释由主会话 fix pass 处理（或随 R2-1 一起）

### R2-3 · minor · src/host/specruneTask.ts:223
Evidence: `const source = outdated ? (projection.session ?? session) : session` 的「旧投影无 session → 回退当前会话」分支无仓库测试。独立复现（临时 vitest，已删）验证了回退行为：旧投影无 session + 当前会话有本任务事件 → `steps` 带 `at`；但仓库里只有「有 session」的 owner 用例。该分支是旧行为回退、主路径有测试，不改变需求。
- R2 deferred: 2026-12-05 · 边界测试缺失；可在后续任务补「无 session 旧投影回退当前会话」用例

### R2-4 · minor · src/host/specruneTask.ts:222
Evidence: `outdated = projection.steps.length === 0` 把「合法 0 步」也当成旧格式。独立验证（临时 vitest，已删）：新格式投影 `steps: []` + 哨兵 document → `ensureDerived` 重算并替换哨兵；真 0 步任务（`follow.steps` 为空）重算后写回 `steps: []`，下次仍重算——即每次 ensure 都重算（代价一次 `readTriggeredSteps`，有 3s/5min 会话缓存）。0 步任务罕见（workflow.md 缺失/换版本），且 PRD 需求 1 明确以 `steps` 空为「要重算」信号，可接受；若将来 0 步成为常态，应改用显式 `outdated` 标志。
- R2 deferred: 2026-12-05 · 边界场景，PRD 设计如此；不阻塞

### R2-5 · minor · src/host/specruneTask.ts:223（已知限制）
Evidence: 跨会话 + **无 session** 的旧投影：`graph/load` 用旧 `document` 显示完整图（已修），但 `run/latest`（viewer）走 `ensureDerived` 时 `projection.session` 不存在 → 回退打开会话；打开会话没有该任务事件 → 重算出的 steps 无 `at`（或 phase 回退）→ 甘特条仍零宽。本机 20 个旧投影全部没有 `session`（实测），所以跨会话打开这些归档任务时甘特条不会按事件时间展开；同会话打开（打开会话就是原 owner）正常。新写的投影带 `session`，跨会话可重算。这是旧投影缺 session 的数据限制，PRD 需求 2 的 `?? session` 回退即此，不是本 diff 的缺陷。
- R2 deferred: 2026-12-05 · 数据缺失；方案已尽力（保留 document、不污染、新投影可跨会话），交主会话/用户知悉

## Rounds

### Round 1 — 2026-12-05
Diff: working tree vs HEAD 69665a7 in `/Users/dae/Downloads/codes/dsh-workflow-lite`（2 文件：`src/host/projections.ts`、`tests/host/projections.spec.ts`）
Reviewer: projver-check-1（specrune-check）
Candidate: red
New: R1-1（blocker）、R1-2（minor）、R1-3（nit）
Verified: none（first round）

**验收逐条**
1. 旧投影（无 `version`）→ `readProjection` 返回 `null`：PASS（新增测试；变异 A 下该测试红）。
2. 历史归档任务重算 `steps` 带 `at`、甘特条非零宽：**同会话 PASS，跨会话 FAIL（R1-1）**。独立 E2E：owner ensure 旧投影重算得 `1.0@1000 2.1@2000`，新投影 `version=2`、cursor `{42,2000}`；归档完成态任务 `run/latest` 现场建实例，2.1 的甘特段宽 1000ms（`runSpans`）；`graph/load` 现场生成写出的投影 `version=2`、steps `at` 1000/2000。跨会话（打开会话没有该任务的事件）时：空会话 → 1 步；有别的任务事件 → 串成当前会话的步骤（复现 B）。
3. 新投影带 `version: 2`、再次打开走 fast path：PASS。独立验证：把新投影的 document 换成哨兵后再 `ensureDerived(owner)`，结果直接复用哨兵（fast path）；`graph/load` 第二次读投影不读会话（代码路径 graph.ts:154-156）。
4. 既有 + 新增测试通过（基线 watchKit 1 + listView 2）：PASS。全量连跑 2 次均 `3 failed | 2158 passed`，失败恰好是 `tests/host/watchKit.spec.ts` 1 + `tests/client/listView.spec.ts` 2；`tests/host/projections.spec.ts` 9/9；projections+graphDerived+specruneTask 三套 106/106。

**实现核对**
- `PROJECTION_VERSION = 2`；`saveProjection` 内部补 `version`（两处调用方 `src/host/specruneTask.ts:300`、`src/host/rpc/graph.ts:171` 未改）；`readProjection` 对 `version !== 2`（含缺失）返回 `null`；原有形状校验（`document.nodes/edges`、`cursor.seq/time`、`steps` 数组）全部保留。PASS。
- 无 spec/代码越界改动；`git diff --check` 干净。

**变异验证（独立做，已恢复）**
- 去掉 `if (parsed.version !== PROJECTION_VERSION) return null` → `projections.spec.ts` 红 2 条（旧格式、ensureDerived 重算得到 `['1.0']`）；恢复后 sha256 `7925dcdd…` 一致。
- `saveProjection` 不写 `version` → 红 4 条（新格式、ensureDerived、save→read、graph/load）；恢复后 sha256 `7925dcdd…` / `5f36bba2…` 与改动前逐字节一致。
- 变异期间临时改过 `src/host/projections.ts`，已按 sha256 恢复；本轮最终未留任何代码改动，`git status --porcelain` 仍只有那 2 个文件。

**回归**
- `pnpm test` 两次：3 failed / 2158 passed（基线不变）。
- `biome check src/ tests/` 0；`tsc --noEmit` 0；`pnpm build` 0；SpecRune 仓 `git status --porcelain core/` 空。

**两个潜在问题的结论**
- `graph/load` 的现场生成**会写投影**（graph.ts:170-178，`session !== undefined` 时）：首次打开慢一次，之后 `graph/load` 走投影。但写入的 cursor 是合成的 `{seq: 0, time: Date.now()}`，`ensureDerived` 的 fast path 永远匹配不上——归档任务的实例路径每个进程仍要重算一次（这是本改动之前就有的，不是本 diff 引入）；跨会话时它还会写坏缓存（R1-1）。
- 「旧 basename slug」测试补 `version` 的判断见 R1-3：必要、未掩盖意图，但该回退对真实旧文件已不可达。

Promote: 投影缓存格式版本（`PROJECTION_VERSION = 2`；`steps` 形状变化时递增）→ `.specrune/spec/plugins/workflow-lite-bridge.md#cache-and-keys`

本轮只写 review.md；未改代码、spec、任务工件或模板。

## Fix record — 主会话（R1-1）

**R1-1（blocker）根因**：旧投影整份作废后，`graph/load` 现场生成用的是**打开图的会话**——跨会话打开归档任务时
会退成 phase 单步、甚至把打开会话里**别的任务**的步骤串进来，并把旧投影覆盖成错误内容。

**改为「document 保留 + steps 清空 + owner 会话重算 + viewer 不写投影」**：
1. `projections.ts`：加 `session?: string`；版本不符时返回 `{ ...parsed, steps: [] }`（`document` 仍可用于显示）。
2. `specruneTask.ensureDerived`：`outdated = projection.steps.length === 0`；重算（`readTriggeredSteps` /
   `readCurrentStepAt` / `subagentActive`）与 fast path 的 cursor 读取都用 `source = projection.session ?? session`；
   写投影带 `session`。
3. `rpc/graph.ts`：用投影的 `document`（不管版本）；**删掉现场生成后写投影**那段（viewer 不写，R1-1 的污染源）。

**新增/更新测试**：
- `projections`：旧格式 → `document` 保留、`steps` 空；
- `graph/load`：旧投影 → 用旧 document 显示、**不覆盖投影**（文件仍无 `version`）；
- `ensureDerived`：旧投影 + `session: 'owner'`、当前是 `viewer` → 用 owner 会话重算，`2.1` 带 `at`。

全量 2160/3（基线）、biome 0（1090 文件）、tsc 0、build 0。

### Round 2 — 2026-12-05

Diff: working tree vs HEAD 69665a7 in `/Users/dae/Downloads/codes/dsh-workflow-lite`（5 文件：`src/host/projections.ts`、`src/host/rpc/graph.ts`、`src/host/specruneTask.ts`、`tests/host/graphDerived.spec.ts`、`tests/host/projections.spec.ts`）
Reviewer: projver-check-2（specrune-check）
Candidate: green
New: R2-1、R2-2、R2-3、R2-4、R2-5（均 minor）
Verified: R1-1（blocker）

**R1-1 复核（独立构造，临时 vitest 已删；未复用实施者测试）**
- 复现 1：归档任务（`phase: finish`）+ 手写 4 步旧投影（无 `version`、无 `session`、steps 无 `at`）+ 打开会话 `readSession: async () => []` + `graph/load { session: 'session-new' }` → 返回旧 `document` 的 4 个步骤节点，不是 phase 单步（finish 现场生成只会是 1 步 `3.4`）。
- 复现 2：同一旧投影 + 打开会话有**另一个任务**的事件（`task create --title 当前任务 --slug 99-99-other`、`--step 1.1`、`--step 2.1`）→ 仍返回旧 `document` 的 4 步，没有 `1.0/1.1/2.1`，不串步骤。
- 复现 3：`graph/load` 前后投影文件**逐字节相同**（仍无 `version`、steps 仍是旧的 4 步）；带 session 与不带 session 两种打开都不覆盖。
- 结论：R1-1 的三个复现消失，`graph/load` 不再现场生成、不再写投影；图完整性与「不覆盖」由两个独立机制保证（见变异 C）。

**owner 会话重算**
- 旧投影带 `session: 'owner'` + 当前 `viewer` 会话无事件 → `ensureDerived` 用 owner 会话重算，`2.1` 带 `at: 2000`（现有测试与独立复现一致）。
- 旧投影**无** `session`（本机 20 个旧投影全部如此）→ 回退当前会话：同会话打开（当前会话有本任务事件）重算带 `at`，合理（唯一可用信息；viewer 不写投影，不污染）。
- owner `ensure` 写新投影：`version: 2`、`session` 记录当前 owner；再次打开走 fast path（独立验证：新投影 + 哨兵 document → `ensureDerived` 复用哨兵、`graph/load` 有投影不读会话）。

**甘特条 E2E（独立构造，临时 vitest 已删）**
- 归档任务 + 旧投影带 `session: 'owner'` + `run/latest { session: 'viewer' }` → 实例 `2.1` 段 `runSpans` `to = 2000`、`to !== from`（非零宽）。
- 限制见 R2-5：跨会话 + 无 session 旧投影时甘特条仍零宽（图完整、不污染）。

**变异验证（3 处，独立做；改动前备份、跑完恢复并 sha256 校验一致）**
- A. `readProjection` 对版本不符返回 `null`（回到旧方案）→ 红 7 条：现有 3 条（projections 旧格式、graphDerived 两条 R1-1 用例）+ 独立复现 4 条（复现 1/2、owner 重算、list 计步）。说明新方案被测试锁住。
- B. `ensureDerived` 的 `source` 改回 `session` → 红 2 条：新增 owner 用例 + 独立复现（`steps` 只剩 `3.4`，无 `2.1`）。说明 owner 重算被锁住。
- C. 只恢复 `graph/load` 写投影（保留 `generated = instanceDoc ?? projection?.document`）→「不覆盖」用例**仍绿**：旧投影有 `document`，根本不进现场生成分支，写投影代码不可达；A+C 组合（真正回到旧方案）→「不覆盖」用例红（先红在 `document` 断言，现场生成 `2.1/task-prd`），独立复现 3 红（文件被改写成 `version: 2`）。结论：「不覆盖」由「删写投影」锁住，「图完整」由「保留 document」锁住，两者独立，缺一不可。

**验收逐条（prd 已更新）**
1. 旧投影（无 `version`）→ `readProjection` 返回 `document`（完整）、`steps` 空：PASS（新增测试 + 独立复现）。
2. 归档任务 `ensureDerived` 用投影记录的 owner 会话重算、`steps` 带 `at`、甘特条非零宽：PASS（有 session 的投影；同会话无 session 旧投影回退当前会话也 PASS）。跨会话 + 无 session 旧投影的限制见 R2-5。
3. `graph/load` 用旧 `document` 显示、不写投影：PASS（文件逐字节不变）。
4. 新投影带 `version: 2`，再次打开走 fast path：PASS（哨兵复用；`graph/load` 有投影不读会话）。
5. 既有 + 新增测试通过（基线 watchKit 1 + listView 2）：PASS。

**回归**
- 全量 `pnpm test` 连跑 2 次：均 `3 failed | 2160 passed`（失败恰为 `tests/host/watchKit.spec.ts` 1 + `tests/client/listView.spec.ts` 2，基线不变）。
- `biome check src/ tests/` 0（1090 文件）；`tsc --noEmit` 0；`pnpm build` 0。
- SpecRune 仓 `git status --porcelain core/` 空；fork 工作区仍只有那 5 个改动文件（变异临时改动已恢复、sha256 与改动前一致；两个临时测试文件已删）。

**两个潜在问题的结论**
1. `steps: []` 作为「要重算」信号：合法 0 步投影（任务无步骤/触发集合全落表外且 `firstStep` 空）每次 `ensure` 都重算；独立验证：新格式 `steps: []` + 哨兵 document → 哨兵被替换，真 0 步任务写回仍 `steps: []` → 每次重算。0 步任务罕见（workflow.md 缺失/换版本），代价一次 `readTriggeredSteps`（有 3s/5min 会话缓存）；PRD 需求 1 明确以 steps 空为信号，可接受（R2-4）。若将来 0 步成为常态，改用显式 `outdated` 标志。
2. `graph/list` 对旧投影（steps 空）的 `nodeCount`：新方案保留 `document`，用 document 的步骤节点数——独立验证旧投影列表 `nodeCount = 4`（不是 phase 回退的 1 步）。R1-2 的「先显示 1 步」退化在新方案下**不再发生**；R1-2 已 deferred，不重新打开。R1-3 的「补 version 必要」在新方案下变为「非必要但无害」（不补也能读回 cursor）。

**本轮写盘**：只写 `review.md`（追加 R1-1 的 `R2 verified` 事件、R2-1…R2-5、本 Round）；未改代码、spec、任务工件或模板；fork 的变异改动已全部恢复并逐文件 sha256 校验。

## 归档前收尾（R2-1 / R2-2）

- **R2-1（工件同步）**：`prd.md` 的 Goal 与需求 3、`design.md` 的 `readProjection` 行与「为什么」段、`implement.md` 第 1 步
  都改成新方案（`document` 保留 + `steps: []` + owner 会话重算 + `graph/load` 不写投影）。
- **R2-2（过时测试名）**：`无投影时 graph/load 现场生成（读会话一次）并写投影（J）` 改为
  `…，不写投影（viewer 不污染历史，R1-1）`，注释同步。
- R2-3（无 session 回退无测试）、R2-4（0 步边界）、R2-5（跨会话 + 无 session 旧投影甘特仍零宽，数据缺失）deferred。

全量 2160/3（基线）、biome 0（1090 文件）、tsc 0、build 0。fork 提交 `983371d`。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-05）。R1-1（blocker）verified（三个复现消失、变异 A/B 红）；
R2-1/R2-2 已收尾；R2-3~R2-5 deferred。
