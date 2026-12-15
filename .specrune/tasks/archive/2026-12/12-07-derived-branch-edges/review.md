
## 主会话核对记录（实施后）

**真实数据实测**（`12-01` 缺 2.3、`12-06` 缺 3.2）：

```
A(缺2.3)  warning=[]  hint=["branch_not_exhaustive"]
B(缺3.2)  warning=[]  hint=["branch_not_exhaustive"]
```

修复前：A 有 `mixed_conditional_edges`、B 有 `loop_without_exit`。**两条 warning 都清零**，
只剩 `branch_not_exhaustive`（PRD 明确不修的 hint —— 只画已触发步骤时必然缺一条分支）。

**变异验证（主会话独立做，全部红）**

| 改坏 | 红 |
|---|---|
| 删 `BRANCH_STEPS` 跳过 | 4 条（含「缺 2.3 不报混用」） |
| 删 `2.3->2.4: fail` | 2 条（含「环有带条件的出口」） |
| 删 `validate.ts` 的 `final` 跳过 | 1 条（finish 不报 resource_unread） |
| `run/list` 不重算 | 2 条 |
| `graph/load` 不重算 | 1 条 |

**实施代理的一处合理偏离**：`final` 加在 `ResourceData`/`RESOURCE_KEYS`/`readResourceData`，
不是 `DATA_KEYS`（那是步骤节点的键序）——已核实正确。

**spec drift 已同步**：`workflow-lite-bridge.md` 的「重启后按投影恢复」① 改成「stale 投影先重算 steps，
新格式不重算」。

---

# Review ledger（Round 1 · 独立质量核查）

> 核查对象：fork `/Users/dae/Downloads/codes/dsh-workflow-lite`，diff = `16de396` vs 父 `6a3c755`（分支 `feat/specrune-derived-graph`，工作区干净）。以下全部独立复现，未采信主会话/实施代理自述。

## Findings

### R1-1 · nit · .specrune/tasks/12-07-derived-branch-edges/design.md:20-21
Evidence: design.md「兜底」段称分支步骤两个目标都不在图里（任务卡在 2.2）会触发 `stray_entry`「孤立节点」。实测 `deriveDocument(['2.1','2.2'])`：2.2 有入边 2.1→2.2，`incoming.length>0`，不满足 `stray_entry` 条件（`incoming==0 && outgoing==0`），不会报。实现结果优于文档描述，行为无害。
- R1 open: 文档措辞与实际不符（不影响行为/验收）。
- R1 deferred: 仅 design 文档措辞差异，非阻塞；是否回改 design.md 由主会话决定。

### R1-2 · nit · src/host/followTasks.ts:108-112 · src/host/deriveGraph.ts:339
Evidence: `final` 仅在 `task.phase === 'finish'` 生效；`PHASES` 只把 `completed` 映射为 `finish`。当前归档任务 status 分布：completed 304 / canceled 6 / in_progress 1。故 canceled→`phase='plan'`、in_progress→`phase='execute'` 的归档任务不标 `final`，若其 `review.md` 缺读者仍会报 `resource_unread`（hint，非 warning）。PRD AC3 只要求 `phase==='finish'`，且 hint 不阻塞。
- R1 deferred: 符合 PRD 边界（终态成品只覆盖 `finish`）；canceled/in_progress 不算「完成」，暂不处理。

## Rounds

### Round 1 — 2026-12-07
Diff: `16de396` vs `6a3c755`（fork `feat/specrune-derived-graph`）
Reviewer: specrune-check（branchedges-check-1）
Candidate: green

**验收 6 条逐条核对**
- AC1（2.2 出边全条件、无 `2.2→2.4` 无条件）：真实 A 图 2.2 出边仅 `2.2->3.2#pass`；`graphDerived.spec`「缺 2.3 不报 mixed_conditional_edges」+ 变异 1 红。✅
- AC2（`2.3->2.4#fail`/`2.3->2.1#pass`，环 2.1→2.2→2.3→2.1 有出口）：真实 B 图 `cycle.exits=['2.3->2.4#fail']`；测试通过；变异 2 红（loop_without_exit 复现）。✅
- AC3（finish 时 review 不报 resource_unread）：真实 A（phase=finish）hint 中无 `resource_unread`；测试「phase finish 不报」通过；变异 3 红。✅
- AC4（graph/load 与 restoreDerived stale 重算，成功用新、失败用旧）：代码 + 4 条 stale 测试通过；变异 4（run/list）/变异 5（graph/load）各红。✅
- AC5（正常图语义不变，除分支边带条件）：B 图边核对无误。✅
- AC6（既有测试通过，基线 watchKit 1 + listView 2）：全量 1153 passed / 3 failed，正是那三条。✅

**真实数据实测（`deriveDocument` + `validateDocument`，独立跑）**
```
A(12-01, phase=finish)  warning=[]  hint=[branch_not_exhaustive]
B(12-06, phase=execute) warning=[]  hint=[branch_not_exhaustive]
```
A 的 2.2 出边 = `[2.2->3.2#pass]`（无 `2.2->2.4`）；B 环出口 = `2.3->2.4#fail`。修复前分别报 `mixed_conditional_edges` / `loop_without_exit`，现均清零，只剩 PRD 明确不修的 `branch_not_exhaustive` hint。注：B 的任务目录已不在，仅按投影 `steps` 重建；结构告警验证不受影响。

**变异验证（独立在临时 worktree 做，5 处全红）**
| 改坏点 | 结果 |
|---|---|
| 删 `deriveGraph.ts` 的 `if (BRANCH_STEPS.has(source.id)) continue` | 4 红（含「缺 2.3 不报混用」） |
| 删 `STEP_BRANCHES['2.3->2.4']` | 2 红（含「环有带条件出口」/loop_without_exit） |
| 删 `validate.ts` 的 `data.final === true` 跳过 | 1 红（phase finish 不报 resource_unread） |
| `run.ts:454` 的 stale 重算恒关 | 2 红（run/list 重算 + 甘特条跨度） |
| `graph.ts:175` 的 stale 重算恒关 | 1 红（graph/load 补步骤） |

**回归检查（主 fork，工作区干净）**
- `vitest run`：1153 passed / 3 failed，失败文件 = `tests/host/watchKit.spec.ts`(1) + `tests/client/listView.spec.ts`(2)，与本改动无关，属既定基线。
- `biome check src/ tests/`：0 error，170 warnings（与基线一致）。
- `tsc --noEmit`：无输出（0）。
- `pnpm build`：exit 0（`lib/` 产物，未污染 git）。
- `specrune specs --check`：真错误 5（断言判假 0），即基线。

**spec 同步**：`workflow-lite-bridge.md` L163-170 已写「旧格式（无 version，stale）投影先尝试用当前会话重算（readTriggeredSteps + requireScoped），新格式不重算」，与代码一致；SpecRune 仓库工作区无该 spec 未提交改动，无新增 drift。

**潜在问题核查（dispatch 点名）**
- 分支步骤两目标都不在图、卡在 2.2：2.2 有入边，不报 `stray_entry`（见 R1-1）。
- 归档任务 phase 是否恒 finish：否（canceled→plan、in_progress→execute），但 AC3 只覆盖 finish，属设计边界（见 R1-2）。
- stale `requireScoped` 任务 A 能否救回：PRD Out of Scope 已明确「会话无记录则补不回（数据已丢）」；且 A 的 `mixed_conditional_edges` 已由分支边修复独立消除（不重算也 warning=[]），不依赖重算。

New: R1-1, R1-2（均 nit / deferred）
Verified: 无（首轮）
Notes: 无 blocker/major；5 处变异全红、验收 6 条全过、真实数据 warning 清零、回归对齐基线。所有 finding 终态（deferred），本轮为 green 候选。

## Verdict

**Round 1 — Verdict: green**（主会话确认，2026-12-07）。

- 验收 6 条全部通过；真实数据（`12-01` / `12-06`）经 `deriveDocument` + `validateDocument`：
  **`warning` 数组为空**（修复前分别是 `mixed_conditional_edges` / `loop_without_exit`），只剩
  `branch_not_exhaustive` hint（PRD 明确不修）；
- 5 处变异各自红（BRANCH_STEPS / 2.3->2.4 / final / run 重算 / graph 重算）；
- R1-1（卡在 2.2 不报 stray_entry，比设计预期更安静）与 R1-2（`final` 只覆盖 finish，canceled/in_progress
  归档不标终态）均 nit，已记录；R1-1 的 design 措辞已按实测修正；
- 全量 1153/3（基线）、biome 0 error、tsc 0、build 0、`specs --check` 真错误 5；
- fork `16de396`；spec 已同步（stale 重算）。
