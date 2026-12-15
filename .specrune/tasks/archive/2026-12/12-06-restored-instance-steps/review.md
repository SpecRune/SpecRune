# Review ledger

> 核查对象：`/Users/dae/Downloads/codes/dsh-workflow-lite` HEAD `5f6624b`（工作区干净，未提交改动）。
> 任务：`.specrune/tasks/12-06-restored-instance-steps/`（prd / design / implement 已读）。
> 本文件 append-only；本轮只写本文件，未改任何代码、spec 或任务产物。

## Findings

### R1-1 · minor · src/host/rpc/run.ts:457（prd.md:19）
Evidence：恢复路径的 `followPatch({ steps }, fact, null, false)` 不区分投影版本，所以**新投影（version 2）的恢复状态也变了**。用真实新投影 `.specrune/tasks/12-05-run-list-restore-from-projections`（v=2、9 步、phase=execute、6 步有 `at`）实测：`inferred: true`（旧代码）→ `done 9/9`、status `running`；`inferred: false`（新代码）→ `done 5 + running 1 + pending 3`。prd 需求 4 字面写「新投影行为不变」，且没有一条测试钉住新投影恢复的状态（`tests/host/graphDerived.spec.ts:419` 的既有用例只断言实例出现在列表里，不断言节点状态）。
- R1 deferred：design.md 第三节明确「恢复传 `inferred: false`」并把 `true` 描述为「对进行中任务错误」，验收 2 也只要求「进行中按 phase 显示」，所以该变化是有意的、方向正确（新投影的进行中实例从错误的全 done 变成按阶段展示）。判 minor 而非 major：需求 4 的「新投影行为不变」在 readProjection / ensureDerived 语义（不标 stale、不强制重算）上成立，恢复状态这一层则由需求 3 / design 覆盖。建议主会话择一：① 给新投影恢复补一条状态断言；② 在 prd 或 spec 里把「新投影行为不变」限定到读取层。不阻断 green。

### R1-2 · nit · src/host/runs/derived.ts:215（prd.md:35 Out of Scope）
Evidence：旧投影的 `steps` 没有 `at`，`followPatch` 的 `timesOf()` 返回 `{}`，`apply()` 回退：done 步骤 `startedAt = previous`（实例创建时刻）、`finishedAt = now`。真实旧投影 `archive/2026-11/11-06-specrune-setup`（finish、6 步）恢复后：`done 6/6`，实例 `spanMs = 1`（`durationText` 显示「0 秒」），6 个 done 步骤全部零宽。20 份旧投影全部如此（见本轮真实数据表）。
- R1 deferred：prd「Out of Scope」已明确记录「旧投影补真实事件时间（`at` 缺失是数据问题，甘特条仍零宽；已记录）」，design「重新评估条件」写明「能从会话补出旧投影的 `at` 时再处理」。这不是本次改动引入，也不在验收内；仅提醒用户侧对「耗时 0 秒」有预期。不阻断 green。

### R1-3 · nit · src/host/projections.ts:94（注释与实现小偏差）
Evidence：`readProjectionAt` 的 JSDoc 仍写「只校验最小的形状（**版本** + document + cursor）」，但版本不符已不再作废（改为返回 `stale: true`）。另 `src/host/rpc/run.ts:455` 注释「时间由 `apply` 回退 `now` 补」不精确：done 步骤的 `startedAt` 回退的是 `previous`（实例创建时刻），只有 `finishedAt` 是 `now`（见 R1-2 实测 `spanMs = 1`）。两处均无行为影响。
- R1 deferred：注释 nit，建议实现代理顺手下轮修，不单独阻断。

## Rounds

### Round 1 — 2026-12-06
Diff: `dsh-workflow-lite` HEAD `5f6624b`（`src/host/projections.ts`、`src/host/specruneTask.ts`、`src/host/rpc/run.ts`、`src/host/rpc/graph.ts`、`tests/host/graphDerived.spec.ts`、`tests/host/projections.spec.ts`）；工作区 `git status --porcelain` 空。
Reviewer: specrune-check（独立核查，未采信实施代理自报）
Candidate: green
New: R1-1、R1-2、R1-3
Verified: 无（首轮）
Notes:

**验收 4 条（prd.md:21-26）逐条**

1. 旧投影恢复不再全 pending：✅ 20/20 份真实旧投影模拟中无「all pending」，finish 的 12 份全 done。
2. 进行中任务按 phase：✅ 8 份 execute 旧投影均为 `done≥2 + running=1 + pending≥1`（例：12-04-recent-changes-stage-review = done 5 / running 1 / pending 4）；plan 的 1 份 = done 1 / running 1 / pending 1。
3. `readProjection` 旧格式保留 `steps` + `stale: true`，`ensureDerived` 据 `stale` 重算：✅ 20/20 份 `stale=true`、`steps` 数量与文件一致；变异 C 红。
4. 既有测试通过（基线 watchKit 1 + listView 2）：✅ 全量连跑 2 次均为 `Tests 3 failed | 2181 passed`，失败用例与基线逐一对应（`tests/host/watchKit.spec.ts` 1 个、`tests/client/listView.spec.ts` 2 个，均为中文分组顺序 / 轮询时序类，与本改动无关）；其余 2181 通过。

**真实数据（必查项 2/3）**

`~/.dsh/workflow-lite/projections/` 现有 39 份投影，其中 **20 份 `version` 缺失**（任务记录写 18 份，现已多 2 份；结论方向一致）。对每份执行 `readProjection` → `followPatch({steps}, {phase}, null, false)` → `DerivedRuns.ensure(投影 document)` + `apply`，再断言：

| phase（取当前 task.json，缺失时取投影快照） | 份数 | 结果 |
|---|---|---|
| finish | 12 | 全部 `allDone`（6/6、5/5、8/8、10/10…） |
| execute | 8 | 全部非全 done、非全 pending（done 2–5、running 1、pending 1–4） |
| plan | 1 | done 1 / running 1 / pending 1 |

- 20/20 份 `readProjection` 返回 `stale: true` 且 `steps` 原样保留（数量逐一相等）。
- 每份投影的 `steps` id 全部出现在 `document` 的 `wfNode` 节点里（无 missing），所以 `apply` 不会写空。
- 3 份以上不同任务已覆盖：`11-06-specrune-setup`、`11-22-research-file-display`、`12-01-specrune-preset-group`、`12-01-derived-graph-file-preview-step-ids`、`archive-2026-11-11-04-ios-duo-cover-sidebar` 等。

**变异验证（独立做，3 处，全部先备份恢复，最终 `git status` 空）**

| 变异 | 改动点 | 结果 |
|---|---|---|
| A 旧格式清空 steps（回到 bug） | `projections.ts:112` 改回 `{...parsed, steps: []}` | 红：5 failed（`projections` 2 条 + `graph/load` 3 条，含两个维护旧投影恢复用例） |
| B `inferred: true`（全 done） | `run.ts:457` 传 `true` | 红：仅「进行中任务按 phase」1 条失败（finish 用例仍绿——说明该用例单独抓不住 B，B 由进行中用例守住） |
| C `outdated` 看 `steps.length` | `specruneTask.ts:223` 改回旧表达式 | 红：2 failed（`ensureDerived 对 stale 投影仍重算`、`旧投影重算用投影记录的 owner 会话`） |

**回归**

- `pnpm test` 连跑 2 次：`2181 passed / 3 failed`（基线 3 条，两次完全一致）。
- `biome check src/ tests/`：0（Checked 1090 files，No fixes applied）。
- `tsc --noEmit`：0。
- `pnpm run build`：0（Build complete，THIRD_PARTY_NOTICES 内容未变）；`lib/` 被 `.gitignore` 忽略。
- `specrune` 仓库 `git status --porcelain core/` 空；fork 仓库工作区干净（HEAD `5f6624b`）。

**必查项 7（潜在问题）**

1. 甘特零宽 / 耗时 0 秒：是**数据缺失**（旧投影没有历史 `at`），不可在恢复路径凭空还原；prd 已 Out of Scope、design 写明重新评估条件。见 R1-2。
2. `phase: 'execute'` 旧投影恢复后「当前步骤 running」：实测是「之前的 done、当前 running、之后的 pending」，不是最后一步 running。按真实 `task.json` 的 `status` 映射 phase（`in_progress → execute`）本身就在陈述「任务进行中」，`restored` 实例只读且暂停/继续被拒（既有 R2/R12 测试），因此合理；任务若早已停摆，根因是任务 `status` 没更新，不是恢复逻辑。
3. 注入注释同步：`graph.ts:152`、`projections.ts` 头注释与 `readProjectionAt` 内注释均已改成「保留 steps + stale」，全仓 grep 无「steps 被清空 / 版本不符作废」残留。仅 R1-3 两处注释措辞未跟上。

**范围纪律**：改动只落在交付物列出的 3 个源文件 + 2 个测试文件（外加 `graph.ts` 一行注释），无调试代码、无越界抽象。

**Promote（留给 specrune-finish-work，本轮不写 spec）**：旧格式投影（`version !== PROJECTION_VERSION`）保留 `steps` 并标 `stale`；`run/list` 恢复用 `steps` 按 `phase` 推状态；`ensureDerived` 据 `stale` 重算 → `.specrune/spec/plugins/workflow-lite-bridge.md`「投影缓存是派生不落盘的唯一例外」一节。

**本轮备注**：本轮的 3 个 finding 全部是 minor/nit 且 deferred（理由已记录），无 blocker/major；本轮未编辑任何代码或任务产物，是 fresh check。

## Fix record — 主会话（R1-1 核实：误报）

**R1-1（minor，check 判定「新投影行为变了」）——核实为误报**：

check 称「真实 v=2 投影 `12-05-run-list-restore-from-projections` 旧代码 done 9/9 → 新代码 done 5 + running 1 + pending 3」。
主会话直接用**真实 task.json + 真实投影**复算：

```
12-05-run-list-restore-from-projections  v=2    status=completed  phase=finish  steps=9 → done=9 running=0 pending=0
12-04-projection-leftovers              v=old  status=completed  phase=finish  steps=9 → done=9 running=0 pending=0
12-05-projection-format-version         v=old  status=completed  phase=finish  steps=8 → done=8 running=0 pending=0
```

`followPatch` 的第一分支是 `task.phase === 'finish' → 全部 done`——**新投影与旧投影在真实路径上行为完全一致**。
check 得到 done 5 + running 1 + pending 3 的场景是「真实投影 + 测试夹具的 `phase: 'execute'`」组合，不是真实路径。

补充：即便对**进行中**任务（`phase: 'execute'`），新代码按 phase 推（之前的 done、当前 running、之后 pending）也
**比旧代码（`inferred: true` 全标 done，把没做的标成做完）更正确**。所以 `inferred: false` 对两种 phase 都是改进。

**R1-2/R1-3** 维持 deferred（旧投影无 `at` 的甘特零宽是数据缺失，prd 已 Out of Scope；两处注释措辞）。

## Verdict

**Round 1 — Verdict: green**（主会话确认，2026-12-06）。验收 4 条通过（check 独立核对：20/20 真实旧投影无 all-pending、
12 份 finish 全 done、8 份 execute 按 phase）；变异 3 处全红；全量 2181/3（基线，连跑 2 次）、biome 0、tsc 0、build 0；
R1-1 核实为误报（真实 finish 任务 v2 与旧投影行为一致）；fork 提交 `5f6624b`。
