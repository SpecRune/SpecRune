# Review ledger

## Findings

### R1-1 · major · src/host/rpc/run.ts:465-479

Evidence: 验收 3 要求「会话里认不出该任务时，恢复仍成功（图在、状态按 phase），**时间回退 now**」。
实现只在 `triggered.length === 0` 时回退；但 `readTriggeredSteps` 对「会话里没有本任务的
`task create` / `task start`、却有**别的任务**的事件」并不返回空数组：`workflowSteps.ts` 的
`taskBoundary` 会回退到最近一次 create/start（别的任务的），`hasTaskCommand` 为 false 时不按
本任务切范围，于是把该会话里别的任务的步骤（同编号 1.1 / 2.1 等）收进 `triggered`。
`run.ts` 随后按 id 把这些 `at` 贴到投影 steps 上，历史实例的甘特条就显示**别的任务的耗时**。

复现（原仓库源码，独立脚本）：旧投影（无 `version`）steps = `1.1`、`2.1`；会话事件为
`specrune task start 12-02-other`（T）、`specrune context --mode phase --step 1.1`（T+1m）、
`--step 2.1`（T+2m），**没有本任务（12-01-demo）的任何命令**。`run/list` 恢复后：
`1.1` startedAt = finishedAt = T+1m，`2.1` 区间 T+1m → T+2m，总跨度 **1 分钟**；
验收 3 要求的是时间回退 `now`（跨度 0）。换一个跑过别的任务的会话打开「运行实例」页时
就会发生。

测试缺口：新增的「认不出」用例用 `readSession: async () => []`（真正空会话），覆盖不到
「会话里有别的任务事件」这条路径；`projection.stale` 才读会话的路径也没有该场景的断言。
改动范围：这是 `ae43dc4` 新增行为（改动前恢复不读会话、时间一律回退 now），不是既有问题。
Out of Scope 写的是「跨会话任务的时间补全（拿不到原会话的事件）」——本场景拿不到原会话事件，
按该条应回退，实际却贴了当前会话别的任务的时间，方向相反。

- R1 open: 核实于 `ae43dc4`；真实数据端到端（12-04-projection-leftovers，session-adeeeea0）
  正常（140 分钟），但上述「认不出却有别的任务」路径可复现错误时间。severity 判 major
  （partial requirement + 错误展示 + 测试覆盖不到）；是否升级为 blocker、或按 Out of Scope
  豁免，需主会话判断，check 代理不自行 reject/defer。
- R2 verified: 在 `95c25b1` 上独立复现（脱离主会话测试，副本 `/tmp/wl-check2`）：旧投影 steps
  `1.1`/`2.1` 无 `at`，会话只有 `12-02-other` 的 create/start 与 `--step 1.1`(T+1m)、`--step 2.1`(T+2m)，
  恢复后跨度 **1 ms**（回退 now），不再是那个任务的 1 分钟；把 `requireScoped` 守卫去掉的变异下同一
  场景跨度 **1 分钟**、仓库新增用例红；真实数据端到端 12-04 仍是 **139.96 分钟**（见 Round 2）。
  修复有效、未误伤真实归档任务。

### R2-1 · minor · src/host/workflowSteps.ts:685

Evidence: `requireScoped` 把「会话里认得出本任务」定义为 `hasTaskCommand`（本任务的 `task create` / `task start`
命令）。会话里只跑了本任务的 `--step`、没有 create/start 时（例如任务在别的会话创建、本会话直接续跑），
恢复用投影 steps（无 `at`）、时间回退 `now`——验收 1 的「同会话跑过的历史实例有真实时间」在这类实例上不成立。

- R2 open: 独立复现（本机副本，旧投影 `1.1`/`2.1` 无 `at`；会话只有本任务的 `--step 1.1`(T)、
  `--step 2.1`(T+20m)，没有本任务 create/start）→ 恢复跨度 **0 分**；而同一份会话加上 create 后跨度 20 分。
- R2 deferred: 这是 R1-1 修复的明确取舍（fix record：只信本任务的 create/start 记录）；`--step` 命令文本
  本身不带任务标识，无法可靠归属（带 `--step` 却认错任务比回退 now 更糟）。真实数据（session-adeeeea0，
  40 个恢复实例）里本会话跑过的 9 个旧投影任务**全部**有 create/start、无一被挡；prd 验收 3 允许
  「认不出 → 回退 now」。属假设性场景，记为 minor，不阻塞本轮；如实测发现此类实例再评估是否用
  「命令里带任务目录引用」补充归属（另开任务）。

## Rounds

### Round 1

Diff: fork HEAD `ae43dc4`（相对父提交 `5f6624b`）——`src/host/rpc/run.ts`、`src/host/workflowSteps.ts`、
`tests/host/graphDerived.spec.ts`、`tests/host/workflowSteps.spec.ts`；工作区干净（`git status --porcelain` 空）。
Reviewer: specrune-check（times-check-1）
Candidate: red
New: R1-1
Verified: none
Notes:

- 验收 1（恢复实例有真实时间）：真实会话 `session-adeeeea0-b7df-4dda-919f-59fbbb526328` +
  真实旧投影 `12-04-projection-leftovers`（`version` 缺失、steps 无 `at`）端到端：
  `runSpans(view.state, view.summary.createdAt, now)` 跨度 **140 分钟**；每段
  2m / 11m / 127m，首步 1.0 与同刻的 1.4 为 0m（design 内），无 0 秒、无 1970 天文数字。
- 验收 2（步骤集合与投影一致）：12-04 投影 steps 9 个 = `state.nodes` 9 个；真实 `run/list`
  恢复的 19 个实例逐一比对投影 steps 与 `state.nodes`，**0 个不一致**；重算多出的 id 被忽略。
- 验收 3（认不出仍成功、时间回退 now）：空会话用例绿；**R1-1** 是有别的任务事件时的偏差。
- 验收 4（同会话只读一次）：真实 `run/list` 恢复 19 个有投影的任务，`readSession` 调用 **1 次**。
  （真实脚本另跑一次独立复算：19 实例 / 1 次读 / 0 集合不一致。）
- 验收 5（既有测试基线）：HEAD 全量连跑 2 次均 2184 passed / 3 failed；父提交 `5f6624b`
  的 /tmp 副本（无 `.git`，9 个测试被 skip）全量 2172 passed / 3 failed / 9 skipped——失败数同为
  3；父提交上单独跑 `tests/host/watchKit.spec.ts` + `tests/client/listView.spec.ts` 也是同 3 条失败
  （watchKit 1 + listView 2，watchKit 是 timing 型 flaky）→ 既有问题，与本次改动无关（diff 不含这两个测试）。
- 变异验证（在 /tmp 干净副本上独立做，未改原仓库）：
  - 去掉补时间块 → 新跨度测试红（`expected 0 to be greater than 0`）。
  - 用重算的 steps 替换投影 steps → 红 3 条（两条旧恢复测试 + 新跨度测试），
    证明「步骤集合不变」有覆盖，不存在测试缺口。
  - 去掉 `eventsCache` 命中 → 红（`readSession` 2 次，期望 1 次）。
- 潜在问题 7 的四条：`eventsCache` TTL 用 `maxAgeMs` 不会让 ensure 的 3 秒更慢——同一 taskDir
  的 ensure 本来每 3 秒读一次，现在这次读刷新 `eventsCache`，不同 taskDir 反而共享；
  `clearSessionCache()` 清了 `logCache` / `eventsCache` / `traceCache` 三个 Map；
  首步 1.0 零宽在 design / implement 内明确接受；
  恢复现在只在 `stale` 投影上读会话，`RESTORE_INTERVAL_MS = 30_000` 仍生效，真实 19 实例只读 1 次。
- 回归：biome 0、`tsc --noEmit` 0、`pnpm build` 0（副本）、fork `git status --porcelain` 空、
  SpecRune `git status --porcelain core/` 空。

## Fix record — 主会话（R1-1）

**R1-1（major）**：`readTriggeredSteps` 在会话里没有**本任务**的 `create`/`start` 时，`hasTaskCommand` 为假 →
边界回退到整段会话 → 把**别的任务**的 `--step` 时间贴到历史实例上（check 复现：1.1 贴上 T+1m、2.1 贴 T+1m→T+2m）。

**修**：`readTriggeredSteps` 加 `requireScoped?: boolean` 选项——为真时 `hasTaskCommand(main, taskDir)` 为假就返回 `[]`；
`restoreDerived` 传 `{ skipChildren: true, requireScoped: true }`。认不出 → 空的 `triggered` → 用投影的 steps（无时间，
`apply` 回退 `now`），与验收 3 一致。

**测试**：新增「会话里只有别的任务的事件时，不把它的步骤时间贴上来」——会话有 `12-02-other` 的 create/start + 两个 `--step`
（带 time），恢复后 `1.1` 的 `finishedAt` **不等于**那个任务的时间；变异（去掉 `requireScoped` 守卫）→ 红 ✓。

**顺带修正一处测试构造**：原跨度测试的 `taskDir` 是随机临时目录，`matchesTaskRef` 认不出（`basename` 不匹配），
在加了 `requireScoped` 后失效。改为在临时目录里建 `12-01-demo` 子目录当 `taskDir`——语义正确（会话里的 `--slug 12-01-demo` 能匹配）。

全量 2185/3（基线）、biome 0、tsc 0、build 0。fork 提交 `95c25b1`。

### Round 2 — 2026-12-06

Diff: fork `95c25b1`（相对 `ae43dc4` 只改 `src/host/rpc/run.ts`、`src/host/workflowSteps.ts`、
`tests/host/graphDerived.spec.ts`；`git status --porcelain` 空）。
Reviewer: specrune-check（times-check-2，独立子代理）
Candidate: green
New: R2-1
Verified: R1-1
本轮只在 `/tmp/wl-check2`（clone + `95c25b1`，node_modules 符号链接）上做变异与探针，未改原仓库代码 /
规格 / 任务产物；本文件之外的唯一写入是 `review.md`。（核查中在原仓库跑 `pnpm vitest` 触发了 pnpm 的
install 校验、改写了 `pnpm-workspace.yaml`（`allowBuilds: esbuild`），已 `git checkout --` 还原，
最终 `git status --porcelain` 为空。）

Notes:

- **R1-1 独立复现（不依赖主会话测试）**：旧投影 steps `1.1`/`2.1` 无 `at`；会话只有 `12-02-other` 的
  create/start 与 `--step 1.1`(T+1m)、`--step 2.1`(T+2m)，恢复后总跨度 **1 ms**（回退 now），
  `1.1` 的区间是 now 而不是 T+1m。变异（删掉 `if (options.requireScoped === true && !hasTaskCommand(...)) return []`）
  → 同一场景跨度 **1 分钟**、仓库新增用例红（`expected 1800000060000 not to be 1800000060000`）。
- **真实数据端到端（关键，防误伤）**：真实会话 `session-adeeeea0-b7df-4dda-919f-59fbbb526328`
  （13394 事件 / 25 MB，`~/.dsh/sessions/.../session.v4.jsonl.zstd` 解压后构造 `readSession` 快照）、
  真实投影目录 `~/.dsh/workflow-lite/projections`（40 slug）、真实 follow 索引（3 个工作区、340 个任务；
  工作区路径用投影里的 `/Users/Dae/...` 写法，避免大小写差异误判）。
  `run/list` 一次恢复 **40 个实例**、`readSession` **1 次**。
  `12-04-projection-leftovers`：index 的 `taskDir` 是**归档路径** `archive/2026-12/...`、投影 `taskRef`
  是活跃路径 → 恢复跨度 **139.96 分钟**（Round 1 为 140），`state.nodes` 9 = 投影 9；直接
  `readTriggeredSteps(..., taskDir=归档路径, { requireScoped: true })` 返回 **8 步**
  （1.0/1.4/2.2/3.3/3.4/1.3/2.1/1.5）→ **归档 basename 匹配成立，守卫没有挡住真实归档任务**。
  同会话跑过的其它 SpecRune 旧投影实例跨度 57.6 / 116.2 / 163.2 / 32.2 / 38.1 / 16.9 / 16.1 分钟，都有时间。
  真实数据里 6 个其它工作区的旧投影实例 → 0 分（本会话没跑过、认不出 → 回退 now；与改动前一致，
  属 Out of Scope「跨会话任务拿不到事件」）。
- **验收 1**：12-04 跨度 139.96 分钟 > 0、除同刻的 1.0/1.3/1.4（数据里 2 段零宽）外各段有宽度。
- **验收 2**：真实恢复的 40 个实例逐一比对 `state.nodes`（步骤 id 集合）与投影 document 的步骤节点
  （`type !== wfResource/wfInput/wfTrigger`）→ **0 不一致**，`readSession` 仍 1 次。
- **验收 3**：独立场景（本任务无 create/start、只有别的任务）跨度 ~0 且恢复成功；空会话用例在仓库测试里绿。
- **验收 4**：真实 40 实例 / `readSession` 1 次；变异（禁用 `eventsCache` 命中）→ 真实恢复 20 次、
  仓库计数测试红（`expect(readSession).toHaveBeenCalledTimes(1)`）。
- **验收 5**：`/tmp` 副本全量连跑 2 次均 `3 failed | 2176 passed | 9 skipped`，失败正是
  `watchKit` 1 + `listView` 2；父提交 `5f6624b` 的 `/tmp` 副本单独跑这两个文件也是同 3 条 → 既有问题。
  （副本环境 9 个 skip 与 Round 1 的 /tmp 副本同口径；失败集合不变。）
- **变异（独立做，每个都还原后才做下一个）**：去掉 `requireScoped` 守卫 → 红（上述）；去掉补时间块
  （`projection.stale && steps.length > 0` 的整块）→ 本任务 create+step 的恢复跨度 **0 分**（红：
  `expected 0 to be greater than 19`）；去掉 `eventsCache` → 计数红（20 次 ≠ 1）。
- **回归**：`biome check .` 0（1092 files）；`tsc --noEmit` 0；`tsdown` + `scripts/notices.mjs` 0；
  fork `git status --porcelain` 空；SpecRune `git status --porcelain core/` 空。
- **潜在问题 6**：归档 taskDir 与活跃路径的 basename 匹配 → 已验证成立（12-04 直读 8 步、恢复 139.96 分钟）；
  「只有 `--step` 没有 create/start」会被守卫挡住 → 记为 **R2-1 minor**，真实数据无损。

Verdict 由主会话记录；本轮不声明任务完成。


## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-06）。

- R1-1 verified（`requireScoped` 生效；独立复现「别的任务 1 分钟跨度」消失）；
- **真实数据未误伤**：40 份投影恢复 40 个实例、`readSession` 仅 1 次；`12-04` 跨度 **139.96 分钟**（Round 1 为 140）、
  9 个节点与投影一致；归档路径的 basename 匹配成立；
- 验收 5 条通过（40 个实例的 `state.nodes` 与投影步骤逐一比对 0 不一致）；
- 变异 3 处红（requireScoped / 补时间块 / eventsCache）；
- 全量 2185/3（基线，主会话本地两次；check 在 clone 上同样基线）、biome 0、tsc 0、build 0；
- R2-1（只跑 `--step` 没有 create/start 的会话拿不到时间）为已知取舍，deferred。

fork 提交 `95c25b1`；教训写入 `.specrune/spec/plugins/workflow-lite-bridge.md`（会话事件的时间归属）。
