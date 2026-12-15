# 投影版本 3 — Review

## 主会话自查（Round 1）

**根因**：`version: 2` 的投影被当作「当前版本」直接信任（不重算），但它们是「文件信号按精确路径匹配」那版
生成的——归档任务的 `prd.md`/`review.md` 写入路径与归档 `taskDir` 不等 → `1.1/1.3/2.2` 全丢。
修好信号后，这些旧投影仍不会被重算，因为 `stale` 只看版本号。

**修法**：`PROJECTION_VERSION` 2 → 3 → 旧投影 `stale: true` → 走既有重算路径（当前会话 `readTriggeredSteps`，
`requireScoped`），非空用重算 steps，空则退回投影 steps。

**端到端（真实数据）**：`12-05-console-bind-host`（owner 会话 `session-46d3e422`）：
```
重算步骤: 1.0,1.4,2.1,2.2          （原投影只有 1.0,1.4,2.1）
资源边:   task-prd → 2.1
          task-design → 2.1
          2.2 → task-review        ← 审查报告卡终于连上了
```

**测试**：新增「`version: 2` 的投影 → `stale: true` 且 steps 保留」；夹具里的 `version: 2` 全部改用
`PROJECTION_VERSION`。

**门禁**：全量 1157/3（基线）、tsc 0、biome 0 error、build 0。

**已知残余（数据缺失，非代码）**：该任务的 `1.1 需求探索` 补不回来——会话里从未有 `--step 1.1`，
`prd.md` 是 `specrune task create` 脚手架生成的，不产生写信号。所以 `prd/design` 仍只有**读**线、
没有**产出**线，但卡不再“孤立”。

---

## 独立核查（specrune-check 代理 projv3-check-1）

### Round 1 — 2026-12-07
Diff: fork `/Users/dae/Downloads/codes/dsh-workflow-lite` HEAD `3a0ea1a`（vs `HEAD~1` / 工作区干净，无未提交改动）
Reviewer: projv3-check-1（独立核查子代理，全部证据自采，不采信主会话自述）
Candidate: green

#### 新 finding
- F1 · minor · `.specrune/spec/plugins/workflow-lite-bridge.md:170` — 该句仍写「**新格式（`version: 2`）不重算**（它的 steps 是 owner 会话算的，可信）」。升到 `PROJECTION_VERSION = 3` 后，`version: 2` 已属 stale、实际会重算；只有 `version === 3` 才是「当前格式不重算」。策略（stale 重算 / 当前格式不重算）没变，但「新格式」的版本号举例过时、与实现相反。证据：`readProjectionAt` 对 `parsed.version !== PROJECTION_VERSION` 一律返回 `stale: true`（projections.ts:111-113）；变异测试（常量=2）证实 v2 会被当新格式。
  - R1 deferred：不改运行时行为/测试/验收；spec 写入归 main session，建议 `specrune-update-spec` 把「新格式（`version: 2`）」改为「当前格式（`PROJECTION_VERSION` = 3），`version < 3`（含 2）一律 stale 重算」。
- F2 · minor · `tests/host/projections.spec.ts:161` — 用例标题「新格式：saveProjection 写 version 2」与实际不符（`saveProjection` 现写 `PROJECTION_VERSION` = 3，断言已用常量、测试本身正确）。标题过时易误导。
  - R1 deferred：不影响任何断言；建议 fix pass 顺手把标题里的「version 2」改成「当前版本」。

#### 必查项核对（全部自验）
1. **验收 4 条** — 全过。
   - `PROJECTION_VERSION === 3`、`saveProjection` 写入 3：脚本 `saveProjection`→`readProjection` 读回 `version = 3`、`stale = undefined`。
   - `version: 2` 读出 `stale === true` 且 `steps` 不清空：脚本读到 `stale = true`、`steps` 原 2 项保留。
   - 真实投影 `12-05-console-bind-host` 重算含 `2.2` 且 `2.2 → task-review` 边存在：见下第 2 条。
   - 既有测试通过（基线 watchKit 1 + listView 2 失败）：全量 2 failed files / **1157 passed / 3 failed**，失败为 `watchKit.spec` 1 + `listView.spec` 2，与改动无关的既有基线。
2. **真实数据端到端（自行解压 `session.v4.jsonl.zstd`，12408 事件，session-46d3e422…）**：
   - `readTriggeredSteps(query, sid, <归档 taskDir>, {skipChildren:true, requireScoped:true})` → **`1.0, 1.4, 2.1, 2.2`**（含 `2.2`，旧投影只有 `1.0,1.4,2.1`）。
   - 读该仓库 `.specrune/workflow.md`（14 步）→ `shownSteps` → `deriveDocument({task: 归档事实, phase:'finish'})`：资源边 = `task-prd → 2.1`、`task-design → 2.1`、**`2.2 → task-review`**（边 `{"id":"2.2->task-review","source":"2.2","target":"task-review"}` 存在），资源节点 `task-prd, task-design, task-review`。与主会话自述一致。
3. **v2 作废语义**：`version: 2` → `stale === true` 且 `steps` 保留（非清空）；`version: 3` → 正常读回、`stale` 为 `undefined`。均脚本实证。
4. **变异**：把 `PROJECTION_VERSION` 临时改回 2（在独立 git worktree `/tmp/proj-mut` 中，非交付树），`vitest run tests/host/projections.spec.ts` → 新增用例「旧版本（version: 2）也按『要重算』处理」变红（`expected undefined to be true`）。变异有效，测试能抓到版本回退。
5. **风险检查**：
   - 恢复节流 = `RESTORE_INTERVAL_MS = 30_000`（run.ts:411-424），存在。
   - 事件缓存按 **sessionId** 级：`eventsCache` key = sessionId、`logCache` key = `sessionId|taskDir`（workflowSteps.ts:338-345, 403-416），同会话多任务只读一次会话。首次 `run/list` 会一次性把所有 stale 投影重算（设计已知代价），有节流 + 会话缓存兜底；重算后写 v3 走 fast path。
   - `restoreDerived` 也受益：`projection.stale === true ? readTriggeredSteps(...) : []`（run.ts:453-460），升版本让其同样重算。
   - 其他硬编码 `version: 2` 漏改：源码/测试无（`src`、`tests` 中投影版本均已走 `PROJECTION_VERSION`）；仅 `lib/types/host/projections.d.ts`（构建产物、`/lib/` 已在 .gitignore、git 不跟踪）是陈旧副本，`build` 会重生成，不影响交付。
6. **回归**：全量测试 **1157 passed / 3 failed（watchKit 1 + listView 2，基线）**；`tsc --noEmit` 退出 0；`biome check src/ tests/` 退出 0（仅 168 warning / 1 info，无 error，均为既有 `noNonNullAssertion` 等）；`build` 退出 0；`specrune specs --check` **真错误 5（断言判假 0）**，符合基线。

#### 本轮合规
- 未改动 fork 交付树（`git status` 干净、HEAD `3a0ea1a`、常量仍为 3）；变异仅在临时 worktree 完成并已删除。
- 本文件是唯一写入。

## 归档前收尾（F1 / F2）

- **F1**：bridge spec 的「新格式（`version: 2`）不重算」改为「当前格式（`PROJECTION_VERSION`=3）不重算；
  `version < 3` 一律 stale 重算（3 修了归档任务的文件类步骤信号）」。
- **F2**：`projections.spec` 用例标题「写 version 2」→「写当前版本（`PROJECTION_VERSION`）」。

## Verdict

**Round 1 — Verdict: green**（主会话确认，2026-12-07）。

- 验收 4 条通过；真实数据（会话 `46d3e422`）重算后 `1.0,1.4,2.1,2.2`、`2.2 → task-review` 边存在；
- `version: 2` → `stale: true` 且 steps 保留；`version: 3` → 正常；
- 变异（常量改回 2）→ 用例红；恢复节流 30 秒 + sessionId 级事件缓存都在，`restoreDerived` 同受益；
- 全量 1157/3（基线）、tsc 0、biome 0 error、build 0、`specs --check` 真错误 5；
- fork `3a0ea1a` + `e27c204`；spec 已同步。
