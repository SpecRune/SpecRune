# Review ledger

> 核查对象：`/Users/dae/Downloads/codes/dsh-workflow-lite` HEAD `05e7954`（工作区干净）。
> 任务：`.specrune/tasks/12-06-step-time-monotonic/`。Diff：`b6d20d9..05e7954`。
> Reviewer：specrune-check（mono-check-1），2026-12-06。

## Findings

### R1-1 · major · src/host/specruneTask.ts:152-155（tests/host/specruneTask.spec.ts:171-194）
Evidence: 预计算里「不倒退」的 `(cursor === undefined || own >= cursor)` 被 `05e7954` 的用例名「位置不倒回」声称覆盖，但那条用例实际只由 `own <= nextOwn` 决定：把 cursor 分支删掉后 `vitest run tests/host/specruneTask.spec.ts` 仍 **42/42 全绿**。真实数据确实依赖它：`12-05-run-list-restore-from-projections` 的 3.3 事件时间 `10:42:25` 早于 2.4 的 `10:42:50`（`0a5f328` 下 3.3 输出 `10:42:25` / from `10:26:41` = 15.7 分钟且落在 2.2 区间内，重叠、倒序），`05e7954` 下变零宽 `10:42:50`；`12-06-restored-instance-event-times` 的 3.3 同（`03:48:57` 早于 `03:49:12`）。删掉该分支这两处会回到倒序。
- R1 open: 补一个「`own` 早于前一步有效时间」的用例（例如 1.0@1000、1.1@500、1.3@2000 断言 1.1 零宽在 1000），或说明该分支冗余并在注释里写清为什么不测。

### R1-2 · minor · src/host/specruneTask.ts:156-160
Evidence: 第一步 `own` 无效时 `at = cursor`（此时 cursor 为 `undefined`）→ `times[0] = {}`，`apply` 回退 `now`；且 cursor 不更新，后一步可以拿自己（更早）的时间而不被前一步约束。构造探针：steps = 1.0@1000、1.1@500、1.3@2000 → 1.0 无 at（apply 回退 now）、1.1 at=500 有效、整体倒序。真实数据未触发（5 个任务里 1.0 全部 valid，`task create` 通常最早）。
- R1 deferred: 真实数据不可达（1.0 是 task create 信号、正常时最早）；属边界防御，另开任务或后续加固，不阻断本轮。

### R1-3 · minor · .specrune/tasks/12-06-step-time-monotonic/design.md:5-18
Evidence: design 的代码块仍是 `0a5f328` 的写法（`at <= nextAt` 单侧校验、`from = beforeAt(...)`、无时间用 `nearestAt(index - 1, -1) ?? nextAt`），`05e7954` 已改成 `[cursor, nextOwn]` 预计算 + `at = cursor` + `from = cursor`。行为结论一致，但下一轮按 design 复现会得到旧算法。
- R1 open: 同步 design 的代码块（或注明实现已演进到预计算版本）。

### R1-4 · minor · src/host/specruneTask.ts:151
Evidence: 单调上界只看「后面最近一个有 at 的」`nearestAt(index + 1, 1)`；链尾的串入时间没有更晚步骤可做上界，漏检。构造探针：steps = 1.0@1000、1.3@2000、3.4@9000 → 3.4 被当有效，3.3 被拉成 7000ms 长条；真实 `12-05-run-list` 的 3.4=`18:14:25`（451 分钟）无法区分「真 finish」与「串入」。这是 PRD Out of Scope（扫描层边界）的已知局限，`savedAt` 兜底在别处。
- R1 deferred: 根因在会话扫描（PRD Out of Scope），本轮单调校验按设计只做第二道防线。

## Rounds

### Round 1 — 2026-12-06
Diff: `b6d20d9..05e7954`（工作区 = HEAD，clean）
Reviewer: specrune-check（mono-check-1）
Candidate: red
New: R1-1, R1-2, R1-3, R1-4
Verified: none

Notes:

- **核查 HEAD**：Round 1 开始时为 `0a5f328`；核查期间主会话提交了 `c811d04`（改成按步骤顺序预计算）+ `05e7954`（补用例），本记录以 **`05e7954`** 为准，核查结束时工作区干净、HEAD 未再前进。
- **验收 4 条**（prd.md:24-27）：
  1. `1.1` 零宽 ✓：真实 lineage（主会话 `session-adeeeea0…` + 76 个子会话）重算，1.1 `at=from=13:04:54`（0.0 分钟）；基线 `b6d20d9` 为 `15:48:05` / 163 分钟。
  2. 正常顺序区间不变 ✓：`12-04-projection-leftovers` 在 `0a5f328` vs `05e7954` 下 9 步全部 SAME（总跨度 01:47:53→04:09:15 = 141.4 分钟；3.3 126.7、3.4 1.4、2.1 2.6 分钟）；`12-04-recent-changes-stage-review` 的 3.3（26.6）/3.4（21.8）也 SAME。注意 12-04-recent 的 2.1@13:18:11 晚于其后的 2.2@13:09:15，按需求 1 被判零宽（`0a5f328` 起即如此）；验收 2 里的「2.1」若指这个任务，它与验收 1 冲突，实际应指 `12-04-projection-leftovers` 的 2.1（SAME）。
  3. 推断步骤 `1.5` 零宽 ✓（单测 + 5 个真实任务）。
  4. 既有测试 ✓：`pnpm test` 连跑 2 次均 **2194 passed / 3 failed**（`watchKit.spec.ts` 1 + `listView.spec.ts` 2，与本次改动无关的既有失败）；`biome check src/ tests/` 0、`tsc --noEmit` 0、`pnpm build` 0；`git status --porcelain` 空；SpecRune `git status --porcelain core/` 空。
- **真实数据**（按真实会话事件重算，不是照抄主会话自述）：
  - `12-04-recent-changes-stage-review`（真实投影对应的会话）：1.1 零宽 13:04:54；1.3 `at=13:07:16 / from=13:04:54` = 2.4 分钟（`from` 跳过 1.1 的 15:48 错时间）；3.3 26.6 分钟；3.4 21.8 分钟。1.1 的 15:48:05 来自子会话（写本任务 `prd.md` 的信号补 `at`），正是串入事件。
  - `12-04-projection-leftovers`：全步与 `0a5f328` SAME，总跨度 141.4 分钟；2.4 的串入时间 13:17:48 在 `0a5f328` 已被单侧校验消除（两版均零宽 02:01:08）。
  - `12-05-run-list-restore-from-projections`、`12-05-stale-instance-gantt-times`、`12-06-restored-instance-event-times`、`12-06-restored-instance-steps`、`12-06-restored-instance-projection-time`：5 个任务倒序数 **0**、负区间 **0**、相邻步骤 from=前一步 at 不重叠。
- **变异验证**（均临时改 `src/host/specruneTask.ts` 后 `git checkout` 还原，最终工作区干净）：
  - A `at = own ?? nextOwn`（去掉顺序预计算）→ 4 个用例红；
  - B 删 `(nextOwn === undefined || own <= nextOwn)` → 2 个用例红；
  - C `from = nearestAt(index - 1, -1) ?? at`（`from` 不再用 cursor）→ 2 个用例红；
  - D 删 `(cursor === undefined || own >= cursor)` → **42/42 全绿** → R1-1。
- **旧/新对比**（`0a5f328` worktree vs `05e7954`）：12-04 两任务全 SAME；`12-05-run-list` 的 3.3 由 10:42:25（倒序、15.7 分钟、与 2.2 重叠）→ 零宽 10:42:50；`12-06-event-times` 的 3.3 由 03:48:57（倒序）→ 零宽 03:49:12。即 R1-1 的 cursor 分支在真实数据上有行为，只是没有测试。
- **口径**：验收里的「3.3 有 35 分钟」对应主会话（`skipChildren`）口径；lineage（画布 `ensureDerived` 的真实路径）下为 26.6 分钟——多出的 2.4@13:17:48 来自子代理事件，属既有时间来源，不是本次改动；两者都不是零宽。
- **潜在问题（用户第 6 项）**：回环（2.3 → 2.1）时位置在前面的步骤会因晚于后序步骤而零宽，design.md:48 已记录取舍，可接受（不画假长条）；无 `at` 的普通步骤（2.1 实现、3.2 更新规范）零宽优于编造区间（真实任务里 2.1 有事件时间、3.2 零宽）；`nearestAt(index + 1, 1)` 链尾串错会漏检 → R1-4。

## Fix record — 主会话（R1-1 / R1-2 / R1-3）

**R1-1（major，cursor 校验无测试）**：补「own 早于前一步有效时间」用例——
`1.0(1000) → 2.2(5000) → 2.4(6000) → 3.1(3000) → 3.3(9000)`：3.1 的 3000 **早于** cursor（5000）但**晚于**链尾（9000），
只有 cursor 校验能挡；期望 3.1 零宽停在 5000。变异（删 `own >= cursor`）→ **红** ✓。

**R1-2（minor，第一步无有效时间返回 `{}`）**：改为 `at = cursor ?? nextOwn`——第一步退到后面最近的
（仍零宽、不编区间），后续步骤的 cursor 从此建立。

**R1-3（minor，design 过时）**：design.md 的算法段改成「按步骤顺序预计算」的伪代码 + 两个方向都要校验的说明。

全量 2195/3（基线）、biome 0、tsc 0、build 0。fork 提交 `05e7954` + 本次。

## Round 2 核查记录（mono-check-2）

### R1-1 · major · R2 verified

- 用例「own 早于前一步的有效时间：被 cursor 挡住（不是 nextOwn），零宽（R1-1）」
  （`tests/host/specruneTask.spec.ts:171-194`）断言 3.1 `at=from=5000`、整串 `[1000,5000,5000,5000,9000]`。
- 独立变异删 `(cursor === undefined || own >= cursor)` → `vitest run tests/host/specruneTask.spec.ts`
  **1 failed / 42 passed**，唯一红的是该用例（3.1 变 3000、倒序）。用例有效，R1-1 闭合。

### R1-2 · minor · R2 reopened（不是终态）

- 实现已改成 `at = ok ? own : (cursor ?? nextOwn)`（`src/host/specruneTask.ts:157`），但**没有配套用例**：
  既有 43 个 `followPatch` 用例里没有一个「第一步 at 无效」（所有 `1.0` 都带 `at`）。
- 独立变异改回 `at = ok ? own : cursor` → 全量 2199 例（当时还多一个未入库探针）中
  **2196 passed / 3 failed**，失败仍只有基线 watchKit 1 + listView 2、**无新增**；
  `tests/host/specruneTask.spec.ts` **43/43 全绿**。只有我在 `/tmp` 写的一次性探针（未入库、已删除）能红。
- 必查项「变异 → 红」不成立，修复无法由测试验证。处置二选一：(a) 补一个「第一步 at 晚于后面 →
  退到 nextOwn、零宽」用例；(b) 回退该行、维持 R1 的 deferred（真实数据 7 个任务第一步全部有效，
  两版真实输出零差异）。补齐前 R1-2 不是终态。

### R1-3 · minor · R2 verified

- `design.md:5-28` 已是「按步骤顺序预计算」伪代码：`ok` 三条件、`at = ok ? own : (cursor ?? nextOwn)`、
  `from: cursor ?? at`、`cursor = at` 与 `src/host/specruneTask.ts:146-166` 逐项一致；23-28 行补了
  「两个方向都要校验」「无效退前一步」「首步退后面最近」的说明。R1-3 闭合。

### R1-4 · minor · R2 confirmed deferred

- 实现按 `prd.md:17` 的需求 1 只校验「后面最近一步」；链尾没有更晚步骤可作上界，根因在会话扫描层，
  `prd.md:34-36` 已把它列入 Out of Scope。minor + deferred 合理，不阻断本轮。

## Rounds

### Round 2 — 2026-12-06
Diff: `05e7954..5feb493`（工作区 = HEAD `5feb493`，`git status --porcelain` 空、`git diff HEAD` 空）
Reviewer: specrune-check（mono-check-2）
Candidate: red
New: none（R1-2 reopened，沿用原 id）
Verified: R1-1, R1-3
Notes:

- **真实数据回归（自己重算，不照抄 Fix record）**：真实主会话 `session-adeeeea0…`（14020 事件）+
  `subagent/catalog` 的 77 个子会话（zstd 解压）+ 真实投影 `~/.dsh/workflow-lite/projections/*.json`，
  7 个任务全部重算 → **倒序 0、负区间 0**：
  - `12-04-recent-changes-stage-review`：1.1 `at=from=13:04:54`（0 分钟，不再是 163）；1.3 2.4、
    3.3 26.6、3.4 21.8 分钟。
  - `12-04-projection-leftovers`：1.0 01:47:53 → 3.4 04:09:15（141.4 分钟）、3.3 04:07:51、
    2.1 01:53:01（2.6）。同一脚本在 `0a5f328` worktree 下，投影 9 步
    （1.0/1.1/1.3/1.4/1.5/2.1/2.2/2.3/3.3）区间与 `5feb493` 相同；唯一差异是被修正的 3.2
    （13:17:48 → 02:19:21，后者不在 9 步里）。
  - `12-05-run-list`：3.3 由 `0a5f328` 的 10:42:25（倒序、与 2.2 重叠）→ 零宽 10:42:50；
    `12-06-restored-instance-*` 的 3.2/3.3 同样由串入时间 → 零宽。
  - **`05e7954` vs `5feb493` 的同脚本真实输出逐行 0 diff**：本轮修复（`cursor ?? nextOwn`）在 7 个
    真实任务上零行为差异（第一步都有效），即对真实数据无回归。
- **变异（独立做，改后还原，最终 `git status` 空）**：
  - A 删 `(cursor === undefined || own >= cursor)` → 1 failed（3.1 倒序）✓
  - B 删 `(nextOwn === undefined || own <= nextOwn)` → 3 failed ✓
  - C `at = own ?? nextOwn` → 6 failed（含新增用例）✓
  - D 改回 `at = ok ? own : cursor` → 全量无新增失败 ✗（R1-2 无覆盖）
- **回归**：清理临时探针后 `pnpm test` 连跑 2 次均 **2195 passed / 3 failed**（watchKit 1 + listView 2，
  既有基线）；`biome check src/ tests/` 退出码 0、`tsc --noEmit` 0、`pnpm build` 0；
  SpecRune `git status --porcelain core/` 空。
- 本轮对 fork 的持久写入为零：两个临时探针与两个 worktree 均已删除，变异改动全部还原（最终
  `git status --porcelain` 空）；唯一保留的写入是本 `review.md`，未改任何交付文件。
- **Candidate 为 red 的唯一原因**：R1-2 的修复已落地但没有测试，必查项「变异 → 红」不成立；其余 finding
  全部终态（R1-1/R1-3 verified，R1-4 deferred）。补上那一个用例（或回退该行）后即可再开 fresh round。

## Fix record — 主会话（R1-2 测试）

**R1-2（minor reopened）**：`at = ok ? own : (cursor ?? nextOwn)` 行为正确但**无测试**——变异改回 `cursor` 全量全绿。

**补用例**：`1.0@7000 → 1.3@3000`（第一步的 `at` 晚于后面 → 无效 → 退到 `nextOwn` 3000、零宽）；
返回 `{}` 会让 `apply` 回退 `now`（「建立」又变成打开 app 的时刻）。变异（改回 `cursor`）→ **红** ✓。

全量 2196/3（基线）、biome 0、tsc 0。fork 提交见 HEAD。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-06）。

- R1-1（cursor 校验）verified（补用例 + 变异红）；
- R1-2（第一步退 nextOwn）verified（补用例 + 变异红）；
- R1-3（design 同步）verified；
- R1-4（链尾串错无上界）deferred 合理（PRD Out of Scope，扫描层根因）；
- 真实数据（复核代理独立重算 7 个任务）：**倒序 0、负区间 0**；1.1 不再是 163 分钟（0 分钟）；`12-04-projection-leftovers` 141.4 分钟；
  `05e7954` 与 `5feb493` 真实输出逐行 0 diff（本轮修复对真实数据零行为差异）；
- 全量 2196/3（基线，连跑 2 次）、biome 0、tsc 0、build 0。
