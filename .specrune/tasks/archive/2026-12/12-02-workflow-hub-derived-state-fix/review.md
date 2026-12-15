# Review ledger

> 任务：`12-02-workflow-hub-derived-state-fix`（工作流中心派生实例状态与生命周期修复）
> 核查对象：`/Users/Dae/Downloads/codes/dsh-workflow-lite` 分支 `feat/specrune-derived-graph`，HEAD `fc9b3cf`，工作区未提交（任务 I 的 P0/P1 改动）。

## Findings

### R1-1 · major · src/host/specruneTask.ts:199-210（+ src/host/runs/derived.ts:88-90）
Evidence: `ensureDerived` 只在 `document` 变化时调用 `deps.derived.ensure(...)`，而 owner 会话只在 `ensure` 里写（`existing.session === undefined && input.session !== undefined`）。viewer（`graph/load` / `run/latest`，`owner: false`）先建实例且其 document 与 owner 算出的相同时，owner 的 ensure 被整段跳过 → `DerivedInstance.session` 永远为空。探针（HEAD+本改动，`ensureDerived(owner:false,'session-a')` → `ensureDerived(owner:true,'session-a')`，同一份图）：`sessionOf('演示任务') === undefined`，`list('session-a', false)` 为空；即 `run/list`（客户端 `useRuns` 固定带 session）会漏掉该派生实例，`graph/list` 的 `running` 为 undefined（暂停/继续按钮禁用，见 rpc/graph.ts:72-80），`follow/control` 退回到调用方自己的 session（跨会话 viewer 会停错会话，rpc/follow.ts:51）。`implement.md` 声称的「跨会话 owner」测试不存在。
- R1 open: 待修复：owner 路径应无条件认领会话（或在 `ensure` 之外提供 claim），并补「viewer 先建实例、owner 后到且图不变」的回归测试。
- R2 verified: `ensureDerived` 在 `owner: true` 时无条件 `claimSession`（specruneTask.ts:205-208），`claimSession` 只补空 session（derived.ts:120-125）；测试「viewer 先建实例、owner 后到（图没变）」通过，M1（删调用）→ 该用例 1 failed。

### R1-2 · major · src/client/ui/hub/runs/RunHead.tsx:176,180（+ InfoTab.tsx:89-90）
Evidence: design.md 第 6 行与 implement.md 第 3 步都写明客户端判据统一为 `tracked`（含 `RunHead`/`InfoTab`），实际这两个文件本轮一行未改（`git log 5a819f4..HEAD -- RunHead.tsx InfoTab.tsx` 无输出）。派生实例 `statePath === undefined`，于是：`RunHead` 的 `Where` 走进 `item.statePath === undefined` 分支，运行实例页右栏头部显示「只记来源和时间，不记每一步的状态」且不画步骤进度条（与左栏 `执行中 5/11` 自相矛盾）；`InfoTab` 的「状态文件」行显示 `hub.runUntrackedShort`（「不记进度」）。这正是 P0-1「不再显示不记进度」未覆盖的一处。`RunHead.tsx:49` 的 `tracked` 是「状态可否编辑」的闸门（派生只读，可保留），但 176/180 的判据应改用 `isTracked`。
- R1 open: 待修复：`Where` 与 InfoTab 的「是否记状态」判据改用 `isTracked`（`statePath` 只留路径显示/复制）。
- R2 verified: RunHead.tsx:176,180 已改 `!isTracked(item)`；InfoTab.tsx:89-91 已改 `isTracked(item) ? t('hub.runDerivedState') : t('hub.runUntrackedShort')`（中英文案已加）；RunDetail 的 `steps`/`at` 由 `stepLines`/`keyStep` 算，派生实例有内存 state → 进度条可画。无 UI 端到端测试（见未验证项）。

### R1-3 · major · src/client/app/useHubRun.ts:16-19（tests/client/hubRun.spec.ts）
Evidence: `stampOf` 已加 `total`，但没有任何测试钉住「新增步骤后详情刷新」这一验收 6 的机制：变异验证把 `total` 从签名里去掉后 `tests/client/hubRun.spec.ts` 仍 2 passed（全量亦无其它用例命中）。`implement.md` 第 4 步声称有「新增步骤刷新」测试，实际不存在。
- R1 open: 待修复：补 `createHubRunReader` 的签名测试（同一 id、仅 `total` 变化时必须重新读 `run/load`）。
- R2 verified: `stampOf` 已导出并带 `total`（useHubRun.ts:16-19）；M4（去掉 `total`）→ `hubRun.spec` 1 failed。

### R1-4 · major · src/host/specruneTask.ts:235-243,257-261
Evidence: 本轮新增的两处生命周期逻辑没有任何测试：① 串行队列 `runSerial`（P1-4）——去掉/破坏它没有任何用例变红；② 任务切换/改名清理 `previous !== result.name → derived.remove(previous)`（P1-5）——`specruneTask.spec.ts` 的夹具 `port.index` 永远只返回同一个任务，没有「换任务」用例；现有清理测试只有「任务变 null」（`forget`）。`implement.md` 第 4 步声称有「清理」测试。
- R1 open: 待修复：补串行队列（并发通知下最终 document 是最新一次）与任务切换清理（旧图实例被移除、新图在）的测试。
- R2 verified: 任务切换清理用例通过，M9（删 `previous !== result.name → remove`）→ 该用例 1 failed；`make` 的 `index` 已可变（`setFollowTask`）。串行队列仍无专门的并发顺序测试，按 dispatch 记录（见 R2-1）。

### R1-5 · major · src/host/runs/derived.ts:64-113
Evidence: design.md 第五节明确要求「`DerivedRuns.ensure` 在 document 节点集变化时更新 `state.updatedAt`」，prd.md 需求 7 也要求「document 增长时更新 `updatedAt`/revision」。`ensure` 只换 `document`、补/删 state 节点，未碰 `state.updatedAt`。探针（`ensureDerived`：第一轮 `--step 1.1`，第二轮子代理写 review.md 使图从 `[1.1]` 长到 `[1.1,2.2]`）：`updatedAt` 前后完全相同（`2026-12-03T03:48:02.335+08:00`），列表「最近更新」/排序不会动。
- R1 open: 待修复：`ensure` 在节点集变化时更新 `state.updatedAt`（或在 `ensureDerived` 里显式 bump）。
- R2 verified: `ensure` 在节点键集合变化时 `existing.state.updatedAt = isoNow()`（derived.ts:86-92）；M3（删更新）→ `graphDerived.spec`「图增长时更新 updatedAt」1 failed。

### R1-6 · major · src/host/stepSignals.ts:499,531（latestEvidence 见 src/host/specruneTask.ts:88-98）
Evidence: `TriggeredStep.at` 的契约要求事件时间，但文件写入证据的两处 `add(...)` 没传时间（`:499` tool/result 路径兜底、`:531` write/edit/bash 重定向）。`latestEvidence` 只认带 `at` 的条目，于是「子代理写 review.md 完成 2.2」这条最直接的完成证据不参与新旧判定。探针（主会话最后 `--step 2.1` 于 2000ms、子会话 3000ms 写 review.md、无派发记录）：`readTriggeredSteps` 返回 `2.2` 无 `at`；`ensureDerived` 后 `2.1` 仍 `running`、`2.2` `pending`——prd 验收「2.2 审查完成显示完成」在该证据形态下不成立。实际流程里 `specrune_check` 派发记录（带 `at`）通常兜底，但 `pushStep` 先到先得：子会话文件写入先入表时，连子会话显式 `--step` 的 `at` 也会被吞掉。另：若把主会话文件写入也带上 `at`，会引入「实现期写 prd.md（1.1）反而把 2.1 判成 done」的误判，建议只给子代理（`via === 'subagent'`）的文件证据补 `at`。
- R1 open: 待修复：为子代理文件写入证据补事件时间，并补「子代理只写 review.md 完成 2.2」的回归测试。
- R2 verified: 两处文件写入证据（`tool/result.meta.path` 与 `tool/call` 的 write/edit/bash 重定向）只在 `via === 'subagent'` 时补 `at`（stepSignals.ts:496-505,533-542）；回归测试「主会话 --step 2.1 之后子代理写 review.md（无派发）」通过，M2（删 `tool/call` 分支的 `at`）→ 该用例 1 failed。`tool/result` 分支由代码核对（同一判据）。

### R1-7 · minor · src/host/runs/derived.ts:176-191（NODE_EVENT 见 src/host/runs/runProgress.ts:87-96）
Evidence: `apply` 对每次状态变化先 push 一条 `event: 'start'`，再 push `NODE_EVENT[status]`；`running` 的 `NODE_EVENT` 也是 `'start'`，于是 pending→running 写了两条同刻 `start`。探针输出 `2.1` 的流水为 `[{"event":"start","round":1},{"event":"start","round":1}]`。时间线（TimelineTab 逐条渲染）会出现两行「开始」，`runSpans` 也会多出一段零宽的 stopped 段。
- R1 open: 待修复：running 时只保留一条 start（或对 `NODE_EVENT[status] === 'start'` 去重）。
- R2 verified: `apply` 的 running 只写一条 start（derived.ts:186-193）；P0-2 用例断言 2.1 流水 `['start']`，M5（恢复两条）→ 该用例 1 failed。

### R1-8 · minor · tests/host/graphDerived.spec.ts:1257-1259
Evidence: 验收 2 要求「甘特条非零长度」，测试只断言 `spans.steps.get('1.1')?.length > 0`（段数组非空），不检查时长。探针复现同一场景（ensure 后立刻 apply）得到 `{"from":1796240542594,"to":1796240542594}`——`startedAt === finishedAt`，段时长为 0（CSS `min-width: 4px` 让条仍可见；design 允许「无历史时用 apply 时刻」）。测试无法区分「零长度」与「非零长度」。
- R1 open: 建议补一条 running →（等待）→ done 的用例断言 `to > from`。
- R2 verified: P0-2 用例在 ensure/apply 之间加 5ms 并断言 `span.to !== span.from`；M7（删 done/failed 的 `startedAt` 兜底）→ 该用例 1 failed，证明断言能区分零长度。

### R1-9 · minor · src/host/specruneTask.ts:199-213（+ src/host/runs/derived.ts:73-91）
Evidence: viewer 的 `ensureDerived` 会按**调用方会话**重算 document 并覆盖共享实例：探针（owner 会话已有 `[1.0,2.1]` 两步，另一个无事件会话打开图）后实例变成 `[2.1]`，`1.0` 的 state 被删、`total` 从 2 变 1，直到 owner 下一轮通知才恢复（且 `2.1` 会从 done 翻回 running）。另外串行队列只包住 `registerSpecruneFollow` 的 ensure，`graph/load`/`run/latest` 直接调用 `ensureDerived`，绕开队列（design 的「每 workflow 一条队列」未覆盖 RPC 路径）。属瞬态、自愈，故记 minor。
- R1 open: 待确认是否接受该行为；若不接受，viewer 重算应以「合并/不缩小」为准。
- R2 deferred: 行为仍在（`graph/load`/`run/latest` 的 viewer 路径按调用方触发集合重算并覆盖共享实例；`graph/load` 无 session 时还会缩成 phase 第一步，无 session 调用点仅 `useVersions`/`diskPatch`，派生图不常用）。瞬态、owner 下一轮 ensure 收敛；minor，按 dispatch 接受 defer。

### R1-10 · minor · deferred · implement.md:39-43
Evidence: P2 配套三项（`graph/versionSave`/`graph/rename`/`run/bind`/`run/delete` 派生守卫与 UI 隐藏、`run/history` 派生分支、phase 占位不标 done）均未做，`implement.md` 第 5 步明确标「未做」。逐条核对 prd 的 7 条验收：仅影响配套（版本/标签/改名/绑定/历史/InfoTab 文案；其中 InfoTab 文案已并入 R1-2），不改变 7 条验收结论；`run/history` 对派生实例报错会被客户端 `.catch` 吞掉（useRunFile.ts:146-161），不崩。按 dispatch 指令记为 deferred，待后续任务。
- R1 deferred: implement.md 第 5 步三项留待 P2 任务；`run/bind`（移到本会话）对派生实例仍会报错。
- R2 deferred: P2 三项仍未做（implement.md 第 5 步未勾），与 R1 结论一致。

### R2-1 · minor · src/host/specruneTask.ts:250-262（`runSerial` 按 `taskDir` 分键 + `previous` 清理）
Evidence: 临时探针（`/tmp/wl-diff/tests/host/tmp-race.spec.ts`，未留仓库）：会话先跟任务 A，A 的 ensure 在 `readSession` 延迟 120ms 期间切到任务 B（B 的 ensure 立即完成：`previous=A` → `remove(A)` → `followedBySession=B`）；A 的 ensure 随后完成，用切换前读到的 `found` 重建 A 实例、`remove(B)`、把映射写回 A。探针输出 `old alive=true | new alive=false | sessionOf(old)=session-a`。即 P1-5 的「任务切换清理」在旧 ensure 在途时会反向覆盖（旧实例复活、新实例被删）；瞬态（B 下一轮通知会再清 A、重建 B），但若 B 只推一次，运行实例列表会短暂显示 A。`runSerial` 只按 `taskDir` 串行，覆盖不到「同一会话跨任务」的并发。
- R2 deferred: 按 dispatch「串行队列并发顺序无专门测试（记录）」记 minor；建议 `runSerial` 按会话分键，或 ensure 完成时校验 `followedBySession.get(sessionId) === result.name` 再写/清，并补一条「旧 ensure 在途 + 切换」的用例。不影响 7 条验收的静态结论。

## Rounds

### Round 1 — 2026-12-03
Diff: `dsh-workflow-lite` 工作区 vs HEAD（`fc9b3cf`）：26 files, +475/−184（`git status --porcelain` 26 项，全部为任务 I 改动；`git diff --check` 无输出）。
Reviewer: specrune-check（hub-fix-check-1）
Candidate: red
New: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7, R1-8, R1-9, R1-10
Verified: none（首轮，无旧 finding）
Verdict: 待主会话确认

#### 核查范围与依据
- 完整读：`prd.md`、`design.md`、`implement.md`、`check.jsonl`（`.specrune/spec/guides/quality-guidelines.md`）、`implement.jsonl`（`.specrune/spec/plugins/workflow-lite-bridge.md`）；另读 `.specrune/spec/guides/index.md` 对应约定与归档任务 F/G/H 的验收口径（`archive/2026-12/12-02-*`）。
- 改动全量：`derived.ts` / `runState.ts` / `runCore.ts` / `runProgress.ts` / `workflowSteps.ts` / `stepSignals.ts` / `specruneTask.ts` / `rpc/graph.ts` / `rpc/run.ts` / `wire/graph.ts` / 客户端 10 文件 / 5 个测试文件；逐行核对，并用临时 worktree（HEAD + 同一 diff，sha256 与主工作区 diff 完全一致）做探针与变异。
- 未改任何被核查文件：主工作区 `git diff` 前后 sha256 一致（`e3af8bb982abffbc1a357e6538713661ec4122c86642c36ef53a988730e87adc`），本轮唯一写入是本 ledger。

#### 命令结果
| 命令 | 结果 |
|---|---|
| `pnpm test`（全量，主工作区） | 2 files / 3 tests 失败，**2116 passed**：watchKit 1 + listView 2，与 implement.md 基线一致 |
| 基线核对（HEAD 临时 worktree，仅跑两个失败文件） | 同样 3 条失败 → 与本次改动无关 |
| `biome check src/ tests/` | 1086 files，0 问题 |
| `tsc --noEmit` | exit 0 |
| `pnpm build`（tsdown + notices） | exit 0（仅 `use client` 既有告警） |
| SpecRune `git status --porcelain core/` | 空 |
| A-E 提交链 `git rev-list --count 5a819f4..HEAD` | 7（6 个 A-E + `fc9b3cf` H），`d42e181/1878d0c/40bce73/2de2ac5/ba8e715/be3c3d5` 完整；`git diff --check 5a819f4..HEAD` 无输出 |

#### 变异验证（临时 worktree，恢复后逐文件 sha256 一致）
| # | 变异 | 预期 | 实测 |
|---|---|---|---|
| M1 | `specruneTask.ts` 去掉「最新证据」判定（`|| stale`） | P0-3 相关红 | `specruneTask.spec.ts` 4 failed（含「主会话 --step 2.1 后子代理完成 2.2」） |
| M2 | `derived.ts` 回退状态形状（去 `statusFields` + 合成流水） | P0-2 红 | `graphDerived.spec.ts` 1 failed（P0-2 用例） |
| M3 | `derived.ts` `view()` 去掉 `tracked: true` | P0-1 红 | `graphDerived.spec.ts` 1 failed（同 P0-2 用例） |
| M4 | `graph.ts` `graph/list` 忽略 `session` | P1-6 红 | `graphDerived.spec.ts` 1 failed（「带 session…4 步」） |
| M5 | `useHubRun.ts` `stampOf` 去掉 `total` | 应有测试红 | **无测试红**（hubRun 2 passed）→ R1-3 证据 |
- 恢复后 4 个文件 sha256 与变异前一致；整份 worktree diff sha256 与原始 patch 一致。

#### 验收逐条（prd.md Acceptance Criteria）
1. **运行实例页**：2.2 done / 2.1 不再 running —— `specruneTask.spec.ts` P0-3 用例通过（含子会话证据）；runBucket 对 `tracked:true` 落 running/done —— `hubRuns.spec.ts` 通过。**但**右栏头部仍显示「不记进度」（R1-2），owner 会话可能缺失（R1-1）。
2. **画布**：已走边/甘特/时间轴/游标 —— P0-2 用例覆盖 `takenEdges`、`runSpans`、`runCursor`、`log=['start','done']`，通过；甘特时长断言偏弱（R1-8）。
3. **工作流页步数**：`graph/list { session }` 无实例时 4 步 —— 新用例通过（M4 可证）。
4. **跨会话不抢占 / 暂停继续**：`graph/load`/`run/latest` 不写 owner session（代码核对）；但「owner 认领」缺口导致 viewer 先建实例时列表/按钮异常（R1-1），且无测试。
5. **切换/改名清理 + 派生可删**：`run/delete` 派生删除有新测试且通过；切换清理有代码无测试（R1-4）。
6. **新增步骤后刷新**：`stampOf` 含 `total`（代码），无测试（R1-3）；`updatedAt` 增长未实现（R1-5）。
7. **全量测试**：2116 passed + 3 条基线失败（同 HEAD），biome/tsc/build 全绿。

#### 未验证项
- 未跑真实 DSH 会话/浏览器端到端（画布、运行实例页实际渲染）；R1-2 的文案结论由代码路径（RunDetail→RunHead/InfoTab）判定。
- 基线 3 条失败的具体根因未深究（HEAD 同样失败，判定与本改动无关）。
- `git status` 里 SpecRune 仓库的 `implement.md`/`task.json` 修改属实施代理产物，未作核查对象（只读核对勾选项与声称的测试）。

#### 其它
- Promote: none（本轮的契约（tracked/ensureDerived/证据时间）是 fork 实现细节，不改变 `.specrune/spec/plugins/workflow-lite-bridge.md` 的既有断言；无规范漂移）。
- P2 三项按 dispatch 记为 deferred（R1-10），不影响 7 条验收。

## Fix record — 第 1 轮核查

> 纪律：未改 prd 验收条目；未 commit/push。

### R1-1（major）· owner 会话不写入

- **修**：`DerivedRuns.claimSession(workflow, session)`（已有 owner 不动）；`ensureDerived` 在 `owner: true`
  时**无条件**调用它——document 没变（viewer 先建）也认领。
- **测试**：`graphDerived.spec`「viewer 先建实例、owner 后到（图没变）：owner 会话仍会写上」。
- **变异**：删 `claimSession` 调用 → 1 条红（killed）。

### R1-2（major）· RunHead/InfoTab 判据未改 tracked

- **修**：`RunHead.tsx` 的「不记进度」判据改 `!isTracked(item)`；`InfoTab.tsx` 的状态文件行区分
  「不记状态」与「派生实例（内存，无状态文件）」（新增 `hub.runDerivedState` 中英文案）。

### R1-6（major）· 文件写入证据没传 at

- **修**：`collectStepSignals` 的 `tool/call` 与 `tool/result.meta.path` 两处文件信号，只在
  `via === 'subagent'` 时补 `at`（主会话写 prd.md 不压过 `--step`）。
- **测试**：`specruneTask.spec`「主会话 --step 2.1 之后子代理写 review.md（无派发）：2.2 done、2.1 done」。
- **变异**：删 `tool/call` 分支的 `at` → 1 条红（killed）。

### R1-5（major）· 图增长不更新 updatedAt

- **修**：`DerivedRuns.ensure` 的 existing 分支在节点集变化时更新 `state.updatedAt`。
- **测试**：`graphDerived.spec`「图增长时更新 updatedAt」。
- **变异**：删更新 → 1 条红（killed）。

### R1-3（major）· stampOf total 无测试

- **修**：导出 `stampOf`；`hubRun.spec` 加「total 变化 → stamp 变化」。
- **变异**：stampOf 去掉 total → 1 条红（killed）。

### R1-4（major）· 串行队列/任务切换清理无测试

- **修**：`make` 的 `index` 可变（`setFollowTask`）；加「任务切换：清理这个会话之前跟的旧实例」。
- **说明**：串行队列本身（同一 taskDir 两次通知顺序）没有专门的并发测试——清理路径已测。

### R1-7（minor）· pending→running 写两条同刻 start

- **修**：`DerivedRuns.apply` 的 running 只写一条 `start`；其他状态仍 start + 结果。
- **测试**：P0-2 的状态形状用例加「2.1 的流水只有一条 start」。
- **变异**：running 改回写两条 → 1 条红（killed）。

### R1-8（minor）· 甘特断言只查非空

- **修**：断言改为 `span.to !== span.from`（done 段非零时长）；测试里 ensure 与 apply 之间加 5ms。

### R1-9（minor，defer）

- viewer 打开派生图时按自己的触发集合重算 document，可能把共享实例「缩小」；本轮记录 defer
  （同一任务一般只有一个 owner 会话在推进，viewer 重算与 owner 下一轮 ensure 会收敛）。

### R1-10（deferred）

- P2 三项（版本/标签/改名/UI 隐藏、`run/history` 派生分支、phase 占位 `hasEvidence`）保持 defer。

### 验证（第 1 轮核查修复后）

- `pnpm --config.verify-deps-before-run=false test`：`Tests 3 failed | 2121 passed (2124)`；失败恰为
  基线 `watchKit` 1 + `listView` 2。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1086 files. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- 变异 5 处全部 killed（R1-6 需删 `tool/call` 分支那处才红，`tool/result` 分支不是该用例的路径）。

## Rounds

### Round 2 — 2026-12-03

Diff: `dsh-workflow-lite` 工作区 vs HEAD（`fc9b3cf`）：30 files, +636/−196（`git diff --check` 无输出；diff sha256 `b7cb312f…`）。
Reviewer: specrune-check（hub-fix-check-2）
Candidate: green
New: R2-1
Verified: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7, R1-8
Deferred: R1-9, R1-10, R2-1
Verdict: 待主会话确认

#### 核查范围与依据
- 完整读：`prd.md`、`design.md`、`implement.md`、`review.md`（Round 1 + fix record）、`check.jsonl`、`implement.jsonl`；`.specrune/spec/plugins/workflow-lite-bridge.md`（130 行，派生图消费者断言）与 `.specrune/spec/guides/quality-guidelines.md`（新函数单测）。
- 改动全量 30 文件逐行核对（host：derived/runState/runCore/runProgress/workflowSteps/stepSignals/specruneTask/rpc graph+run/wire graph；client 14 文件；测试 6 文件）。
- 两个临时 worktree：`/tmp/wl-head`（HEAD `fc9b3cf`，基线）与 `/tmp/wl-diff`（HEAD + 同一 patch，diff sha256 与主工作区一致 `b7cb312f…`）；变异与探针都在 `/tmp/wl-diff`。主工作区未改（核查前后 diff sha256 一致，`git status --porcelain` 仍 30 项）。

#### 命令结果
| 命令 | 结果 |
|---|---|
| `pnpm test`（全量，主工作区） | 4 failed / 2120 passed（2124）：watchKit 1 + listView 2（基线）+ triggerSources 1（flaky，单跑 41 passed） |
| 基线核对（HEAD worktree，watchKit + listView） | 同样 3 failed → 与本次改动无关 |
| `biome check src/ tests/` | 1086 files，0 问题（exit 0） |
| `tsc --noEmit` | exit 0 |
| `pnpm build` | exit 0（535ms，仅 `use client` 既有告警） |
| SpecRune `git status --porcelain core/` | 空 |
| A-E 提交链（fork `5a819f4..HEAD`） | 7 个提交（6 个 A-E + `fc9b3cf` H），`d42e181/1878d0c/40bce73/2de2ac5/ba8e715/be3c3d5` 完整；`git diff --check` 无输出 |

#### 变异验证（/tmp/wl-diff，恢复后 diff sha256 与主工作区一致）
| # | 变异 | 预期 | 实测 |
|---|---|---|---|
| M1 | specruneTask.ts 删 `claimSession` 调用 | R1-1 红 | graphDerived 1 failed（R1-1 用例） |
| M2 | stepSignals.ts `tool/call` 文件证据去掉 subagent `at` | R1-6 红 | specruneTask 1 failed（R1-6 用例） |
| M3 | derived.ts 删图增长的 `updatedAt` 更新 | R1-5 红 | graphDerived 1 failed（R1-5 用例） |
| M4 | useHubRun.ts `stampOf` 去掉 `total` | R1-3 红 | hubRun 1 failed（R1-3 用例） |
| M5 | derived.ts running 恢复写两条 start | R1-7 红 | graphDerived 1 failed（P0-2 用例） |
| M6 | rpc/run.ts `run/delete` 派生恢复 blocked | P1-5 红 | graphDerived 1 failed（可删用例） |
| M7 | derived.ts 删 done/failed `startedAt` 兜底 | R1-8 红 | graphDerived 1 failed（甘特 `to !== from`） |
| M8 | rpc/graph.ts `graph/list` 忽略 session | P1-6 红 | graphDerived 2 failed（P1-6 + G 现场生成） |
| M9 | specruneTask.ts 删任务切换清理 | R1-4 红 | specruneTask 1 failed（任务切换用例） |

#### 逐条复核（R1 findings）
- R1-1 verified（M1；`claimSession` 只补空 session，owner 路径无条件调用）。
- R1-2 verified（代码：RunHead 判据 `!isTracked`；InfoTab 文案区分派生/不记状态；RunDetail 的 steps/at 对派生实例可用）。无浏览器端到端。
- R1-3 verified（M4）。
- R1-4 verified（M9；串行队列仍无专门并发测试 → R2-1 记录）。
- R1-5 verified（M3）。
- R1-6 verified（M2；`tool/result` 分支代码核对）。
- R1-7 verified（M5）。
- R1-8 verified（M7）。
- R1-9 deferred（minor，瞬态自愈；见 finding 段）。
- R1-10 deferred（P2 三项未做，与 R1 一致）。
- R2-1 deferred（minor，按 dispatch 记录；见 finding 段）。

#### 验收逐条（prd.md Acceptance Criteria）
1. **运行实例页**：2.2/2.1 done —— P0-3 两个用例通过；`runBucket` tracked 用例通过；RunHead/InfoTab 判据已改（R1-2）。**通过**。
2. **画布**：已走边/甘特非零/时间轴/游标 —— P0-2 用例覆盖并通过；甘特断言经 M7 证明能区分零长度。**通过**。
3. **工作流页步数**：`graph/list { session }` 4 步 —— 新用例通过（M8 可证）。**通过**。
4. **跨会话 / 暂停继续**：`graph/load`/`run/latest` 不写 owner（代码）；owner 认领（R1-1 用例）；`sessionRunning` 用 `sessionOf`。**通过**（无真实跨会话端到端）。
5. **切换/改名清理 + 派生可删**：任务切换用例（M9）+ `run/delete` 用例（M6）。**通过**；并发在途的清理缺口见 R2-1（minor，deferred）。
6. **新增步骤刷新**：`stampOf` total（M4）+ `updatedAt` 增长（M3）。**通过**。
7. **全量测试**：2120 passed + 3 条基线失败（+1 flaky），biome/tsc/build 全绿。**通过**。

#### 未验证项
- 未跑真实 DSH 会话/浏览器端到端（画布、运行实例页实际渲染、InfoTab 文案）；R1-2 由代码路径判定。
- 基线 3 条失败的具体根因未深究（HEAD 同样失败）；triggerSources 单跑通过，判为并行负载下的既有 flaky。
- R2-1 的探针是临时文件（`/tmp/wl-diff/tests/host/tmp-race.spec.ts`），未留仓库。

#### 其它
- Promote: none（tracked/ensureDerived/证据时间是 fork 实现细节，未改变 `.specrune/spec/plugins/workflow-lite-bridge.md` 的既有断言）。
- 本轮唯一写入是本 ledger；未改代码/spec/任务产物。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-03）。R1-1~R1-8 verified；R1-9（viewer 重算）/R1-10（P2 三项）/R2-1（串行队列瞬态）deferred；验收 7 条通过。真机验证（重启 DeepSeek Harness.app）进行中。

## 真机验证（数据层）— 2026-12-03

DSH NEXT 重启加载新 lib 后，用真实会话（任务 H 归档后）+ 临时脚本跑 `readTriggeredSteps → shownSteps → deriveDocument → DerivedRuns.ensure → followPatch(inferred) → apply → view`：

```
TRACKED: true
STATE 2.2: {"status":"done","round":1,"startedAt":"...","finishedAt":"..."}
STATE 2.1: {"status":"done","round":1,"startedAt":"...","finishedAt":"..."}
```

- **P0-1**：`tracked: true`（不再「不记进度」）。
- **P0-2**：done 节点带 `round`/`startedAt`/`finishedAt`。
- **P0-3**：2.1/2.2 均 done（不再 2.1 执行中、2.2 还没开始）。

UI 层（运行实例页/画布/时间轴）截图因 DSH NEXT 窗口坐标点击问题未完成，用户回来可直接查看；单测已覆盖 RunHead/InfoTab 判据、画布已走边、甘特非零、时间轴。
