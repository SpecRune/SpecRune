# Review ledger

## Findings

### R1-1 · blocker · src/host/deriveGraph.ts:160-177, src/host/specruneTask.ts:170-172
Evidence: 验收 1 后半句「子代理结束后标记消失」不成立。
- `shownSteps` 的 `pick` 把派发记录（`signal: true`、`via: 'subagent'`）的来源写进 `ShownStep.via`（`deriveGraph.ts:160-168`）；`specruneTask.ensure` 在 `subagentActive` 为 false 时走 `const steps = active ? markSubagentStep(base, current) : base`（`specruneTask.ts:172`），`base` 里的当前步骤仍带 `via`。
- 脚本复现（`/tmp/check-findings.mts`，Node 直接 import 源码）：workflow 为 1.0/1.1/1.2/1.4/2.1/2.2，triggered = 1.0(main, signal) + 1.4(main, signal) + 2.1(subagent, signal)，phase=execute → `shownSteps` 输出 `[["1.0",null],["1.1",null],["1.2",null],["1.4",null],["2.1","subagent"]]`；即使 `subagentActive=false`，`current=2.1` 仍带 `via: 'subagent'`（输出 `F1 inactive current via: subagent`）。
- 现有测试 `tests/host/specruneTask.spec.ts` 的「子代理不活跃（窗口外）：当前步骤不标」没有派发记录，未覆盖这条路径。
- 另外 `subagentActive` 的 10 分钟窗口（`workflowSteps.ts:388-421`）使子代理结束后窗口内仍算活跃；PRD Open Questions 承认窗口是近似，但验收 1 的「结束后标记消失」在窗口内不满足。
- R1 open: 需要区分「当前活跃标记」与「派发记录的历史来源标记」（或让 `markSubagentStep`/`shownSteps` 对当前步骤只按活跃状态标记），并补「活跃 → 结束」的 ensure 测试；本轮只写 ledger，不改代码。
- R2 verified: `deriveGraph.stepNode` 只在 `active === true` 时加「[子代理] 」前缀（`deriveGraph.ts:277`），`via` 只写 `data.via`；`tests/host/deriveGraph.spec.ts` 的「来源（via）只写 data.via…」与 `specruneTask.spec.ts` 的「派发 check…来源不加视觉标记」钉住。变异 1（`description: subagent ? …`）→ 两个文件各 1 条红（`/tmp/r2-check/mut1b.log`）。窗口已收紧到 2 分钟（`workflowSteps.ts:386`），但「结束后 2 分钟内仍算活跃」仍是 PRD Open Questions 记录的近似；窗口值本身没有测试钉住（见 R2-2）。

### R1-2 · blocker · src/host/specruneTask.ts:170-172, src/host/deriveGraph.ts:144-147
Evidence: 验收 3「主会话自己执行的步骤不误标子代理」不成立。
- `current` 取主会话最后一条 `--step`（`specruneTask.ts:170`），`markSubagentStep` 无条件把该步骤标成 `via: 'subagent'`（`deriveGraph.ts:144-147`），不判断这一步是主会话自己跑的、还是子代理在跑。
- 脚本复现（`/tmp/check-findings.mts`）：triggered = 1.0(main, signal) + 1.1(main) + 1.2(subagent, signal)，`subagentActive=true` → `markSubagentStep(base, '1.1')` 后 1.1 的 `via` 为 `subagent`（输出 `F3 1.1 via after active: subagent`）；1.1 是主会话自己执行的步骤。
- 真实工作流可复现：主会话跑 `--step 1.1` 需求探索，随后派 `specrune_research` 子代理做 1.2；子代理活跃期间当前步骤仍是 1.1，1.1 被标「[子代理]」。
- 现有测试只覆盖「没有子代理时主会话不误标」（`make()` 无 activity），没有「子代理活跃 + 当前步骤是主会话自己跑的」用例。
- R1 open: 需要让当前步骤标记只落在子代理对应的步骤（派发记录 / 子代理最近活动），或至少不覆盖主会话自己 `--step` 的步骤；补对应测试。
- R2 verified: 当前步骤来源按「主会话 `--step`（在图里）> 最近派发记录 > phase 推断」取（`specruneTask.ts:178-185`），只有 `active && own === null` 才 `markActiveStep`（`specruneTask.ts:188`）。`specruneTask.spec.ts` 的「子代理活跃但当前步骤是主会话 --step：不误标（R1-2）」同时断言 1.1 无 via/前缀、状态 1.1 running。变异 2（`active && own === null` → `active`）→ 该用例 1 条红（`/tmp/r2-check/mut2.log`）。

### R1-3 · major · src/host/workflowSteps.ts:388-421
Evidence: `subagentActive` 不按 `task create` 边界过滤，上一个任务的子代理在窗口内活动会让新任务误标。
- 实现只用 `const floor = Date.now() - windowMs`（`workflowSteps.ts:402`）和 `traceSession` 的全部 descendants（403-421），没有 `since` / 主会话 `task create` 时间过滤；`traceSession` 返回的是该会话**有史以来**的全部 descendants（与 `childSessionIds` 的注释一致，`workflowSteps.ts:451-452`）。
- 脚本复现（`/tmp/check-findings.mts`）：子会话 `createdAt` 为 20 分钟前（上一个任务派的），但最近一条 `tool/call` 在 1 秒前 → `subagentActive` 返回 true（输出 `F2 active for old child: true`）。新任务的当前步骤会被误标。
- 验收 3 的另一面；测试没有覆盖「子代理活动早于本任务 `task create`」。
- R1 open: `subagentActive` 需要拿到主会话任务边界时间（`task create` 的 `time`）并过滤子会话事件；补边界测试。
- R2 verified: `subagentActive` 先读主会话取 `taskBoundary` 的 `time` 作 `since`（`workflowSteps.ts:408-410`），子会话事件 `time < since` 跳过（`workflowSteps.ts:434`）。`workflowSteps.spec.ts` 的「子代理活动早于本任务 task create：不算活跃（R1-3）」覆盖「窗口内但早于边界」与「边界后活动」两面。变异 3（删 `if (since !== null && time < since) continue`）→ 该用例 1 条红（`/tmp/r2-check/mut3.log`）。

### R1-4 · major · src/client/ui/hub/runs/HubRuns.tsx:166-176
Evidence: 验收 2 的关键修复「运行实例页每 5 秒刷新」没有测试。
- 新增 `window.setInterval(... RUN_POLL_MS)`（`HubRuns.tsx:171-174`），但没有任何测试渲染 `HubRuns` 或推进定时器。
- 变异验证：删除整段 `setInterval` / `clearInterval` 后 `pnpm --config.verify-deps-before-run=false exec vitest run tests/client` 只红基线 2 条（`tests/client/listView.spec.ts`，`/tmp/mut9.log`：`Test Files 1 failed | 82 passed (83)`、`Tests 2 failed | 705 passed (707)`），没有 HubRuns 用例。
- 这意味着删掉轮询后验收 2 的「页面打开后状态继续推进」会静默回退，测试发现不了。
- R1 open: 补 `HubRuns` 的定时刷新测试（fake timers 或抽纯函数），或至少钉住 `setInterval` 的接线。
- R2 verified: 抽出的 `pollRuns`（`src/client/ui/hub/runs/pollRuns.ts`）有 3 条 fake-timer 测试（按间隔调、不可见跳过并恢复、默认 `RUN_POLL_MS` 5 秒）；变异 7（去掉 `setInterval`）→ `tests/client/pollRuns.spec.ts` 3 条红（`/tmp/r2-check/mut7.log`）。残留限制：`HubRuns.tsx:170-173` 的 effect 接线本身仍无测试（node 环境无 DOM，SSR 不执行 `useEffect`），删掉 `return pollRuns(...)` 不会红；项目惯例是抽纯函数测，接线是一行、结构简单。作为未验证项记录，不阻塞。

### R1-5 · major · src/host/specruneTask.ts:139, src/host/specruneTask.ts:181
Evidence: 第 0 步根因修复「`tracked` 签名与实例生命周期对齐」没有测试。
- `signature = JSON.stringify({ workflow: follow.name, patch })`（`specruneTask.ts:139`）与 `if (currentDocument === undefined) tracked.delete(follow.name)`（`specruneTask.ts:181`）是本次修复。
- 变异验证：把签名改回 `JSON.stringify(patch)` 并删掉 `tracked.delete` 后，`pnpm --config.verify-deps-before-run=false exec vitest run tests/host/specruneTask.spec.ts` **26 条全绿**（`/tmp/mut10.log`）。
- 没有测试模拟「实例被回收 / 重建后首次写入」的路径，修复无法被回归测试保护。
- R1 open: 补「实例删除后重新 ensure，旧签名不挡首次 apply」的用例；同时核对 `tracked.delete` 的路径是否可达（见 R1-10）。
- R2 verified: `specruneTask.spec.ts` 的「实例被回收后重建：旧签名不挡新实例的首次写入（R1-5）」先 `derived.remove()` 再通知，断言新实例 1.1 仍 running。变异 4（删 `if (currentDocument === undefined) tracked.delete(follow.name)`）→ 该用例 1 条红（`/tmp/r2-check/mut4.log`）。`tracked.delete` 路径可达：`ensure` 的 `currentDocument === undefined` 与 `forget`（任务消失）两处。

### R1-6 · minor · src/host/workflowSteps.ts:103-106
Evidence: `runsCommand` 的 `stripHeredocs` / `unquoted` / 切段逻辑没有测试钉住，且对当前正则冗余。
- 变异验证：把 `runsCommand` 改成 `return pattern.test(text)`（去掉全部清洗与切段）后，`tests/host/workflowSteps.spec.ts` **45 条全绿**（`/tmp/mut3.log`）。
- 真正保护段首的是 `STEP_COMMAND` 的 `^` 与 `stepFromText` 的切段：变异 `stepFromText`（去掉 `stripHeredocs`/切段）后 2 条红（`/tmp/mut4.log`）。
- `COMMAND_SIGNALS` 的正则都带 `^`，所以 `runsCommand` 的清洗在现有命令形态下不改变结果；注释声称的「剥 heredoc / 引号」职责实际由 `stepFromText` 承担。
- R1 open: 简化 `runsCommand`（复用 `stepFromText` 的切段结果）或补直接单测；不影响当前验收行为。
- R2 verified: `runsCommand` 已导出并有 3 条直接单测（段首 / `&&` / 换行 / `;`、heredoc、引号内 `&&`）。变异 5（`return pattern.test(text)`）→ 段首 / `&&` / 换行用例 1 条红（`/tmp/r2-check/mut5.log`）；heredoc / 引号用例仍绿说明 `^` 本身也挡了一部分，但切段行为已被「`cd repo && …`」用例钉住。

### R1-7 · minor · src/host/deriveGraph.ts:169-176
Evidence: `shownSteps` 的 `explicit` 判定与注释不一致。
- `explicit` 只看触发集合里是否存在非 `signal` 项（`deriveGraph.ts:169`），随后 `if (explicit && shown.length > 0) return shown`（172）；`shown` 可能只包含命令信号步骤，而显式 `--step` 本身不在 `workflow.md` 的步骤表里。
- 脚本复现（`/tmp/check-r7.mts`）：workflow = 1.0/1.1/2.1，triggered = 1.0(main, signal) + 9.9(main)，phase=execute → `shownSteps` 返回 `['1.0']`，没有按 phase 补全到 2.1；注释说「显式的 `--step` 有落在步骤表里的：只画触发过的」，但 9.9 没有落在表里。
- 现有测试「触发集合里全是步骤表外的编号」只覆盖 fired 全部不在表（`fired('9.9')`），没有覆盖「显式不在表 + 命令信号在表」的混合。
- R1 open: `explicit` 改为「显式 `--step` 有落在步骤表里的」再走只画分支；补混合用例。
- R2 verified: `explicitShown` 现在同时要求 `signal !== true` 且 `steps` 里有该 id（`deriveGraph.ts:176-178`）。`deriveGraph.spec.ts` 的「显式 --step 不在步骤表里、只有命令信号在表：退回按阶段补全（R1-7）」断言 `['1.0','1.1','2.1']`。变异 6（改回 `triggered.some((entry) => entry.signal !== true)`）→ 该用例 1 条红（`/tmp/r2-check/mut6.log`）。

### R1-8 · minor · .specrune/tasks/12-02-derived-graph-subagent-signal-status/design.md:42
Evidence: 14 步覆盖表的 2.3 行与实现不一致。
- `design.md:42` 写「2.3 修复 | 再次 `specrune_implement` 派发（与 2.1 同工具） | 中（按 2.2 之后推断）」。
- 实现 `DELEGATION_STEPS`（`workflowSteps.ts:151-156`）只把 `specrune_implement` 映射到 2.1、`specrune_check` → 2.2、`specrune_research` → 1.2；没有 2.3 的推断逻辑，再次 implement 仍只补 2.1。
- 覆盖表是验收 6 的交付物，2.3 行的信号来源描述不准确（会让人以为 2.3 有自动信号）。
- R1 open: 修正覆盖表 2.3 行（改为「仅 `--step 2.3` / 已知缺口」或实现 2.2 之后的 implement 推断）；不阻塞功能。
- R2 verified: `delegationStep(name, reviewed)` 在 `reviewed` 后把 `specrune_implement` 映射到 2.3（`workflowSteps.ts:157-162`），`mainStepsFrom` 遇到 `specrune_check` 置 `reviewed`（`workflowSteps.ts:368-372`）。`workflowSteps.spec.ts`「审查之后再派 implement → 2.3」与 `specruneTask.spec.ts`「审查之后再派 implement：图上出现 2.3」覆盖；`design.md:43` 2.3 行已改为「`specrune_check` 之后的 `specrune_implement` 派发 + `--step`」。变异 8（去掉 `reviewed`）→ 2 条红（`/tmp/r2-check/mut8.log`）。

### R1-9 · nit · tests/host/specruneTask.spec.ts:502
Evidence: 用例名「派发 specrune_check：图上出现 2.2 审查节点并带「[子代理]」标记（验收 3）」；prd 验收第 4 条才是「派 `specrune_check` 后出现 2.2」，第 3 条是「主会话自己执行的步骤不误标子代理」。
- R1 open: 把注释编号改为验收 4。
- R2 verified: `tests/host/specruneTask.spec.ts` 用例名已是「派发 specrune_check：图上出现 2.2 审查节点（验收 4）；来源不加视觉标记」。

### R1-10 · nit · src/host/specruneTask.ts:137-139
Evidence: `tracked` 的注释说「签名带图名：`tracked` 的键已经是图名，但实例可能被删掉后重建…图名一起进签名…旧签名不该把新实例的首次写入挡掉」。键已经是图名，把图名再放进签名不会改变同一图名的签名；真正解决「新实例首次写入」的是 `specruneTask.ts:181` 的 `tracked.delete`（且 `forget` 在 `specruneTask.ts:129` 也删）。注释把两件事混在一起，容易误导后续维护。
- R1 open: 改注释，明确「签名按图名 + patch；实例不存在时显式清签名」；无行为影响。
- R2 verified: `specruneTask.ts:147-149` 已拆成两句：签名 = 图名 + patch（同一张图 patch 变了才写）；真正防「新实例被旧签名挡住」的是实例不存在时的 `tracked.delete`（`specruneTask.ts:196-197`）。

### R2-1 · minor · .specrune/tasks/12-02-derived-graph-subagent-signal-status/implement.md:50, implement.md:66, prd.md:16
Evidence: 任务工件没有同步 Round 1 对 R1-1 / R1-2 的修复，描述与当前实现不符。
- `implement.md:50` 写「`subagentActive(query, sessionId, windowMs = 10min)`」，实现是 2 分钟（`workflowSteps.ts:386`；design.md:9/77 与 prd.md:47 都已写 2 分钟）。
- `implement.md:66` 写「当前步骤（phase 推断或最后 `--step`）…加「[子代理] 」」，实现是「主会话 `--step`（在图里）> 最近派发记录 > phase 推断」，且 `own !== null` 时不标（`specruneTask.ts:178-188`，R1-2 的裁决）。
- `prd.md:16`（需求 2）同样写「phase 推断或最后 `--step`」，与验收 3「主会话自己执行的步骤不误标」及当前实现冲突；R1-2 已按验收 3 裁决，需求 2 的措辞未同步。
- R2 deferred: 不影响验收行为（R1-1/R1-2 已 verified），建议收尾前同步三处措辞；本轮只写 ledger。

### R2-2 · minor · tests/host/workflowSteps.spec.ts:824, src/host/workflowSteps.ts:386
Evidence: 2 分钟窗口没有测试钉住，且测试名仍写 10 分钟。
- `SUBAGENT_WINDOW_MS = 2 * 60 * 1000`（`workflowSteps.ts:386`），但 `workflowSteps.spec.ts:824` 的用例名是「窗口外（默认 10 分钟）→ 不活跃」，且断言用 `now - SUBAGENT_WINDOW_MS - 1000`（跟着常量走）。
- 变异 10：把常量改回 `10 * 60 * 1000` → `vitest run tests/host/workflowSteps.spec.ts tests/host/specruneTask.spec.ts` **80/80 全绿**（`/tmp/r2-check/mut10.log`）。也就是说「窗口 10 分钟 → 2 分钟」这个 Round 1 修复可以被静默回退，验收 1 的「结束后标记消失」会退回到更长的窗口。
- 窗口是 PRD Open Questions 承认的近似（窗口内本来就不保证消失），具体值不是验收硬指标，所以记 minor 而不是 major；但测试名与常量必须一致。
- R2 deferred: 建议下一轮加一条 `expect(SUBAGENT_WINDOW_MS).toBe(2 * 60 * 1000)`（或 `now - 2min ± ε` 的边界断言）并把用例名改成「窗口外（默认 2 分钟）」；本轮只写 ledger。

### R2-3 · nit · src/host/workflowSteps.ts:392-394
Evidence: `subagentActive` 的注释说「只读 descendants 的事件，不读主会话自己——主会话自己执行时不误标」，但实现会 `readSessionLog(query, sessionId)` 读主会话（只取 `taskBoundary` 的 `time` 作 `since`，不把主会话的 `tool/call` 算作活跃，`workflowSteps.ts:408-410`）。
- R2 deferred: 建议改为「只用主会话的任务边界，不把主会话的工具调用算作活跃」；无行为影响。

### R2-4 · nit · src/host/specruneTask.ts:124-125
Evidence: 注释说「`readSession` 是低频调用（每轮每个相关会话一次）」，现在每轮 `ensure` 会读主会话 3 次（`readTriggeredSteps` / `readCurrentStep` / `subagentActive`），子会话 2 次（触发集合 + 活跃判定）；`specruneTask.spec.ts` 的 `reads.length` 断言已从 4 改成 6。
- R2 deferred: 建议改成「每轮每个会话若干次（触发集合、当前步骤、子代理活跃）」或合并读取；无行为影响。

## Rounds

### Round 1 — 2026-12-02
Diff: `dsh-workflow-lite` 工作区 vs `HEAD`（`be3c3d5`，未提交）：27 个修改文件 + 4 个未跟踪文件（`followControls.ts`、`followControls.spec.ts`、`launchFollow.spec.ts`、`workflowRow.spec.ts`）。工作区同时包含上一个任务 F（完成态保护 / 行按钮移除 / 子代理标记）与本任务改动；本任务重点：`src/host/workflowSteps.ts`、`src/host/deriveGraph.ts`、`src/host/specruneTask.ts`、`src/host/runs/derived.ts`、`src/host/rpc/run.ts`、`src/client/ui/hub/runs/HubRuns.tsx`、`src/shared/types.ts`（`via`）与 4 个 host 测试文件。SpecRune 仓库无代码改动，只有两个任务目录未跟踪。
Reviewer: specrune-check（signal-check-1）
Candidate: red
New: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7, R1-8, R1-9, R1-10
Verified: none

核查范围：
- 任务工件：`prd.md`、`design.md`、`implement.md`、`implement.jsonl`、`check.jsonl`、`task.json`；`review.md` 不存在（本轮创建）。
- `check.jsonl` 指定 `.specrune/spec/plugins/workflow-lite-bridge.md`、`.specrune/spec/guides/quality-guidelines.md`。
- 全量 `git diff HEAD`（27 文件）与 4 个未跟踪文件；重点本任务 6 个源文件与 4 个测试文件（`workflowSteps.spec.ts`、`specruneTask.spec.ts`、`deriveGraph.spec.ts`、`graphDerived.spec.ts`）。
- 上一个任务 F 的 `review.md`（完成态保护、行按钮移除、子代理标记的既有验收）用于回归核对。

命令结果（本机）：
- `pnpm --config.verify-deps-before-run=false test` 连续两次：两次均 `Test Files 2 failed | 145 passed (147)`、`Tests 3 failed | 2049 passed (2052)`；失败恰为基线 `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条（`/tmp/wl-signal-test-run1.log`、`/tmp/wl-signal-test-run2.log`）。新增/修改测试全绿；F 后基线 2026 条 → 本任务 2052 条（+26）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1080 files in 280ms. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- `git status --porcelain core/`（SpecRune 仓库）：空（exit 0）。
- `git status --porcelain`（workflow-lite）：与初始一致（27 M + 4 ??）；变异目标 6 个文件恢复后 `shasum -a 256 -c /tmp/sha-before.txt` 全部 OK；`git diff --stat` 与初始一致（27 files changed, 1101 insertions(+), 220 deletions(-)）。

真实会话复验（`~/.dsh/sessions/--Users-Dae-Downloads-codes-SpecRune--/session-adeeeea0-…`，zstd 解压到 `/tmp/session-adeeeea0.jsonl`，用 `node --experimental-strip-types` 直接 import 当前 `workflowSteps.ts`，`traceSession` 返回空 descendants）：
- 本任务边界（`task create` @1796146426831）之后：`readTriggeredSteps` = `1.0(main, signal), 1.4(main, signal), 2.1(subagent, signal), 2.2(subagent, signal)`；`readCurrentStep` = null。没有 3.3/3.4 误报（任务尚未 finish/commit）。
- 任务 F 边界（`task create` @1796143137188）之后：`1.0(main, signal), 1.4(main, signal), 2.1(subagent, signal), 2.2(subagent, signal)`；`readCurrentStep` = null。没有把 12-01 旧任务的 3.3/3.4 混进来。
- 上一个任务（12-01-derived-graph-file-preview-step-ids）边界后：`1.0, 1.4, 2.1, 2.2, 3.4, 3.3`——该任务确实执行过 finish/archive/git commit，属真实信号，不是 heredoc 误报。
- 段首判断：当前实现剥掉本任务 `prd.md`/`implement.md` 写入命令（`cat > … <<'EOF'`）里的 `specrune task finish` / `git commit` 字样后，没有 3.4/3.3；`stepFromText` 对真实 `--step` 命令仍能解析（真实日志 2.1/2.2/3.2/1.2 等）。
- 说明：真实 `traceSession` 的 descendants 未在脚本中复现（脚本传空数组）；`subagentActive` 的真实子会话行为见「未验证项」。

变异验证（10 处，均临时施加并恢复；恢复后 sha256 一致）：

| 变异 | 目标 | 结果 |
|---|---|---|
| 1. 去掉派发信号（`DELEGATION_STEPS` 置空） | `src/host/workflowSteps.ts` | `workflowSteps.spec.ts` + `specruneTask.spec.ts`：4 条红（`/tmp/mut1.log`） |
| 2. 去掉命令信号（`COMMAND_SIGNALS` 置空） | `src/host/workflowSteps.ts` | 同两文件：24 条红（`/tmp/mut2.log`） |
| 3. `runsCommand` 改为 `pattern.test(text)`（去掉清洗/切段） | `src/host/workflowSteps.ts` | `workflowSteps.spec.ts` **45 条全绿**（`/tmp/mut3.log`）→ R1-6 |
| 4. `stepFromText` 去掉 `stripHeredocs`/切段 | `src/host/workflowSteps.ts` | `workflowSteps.spec.ts` 2 条红（heredoc / 既有 `other context` 用例，`/tmp/mut4.log`） |
| 5. 去掉 `active ? markSubagentStep(base, current) : base` 的标记 | `src/host/specruneTask.ts` | `specruneTask.spec.ts` 1 条红（「子代理活跃」用例，`/tmp/mut5.log`） |
| 6. 删掉 `derived.ensure` 的 state 节点同步 | `src/host/runs/derived.ts` | `graphDerived.spec.ts` 1 条红（「图增长时 state 跟着补节点」，`/tmp/mut6.log`） |
| 7. `apply` 改回 `?? { status: 'pending' }`（不限制图内） | `src/host/runs/derived.ts` | `graphDerived.spec.ts` 1 条红（「apply 只更新图内节点」，`/tmp/mut7.log`） |
| 8. 删掉 `run/latest` 的 `followPatch`/`apply` | `src/host/rpc/run.ts` | `graphDerived.spec.ts` 1 条红（run/latest 进度断言，`/tmp/mut8.log`） |
| 9. 删掉 `HubRuns` 的 5 秒 `setInterval` | `src/client/ui/hub/runs/HubRuns.tsx` | `vitest run tests/client` 只红基线 listView 2 条（`/tmp/mut9.log`）→ R1-4 |
| 10. 签名改回 `JSON.stringify(patch)` + 删掉 `tracked.delete` | `src/host/specruneTask.ts` | `specruneTask.spec.ts` **26 条全绿**（`/tmp/mut10.log`）→ R1-5 |

验收逐条（prd.md Acceptance Criteria，7 条 checkbox）：
1. 子代理执行时当前步骤带「[子代理]」标记、结束后消失 — **部分 PASS / FAIL**：活跃时标记与 `data.via` PASS（`specruneTask.spec.ts`「子代理活跃」用例；变异 5 红）；「结束后消失」FAIL（R1-1：派发记录的 `via` 让当前步骤在 `subagentActive=false` 时仍带标记；窗口内也仍算活跃）。
2. 运行实例页步骤状态反映进度（1.x done、当前 running） — **PASS（逻辑与测试）**：`run/latest` 现场建实例后 `followPatch` apply（变异 8 红）、`derived.ensure` 同步 state（变异 6 红）、`apply` 只更新图内（变异 7 红）、端到端 `ensure → advance → run/list` done/total 与 `run/load` done/running 测试通过；`HubRuns` 轮询是 UI 侧修复但没有测试（R1-4）。
3. 主会话自己执行的步骤不误标子代理 — **FAIL**：子代理活跃时 `markSubagentStep` 把主会话最后 `--step` 的步骤标成 subagent（R1-2，脚本 `F3`）；上一个任务的子代理窗口内活动也会让新任务误标（R1-3，脚本 `F2`）。
4. 派 `specrune_check` 后出现 2.2、`specrune_implement` 后出现 2.1、`specrune_research` 后出现 1.2（按 `task create` 边界过滤） — **PASS**：`workflowSteps.spec.ts` 派发/边界用例 + `specruneTask.spec.ts` 的 check/implement/research 用例；真实日志本任务 2.1/2.2 出现；变异 1 红 4 条。
5. 命令信号：`task create` → 1.0、`task start` → 1.4、`finish`/`archive` → 3.4、`git commit` → 3.3（按 `task create` 边界过滤） — **PASS**：`workflowSteps.spec.ts` 命令信号与旧命令边界用例；变异 2 红 24 条；真实日志本任务 1.0/1.4，旧任务 3.4/3.3 属真实命令。
6. 14 步信号覆盖表写入 prd/design，六步缺口明确 — **PASS（design.md 有完整表；六步 1.1/1.3/1.5/2.4/3.1/3.2 标为仅 `--step`）**，但 2.3 行与实现不一致（R1-8，minor）。
7. 既有测试 + 新增测试通过（基线失败除外） — **PASS**：两次全量均基线 3 条失败、2049 通过；F 的完成态保护、行按钮移除、子代理标记测试仍绿（回归 PASS）。
补充（任务 prompt 的「进行中行为不变」）：**PASS**——`follow/control` 的 pause/resume 既有测试、`launchFollow`/`workflowRow`/`followControls` 的 F 回归测试均绿；全量除基线无新增失败。

未验证项：
- 真实 DSH 宿主中 `subagentActive` 的 `traceSession` descendants 与窗口行为：脚本用假 descendants 验证了逻辑（含 R1-3 的旧子代理场景），但没有在真实宿主里观察子代理结束后标记的实际消失时间；R1-1 的窗口行为只由代码与脚本推断。
- `HubRuns` 的 5 秒轮询未在浏览器/画布人工验证（页面可见性、与 `useRun` 轮询叠加、闪烁）；没有测试（R1-4）。
- `run/latest` 现场建实例在真实模板视图（工作流中心直接开图）的 UI 呈现未人工验证；测试只覆盖 host 断言。
- `tracked` 签名修复的「实例被回收重建」路径没有真实触发；变异 10 全绿说明测试缺口（R1-5）。
- 真实日志复验的 `traceSession` 传空数组，未聚合真实子会话的 `--step`；`subagentActive` 的真实子会话读取未验证。
- 变异 3（`runsCommand`）与变异 9/10 的绿是测试缺口证据，不代表行为一定错；但 R1-4/R1-5 是验收 2 / 第 0 步根因修复的测试缺口。
- 未做浏览器 / 画布人工点击验证；基线 3 条失败沿用 `implement.md` 的记录，未在 clean HEAD 上复跑。

Candidate: red

## Fix record — Round 1

> 纪律：只改代码 / 测试 / design 的说明，不改 prd 验收条目（Open Questions 的窗口描述同步为 2 分钟）。

### R1-1（blocker）· 子代理标记在 subagentActive=false 时仍存在

- **修**：来源与活跃分开。`ShownStep.via`（子代理跑过 / 派发记录补的）只写 `data.via`，**不产生**
  「[子代理] 」前缀；新增 `ShownStep.active`（子代理**现在**在做），只有它加前缀。
  `markSubagentStep` → `markActiveStep`（设置 `active: true`）。活跃窗口 10 分钟 → **2 分钟**。
- **测试**：`deriveGraph.spec.ts`「来源只写 data.via，不加前缀；active 才加」；
  `specruneTask.spec.ts`「派发 check…来源不加视觉标记」「子代理活跃 / 不活跃」。
- **变异**：把 `stepNode` 的 description 改回按 `via` 加前缀 → 2 条红（killed）。

### R1-2（blocker）· 主会话自己执行的步骤被误标

- **修**：当前步骤来源优先级：主会话 `--step`（在图里）> 最近一次派发记录 > phase 推断。
  **主会话 `--step` 非空时一律不标**（`active && own === null`）；状态高亮也用同一个 `current`，
  两处不再各指一步。
- **测试**：`specruneTask.spec.ts`「子代理活跃但当前步骤是主会话 --step：不误标」+ 派发 check
  后当前步骤是派发推断的 2.2。
- **变异**：`active && own === null` 改回 `active` → 1 条红（killed）。

### R1-3（major）· subagentActive 不按 task create 边界过滤

- **修**：`subagentActive` 先读主会话、取 `taskBoundary` 的 `time` 作为 `since`；子会话事件
  `time < since` 的不算。窗口内但早于本任务 `task create` 的活动不再误标。
- **测试**：`workflowSteps.spec.ts`「子代理活动早于本任务 task create：不算活跃」——第一版用
  1970 年绝对时间导致变异存活，改为「窗口内但早于边界」后 killed。
- **变异**：删 `if (since !== null && time < since) continue` → 1 条红（killed）。

### R1-4（major）· HubRuns 轮询无测试

- **修**：抽 `pollRuns(load, { ms, visible })` 到 `src/client/ui/hub/runs/pollRuns.ts`，
  `HubRuns` 的 effect 直接 `return pollRuns(() => void load())`。
- **测试**：`tests/client/pollRuns.spec.ts`（fake timers）：按间隔调用、stop 后不再调、
  不可见跳过并在恢复后继续、默认间隔 5000ms。
- **变异**：去掉 `setInterval`（返回空 stop）→ 3 条红（killed）。
- **限制**：SSR 测不到 `useEffect`，「删 HubRuns 里的 `pollRuns` 调用」不会红；抽纯函数是
  review 给的可接受方案，接线由代码结构保证（effect 体只有这一行）。

### R1-5（major）· tracked 签名修复无测试

- **测试**：`specruneTask.spec.ts`「实例被回收后重建：旧签名不挡新实例的首次写入」——
  `derived.remove()` 后再次通知，新实例的 1.1 仍是 running。
- **变异**：删 `if (currentDocument === undefined) tracked.delete(follow.name)` → 1 条红（killed）。

### R1-6（minor）· runsCommand 的清洗/切段无测试

- **修**：导出 `runsCommand`（保留清洗与切段；它们不是冗余：heredoc 行首的命令、引号内的
  `&&` 都会造成误判）。
- **测试**：`workflowSteps.spec.ts`「runsCommand：命令段首判断」：段首 / `&&` / 换行 / `;`；
  heredoc；引号内 `&&` 不切出假命令段。
- **变异**：`runsCommand` 改为 `pattern.test(text)` → 1 条红（killed）。

### R1-7（minor）· shownSteps 的 explicit 判定与注释不一致

- **修**：`explicitShown` 改为「显式 `--step` **有落在步骤表里的**」才走只画分支；编号表外的
  显式步骤（workflow.md 换版本）退回按阶段补全。
- **测试**：`deriveGraph.spec.ts`「显式 --step 不在步骤表里、只有命令信号在表：退回按阶段补全」。
- **变异**：改回 `triggered.some((entry) => entry.signal !== true)` → 1 条红（killed）。

### R1-8（minor）· 覆盖表 2.3 行与实现不符

- **修**：实现 2.3 推断——本任务第一次 `specrune_check` 之后的 `specrune_implement` 派发映射到
  2.3（此前映射 2.1）；design 覆盖表 2.3 行改为「`specrune_check` 之后的 `specrune_implement`
  派发 + `--step` | 低（派发补）」，六步缺口不变（1.1/1.3/1.5/2.4/3.1/3.2）。
- **测试**：`workflowSteps.spec.ts`「审查之后再派 implement → 2.3」；`specruneTask.spec.ts`
  「审查之后再派 implement：图上出现 2.3」。

### R1-9（nit）· 测试注释编号

- 用例名「…（验收 3）」→「…（验收 4）」。

### R1-10（nit）· tracked 注释

- 拆开写：签名 = 图名 + patch（同图内 patch 变了才写）；真正防「新实例被旧签名挡住」的是
  实例不存在时的 `tracked.delete`。

### 验证（Round 1 修复后）

- `pnpm --config.verify-deps-before-run=false test`：`Test Files 2 failed | 146 passed (148)`、
  `Tests 3 failed | 2062 passed (2065)`；失败恰为基线 `watchKit` 1 + `listView` 2。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1082 files.
  No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- 变异 7 处全部 killed（R1-1/2/3/4/5/6/7）；变异后源码 sha256 全部恢复一致。
- 真实会话复验（当前任务 G，派发 implement + check 之后）：图 1.0–2.2；2.1 的 `data.via=subagent`
  但 description 无前缀（历史来源），2.2 是当前步骤（派发推断）且 `description=[子代理] …`；
  状态 1.0–2.1 done、2.2 running；实例 `done: 7, total: 8`。

### Round 2 — 2026-12-02

Diff: `dsh-workflow-lite` 工作区 vs `HEAD`（`be3c3d5`，未提交）：27 个修改文件 + 6 个未跟踪文件
（`pollRuns.ts`、`followControls.ts`、`followControls.spec.ts`、`launchFollow.spec.ts`、
`pollRuns.spec.ts`、`workflowRow.spec.ts`）；`git diff --stat` = 27 files, 1305 insertions, 224
deletions。工作区同时包含上一个任务 F 与本任务改动（与 Round 1 相同）。本任务重点：
`src/host/workflowSteps.ts`、`src/host/deriveGraph.ts`、`src/host/specruneTask.ts`、
`src/host/runs/derived.ts`、`src/host/rpc/run.ts`、`src/client/ui/hub/runs/HubRuns.tsx`、
`src/client/ui/hub/runs/pollRuns.ts`、`src/shared/types.ts` 与 5 个测试文件。
Reviewer: specrune-check（signal-check-2）
Candidate: green
New: R2-1, R2-2, R2-3, R2-4
Verified: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7, R1-8, R1-9, R1-10

核查范围：
- 任务工件：`prd.md`、`design.md`、`implement.md`、`check.jsonl`、`implement.jsonl`、`task.json`、
  `review.md`（Round 1 findings 与 fix record）。
- `check.jsonl` 指定 `.specrune/spec/guides/quality-guidelines.md`（新函数必须有单测）；
  `implement.jsonl` 指定 `.specrune/spec/plugins/workflow-lite-bridge.md`（派生图与任务事实边界）。
- 全量 `git diff HEAD`（27 文件）与 6 个未跟踪文件；重点本任务 8 个源文件与 5 个测试文件
  （`workflowSteps.spec.ts`、`specruneTask.spec.ts`、`deriveGraph.spec.ts`、`graphDerived.spec.ts`、
  `pollRuns.spec.ts`）。
- 任务 F 的完成态保护、行按钮移除、跟随标记测试用于回归核对。

命令结果（本机）：
- `pnpm --config.verify-deps-before-run=false test` 连续两次：两次均
  `Test Files 2 failed | 146 passed (148)`、`Tests 3 failed | 2062 passed (2065)`；失败恰为基线
  `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条
  （`/tmp/r2-check/test-run1.log`、`/tmp/r2-check/test-run2.log`）。与 Round 1 修复后的记录一致；
  新增/修改测试全绿。
- 恢复变异后再跑两次全量：第三次多出 1 条 `tests/host/triggerSources.spec.ts` 的监听 flaky
  （`expected 'skip' to be 'fire'`，`/tmp/r2-check/test-run3-after-restore.log`），单独重跑该文件
  41/41 绿（`/tmp/r2-check/triggerSources-rerun.log`）；第四次恢复为基线 3 条失败、2062 通过
  （`/tmp/r2-check/test-run4.log`）。工作区 14 个文件 sha256 与变异前一致，该 flaky 与本任务改动无关。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：
  `Checked 1082 files in 288ms. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- `git status --porcelain core/`（SpecRune 仓库）：空（exit 0）；SpecRune 仓库只有两个任务目录未跟踪。
- 变异恢复后 `shasum -a 256 -c /tmp/r2-check/sha-before.txt`：14 个文件全部 OK；`git status --porcelain`
  与初始一致（27 M + 6 ??）；恢复后重跑 5 个相关测试文件：`Test Files 5 passed (5)`、
  `Tests 162 passed (162)`（`/tmp/r2-check/after-restore.log`）。

变异验证（10 处，均临时施加并恢复；恢复后 sha256 一致）：

| 变异 | 目标 | 结果 |
|---|---|---|
| 1. `stepNode` 的 description 改为 `subagent ? …`（via 也加前缀） | `src/host/deriveGraph.ts` | `deriveGraph.spec.ts` + `specruneTask.spec.ts` 各 1 条红（`/tmp/r2-check/mut1b.log`）→ R1-1 修复被钉住 |
| 2. `active && own === null` → `active` | `src/host/specruneTask.ts` | `specruneTask.spec.ts` 1 条红（`/tmp/r2-check/mut2.log`）→ R1-2 修复被钉住 |
| 3. 删 `if (since !== null && time < since) continue` | `src/host/workflowSteps.ts` | `workflowSteps.spec.ts` 1 条红（`/tmp/r2-check/mut3.log`）→ R1-3 修复被钉住 |
| 4. 删 `if (currentDocument === undefined) tracked.delete(follow.name)` | `src/host/specruneTask.ts` | `specruneTask.spec.ts` 1 条红（`/tmp/r2-check/mut4.log`）→ R1-5 修复被钉住 |
| 5. `runsCommand` 改为 `pattern.test(text)` | `src/host/workflowSteps.ts` | `workflowSteps.spec.ts` 1 条红（`/tmp/r2-check/mut5.log`）→ R1-6 测试有效 |
| 6. `explicitShown` 改回 `triggered.some((entry) => entry.signal !== true)` | `src/host/deriveGraph.ts` | `deriveGraph.spec.ts` 1 条红（`/tmp/r2-check/mut6.log`）→ R1-7 修复被钉住 |
| 7. `pollRuns` 去掉 `setInterval`（返回空 stop） | `src/client/ui/hub/runs/pollRuns.ts` | `pollRuns.spec.ts` 3 条红（`/tmp/r2-check/mut7.log`）→ R1-4 纯函数被钉住 |
| 8. `delegationStep` 去掉 `reviewed`（implement 恒 2.1） | `src/host/workflowSteps.ts` | `workflowSteps.spec.ts` + `specruneTask.spec.ts` 2 条红（`/tmp/r2-check/mut8.log`）→ R1-8 修复被钉住 |
| 9. `apply` 改回 `?? { status: 'pending' }`（写图外节点） | `src/host/runs/derived.ts` | `graphDerived.spec.ts` 1 条红（`/tmp/r2-check/mut9.log`）→ 第 0 步根因修复被钉住 |
| 10. `SUBAGENT_WINDOW_MS` 改回 10 分钟 | `src/host/workflowSteps.ts` | **80/80 全绿**（`/tmp/r2-check/mut10.log`）→ R2-2（窗口值无测试） |

逐条复核结论：
- **R1-1 verified**：`via` 只写 `data.via`、`active` 才加前缀（`deriveGraph.ts:277`）；变异 1 红 2 条；
  「结束后消失」在 2 分钟窗口内仍是 PRD Open Questions 记录的近似，窗口值无测试钉住（R2-2）。
- **R1-2 verified**：当前步骤来源「主会话 `--step` > 派发记录 > phase」，`own !== null` 时不标
  （`specruneTask.ts:178-188`）；变异 2 红。
- **R1-3 verified**：`subagentActive` 用主会话 `task create` 边界时间过滤子会话事件
  （`workflowSteps.ts:408-410,434`）；变异 3 红。
- **R1-4 verified**：`pollRuns` 抽出并有 3 条 fake-timer 测试；变异 7 红。残留：`HubRuns` 的 effect
  接线本身未测（node 环境无 DOM、SSR 不执行 `useEffect`；项目惯例是抽纯函数），删掉
  `return pollRuns(...)` 不会红，作为未验证项记录。
- **R1-5 verified**：实例回收重建用例 + `tracked.delete`；变异 4 红。
- **R1-6 verified**：`runsCommand` 导出并补直接单测；变异 5 红。
- **R1-7 verified**：`explicitShown` 要求显式 `--step` 落在步骤表里；变异 6 红。
- **R1-8 verified**：2.3 推断（check 之后的 implement）+ design 覆盖表 2.3 行；变异 8 红。
- **R1-9 verified**：用例名已改为「（验收 4）」。
- **R1-10 verified**：`tracked` 注释已拆成「签名 = 图名 + patch」与「实例不存在时 `tracked.delete`」两句。

验收逐条（prd.md Acceptance Criteria，7 条）：
1. 子代理执行时当前步骤带「[子代理]」标记、结束后消失 — **PASS（含已知近似）**：活跃时标记与
   `data.via` 有测试；`via` 不再产生视觉标记（R1-1）；「结束后消失」由 2 分钟窗口近似，窗口内
   仍算活跃（PRD Open Questions / design 取舍），窗口值无测试钉住（R2-2）。
2. 运行实例页步骤状态反映进度 — **PASS（host 端 + 轮询逻辑）**：`run/latest` 现场建实例后 apply
   （变异 9 的相邻修复）、`ensure` 同步 state、`apply` 只更新图内、端到端 `run/list`/`run/load`/
   `graph/list` 测试通过；`pollRuns` 有测试（R1-4）。UI 未人工验证（未验证项）。
3. 主会话自己执行的步骤不误标 — **PASS**：R1-2 用例 + 变异 2。
4. 派 `specrune_check` 出现 2.2、`specrune_implement` 出现 2.1、`specrune_research` 出现 1.2
   （按 `task create` 边界过滤） — **PASS**：派发/边界用例；2.3 推断另有用例；变异 1/8 相关。
5. 命令信号 `task create`→1.0、`task start`→1.4、`finish`/`archive`→3.4、`git commit`→3.3
   （按边界过滤） — **PASS**：命令信号、旧命令边界、heredoc/引号不误判用例；变异 5 相关。
6. 14 步信号覆盖表写入 prd/design，六步缺口明确 — **PASS**：`design.md:31-50` 完整表；六步
   （1.1/1.3/1.5/2.4/3.1/3.2）标为仅 `--step`；2.3 行已与实现一致（R1-8）。
7. 既有测试 + 新增测试通过（基线失败除外） — **PASS**：两次全量均基线 3 条失败、2062 通过。

回归（任务 F）：
- 完成态保护（`follow/control` 对 completed/finish 返回 `blocked`）测试绿
  （`tests/host/graphDerived.spec.ts` 的两条用例）。
- 行按钮移除（`WorkflowRow` / `WorkflowList` / `HubWorkflows` 的 `onFollow` 删除）测试绿
  （`tests/client/workflowRow.spec.ts`、`followControls.spec.ts`、`launchFollow.spec.ts`）。
- 跟随标记 / 派生图列表 `status` / `running` 测试绿（`followTasks.spec.ts`、`triggerSessions.spec.ts`）。
- 全量除基线无新增失败；任务 F 的行为未被本任务改动破坏。

真实会话复验（`/tmp/session-adeeeea0.jsonl`，`node --experimental-strip-types` 直接 import 当前源码）：
- 本任务边界（`task create` @1796146426831）之后：`readTriggeredSteps` =
  `1.0(main,signal), 1.4(main,signal), 2.1(subagent,signal), 2.2(subagent,signal)`；
  `readCurrentStep` = null；`subagentActive` = false（脚本 `traceSession` 返回空 descendants）。
- 写文档的 heredoc 里出现的 `task create` / `task finish` / `git commit` 没有被当成执行过：
  本任务没有 3.3/3.4 误报（`runsCommand` 的 heredoc/段首剥离生效）。
- 与 Round 1 的真实日志复验一致；真实子代理 descendants 的行为仍未在宿主中验证（未验证项）。

未验证项：
- 真实 DSH 宿主中 `subagentActive` 的 `traceSession` descendants 与 2 分钟窗口行为：脚本用空
  descendants，无法复现真实子代理会话；「子代理结束后标记消失」的实际时间未观察。
- `HubRuns` 的 5 秒轮询未在浏览器/画布人工验证（页面可见性、与 `useRun` 轮询叠加、列表闪烁）；
  `HubRuns` 的 effect 接线本身无测试（R1-4 残留限制）。
- `run/latest` 现场建实例在真实模板视图（工作流中心直接开图）的 UI 呈现未人工验证；测试只覆盖 host 断言。
- `tracked` 签名「实例被回收重建」路径由 `derived.remove()` 模拟，未在真实内存回收/重启路径触发。
- 窗口值 2 分钟无测试钉住（R2-2）；`implement.md` / `prd.md` 的过时措辞未同步（R2-1）。
- 未做浏览器/画布人工点击验证；基线 3 条失败沿用 `implement.md` 记录，未在 clean HEAD 上复跑。

Candidate: green

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-02）。两个 blocker（R1-1 标记分离、R1-2 own 判断）verified；R1-3~R1-10 verified；R2-1/R2-2 minor deferred（文档已同步窗口 2min 与来源规则）；R2-3/R2-4 nit deferred。真机验证待宿主重启。

## Fix record — Round 2（用户真机反馈）

> 纪律：未改 prd 验收条目；prd 需求 7/8、design「一点七」、implement「第 1.7 步」由 lead 写入，本轮只实现 + 勾选。

### 问题 1（req 7）· 没触发调研却有调研节点

- **修**：`shownSteps` 重写——触发集合非空（`--step` / 命令 / 派发记录）→ **只画它们**；空（或全落在步骤表外）→ 只画该阶段第一步（`firstStep`：plan→1.1、execute→2.1、finish→3.4）。删掉 `completedSteps` 的按阶段补全。
- **影响**：`graph/load` / `run/latest` 的现场生成走同一个 `shownSteps`，任务 F 场景不再画出 1.1/1.2/1.3/1.5。
- **测试**：`deriveGraph.spec.ts` 的 execute/plan/finish 空触发只画第一步、「有证据就只画证据」；`graphDerived.spec.ts` 的 nodeCount / 现场生成 / run/latest 期望同步。
- **变异**：空触发改回全画 → 5 条红（killed）。

### 问题 2 · 没看到 2.2 审查节点

- **根因（不是信号丢失）**：真实会话（任务 F 边界 @1796143137188）`readTriggeredSteps` 返回
  `1.0/1.4/2.1/2.2`，`shownSteps` 也没有过滤。用户截图是 **`completedSteps` 按阶段补全**的结果
  （1.0–1.5 + 2.1），而 `run/latest` / `graph/load` 现场生成用**空触发集合**（`shownSteps(task.steps, [], phase)`），
  所以永远没有 2.2；截图时间也早于 check 派发。
- **修**：`shownSteps` 只画证据（见问题 1），派发信号 `2.2` 直接进图；现场生成与实例走同一函数。
- **测试**：`deriveGraph.spec.ts`「任务 F 场景：create/start/implement/check 之后只画 1.0/1.4/2.1/2.2」。
- **变异**：只 pick 显式 `--step`（丢掉 signal）→ 4 条红（killed）。
- **真实数据复验**：任务 F 边界 → `triggered = 1.0 1.4 2.1[子代理] 2.2[子代理]`、
  `shown = 1.0 1.4 2.1[子代理] 2.2[子代理]`。

### 问题 3（req 2）· 历史子代理要可见

- **修**：`stepNode` 的 description：`via === 'subagent'` **始终**加「[子代理] 」前缀；`active` 再追加「（执行中）」。
  `markActiveStep` 仍只给当前步骤加 `active`；主会话 `--step` 命中的步骤仍不标（R1-2 保留）。
- **测试**：`deriveGraph.spec.ts`「来源常驻「[子代理] 」；active 再追加「（执行中）」」；
  `specruneTask.spec.ts` 的派发 check / 活跃用例同步。
- **变异**：改回只在 active 加前缀 → 4 条红（killed）。
- **与旧验收 1 的冲突**：prd 验收仍写「子代理结束后标记消失」，需求 2 改为「历史常驻、active 追加执行中」；
  按需求 2 实现，验收条目未改，由 lead 裁决是否更新。

### 问题 4（req 8）· 状态文字与图标不一致

- **根因**：`GanttRow` 的「没有时间段」文案固定写 `hub.runNotYet`（「还没开始」），而图标按 `step.status`；
  派生实例的 `state.log` 为空（状态由跟随任务直接写 `nodes`），`runSpans` 只从流水算段 → done 的步骤没有段。
- **修**：① `runSpans` 对没有段的步骤用 `startedAt` / `finishedAt` 补一段（done 只有 `finishedAt` 时零时长段）；
  ② 抽 `emptyStepText(status)`：pending→「还没开始」、其余按 `RUN_TEXT`（done→「完成」、running→「执行中」）。
- **测试**：`tests/client/runSpans.spec.ts`「派生实例没有流水：按 startedAt / finishedAt 补段」；
  `tests/client/runStatusText.spec.ts`（`emptyStepText` 映射 + 服务端渲染 `OverviewTab` 断言 done 不写「还没开始」）。
- **变异**：`emptyStepText` 固定「还没开始」→ 2 条红；删 `runSpans` 补段 → 1 条红（均 killed）。

### 验证（Round 2 修复后）

- `pnpm --config.verify-deps-before-run=false test`：`Test Files 2 failed | 147 passed (149)`、
  `Tests 3 failed | 2067 passed (2070)`；失败恰为基线 `watchKit` 1 + `listView` 2。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1083 files. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- 变异 5 处全部 killed；变异后源码 sha256 全部恢复一致。

### Round 3 — 2026-12-02

Diff: `dsh-workflow-lite` 工作区 vs `HEAD`（`be3c3d5`，未提交）：30 个修改文件 + 7 个未跟踪文件
（`pollRuns.ts`、`followControls.ts`、`followControls.spec.ts`、`launchFollow.spec.ts`、
`pollRuns.spec.ts`、`runStatusText.spec.ts`、`workflowRow.spec.ts`）；`git diff --stat` =
30 files, 1451 insertions, 296 deletions。工作区同时包含上一个任务 F 与本任务改动（与 Round 1/2
相同）。本任务重点：`src/host/workflowSteps.ts`、`src/host/deriveGraph.ts`、
`src/host/specruneTask.ts`、`src/host/runs/derived.ts`、`src/host/rpc/run.ts`、`src/host/rpc/graph.ts`、
`src/client/ui/hub/runs/HubRuns.tsx`、`src/client/ui/hub/runs/pollRuns.ts`、
`src/client/ui/hub/runs/OverviewTab.tsx`、`src/client/model/runSpans.ts`、`src/shared/types.ts` 与 6 个
测试文件。
Reviewer: specrune-check（signal-check-3，独立第 3 轮）
Candidate: red
New: R3-1, R3-2, R3-3, R3-4
Verified: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7, R1-8, R1-9, R1-10

核查范围：
- 任务工件：`prd.md`（主会话已更新为 9 条验收）、`design.md`、`implement.md`、`check.jsonl`、
  `implement.jsonl`、`task.json`、`review.md`（Round 1/2 findings、两轮 fix record）。
- `check.jsonl` 指定 `.specrune/spec/guides/quality-guidelines.md`（新函数必须有单测）；
  `implement.jsonl` 指定 `.specrune/spec/plugins/workflow-lite-bridge.md`（派生图与任务事实边界）。
- 全量 `git diff HEAD`（30 文件）与 7 个未跟踪文件；重点本任务 11 个源文件与 6 个测试文件。
- 任务 F 的完成态保护、行按钮移除、跟随标记测试用于回归核对。
- 不相信 Round 1/2 的自报：四个用户反馈修复、R1/R2 findings、变异结论均在本轮重新验证。

命令结果（本机）：
- `pnpm --config.verify-deps-before-run=false test` 连续两次：两次均
  `Test Files 2 failed | 147 passed (149)`、`Tests 3 failed | 2067 passed (2070)`；失败恰为基线
  `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条
  （`/tmp/r3-check-test-run1.log`、`/tmp/r3-check-test-run2-clean.log`；第二次在全部变异恢复后跑，
  避免与变异并发）。新增/修改测试全绿。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：
  `Checked 1083 files in 286ms. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- `git status --porcelain core/`（SpecRune 仓库）：空（exit 0）；SpecRune 仓库只有两个任务目录未跟踪。
- `git status --porcelain`（workflow-lite）：30 M + 7 ??，与初始一致；`git diff --stat` 与初始一致
  （30 files, 1451 insertions, 296 deletions）。变异恢复后 `shasum -a 256 -c /tmp/r3-check/sha-before.txt`：
  3 个目标文件全部 OK。

变异验证（4 处，独立施加、跑对应测试、恢复并核对 sha256）：

| 变异 | 目标 | 结果 |
|---|---|---|
| 1. `shownSteps` 改回全画（`return pick(steps.map(...))`，不再只画证据） | `src/host/deriveGraph.ts` | `deriveGraph.spec.ts` **13 条红**，含「任务 F 场景只画 1.0/1.4/2.1/2.2」「有证据就只画证据」「execute/plan/finish 空触发只画第一步」（`/tmp/r3-check/mut1.log`）→ req 7 修复被钉住 |
| 2. `stepNode` 的 description 改回只在 `active` 加前缀（`step.active === true ? … : base`） | `src/host/deriveGraph.ts` | `deriveGraph.spec.ts` + `specruneTask.spec.ts` **2 条红**：「来源（via）常驻「[子代理] 」前缀」「派发 specrune_check…来源常驻「[子代理] 」标记」（`/tmp/r3-check/mut2.log`）→ 历史常驻修复被钉住 |
| 3. `emptyStepText` 固定返回 `'hub.runNotStarted'`（不再按状态） | `src/client/ui/hub/runs/OverviewTab.tsx` | `runStatusText.spec.ts` **2 条红**：`emptyStepText` 映射 + `OverviewTab` SSR「done 不写还没开始」（`/tmp/r3-check/mut3.log`）→ 状态文字修复被钉住 |
| 4. 删 `runSpans` 的 `startedAt` / `finishedAt` 补段循环 | `src/client/model/runSpans.ts` | `runSpans.spec.ts` **1 条红**：「派生实例没有流水：按 startedAt / finishedAt 补段」（`/tmp/r3-check/mut4.log`）→ 补段修复被钉住 |

恢复后 sha256：`src/host/deriveGraph.ts`、`src/client/ui/hub/runs/OverviewTab.tsx`、
`src/client/model/runSpans.ts` 全部 OK；工作区 30 M + 7 ?? 与初始一致。

独立场景复验（`node --experimental-strip-types` 直接 import 当前 `deriveGraph.ts` /
`workflowSteps.ts`，用真实 `.specrune/workflow.md` 的 14 步）：
- 任务 F 场景（1.0 main signal、1.4 main signal、2.1 subagent signal、2.2 subagent signal，
  phase=execute）→ `shownSteps` = `1.0,1.4,2.1,2.2`，**不出现 1.2**；2.1/2.2 带 `via: subagent`。
- 空触发：execute → `2.1`、plan → `1.1`、finish → `3.4`（只画第一步，不再补全）。
- 有调研触发（1.0/1.2/1.4/2.1）→ `1.0,1.2,1.4,2.1`（有证据才画）。
- 真实会话日志（`/tmp/session-adeeeea0.jsonl`，任务 G 边界）：`readTriggeredSteps` =
  `1.0(main,signal), 1.4(main,signal), 2.1(subagent,signal), 2.2(subagent,signal)`；
  `readCurrentStep` = null；`shownSteps` = `1.0,1.4,2.1,2.2`（2.1/2.2 `via: subagent`）。
  2.2 派发信号确实进图，没有被补全遮蔽。

逐条复核 R1/R2 findings（全部对着当前 diff 重新验证）：
- **R1-1 verified（按更新后的验收 1）**：`stepNode` 现在 `via === 'subagent' || active === true`
  时加「[子代理] 」常驻前缀，`active` 再追加「（执行中）」（`deriveGraph.ts:262-283`）；
  `data.via` 只在来源/活跃时写。Round 2 用户反馈把验收 1 改为「历史常驻、结束后保留」，原
  「结束后消失」的前提已被验收更新取代；变异 2 红 2 条。主会话 `--step` 不标由 R1-2 保证。
- **R1-2 verified**：当前步骤来源「主会话 `--step`（在图里）> 最近派发记录 > phase 推断」
  （`specruneTask.ts:178-188`），`own !== null` 时不 `markActiveStep`；`specruneTask.spec.ts`
  「子代理活跃但当前步骤是主会话 --step：不误标（R1-2）」绿。
- **R1-3 verified**：`subagentActive` 用主会话任务边界 `since` 过滤子会话事件
  （`workflowSteps.ts:408-410,434`）；「子代理活动早于本任务 task create：不算活跃」绿。
- **R1-4 verified（残留限制保留）**：`pollRuns` 抽纯函数 + 3 条 fake-timer 测试（按间隔、不可见
  跳过、默认 5 秒）；`HubRuns.tsx:168-173` 的 effect 接线本身仍无测试（SSR 不执行 `useEffect`），
  删 `return pollRuns(...)` 不会红，作为未验证项记录。
- **R1-5 verified**：`tracked` 签名 = 图名 + patch（`specruneTask.ts:150`），实例不存在时
  `tracked.delete`（`specruneTask.ts:197`）；「实例被回收后重建：旧签名不挡新实例的首次写入」绿。
- **R1-6 verified**：`runsCommand` 导出并有段首 / `&&` / 换行 / `;`、heredoc、引号内 `&&` 直接单测。
- **R1-7 verified（行为按 req 7 更新）**：`explicitShown` 已随 `shownSteps` 重写删除；现在触发集合
  非空只画表内触发项，混合场景（显式 9.9 不在表 + 命令 1.0 在表）断言 `['1.0']`
  （`deriveGraph.spec.ts:166-176`），与「只画有证据的步骤」一致，原「注释与判定不一致」不再存在。
  这是 Round 2 修复轮的有意行为变更，不是回归。
- **R1-8 verified**：`delegationStep(name, reviewed)` 在 `specrune_check` 之后把
  `specrune_implement` 映射到 2.3（`workflowSteps.ts:157-162,368-372`）；两条用例绿；design 2.3 行
  与实现一致。
- **R1-9 verified**：用例名仍为「派发 specrune_check：图上出现 2.2 审查节点（验收 4）；来源常驻
  「[子代理] 」标记」。
- **R1-10 verified**：`tracked` 注释已拆成「签名 = 图名 + patch」与「实例不存在时 `tracked.delete`」。
- **R2-1 仍部分存在（保持 deferred，minor）**：`prd.md:16` 已改为「始终带」、`implement.md:50`
  已同步 2 分钟；但 `implement.md:84`（第 2 步）仍写「`active` 时 `description` 加「[子代理] 」」，
  与第 1.7 步「`via` 常驻」冲突。不影响验收行为，建议收尾前改一句。
- **R2-2 仍存在（保持 deferred，minor）**：`tests/host/workflowSteps.spec.ts:824` 用例名仍写
  「窗口外（默认 10 分钟）」，断言用 `SUBAGENT_WINDOW_MS` 跟常量走，没有 `expect(SUBAGENT_WINDOW_MS)
  .toBe(2 * 60 * 1000)`；把常量改回 10 分钟仍不会红。
- **R2-3 仍存在（保持 deferred，nit）**：`workflowSteps.ts:392-394` 注释仍写「只读 descendants 的
  事件，不读主会话自己」，实现会读主会话取任务边界时间。
- **R2-4 仍存在（保持 deferred，nit）**：`specruneTask.ts:124-125` 注释仍写「`readSession` 是低频
  调用（每轮每个相关会话一次）」，实际每轮主会话 3 次（触发集合 / 当前步骤 / 子代理活跃）。

prd 验收逐条（9 条，按当前 prd.md:25-35）：
1. 派子代理的步骤始终带「[子代理] 」、执行中追加「（执行中）」、结束后保留 — **PASS**：
   `stepNode` 常驻 + `active` 追加；`deriveGraph.spec.ts`「来源常驻…」、`specruneTask.spec.ts`
   「派发 check…来源常驻」；变异 2 红 2 条。
2. 运行实例页步骤状态反映进度（1.x done、当前 running） — **PASS（host 端 + 轮询逻辑）**：
   `run/latest` 现场建实例后 `followPatch` apply（`rpc/run.ts:344-352`）、`derived.ensure` 同步
   state 节点（`derived.ts:75-86`）、`apply` 只更新图内（`derived.ts:143-147`）、端到端
   `run/list` done/total 与 `run/load` done/running 测试绿；`pollRuns` 有测试。UI 未人工验证。
3. 主会话自己执行的步骤不误标 — **PASS**：R1-2 用例 + `own` 判断。
4. 派 `specrune_check` 出现 2.2、`specrune_implement` 出现 2.1、`specrune_research` 出现 1.2
   （按 `task create` 边界过滤） — **PASS**：派发/边界用例 + 真实日志本任务 2.1/2.2；任务 F 场景
   只画 1.0/1.4/2.1/2.2。
5. 命令信号 `task create`→1.0、`task start`→1.4、`finish`/`archive`→3.4、`git commit`→3.3
   （按边界过滤） — **PASS**：命令信号、旧命令边界、heredoc/引号不误判用例；真实日志本任务 1.0/1.4，
   无 3.3/3.4 误报。
6. 14 步信号覆盖表写入 prd/design，六步缺口明确 — **PASS**：`design.md:31-50` 完整表；六步
   （1.1/1.3/1.5/2.4/3.1/3.2）标为仅 `--step`；2.3 行与实现一致。
7. 只显示有证据的步骤：未触发调研不出现 1.2；触发集合空只画该阶段第一步 — **PASS**：独立脚本
   + `deriveGraph.spec.ts` 任务 F 场景 / 空触发三阶段；变异 1 红 13 条。
8. 状态文字与图标一致：done→已完成、running→执行中、pending→还没开始 — **PASS（措辞差异见 R3-2）**：
   `emptyStepText` done→`run.status.done`（「完成」）、running→「执行中」、pending→「还没开始」；
   图标 `STEP_ICON` 按同一 `status`；变异 3 红 2 条。
9. 既有测试 + 新增测试通过（基线失败除外） — **PASS**：两次全量均基线 3 条失败、2067 通过。

回归（任务 F）：
- 完成态保护（`follow/control` 对 completed/finish 返回 `blocked`）测试绿
  （`tests/host/graphDerived.spec.ts:835,858`）。
- 行按钮移除（`WorkflowRow` / `WorkflowList` / `HubWorkflows` 的 `onFollow` 删除）测试绿
  （`tests/client/workflowRow.spec.ts:41,61`、`followControls.spec.ts`、`launchFollow.spec.ts`）。
- 跟随标记 / 派生图列表 `status` / `running` 测试绿（`followTasks.spec.ts`、`triggerSessions.spec.ts`）。
- 全量除基线无新增失败；任务 F 的行为未被本任务改动破坏。

新 finding：

#### R3-1 · major · src/client/model/runSpans.ts:119-143
Evidence: Round 2 新增的补段循环在 `opened` 段落盘之前执行，同一步会补出两段。
- 补段循环只跳过 `steps.has(id)`；而 `steps` 只在 `close()` 时写入，`log` 里只有 `start`、
  还没 `done`/`failed`/`waiting` 的步骤在 `opened` 里，`steps` 里没有 → 补段循环先补一段，
  随后 `for (const [id, open] of opened)`（`runSpans.ts:147-155`）再 push 一段。
- 脚本复现（`/tmp/r3-check/span-overlap.mts`）：`state.nodes.a = { status: 'running',
  startedAt: T0 }`、`log = [{ at: T0, event: 'start', node: 'a' }]`、`status: 'running'` →
  `spans.steps.get('a')` = 两段完全相同的
  `{from: T0, to: T0+5min, status: 'running', open: true}`。
- 真实触发路径：普通实例的 `RunProgress.applyPatch` 改步骤为 `running` 时，`statusFields` 写
  `nodes[id].startedAt`（`src/shared/runState.ts:798`），同一 `now` 又 push `log` 的 `start`
  （`src/host/runs/runProgress.ts:289-320`）——普通实例的**当前执行步骤**同时满足「open 段」与
  「节点有 startedAt」，打开运行实例页会画两条重叠的 `.bar`（`OverviewTab` 的 `useSlots(parts.length)`
  也多一个槽位；键盘焦点 / `aria-label` 重复）。
- 测试缺口：`tests/client/runSpans.spec.ts` 的 open 段用例（`ask` / `test`）`nodes` 为空，
  没有「log 有 open 段 + 节点有 startedAt」的组合；全量测试绿说明发现不了。
- 派生实例（`state.log` 为空）不触发；这是对既有普通实例的回归，不是本任务验收 8 的核心路径。
- R3 open: 补段循环跳过 `opened.has(id)`（或把补段放到 `opened` 落盘之后），并补一条
  「log 有 open 段 + startedAt：只一段、不重复」的测试。属局部机械修复，本轮只写 ledger。

#### R3-2 · nit · src/client/ui/hub/runs/OverviewTab.tsx:38-41
Evidence: prd 验收 8 写「done→已完成」，实现 `emptyStepText('done')` 返回 `run.status.done`
（`src/client/i18n/run.ts:38` =「完成」）。语义与图标一致，且 `run.status.done` 是项目统一的步骤
状态文案（画布 / 展示 / 状态菜单共用）；改文案会波及全局。建议 lead 决定是否把验收措辞统一为
「完成」，不建议单独改这一处 i18n。不阻塞。

#### R3-3 · nit · src/host/deriveGraph.ts:10、src/host/specruneTask.ts:12、src/host/rpc/graph.ts:121、tests/host/graphDerived.spec.ts:220
Evidence: 这些注释 / 用例名仍写「按阶段补全」：
- `deriveGraph.ts:10`「图只画已触发（或按阶段补全）的步骤」；
- `specruneTask.ts:12`「一步都没触发时按任务事实的 phase 补全已完成的步骤（finish 全部、execute 到 2.1）」；
- `rpc/graph.ts:121`「现场生成只能按阶段补全（`shownSteps` 的空集合分支）」；
- `graphDerived.spec.ts:220` 用例名「派生图现场生成：按阶段补全的步骤…」（断言已是只画 2.1）。
实现已是「只画证据 / 空触发只画第一步」，建议顺手同步措辞。不阻塞。

#### R3-4 · nit · src/client/i18n/hub.ts:283,620
Evidence: `hub.runNotYet`（中英各一条）在 `GanttRow` 改用 `emptyStepText` 后不再被引用
（`grep -rn "hub.runNotYet" src/ tests/` 只剩 i18n 定义）；`hub.runNotStarted` 是现用键，两者文案
相同。死键可删，不阻塞。

未验证项：
- 真实 DSH 宿主中 `subagentActive` 的 `traceSession` descendants 与 2 分钟窗口：脚本用空
  descendants，无法复现真实子代理会话；「子代理结束后标记消失」的实际时间未观察（验收已改为
  常驻，标记不再依赖窗口）。
- `HubRuns` 的 5 秒轮询未在浏览器 / 画布人工验证（页面可见性、与 `useRun` 轮询叠加、列表闪烁）；
  `HubRuns` 的 effect 接线本身无测试。
- `run/latest` 现场建实例在真实模板视图（工作流中心直接开图）的 UI 呈现未人工验证；测试只覆盖
  host 断言。
- `tracked` 签名「实例被回收重建」路径由 `derived.remove()` 模拟，未在真实内存回收 / 重启路径触发。
- R3-1 的重复段未在真实运行中的实例上观察：现有 `.workflow-lite/runs` 的 15 个状态文件都是结束态
  （无 open 段），用脚本构造 open 段 + `startedAt` 复现；真实普通实例正在执行时应能触发。
- 窗口值 2 分钟仍无测试钉住（R2-2）；`implement.md:84` 的过时措辞未同步（R2-1）。
- 未做浏览器 / 画布人工点击验证；基线 3 条失败沿用 `implement.md` 记录，未在 clean HEAD 上复跑。

Candidate: red（新 finding R3-1 为 major：Round 2 补段修复对普通实例 open 段产生重复段，
有可复现脚本与测试缺口；R3-2~R3-4 为 nit。R1/R2 findings 已全部复核，R2-1/R2-2/R2-3/R2-4 保持
deferred）。

## Fix record — Round 3

> 纪律：未改 prd 验收条目（R3-2 的措辞统一在实现侧）；未 commit/push。

### R3-1（major）· runSpans 补段与 open 段重复

- **根因**：Round 2 的补段循环在 `opened` 落盘前执行，只跳过 `steps.has(id)`；普通实例的当前执行步骤
  同时有 `log` 的 `start`（在 `opened`）与 `nodes[id].startedAt`（同一 `now` 写两处）→ 补出一段，
  随后 `opened` 循环再 push 一段，画布上两条重叠的 bar。
- **修**：补段循环 `if (steps.has(id) || opened.has(id)) continue`。
- **测试**：`runSpans.spec.ts`「流水里有 start（open 段）且节点也有 startedAt：只一段，不重复补（R3-1）」。
- **变异**：删掉 `opened.has(id)` → 1 条红（killed）。

### R3-2（nit）· 「已完成」措辞统一

- prd 验收 8 已由主会话改为「done→已完成」；实现侧原来复用实例级 `run.status.done`（「完成」）。
- **修**：`emptyStepText('done')` 返回新 key `hub.runStepDone`（「已完成」/「Done」），与验收一致；
  通用 `run.status.done`（实例级状态）不动。
- **测试**：`runStatusText.spec.ts` 的 `emptyStepText('done') === 'hub.runStepDone'` 与 SSR 断言。
- **变异**：删掉 done 分支（落回 `run.status.done`）→ 2 条红（killed）。

### R3-3（nit）· 注释里的「按阶段补全」

- 统一为「只画有证据的步骤」：`deriveGraph.ts`（模块头、`firstStep`、`shownSteps`、`deriveDocument` 参数）、
  `specruneTask.ts`（模块头、`ensure` 注释）、`rpc/graph.ts`（nodeCount、graph/load 注释）、
  `graphDerived.spec.ts` 用例名，另同步 `deriveGraph.spec.ts` 的文件头与两处用例名。
- 保留两处否定说明（`workflowSteps.ts`「不再按阶段补全」、`specruneTask.ts`「不按阶段补全」）——它们是
  「为什么 signal 不算显式进度」的依据，语义准确。

### R3-4（nit）· `hub.runNotYet` 死键

- 删掉中英两份 `hub.runNotYet`（Round 2 起已由 `hub.runNotStarted` / `RUN_TEXT` 取代，无引用）。

### R2-1 残留 · implement.md

- 第 2 步改为「`via` 常驻「[子代理] 」、`active` 追加「（执行中）」」，与实现一致。

### 验证（Round 3 修复后）

- `pnpm --config.verify-deps-before-run=false test`：`Test Files 2 failed | 147 passed (149)`、
  `Tests 3 failed | 2068 passed (2071)`；失败恰为基线 `watchKit` 1 + `listView` 2。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1083 files. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- 变异 2 处（R3-1、R3-2）全部 killed；变异后源码 sha256 恢复一致。

## 用户决定 — 2026-12-02（Round 3 后）

主会话按 3 轮断路器停下询问，用户选择：**延长 1 轮**（review 预算 → 4 轮），验证 R3-1 修复后开第 4 轮 fresh check。此授权即第 4 轮的依据。

### Round 4 — 2026-12-02

Diff: `dsh-workflow-lite` 工作区 vs `HEAD`（`be3c3d5`，未提交）：30 个修改文件 + 7 个未跟踪文件
（`pollRuns.ts`、`followControls.ts`、`followControls.spec.ts`、`launchFollow.spec.ts`、
`pollRuns.spec.ts`、`runStatusText.spec.ts`、`workflowRow.spec.ts`）；`git diff --stat` =
30 files, 1477 insertions, 307 deletions。工作区同时包含上一个任务 F 与本任务改动（与 Round 1-3
相同）。本任务重点：`src/host/workflowSteps.ts`、`src/host/deriveGraph.ts`、
`src/host/specruneTask.ts`、`src/host/runs/derived.ts`、`src/host/rpc/run.ts`、`src/host/rpc/graph.ts`、
`src/client/ui/hub/runs/HubRuns.tsx`、`src/client/ui/hub/runs/pollRuns.ts`、
`src/client/ui/hub/runs/OverviewTab.tsx`、`src/client/model/runSpans.ts`、`src/shared/types.ts` 与
6 个测试文件。
Reviewer: specrune-check（signal-check-4，独立第 4 轮；用户授权延长 1 轮，见「用户决定」）
Candidate: green
New: R4-1, R4-2
Verified: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7, R1-8, R1-9, R1-10, R2-1, R3-1, R3-2, R3-4
Reopened: R3-3
Deferred: R2-2, R2-3, R2-4, R3-3, R4-1, R4-2

核查范围：
- 任务工件：`prd.md`（9 条验收）、`design.md`、`implement.md`、`check.jsonl`、`implement.jsonl`、
  `task.json`、`review.md`（Round 1-4 全部记录，含 Round 3 fix record 与「用户决定」）。
- `check.jsonl` 指定 `.specrune/spec/guides/quality-guidelines.md`（新函数必须有单测）；
  `implement.jsonl` 指定 `.specrune/spec/plugins/workflow-lite-bridge.md`（派生图与任务事实边界）。
  两份 spec 本轮重读，改动未违反「派生图不落盘」「消费者 inject、SpecRune 只 provide」「服务不承诺
  步骤进度」。
- 全量 `git diff HEAD`（30 文件）与 7 个未跟踪文件；重点本任务 11 个源文件与 6 个测试文件。
- 任务 F 的完成态保护、行按钮移除、跟随标记测试用于回归核对。
- 不相信 Round 1-3 的自报：R3-1 补段、R3-2~R3-4、R2-1 残留、四个用户反馈修复、prd 9 条验收
  均在本轮重新验证（含独立脚本与独立变异）。

命令结果（本机）：
- `pnpm --config.verify-deps-before-run=false test` 连续两次：两次均
  `Test Files 2 failed | 147 passed (149)`、`Tests 3 failed | 2068 passed (2071)`；失败恰为基线
  `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条
  （`/tmp/r4-check/test-run1.log`、`/tmp/r4-check/test-run2.log`）。与 Round 3 记录一致；新增/修改
  测试全绿。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：
  `Checked 1083 files in 270ms. No fixes applied.`（exit 0，`/tmp/r4-check/biome.log`）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0，
  `/tmp/r4-check/tsc.log`）。
- `git status --porcelain core/`：`dsh-workflow-lite` 空（exit 0）；SpecRune 仓库空（exit 0）。
  SpecRune 仓库只有两个任务目录未跟踪。
- 相关回归 12 个测试文件（`runSpans`、`runStatusText`、`pollRuns`、`workflowRow`、
  `followControls`、`launchFollow`、`deriveGraph`、`specruneTask`、`workflowSteps`、
  `graphDerived`、`followTasks`、`triggerSessions`）：`Test Files 12 passed (12)`、
  `Tests 217 passed (217)`（`/tmp/r4-check/regression.log`）。
- 变异恢复后 `shasum -a 256 -c /tmp/r4-check/sha-before.txt`：12 个文件全部 OK；`git status
  --porcelain` 与初始逐行一致（30 M + 7 ??）；`git diff --stat` 与初始一致
  （30 files, 1477 insertions, 307 deletions）。

变异验证（2 处，均独立施加、跑对应测试、恢复并核对 sha256）：

| 变异 | 目标 | 结果 |
|---|---|---|
| 1. 补段循环改回只跳过 `steps.has(id)`（删 `opened.has(id)`） | `src/client/model/runSpans.ts:123` | `tests/client/runSpans.spec.ts` **1 条红**：「流水里有 start（open 段）且节点也有 startedAt：只一段，不重复补（R3-1）」（`/tmp/r4-check/mut1.log`：`Tests 1 failed | 10 passed`）→ R3-1 修复被钉住 |
| 2. 删 `emptyStepText` 的 done 分支（落回 `RUN_TEXT.done`） | `src/client/ui/hub/runs/OverviewTab.tsx:41-42` | `tests/client/runStatusText.spec.ts` **2 条红**：`emptyStepText` 映射 + `OverviewTab` SSR 断言（`/tmp/r4-check/mut2.log`：`Tests 2 failed | 2 passed`）→ R3-2 修复被钉住 |

恢复后 `src/client/model/runSpans.ts`、`src/client/ui/hub/runs/OverviewTab.tsx` sha256 与变异前
一致；重跑 `runSpans.spec.ts` 11/11 绿（`/tmp/r4-check/after-restore.log`）。

独立复验（`node --experimental-strip-types` 直接 import 当前源码；真实会话日志
`/tmp/session-adeeeea0.jsonl` + 真实 `.specrune/workflow.md` 的 14 步）：
- 真实会话（任务 G 边界）`readTriggeredSteps` = `1.0(main,signal), 1.4(main,signal),
  2.1(subagent,signal), 2.2(subagent,signal)`；`readCurrentStep` = null；`shownSteps` =
  `1.0, 1.4, 2.1, 2.2`（2.1/2.2 `via: subagent`）。
- 任务 F 场景（1.0/1.4 main signal + 2.1/2.2 subagent signal）→ `1.0, 1.4, 2.1, 2.2`，
  **不出现 1.2**。
- 空触发：execute → `2.1`、plan → `1.1`、finish → `3.4`（只画阶段第一步）。
- 有调研触发（1.0/1.2/1.4/2.1）→ `1.0, 1.2, 1.4, 2.1`（有证据才画）。

逐条复核（对着当前 diff 重新验证，不沿用前三轮结论）：
- **R3-1 verified**：`runSpans.ts:122-123` 的补段循环是
  `if (steps.has(id) || opened.has(id)) continue`；`tests/client/runSpans.spec.ts:108-115` 有
  「log 有 start（open 段）+ `nodes[id].startedAt`：只一段」用例；变异 1 killed。补段循环仍在
  `opened` 落盘（`runSpans.ts:150-158`）之前，跳过 `opened` 后不再重复。
- **R3-2 verified**：`emptyStepText('done')` 返回 `hub.runStepDone`（`OverviewTab.tsx:39-44`）；
  `hub.runStepDone` 中英都存在（`src/client/i18n/hub.ts:275`「已完成」、`:612`「Done」）；
  `runStatusText.spec.ts:70,91` 钉住；变异 2 killed。通用 `run.status.done`（「完成」）未动，
  见 R4-2 的措辞范围说明。
- **R3-3 reopened（nit）**：`deriveGraph.ts:10`、`rpc/graph.ts:121`、
  `graphDerived.spec.ts:220` 三处已改成「只画有证据的步骤 / 只画阶段第一步」；但
  `src/host/specruneTask.ts:11-12` 的模块头仍写「一步都没触发时按任务事实的 `phase` 补全已完成的
  步骤（finish 全部、execute 到 2.1）」——实现是空触发只画该阶段第一步（`shownSteps` 的
  `firstStep` 分支），与 `ensure` 注释（`:169-170`「不按阶段补全」）冲突。Round 3 fix record 说
  「`specruneTask.ts`（模块头、`ensure` 注释）」已统一，实际模块头未改。属文档残留，无行为影响，
  deferred（nit）。
- **R3-4 verified**：`grep -rn "hub.runNotYet" src/ tests/` 无引用；中英两份键已删
  （`hub.ts` 的 diff 里各一条删除）。
- **R2-1 verified**：`prd.md:16` 已改为「**始终**带「[子代理] 」标记」；`implement.md:50` 已是
  `windowMs = 2min`；`implement.md:84`（第 2 步）已改为「`via` 常驻「[子代理] 」、`active` 追加
  「（执行中）」」。
- **R2-2 仍存在（保持 deferred，minor）**：`tests/host/workflowSteps.spec.ts:824` 用例名仍写
  「窗口外（默认 10 分钟）」，断言用 `SUBAGENT_WINDOW_MS` 跟常量走，没有
  `expect(SUBAGENT_WINDOW_MS).toBe(2 * 60 * 1000)`；把常量改回 10 分钟仍不会红。
- **R2-3 仍存在（保持 deferred，nit）**：`workflowSteps.ts:392-394` 注释仍写「只读 descendants 的
  事件，不读主会话自己」，实现会 `readSessionLog(query, sessionId)` 读主会话取任务边界时间。
- **R2-4 仍存在（保持 deferred，nit）**：`specruneTask.ts:124-125` 注释仍写「`readSession` 是低频
  调用（每轮每个相关会话一次）」，实际每轮主会话 3 次（触发集合 / 当前步骤 / 子代理活跃）。
- **R1-1~R1-10 verified（本轮复核）**：`stepNode` 的 `via === 'subagent'` 常驻前缀、`active` 追加
  「（执行中）」（`deriveGraph.ts:266-270`，`deriveGraph.spec.ts:385` 绿）；`own !== null` 时不标
  （`specruneTask.ts:181-188`，`specruneTask.spec.ts:507` 绿）；`subagentActive` 的 `since` 边界
  （`workflowSteps.ts:408-410,434`，边界用例绿）；`pollRuns` 3 条 fake-timer 测试（`HubRuns` effect
  接线仍无测试，未验证项）；`tracked` 签名 + `tracked.delete`（`specruneTask.spec.ts:668` 绿）；
  `runsCommand` 直接单测；`explicitShown` 已随 `shownSteps` 重写删除、行为按 req 7；
  `delegationStep` 的 `reviewed` 分支（`workflowSteps.ts:157-162,368-372`）；R1-9 用例名「验收 4」
  （`specruneTask.spec.ts:525`）；R1-10 注释两句。

四个用户反馈修复（本轮独立复核）：
- **只画证据（req 7）PASS**：`shownSteps` 触发集合非空只画触发项、空触发只画阶段第一步
  （`deriveGraph.ts:164-181`）；`deriveGraph.spec.ts:94-115` 的任务 F 场景 / 有证据只画证据 / 空
  触发三阶段绿；独立脚本同结果。
- **2.2 审查节点 PASS**：派发记录 `specrune_check → 2.2` 进触发集合（`workflowSteps.ts:157-162`）；
  任务 F 场景 `shownSteps` 含 2.2；`specruneTask.spec.ts:525` 派发 check 后图上出现 2.2；真实日志
  脚本含 2.2。现场生成（`rpc/graph.ts`、`rpc/run.ts`）走同一 `shownSteps`，空触发只画阶段第一步，
  不再用补全遮蔽派发步骤。
- **历史标记 PASS**：`stepNode` 对 `via === 'subagent'` 始终加「[子代理] 」；`active` 再追加
  「（执行中）」；`data.via` 只在来源/活跃时写（`deriveGraph.ts:262-283`）；
  `deriveGraph.spec.ts:385-408` 绿。
- **状态文字 PASS（核心；措辞见 R4-2）**：`emptyStepText` pending→「还没开始」、done→
  「已完成」、running/failed/skipped→`RUN_TEXT`；`runStatusText.spec.ts` 的纯函数映射 + SSR
  断言绿。

prd 验收逐条（9 条，按当前 `prd.md:25-35`）：
1. 派子代理的步骤始终带「[子代理] 」、执行中追加「（执行中）」、结束后保留 — **PASS**：
   `via` 常驻、`active` 追加；`deriveGraph.spec.ts:385`、`specruneTask.spec.ts:525`；R1-2 保证主会话
   自己的 `--step` 不误标。
2. 运行实例页步骤状态反映进度（1.x done、当前 running） — **PASS（host 端 + 轮询逻辑）**：
   `run/latest` 现场建实例后 `followPatch` apply（`rpc/run.ts:344-352`）、`derived.ensure` 同步
   state 节点（`derived.ts`）、`apply` 只更新图内节点、端到端 `run/list` / `run/load` / `graph/list`
   测试绿；`pollRuns` 有 3 条 fake-timer 测试。UI 未人工验证（未验证项）。
3. 主会话自己执行的步骤不误标 — **PASS**：`own !== null` 时不 `markActiveStep`
   （`specruneTask.ts:181-188`）；`specruneTask.spec.ts:507` 绿。
4. 派 `specrune_check` 出现 2.2、`specrune_implement` 出现 2.1、`specrune_research` 出现 1.2
   （按 `task create` 边界过滤） — **PASS**：`workflowSteps.spec.ts` 派发/边界用例；
   `specruneTask.spec.ts:525,573`；真实日志本任务 2.1/2.2；任务 F 场景只画 1.0/1.4/2.1/2.2。
5. 命令信号 `task create`→1.0、`task start`→1.4、`finish`/`archive`→3.4、`git commit`→3.3
   （按边界过滤） — **PASS**：`workflowSteps.ts:165-174` 的 `COMMAND_SIGNALS`；
   `workflowSteps.spec.ts` 命令信号 / 旧命令边界 / heredoc / 引号用例绿；真实日志本任务
   `1.0/1.4`，无 `3.3/3.4` 误报（脚本 triggered 无这两项）。
6. 14 步信号覆盖表写入 prd/design，六步缺口明确 — **PASS**：`design.md:31-50` 完整表；六步
   （1.1/1.3/1.5/2.4/3.1/3.2）标为仅 `--step`；2.3 行与 `delegationStep(reviewed)` 一致。
7. 只显示有证据的步骤：未触发调研不出现 1.2；触发集合空只画该阶段第一步 — **PASS**：
   `deriveGraph.spec.ts:94-115`；独立脚本任务 F 场景 / 空触发三阶段；变异 1（Round 3）曾 13 条红，
   本轮复核行为未回退。
8. 运行实例页/画布的状态文字与图标一致：done→已完成、running→执行中、pending→还没开始 —
   **PASS（核心）**：`emptyStepText` 与 `STEP_ICON` 按同一 `status`；done 无段写「已完成」、
   running 写「执行中」、pending 写「还没开始」；`runStatusText.spec.ts` 绿。画布 / 图例 / 步骤
   chip 的 done 仍用通用「完成」，字面差异见 R4-2（nit）。
9. 既有测试 + 新增测试通过（基线失败除外） — **PASS**：两次全量均基线 3 条失败、2068 通过；
   相关回归 12 文件 217 条全绿。

回归（任务 F）：
- 完成态保护：`tests/host/graphDerived.spec.ts:835`「任务已完成 / 已归档：暂停与继续都 blocked」
  绿（217 条回归包含该文件）。
- 行按钮移除：`tests/client/workflowRow.spec.ts`、`followControls.spec.ts`、
  `launchFollow.spec.ts` 绿（`launchFollow.spec.ts` 还钉住完成态下按钮禁用 / 只读提示的渲染绑定）。
- 跟随标记 / 派生图列表 `status` / `running`：`tests/host/followTasks.spec.ts`、
  `tests/host/triggerSessions.spec.ts` 绿。
- 全量除基线无新增失败；任务 F 的行为未被本任务改动破坏。

新 finding：

#### R4-1 · nit · tests/client/runStatusText.spec.ts:79
Evidence: 用例名「done 的步骤写「完成」、running 写「执行中」，不写「还没开始」」；实现与断言是
`hub.runStepDone`（「已完成」，`OverviewTab.tsx:42`、`hub.ts:275`），prd 验收 8 也写「done→已完成」。
断言用 key（`:70,91`），行为正确，仅用例名措辞落后于 Round 3 的文案统一。
- R4 deferred: 收尾前把用例名改成「已完成」即可；不影响验收行为。

#### R4-2 · nit · src/client/ui/hub/runs/CanvasTab.tsx:118,177,209、src/client/ui/hub/runs/OverviewTab.tsx:134,172,448
Evidence: prd 验收 8 的字面是「done→已完成」；`emptyStepText` 已按「已完成」修，但画布页签的计数 /
tooltip / 聚焦 chip、概览的统计 / 图例 / 步骤 chip 仍用 `RUN_TEXT[status]`（`runFace.ts:15` →
`run.status.done` =「完成」，`i18n/run.ts:38`）。即同一页面里 done 可能同时出现「已完成」（无段
文字）与「完成」（图例 / chip）。核心的「文字与图标一致」（都表示 done、勾）已满足；这是全局
`run.status.done` 文案是否统一的判断，R3-2 的裁决明确「通用 `run.status.done` 不动」。
- R4 deferred: 建议 lead 在收尾前裁决：统一 `run.status.done` 为「已完成」，或把验收 8 的措辞
  放宽为「完成」；不建议只改画布一处。不影响验收行为。

未验证项：
- 真实 DSH 宿主中 `subagentActive` 的 `traceSession` descendants 与 2 分钟窗口：脚本用空
  descendants，无法复现真实子代理会话；「子代理结束后标记消失」的实际时间未观察（验收已改为
  常驻，标记不再依赖窗口）。
- `HubRuns` 的 5 秒轮询未在浏览器 / 画布人工验证（页面可见性、与 `useRun` 轮询叠加、列表闪烁）；
  `HubRuns.tsx:168-172` 的 effect 接线本身无测试（SSR 不执行 `useEffect`），删掉
  `return pollRuns(...)` 不会红。
- `run/latest` 现场建实例在真实模板视图（工作流中心直接开图）的 UI 呈现未人工验证；测试只覆盖
  host 断言。
- `tracked` 签名「实例被回收重建」路径由 `derived.remove()` 模拟，未在真实内存回收 / 重启路径触发。
- R3-1 的重复段未在真实运行中的实例上观察：现有 `.workflow-lite/runs` 状态文件都是结束态（无 open
  段），用脚本 / 测试构造「open 段 + `startedAt`」复现；变异 1 证明测试能抓住回归。
- 窗口值 2 分钟仍无测试钉住（R2-2）；`implement.md` 已同步，`prd.md:16` 已同步（R2-1）。
- R3-3 的模块头残留、R4-1 / R4-2 的措辞由 lead 在收尾前裁决；本轮不改代码。
- 未做浏览器 / 画布人工点击验证；基线 3 条失败沿用 `implement.md` 的记录，未在 clean HEAD 上复跑。

Candidate: green（R3-1 修复被测试与变异钉住；R3-2/R3-4/R2-1 verified；R3-3 仅模块头注释残留
（nit）并 deferred；R2-2 minor、R2-3/R2-4 nit 保持 deferred；新 finding R4-1/R4-2 均为 nit 并
deferred。无新 blocker/major，所有 finding 终态。）

## Verdict

**Round 4 — Verdict: green**（主会话确认，2026-12-02）。R3-1 已 verified（opened 去重 + 测试 + 变异红）；R3-2/R3-4/R2-1 verified；R3-3 残留（specruneTask 模块头）与 R4-1/R4-2 nit 由主会话收尾时修；R2-2/R2-3/R2-4 deferred。真机验证待宿主重启。

## Fix record — Round 5（重启后现场生成带会话，用户反馈）

> 纪律：未改 prd 验收条目（需求 8 已由 lead 写入）；未 commit/push。

### 现象与根因

- 重启后打开任务 G 的图只有 2.1，任务 F 的实例也只剩 2.1（0/1）。
- 根因：`graph/load` / `run/latest` 在**实例不存在**时现场生成，用空触发集合
  （`shownSteps(task.steps, [], phase)`）→ 只画 phase 第一步；带触发集合的 `ensure` 要等主会话
  下一轮 assemble 才跑，用户打开画布时还没跑。

### 修复

1. **`rpc/graph.ts` 的 `graph/load` 派生分支**：payload 加可选 `session`；有会话 →
   `readTriggeredSteps(deps.sessionQuery?.(), session)` + `shownSteps`；无会话 → 空集合回退。
   实例已存在时仍优先用实例的 document（ensure 建的，已含触发集合）。
2. **`rpc/run.ts` 的 `run/latest` 派生分支**：同样加可选 `session`；现场建实例的图用会话触发集合。
   初始进度仍按 phase 第一步（`followPatch(..., null)`），下一轮 `ensure` 再推进。
3. **请求类型**：`GraphLoadRequest.session?`、`RunLatestRequest.session?`（`src/shared/wire/`）。
4. **客户端**：新增 `withSession(payload, session)`（`src/client/rpc.ts`，无会话原样返回）；
   - `useWorkflow(rpc, t, prefer?, session?)`：4 处 `graph/load` 用 `withSession({ name }, sessionRef.current)`
     （session 放 ref，换会话不重挂加载/保存闭包）；`WorkflowView` 传 `props.session`。
   - `useLatestOutputs(rpc, workflow, doc, quiet, session?)`：`run/latest` 用 `withSession`，effect 依赖加 `session`。
   - `useCanvasDisplay({ …, session })`：透传给 `useLatestOutputs` 与按需的 `want`；`WorkflowView` 传 `props.session`。
   - `useDisplayStats`（`run/stat`，实例视图）不需要 session：实例 id 已知。

### 测试

- `graphDerived.spec.ts`「带 session 现场生成：用会话的触发集合」：F 场景
  （create/start/implement/check）→ 图 `1.0/1.4/2.1/2.2`；无 session 的既有用例仍回退 `2.1`。
- `graphDerived.spec.ts`「run/latest 带 session：现场建实例的图含会话触发集合」：图 4 步，
  初始状态 2.1 running、2.2 pending。
- `tests/client/withSession.spec.ts`：有会话带 session、无会话/空串原样返回。
- **限制**：`useWorkflow` / `useLatestOutputs` 是 hook，SSR 测不到 `useEffect` 里的 RPC 调用；
  接线由 `withSession` 单测 + payload 类型（含 `session?`）+ 调用点代码保证（与 R1-4 的轮询接线同一限制）。

### 验证（Round 4 修复后）

- `pnpm --config.verify-deps-before-run=false test`：`Test Files 2 failed | 148 passed (150)`、
  `Tests 3 failed | 2072 passed (2075)`；失败恰为基线 `watchKit` 1 + `listView` 2。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1084 files. No fixes applied.`（exit 0）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0）。
- 变异 3 处全部 killed：`graph/load` 忽略 session（1 红）、`run/latest` 忽略 session（1 红）、
  `withSession` 不传 session（1 红）；变异后源码 sha256 恢复一致。

### Round 5 — 2026-12-02

Diff: `dsh-workflow-lite` 工作区 vs `HEAD`（`be3c3d5`，分支 `feat/specrune-derived-graph`，未提交）：
37 个修改文件 + 8 个未跟踪文件（`pollRuns.ts`、`followControls.ts`、`pollRuns.spec.ts`、
`followControls.spec.ts`、`launchFollow.spec.ts`、`runStatusText.spec.ts`、`workflowRow.spec.ts`、
`withSession.spec.ts`）；`git diff --stat` = 37 files, 1655 insertions, 328 deletions。工作区同时包含
上一个任务 F（完成态保护 / 行按钮）与本任务改动（与 Round 1-4 相同）。本任务 Round 5 修复重点：
`src/host/rpc/graph.ts`、`src/host/rpc/run.ts`、`src/shared/wire/graph.ts`、`src/shared/wire/run.ts`、
`src/client/rpc.ts`、`src/client/app/useWorkflow.ts`、`src/client/app/useDisplayStats.ts`、
`src/client/ui/shell/workflowView/useCanvasDisplay.ts`、`src/client/ui/shell/WorkflowView.tsx`、
`tests/host/graphDerived.spec.ts`、`tests/client/withSession.spec.ts`。
Reviewer: specrune-check（signal-check-5，独立第 5 轮；用户授权第 5 轮，验证反馈「重启后图只剩 2.1」的修复）
Candidate: green
New: R5-1, R5-2, R5-3
Verified: R3-3, R4-1；R1-1~R1-10、R2-1、R3-1、R3-2、R3-4 按当前 diff 重新复核仍成立
Deferred: R2-2, R2-3, R2-4, R4-2, R5-1, R5-2, R5-3

核查范围：
- 任务工件：`prd.md`（10 条需求 + 10 条验收）、`design.md`（含一点八「现场生成带会话」）、
  `implement.md`（第 1.8 步）、`check.jsonl`、`implement.jsonl`、`task.json`、`review.md`
  （Round 1-5 全部记录与 Round 5 fix record）。
- `check.jsonl` 指定 `.specrune/spec/guides/quality-guidelines.md`（新函数必须有单测）：
  `withSession` 有单测；`sessionRunning` 有 3 条 `graph/list` 测试。`implement.jsonl` 指定
  `.specrune/spec/plugins/workflow-lite-bridge.md`：本轮改动只经 `deps.sessionQuery` 读会话事件
  （消费者 inject、SpecRune 只 provide），派生图仍不落盘、不写图副本，未违反契约。
- 全量 `git diff HEAD`（37 文件）与 8 个未跟踪文件；本轮重点 9 个源文件 + 2 个测试文件。
- 任务 F 的完成态保护、行按钮移除、跟随标记测试用于回归核对。
- 不相信 Round 5 fix record 的自报：`graph/load` / `run/latest` 的 session 分支、`withSession`、
  客户端 6 个调用点（4 处 `graph/load` + 2 处 `run/latest`）、两组新测试、prd 10 条验收均在
  本轮重新验证（独立脚本 + 独立变异）。

命令结果（本机）：
- `pnpm --config.verify-deps-before-run=false test` 连续两次：两次均
  `Test Files 2 failed | 148 passed (150)`、`Tests 3 failed | 2072 passed (2075)`；失败恰为基线
  `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条
  （`/tmp/r5-check/test-run1.log`、`/tmp/r5-check/test-run2.log`）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：
  `Checked 1084 files in 273ms. No fixes applied.`（exit 0，`/tmp/r5-check/biome.log`）。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：无输出（exit 0，
  `/tmp/r5-check/tsc.log`）。
- `git status --porcelain core/`：`dsh-workflow-lite` 无 `core/` 目录（exit 0）；SpecRune 仓库空
  （exit 0）；SpecRune 只有两个任务目录未跟踪。
- 相关回归 14 个测试文件（`graphDerived`、`deriveGraph`、`specruneTask`、`workflowSteps`、
  `followTasks`、`triggerSessions`、`triggers`、`runSpans`、`runStatusText`、`pollRuns`、
  `workflowRow`、`followControls`、`launchFollow`、`withSession`）：`Test Files 14 passed (14)`、
  `Tests 308 passed (308)`（`/tmp/r5-check/regression.log`）。

独立复验（真实会话 live + 真实任务目录；`node --experimental-strip-types` 直接 import 当前源码，
`/tmp/r5-check/verify.mts`、`verify2.mts`、`verify3.mts`、`verify4.mts`）：
- 真实主会话 `session-adeeeea0-b7df-4dda-919f-59fbbb526328`（live 压缩日志 4711 事件；任务 G 的
  `task create` 在事件 4308 / 2026-12-01T17:33:46.831Z，任务 F 的边界切在它之前），用真实
  `.specrune/workflow.md` 的 14 步与真实任务目录跑 `dispatchGraph` / `dispatchRun`。
- 任务 F 边界：`readTriggeredSteps` = `1.0(main,signal), 1.4(main,signal), 2.1(subagent,signal),
  2.2(subagent,signal)`；`shownSteps` = `1.0, 1.4, 2.1[子], 2.2[子]`。
- 任务 G 边界：同上（triggered 4 项、shown 4 项；不出现 1.2、不出现 2.3）。
- `graph/load` 任务 G 带 session（实例不存在）→ `1.0, 1.4, 2.1, 2.2` + 4 个资源节点
  （`task-prd/task-design/task-implement/task-review`）；无 session → `2.1` + 资源（回退 phase 第一步）。
- 实例已建（`DerivedRuns.ensure` 的 4 步图）→ 带 / 不带 session 都返回 4 步（优先实例 document，
  「实例未建/已建均可」两面都验到）。
- `run/latest` 带 session（实例不存在）→ 图 4 步；state = `1.0 done、1.4 done、2.1 running、
  2.2 pending`（与 fix record 一致）。
- 重启模拟（新 `DerivedRuns` + `graph/load` 带 session）→ 4 步；`graph/load` 不建实例
  （`derived.has(id) === false`）。
- 真实图上 `2.1` / `2.2` 的 `data.via === 'subagent'`、description 以「[子代理] 」开头；
  `1.0` / `1.4` 不带（历史标记常驻）。
- 空触发（无 session）只画 2.1；带 session 的任务 F / G 都不画 1.2（只画证据）。

变异验证（3 处，均独立施加、跑对应测试、恢复并核对 sha256）：

| 变异 | 目标 | 结果 |
|---|---|---|
| 1. `graph/load` 忽略 session（triggered 恒空） | `src/host/rpc/graph.ts:126` | `tests/host/graphDerived.spec.ts` **1 条红**：「带 session 现场生成：用会话的触发集合」（`1 failed | 41 passed`，`/tmp/r5-check/mut1.log`） |
| 2. `run/latest` 忽略 session | `src/host/rpc/run.ts:347` | 同文件 **1 条红**：「run/latest 带 session：现场建实例的图含会话触发集合」（`1 failed | 41 passed`，`/tmp/r5-check/mut2.log`） |
| 3. `withSession` 不传 session（恒返回 payload） | `src/client/rpc.ts` | `tests/client/withSession.spec.ts` **1 条红**：「有会话：payload 带上 session」（`1 failed | 1 passed`，`/tmp/r5-check/mut3.log`） |

恢复后 `shasum -a 256 -c /tmp/r5-check/sha-before.txt` 三个文件全部 OK；`git status --porcelain`
与 `git diff --stat` 与变异前逐行一致（37 M + 8 ??；37 files, 1655 insertions, 328 deletions）。

逐条复核（prd 10 条，按当前 `prd.md:28-37`）：
1. 派子代理的步骤始终带「[子代理] 」、执行中追加「（执行中）」、结束后保留 — **PASS**：
   `stepNode` 对 `via === 'subagent'` 常驻前缀、`active` 再追加（`deriveGraph.ts:262-283`，
   `deriveGraph.spec.ts:385`）；真实图 2.1/2.2 带 via 与前缀；主会话 `own !== null` 时不标
   （`specruneTask.ts:181-188`，`specruneTask.spec.ts` 用例绿）。
2. 运行实例页步骤状态反映进度 — **PASS（host 端）**：`ensure → advance → run/list` 的 done/total、
   `run/load` 的 done/running 端到端测试绿（`graphDerived.spec.ts`「端到端」）；`run/latest` 现场
   实例 state 正确（本轮脚本）。UI 未人工验证（见未验证项）。
3. 主会话自己执行的步骤不误标 — **PASS**：`own !== null` 时 `markActiveStep` 不执行；对应用例绿。
4. 派发记录 2.1 / 2.2 / 1.2（按 `task create` 边界） — **PASS**：真实会话触发集合 2.1/2.2；
   `workflowSteps.spec.ts` 派发 / 边界用例、`specruneTask.spec.ts` 2.1/2.2/2.3 用例绿。
5. 命令信号 1.0 / 1.4 / 3.4 / 3.3（按边界） — **PASS**：真实会话 1.0/1.4，无 3.3/3.4 误报；
   `runsCommand` 段首 / heredoc / 引号用例绿。
6. 14 步覆盖表写入 prd/design、六步缺口明确 — **PASS**：`design.md:31-50` 完整表；1.1/1.3/1.5/
   2.4/3.1/3.2 标「仅 `--step`」；2.3 行与 `delegationStep(reviewed)` 一致。
7. 只显示有证据的步骤 — **PASS**：真实任务 F/G 不出现 1.2；无 session 只画 2.1；
   `deriveGraph.spec.ts:94-115` 任务 F 场景 / 有证据 / 空触发三阶段绿。
8. 运行实例页/画布状态文字与图标一致 — **PASS（核心）**：`emptyStepText` pending→「还没开始」、
   done→「已完成」、running→「执行中」（`OverviewTab.tsx:39-44`）；`runStatusText.spec.ts` 绿。
   通用 `run.status.done`（「完成」）的图例 / chip 文案见 R4-2（nit，仍 deferred）。
9. 现场生成带会话 — **PASS**：`graph/load` / `run/latest` 的可选 session 分支、无 session 回退
   2.1、实例优先（本轮独立复验 + 变异 1/2）；客户端 4 处 `graph/load` 与 2 处 `run/latest` 都经
   `withSession`（`useWorkflow.ts:239,340,455,626`；`useDisplayStats.ts:150`；
   `useCanvasDisplay.ts:93`）；`WorkflowView.tsx:147,254` 传 `props.session`；`useDisplayStats`
   本身走 `run/stat`（实例 id，不需要 session）。
10. 既有测试 + 新增测试通过（基线失败除外） — **PASS**：两次全量均基线 3 条失败、2072 通过；
    新增 4 条（graph/load 1、run/latest 1、withSession 2）；回归 14 文件 308 条全绿。

回归（用户反馈四项 + 任务 F）：
- **只画证据**：真实任务 F/G 的图 = 1.0/1.4/2.1/2.2，无 1.2；`deriveGraph.spec.ts:94-115` 绿。
- **2.2 审查节点**：真实图含 2.2（派发记录），`specruneTask.spec.ts:525` 绿。
- **历史标记**：真实图 2.1/2.2 带 `data.via` 与「[子代理] 」；`deriveGraph.spec.ts:385` 绿。
- **状态文字**：`emptyStepText` + `runStatusText.spec.ts` 绿；R3-1 的补段去重仍在
  （`runSpans.ts:122-123` 的 `steps.has(id) || opened.has(id)`，`runSpans.spec.ts:108` 绿）。
- **任务 F**：完成态保护「任务已完成 / 已归档：暂停与继续都 blocked」绿；行按钮
  「行上不再有暂停 / 继续按钮」、`launchFollow.spec.ts` 的完成态只读提示与 running 映射、
  `followControls.spec.ts` 绿；`followTasks` / `triggerSessions` 绿。
- 全量除基线无新增失败；任务 F 的行为未被本任务改动破坏。

旧 finding 复核（按当前 diff）：
- **R3-3 verified**：`specruneTask.ts:11-14` 模块头已改为「一步都没触发时按任务事实的 `phase`
  只画该阶段第一步（plan→1.1、execute→2.1、finish→3.4）」，与 `shownSteps` 一致。
- **R4-1 verified**：`tests/client/runStatusText.spec.ts:79` 用例名已改为「done 的步骤写
  「已完成」…」，与实现 / 验收 8 一致。
- **R2-2 仍存在（保持 deferred，minor）**：`tests/host/workflowSteps.spec.ts:824` 用例名仍写
  「窗口外（默认 10 分钟）」，常量是 2 分钟；断言跟 `SUBAGENT_WINDOW_MS` 走，没有
  `expect(SUBAGENT_WINDOW_MS).toBe(2 * 60 * 1000)`。
- **R2-3 仍存在（保持 deferred，nit）**：`workflowSteps.ts:392-394` 注释仍写「只读 descendants
  的事件，不读主会话自己」，实现会读主会话取任务边界时间。
- **R2-4 仍存在（保持 deferred，nit）**：`specruneTask.ts:125` 注释仍写「`readSession` 是低频调用
  （每轮每个相关会话一次）」，实际每轮主会话 3 次。
- **R4-2 仍存在（保持 deferred，nit）**：`CanvasTab.tsx:118,177,209` 与
  `OverviewTab.tsx:134,172,448` 的图例 / chip 仍用 `RUN_TEXT`（`run.status.done` =「完成」），
  与 `emptyStepText` 的「已完成」字面不同；核心「文字与图标一致」满足，等 lead 裁决是否统一
  全局文案。
- **R1-1~R1-10、R2-1、R3-1、R3-2、R3-4 verified（本轮复核）**：`stepNode` 的 via/active 分离
  （`deriveGraph.ts:266-283`）；`own !== null` 不标（`specruneTask.ts:181-188`）；
  `subagentActive` 的 `since` 边界（`workflowSteps.ts:408-410,434`）；`pollRuns` 3 条 fake-timer
  测试（`HubRuns` effect 接线仍无测试，未验证项）；`tracked` 签名 + `tracked.delete`
  （`specruneTask.ts:147-149,196-197`）；`runsCommand` 直接单测；`delegationStep` 的 `reviewed`
  分支；R1-9 用例名「验收 4」；R1-10 注释两句；`hub.runNotYet` 无引用；`emptyStepText` 的
  done→`hub.runStepDone`。

新 finding：

#### R5-1 · minor · src/host/rpc/run.ts:351-355
Evidence: `run/latest` 带 session 现场建实例时没有把 session 传给 `DerivedRuns.ensure`
（只传 `workflow` / `document` / `cwd`）→ 实例的 `session` 是 `undefined`。`useRuns` 的
`run/list` 走 `{ session }`（不带 `all`），`DerivedRuns.list` 对 `instance.session !== session`
的实例直接跳过 → 本会话的运行实例列表看不到它；只有 `all: true`（`workflowRuns.ts` 的
「最近执行」）能看到。独立脚本（`/tmp/r5-check/verify2.mts`）：`run/latest` 带 session 后
`run/list` = 0 行、实例 `summary.session` = `undefined`、`all: true` = 1 行。
重启后模板视图打开派生图会先走 `run/latest`（`useLatestOutputs` 立即 poll）→ 运行实例页的
本会话列表里没有这个实例，直到下一次 `specrune-task` 通知（`ensure` 传 session）把它认领。
属 Round 4 引入的现场建实例路径，本轮新增的 session 参数没往下传；不影响验收 9（图本身正确），
验收 2 的 ensure 路径不受影响。
- R5 deferred: 建议 `ensure({ …, session })`（一行）；是否要让「浏览者会话」拥有实例由 lead
  裁决。不影响本轮 green。

#### R5-2 · minor · src/host/rpc/graph.ts:98
Evidence: `graph/list` 的派生条目在没有实例时用 `shownSteps(task.steps, [], phase).length`（=1），
而同一时刻 `graph/load` 带 session 现场生成是 4 步（独立脚本 `verify2.mts`：nodeCount=1 vs 图
`1.0/1.4/2.1/2.2`）。`GraphListRequest` 没有 session，客户端 `graph/list` 也不带；重启后
（实例未建）工作流列表显示「1 步」，打开却是 4 步，直到 `specrune-task` 的 `ensure` 建出实例
（之后 nodeCount 走实例图 = 4）。这与 `graph.ts:91-92` 注释「步数按实际画出来的图给」及上一任务
R1-2 的意图不一致；不是验收 9 的硬指标。
- R5 deferred: 要么给 `graph/list` 加可选 session（wire 变更），要么接受「实例未建时步数是下界」
  并在注释 / 工件里写明；属接口判断，交给 lead。

#### R5-3 · nit · src/host/rpc/graph.ts:124-126
Evidence: 实例已存在时 `current` 非空，`triggered` 仍会读会话（`readTriggeredSteps` 读主会话 +
全部 descendants；实测 34 个子会话、每个 800 条事件约 8-11ms 纯 JS，不含 `readSession` 的 RPC
开销），结果被 `current ?? …` 丢弃。`graph/load` 在窗口 focus 时也会走一次。
- R5 deferred: 建议 `current === undefined && session !== undefined` 才读；无行为影响。

未验证项：
- 客户端接线（`useWorkflow` 的 4 处 `withSession`、`useLatestOutputs` / `useCanvasDisplay` 的
  session 传递）没有测试钉住：hook 的 effect 在 SSR / node 测试环境不执行；删掉 `useWorkflow`
  里的 `withSession` 不会红（与 R1-4 的 `HubRuns` 接线同一限制）。payload 类型（`session?`）+
  `withSession` 单测 + 代码审阅是当前证据。
- 真实 DSH 宿主里的 `traceSession` descendants 与 2 分钟窗口未复现（脚本用空 descendants；
  live 日志是主会话快照，不含子会话）。
- 浏览器 / 画布人工验证未做（重启后打开任务 G 的图、运行实例页 5 秒刷新、模板视图「上次执行」）。
- 跨会话打开派生图（实例未建）用调用方会话的触发集合；新会话首次打开会退回 2.1（与 prd
  「调用方带会话」一致，记录为限制）。
- 基线 3 条失败沿用 `implement.md` 记录，未在 clean HEAD 上复跑。

Candidate: green（`graph/load` / `run/latest` 的 session 分支被测试 + 3 处变异钉住；真实会话
F/G 边界与「实例未建/已建」两面独立复验；R3-3 / R4-1 已 verified；R2-2 minor、R2-3/R2-4/R4-2 nit
保持 deferred；新 finding R5-1/R5-2 minor、R5-3 nit 均 deferred。无新 blocker/major，所有 finding
终态。）

## Verdict

**Round 5 — Verdict: green**（主会话确认，2026-12-02）。现场生成带会话 verified（真实会话复验：任务 F/G 图 `1.0/1.4/2.1/2.2`，无 session 回退 2.1）；R3-3/R4-1 verified；R5-1/R5-2 minor、R5-3 nit deferred（R5-1 一行修由收尾处理）。真机验证待宿主重启。
