# Review ledger — 派生图按任务阶段补全已完成步骤

核查对象：`/Users/Dae/Downloads/codes/dsh-workflow-lite`，分支 `feat/specrune-derived-graph`
（未提交，基于 `2de2ac5`），8 个文件（4 个 src + 4 个测试）。
任务：`.specrune/tasks/12-01-derived-graph-phase-progress/`。

## Findings

### R1-1 · major · src/host/workflowSteps.ts:272-284
Evidence: 子会话的 `--step` 没有任务归属。`readTriggeredSteps` 把 `traceSession` 追到的**全部**
descendants（`workflowSteps.ts:253-260`，`descendantIds` 深度优先、只按会话 id 去重）各自的
`sessionSteps` 并进来；而 `sessionSteps`（`workflowSteps.ts:202-223`）对每个子会话用
`taskBoundary(events)` 找边界——子会话里通常没有 `specrune task create` / `task start`，边界回
`-1`，于是**该子会话历史上所有** `--step` 都被算进当前任务。`traceSession` 返回的是该会话
**有史以来**的全部 descendants（harness `packages/session-query/session-query/src/tracing.ts:113-173`，
只按 `parentSession` 建树），不按任务/时间过滤。
真实会话可复现（本机
`~/.dsh/sessions/--Users-Dae-Downloads-codes-SpecRune--`，用改动后的函数直接跑真实日志）：
父会话 `session-72919630-b89a-4f59-922a-c283e52e0054` 有 29 个 descendants，其中子会话
`6de3fc19-8440-4418-9427-6a7a10e3cae6`（创建于 2026-11-15T04:06Z）真实执行过
`specrune context --mode phase --step 2.3`；该父会话最近一次 `specrune task create` 是
2026-11-17T14:09Z（即子会话属于**上一个任务**）。结果：`triggered = ['2.1','2.3']`，
`shownSteps` 在 plan / execute / finish 三个阶段都只画 `2.1,2.3`（finish 不是 14 步）。
这与 design.md §二点五「只聚合当前会话的 descendants；别的会话的任务不混入」以及
`workflowSteps.ts:250-251` 注释的承诺相反；测试只覆盖「子会话属于当前任务」的 happy path，
没有任务切换 + 旧子会话的用例。
建议：给子会话步骤加任务归属（例如只取 `header.createdAt` 晚于主会话最近一次 `task create`
事件时间的 descendants，或用派发提示词里的任务路径认领），并补一条「旧任务的子代理步骤不得
并入新任务」的回归测试。属于判断类改动，留主会话/实施轮处理。
- **R1 fix（Round 1，未 verified）**：子会话的 `--step` 加任务归属。`stepsFrom(log, since)` 的起点取
  `max(会话自己的 task create/task start 时间, 主会话最近一次任务命令的时间)`；子代理一般没有自己的边界，
  只有 `since` 能证明归属，**没有 `time` 的事件证明不了就不收**。`childSessionIds` 另按
  `header.createdAt < since` 先挡一层（不读日志）：预过滤省 IO，事件时间是正确性兜底。
  测试：`tests/host/workflowSteps.spec.ts` 的「子代理的任务归属（R1-1）」6 条（换任务不并入、预过滤放行时按
  事件时间判、子会话边界更晚用它、子会话边界更早仍用 since、创建时间早于起点不读日志、无 `time` 不并入）。
  变异：去掉事件级时间过滤 → 3 failed；去掉 `createdAt` 预过滤 → 1 failed；`own ?? since`（不取 max）→
  1 failed；三次恢复后 `shasum -a 256` 一致。
  真实复现（只读，`~/.dsh/sessions/--Users-Dae-Downloads-codes-SpecRune--`）：`session-72919630-…`
  （29 descendants，本任务 `task create` = 2026-11-17T14:09:59Z）修复前 `triggered=['2.3','2.1']`、
  修复后 `['2.1']` —— 11-15 那个旧子会话的 2.3 不再并入。
- R1 open: 2026-12-01
- R2 verified: 独立复现一致（见 Round 2「真实复现」）：`session-72919630-…` 主会话 boundary =
  2026-11-17T14:09:59.166Z 的 `task create`，29 descendants 中 25 个被 `createdAt` 预过滤、
  4 个本任务子会话读了日志且都无 `--step`；新版 `triggered=['2.1']`，旧逻辑（全部 descendants +
  各自 `taskBoundary`、无时间过滤）为 `['2.1','2.3']`，2.3 确来自 11-15 子会话 `6de3fc19-…`
  （真实跑了 2.1/2.2/2.3，贪婪匹配取最后一个）。代码复核：`stepsFrom` 起点
  `max(own, since)`（`workflowSteps.ts:226-244`）、`floor !== null` 时无 `time` 事件不收
  （`:235`）、`childSessionIds` 的 `createdAt >= since` 预过滤（`:286`）均存在。
  变异 F/G/H 全部复现（3/1/1 failed），恢复后 sha256 一致。R1-1 关闭。

### R1-2 · minor · src/host/deriveGraph.ts:113-131
Evidence: `currentStep` 在正常路径下**不可达**，`execute` 的「到当前步骤」实际上永远等于
「到 2.1」。`shownSteps` 只在触发集合为空时才走 `completedSteps`（`deriveGraph.ts:145-148`），
而 `readCurrentStep`（`workflowSteps.ts:170-191`）与 `readTriggeredSteps` 的主会话部分
（`sessionSteps`）用**同一个** `taskBoundary` 扫**同一批**主会话事件：只要 `currentStep` 非空，
主会话就至少有一个 `--step`，触发集合必非空，`shownSteps` 提前返回、根本不看 `currentStep`。
`graph.ts:85,112` 的 fallback 更是直接传 `null`。因此 design.md 表格里 `execute`「1.0 到当前
步骤」的分支在正常运行时不可达，PRD 验收 2 的「到当前步骤」实际是空条件（永远走「无则 2.1」）。
变异验证：把 execute 的终点夹到 2.1（变异 D）、以及 `specruneTask.ts:158` 改回传 `null`
（变异 E），4 个相关测试文件 97 条用例**全绿**——说明该参数既无生产效果也无测试钉住。
建议：要么按 scope discipline 简化掉这个参数（`execute` 就是 1.0–2.1），要么让它在触发集合非空
时也生效（会与 PRD 要求 3「有 --step 只画已触发」冲突，需要改 PRD/design），并补一条能钉住
「execute 到 currentStep（>2.1）」的测试。
- **R1 fix（Round 1，未 verified）**：按建议删掉 `shownSteps` 的 `currentStep` 参数（`completedSteps(steps, phase)`），
  `execute` 固定补到 `2.1`；`specruneTask.ensure` 恢复「先 `readTriggeredSteps`、后 `readCurrentStep`」的原顺序；
  `graph/list` / `graph/load` 的 fallback 不再传 `null`。`completedSteps` 的注释写明这里为什么不读当前步骤
  （读得到 ⇒ 触发集合非空 ⇒ 不走这条分支）。测试：`tests/host/deriveGraph.spec.ts` 的「execute + 空触发：从
  1.0 到 execute 的第一个步骤（2.1）」与「execute + 空触发：只到 2.1，2.2 及之后不画」。变异：`execute` 改回
  只补第一步（`steps.slice(0, 1)`）→ 6 failed（上一轮同一变异 97 全绿）。
- R1 open: 2026-12-01
- R2 verified: `shownSteps` 确为三参数（`deriveGraph.ts:129-139`），`execute` 固定补到
  `EXECUTE_FIRST_STEP = '2.1'`（`:106,115-123`），`graph/list` / `graph/load` 的 fallback 只传
  `(steps, [], phase)`（`rpc/graph.ts:85,112`）；`specruneTask.ensure` 的调用顺序与 HEAD 逐行一致
  （`readTriggeredSteps` → `shownSteps` → `deriveDocument` → `ensure` → `readCurrentStep`，
  `specruneTask.ts:153-169`），diff 未动顺序。变异 I（`execute` 只补 `steps.slice(0, 1)`）→
  **6 failed**（deriveGraph 3 + specruneTask 1 + graphDerived 2），与 R1 fix 记录一致；恢复后
  sha256 一致。`currentStep` 参数已删、测试钉住「execute 到 2.1」，R1-2 关闭。
  遗留的产物文字不同步见 R2-2。

### R1-3 · minor · src/host/workflowSteps.ts:253-260
Evidence: 每轮通知的会话读取量随 descendants 数线性放大。桥接规范
（`.specrune/spec/plugins/workflow-lite-bridge.md` §zero-impact）写明 `assemble` **每轮都
notify**，`specruneTask.ensure` 每次通知都调 `traceSession`（harness 里先
`corpus.listSessions()` 列全量会话）+ 对每个 descendant **串行** `readSession`（`for...of` +
`await`，`workflowSteps.ts:278-282`）。真实数据：父会话
`session-005a53b0-9ac2-4f90-8a67-cee5e8aa6154` 有 **67** 个 descendants、日志压缩后 19.3 MB，
仅 zstd 解压 + JSON.parse 实测 **602 ms**（真实 `readSession` 还要 replay 校验，更慢）；
当前任务会话 `session-adeeeea0-...` 有 20 个 descendants、实测 284 ms。design.md 的假设
「implement/check/fix 各一轮」与真实语料（67）差一个量级。R1-1 的任务归属过滤能顺带砍掉
绝大部分；至少应改成并行读或按子会话 mtime 缓存。
- **R1 fix（Round 1，未 verified）**：两处优化。(1) `childSessionIds` 用 `header.createdAt` 先挡掉早于本任务
  起点的 descendants，不读它们的日志；(2) 子会话日志改 `Promise.all` 并行读（原来 `for...of` + `await` 串行）。
  实测（真实语料，只解压 + `JSON.parse`，不含 replay 校验）：`session-005a53b0-…` 67 descendants → 预过滤后 0
  （342 ms → 0 ms）；`session-adeeeea0-…` 20 → 2（192 ms → 19 ms）；`session-72919630-…` 29 → 4（94 ms → 6 ms）。
  `readSession` 的实际调用数与预过滤结果一致。剩余成本 = 1 次 `traceSession`（harness 内部
  `corpus.listSessions()`）+ 每个「本任务」子会话一次 `readSession`，与 design「implement/check/fix 各一轮」的
  量级一致；再降要缓存会话日志或改 harness，超出本任务。
- R1 open: 2026-12-01
- R2 verified: 代码两处都在：`childSessionIds` 的 `createdAt` 预过滤（`workflowSteps.ts:286`）、
  子会话日志 `Promise.all` 并行读（`:315`）。独立实测（真实语料，`zstd -dc` + `JSON.parse`，
  统计 `readSession` 实际调用数）：`session-005a53b0-…` 67 descendants → 1 次读（仅主会话，
  247.7 ms 总耗时含 19.3 MB 主日志）、`session-72919630-…` 29 → 5 次（主 + 4 个本任务子会话，
  160.8 ms）、`session-af78ba4b-…` 2 → 3 次（主 + 2 子会话，25.4 ms）。与 R1 fix 记录的
  「67→0、29→4」口径一致（R1 只算子会话部分），数据可信。R1-3 关闭。

### R1-4 · minor · src/host/workflowSteps.ts:54
Evidence: `STEP_COMMAND` 是子串匹配，不要求这条命令真的在**执行** `specrune context`。一条 bash
命令只要文本里同时出现 `specrune context`、`--mode phase`、`--step N`（典型：用 heredoc 写含有
这些字面量的测试夹具）就算触发。实测本机语料：主会话 37 处宽松匹配（其中 4 处在 heredoc 里）、
子会话 26 处（其中 20 处在 heredoc 里）；例如子会话 `33a59b06-e701-4ecc-9978-e61dad6748a1`
用多条 python heredoc 改 `tests/host/workflowSteps.spec.ts`，这些命令里出现
`--step 2.1/2.3/1.2/9.9` 等假步骤。该匹配器是本次改动之前就有的（历史 id R5-1 只钉住 `send_message` / `subagent` 的消息字段），
**不是本 diff 引入**；但 R1-1 的子代理聚合把它从「主会话偶尔踩」扩大到「每个 implement 子会话
都踩」（本核查会话写 `/tmp/verify_agg.mjs` 时就制造了一处 `--step 2.1` 的假匹配，只因同一
heredoc 里还写了 `specrune task create` 触发假边界才没生效）。建议至少把匹配锚到
「命令以 `specrune context` 开头（允许前置 `cd ... &&`）」且排除 heredoc；可另开任务处理。
- **R1 defer（Round 1）**：`STEP_COMMAND` 的子串匹配是本次改动之前就有的（历史 id R5-1 只钉住 `send_message` /
  `subagent` 的消息字段，没钉住「命令是不是真的在跑 specrune」）。本任务不修的理由：(1) 修它要改匹配语义
  （锚到命令开头、排除 heredoc 体），会改变主会话既有行为，`stepFromText` 的 9 条既有用例（`--step 2` 这种短
  编号、`cd repo && …` 前缀）要一起重定；(2) 与 phase 推断/聚合无关，聚合只是放大了踩中的面积；(3) R1-1 的
  任务归属已把「旧任务里的假命中」挡掉大半。建议另开任务：锚到「命令以 `specrune context` 开头（允许
  `cd … &&` 前缀）」并排除 heredoc，同时补「heredoc 里的 `--step` 不算」用例。
- R1 open: 2026-12-01
- R2 deferred (confirmed): defer 理由复核成立。`STEP_COMMAND` 在 HEAD 与当前工作区逐字相同
  （`git show HEAD:src/host/workflowSteps.ts:54` vs `workflowSteps.ts:54`），本 diff 未改它；
  改匹配语义会重定 `stepFromText` 的既有 9 条用例，且与 phase 推断/聚合是两件事。真实语料里
  `taskBoundary` 的假 `task start` 命中（如 `session-1975db4b-…`、`session-8c985e80-…` 的
  python heredoc / `task set-decompose` 文本）与 R1-4 同源，建议与 R1-4 合并另开任务处理。
  残余风险（本任务子会话的 heredoc 假命中仍会并入）已记录在 R1-4，不阻塞本任务。

### R2-1 · minor · tests/host/workflowSteps.spec.ts:569-582
Evidence: R1-1 的 fix 用「子会话自己的边界更晚时取 `max(own, since)`」，测试「子会话自己的
`task create` 更晚：只收它自己的边界之后」用**子会话自己 `task create` 了一个新任务**（夹具
`specrune task create --title 子任务`）来模拟「边界更晚」，并期望把该子会话新任务里的 `--step 2.2`
并入主任务（`['2.2']`）。这与 design.md §二点五「只聚合当前会话的 descendants；别的会话的任务不混入」
有张力：子会话自建的任务不是主会话的任务。真实 `specrune-implement` / `specrune-check` /
`specrune-research` 子代理不会 `task create`（它们不跑 1.0），所以真实场景应为「子会话没有边界」
或「子会话 `task start` 恢复主任务」——用 `task start` 做夹具才与设计语义一致。
建议：把该用例的夹具改成 `task start 12-01-demo`（同一主任务），并在实现里明确「子会话有自己的
`task create` ⇒ 它在做别的任务，不并入」；或把这条语义写进 design.md。
- R2 deferred: 真实子代理不建任务，R1-1 的原始缺陷（旧任务子会话串步）已修且真实复现通过；
  改语义要重定这条用例与 `stepsFrom` 的边界处理，属于判断类改动，留给主会话/后续任务。

### R2-2 · minor · prd.md:22 · design.md:37-44
Evidence: `prd.md` 要求 4 仍写「`shownSteps` 的签名可接收当前步骤（`currentStep?: string | null`），
`specruneTask` 传入 `readCurrentStep` 结果」，`design.md` §四 的签名段也仍是四参数；R1-2 的 fix 已
按「参数不可达」删掉该参数（`deriveGraph.ts:129` 三参数），`implement.md` 第 1 步与「实施偏差」
记录了偏差，但 **prd.md / design.md 没有同步**。这是任务产物与实现不一致（不是运行时缺陷：
验收 2 的「无 `--step`」前提下当前步骤必为 `null`，实际走「无则 2.1」）。
建议：主会话在 finish 前更新 `prd.md` 要求 4 与 `design.md` §四（写明「execute 固定补到 2.1，
不读当前步骤」），或把偏差提升为显式决策。
- R2 deferred: 属于任务产物文字同步，不改运行时行为；核查代理不改任务产物（本轮只写
  `review.md`）。留给主会话在 finish 前处理，不阻塞本轮 green。

## Rounds

### Round 1 — 2026-12-01
Diff: `/Users/Dae/Downloads/codes/dsh-workflow-lite` 工作区 vs `HEAD` (`2de2ac5`)：`src/host/deriveGraph.ts`、
`src/host/workflowSteps.ts`、`src/host/specruneTask.ts`、`src/host/rpc/graph.ts`、`tests/host/{deriveGraph,graphDerived,specruneTask,workflowSteps}.spec.ts`。
Reviewer: specrune-check（独立核查；未采信实施报告）
Candidate: red
Verdict: 由主会话记录（核查代理不写最终结论）
New: R1-1, R1-2, R1-3, R1-4
Verified: none（首轮）

**核查范围**
- 完整读 `prd.md` / `design.md` / `implement.md` / `task.json` / `implement.jsonl` / `check.jsonl`。
- 规范：`.specrune/spec/guides/quality-guidelines.md`、`.specrune/spec/plugins/workflow-lite-bridge.md`、
  `.specrune/spec/plugins/dsh-plugin-conventions.md`；另核对 harness 侧
  `packages/session-query/session-query/src/{index,tracing}.ts` 的 `traceSession` 形状与语义。
- 真实语料：`~/.dsh/sessions/--Users-Dae-Downloads-codes-SpecRune--`（396 个会话）只读分析，
  用改动后的 `readTriggeredSteps` / `readCurrentStep` / `shownSteps` 直接跑真实日志。
- 独立脚本（`/tmp`，未写入仓库）核对 phase 推断、边完整性、聚合、跨任务串步。

**命令结果**
- `pnpm --config.verify-deps-before-run=false test`（连续两次）：`Test Files 2 failed | 142 passed (144)`，
  `Tests 3 failed | 1976 passed (1979)`；失败恰为 `tests/host/watchKit.spec.ts` 1 条 +
  `tests/client/listView.spec.ts` 2 条（与基线一致）。另在 `HEAD` (`2de2ac5`) 的临时 worktree
  上跑同样两个文件，同样这 3 条红 → 非本次改动引入。
- `pnpm ... exec biome check src/ tests/`：exit 0，`Checked 1074 files`，无 fix。
- `pnpm ... exec tsc --noEmit`：exit 0。
- 聚焦 4 个测试文件：97/97 绿（`deriveGraph` 28、`specruneTask` 21、`workflowSteps` 25、`graphDerived` 23）。
- `git -C /Users/Dae/Downloads/codes/SpecRune status --porcelain core/`：空；SpecRune 工作区只有
  新增任务目录，`plugins/` 零改动。fork 的 8 个文件 sha256 在核查前后一致（核查未改工作区）。

**变异验证**（在 `/tmp/wl-mut` 副本上做，原工作区未动；每次变异后恢复，sha256 与原树一致）
| 变异 | 内容 | 结果 |
|---|---|---|
| A | `finish` 改回只返回一个步骤（`steps.slice(-1)`） | 3 条红（`deriveGraph` 2 + `specruneTask` 1）✓ |
| B | `execute` 改回只返回 2.1 | 8 条红（含 `graph/list`、`graph/load`）✓ |
| C | 去掉子代理聚合（只读主会话） | 4 条红（`workflowSteps` 3 + `specruneTask` 1）✓ |
| D | execute 终点夹到 2.1（忽略 currentStep > 2.1） | **97 全绿**（缺口，见 R1-2） |
| E | `specruneTask` 给 `shownSteps` 传 `null` | **97 全绿**（缺口，见 R1-2） |

**验收逐条**
1. finish 无 `--step` → 14 步 + 4 资源 + 23 条边：✓（独立脚本用真实 `workflow.md` 解析 14 步；
   边 = 13 条相邻链（含 `2.2->2.3#fail`）+ `2.3->2.1` 回环 + `2.2->3.2#pass` + 8 条资源读写；
   与 `deriveGraph.spec.ts:129` 的断言一致）。
2. execute 无 `--step` → 1.0 到当前步骤（无则 2.1）、无 2.2+：✓（实际结果 1.0–2.1；「到当前
   步骤」分支不可达，见 R1-2）。
3. plan 无 `--step` → 1.0–1.5：✓（6 步，`deriveGraph.spec.ts:74,198`）。
4. 有显式 `--step` → 只画已触发：✓（`deriveGraph.spec.ts:65-67`、`specruneTask.spec.ts:263-307`
   的既有回归全绿；历史 id R1-1 / R2-1 / R3-1 相关用例全绿）。注意子代理聚合会扩大触发集合，见 R1-1。
5. 子代理聚合：主会话没跑、子会话 `--step 2.1` → 图出现 2.1：✓（`workflowSteps.spec.ts:432-473`、
   `specruneTask.spec.ts:416`；真实语料父会话 `af78ba4b-...` 的两个子会话真实跑过 `--step 2.2`，
   合并后 `triggered=['2.1','2.2']`）。
6. 既有测试 + 新增测试通过（基线失败除外）：✓（见命令结果）。

**Round 1 fix 后（2026-12-01，实施轮自测；不是核查结论）**

- `pnpm --config.verify-deps-before-run=false test`：`Test Files 2 failed | 142 passed (144)`，
  `Tests 3 failed | 1981 passed (1984)`；失败仍是 `watchKit.spec.ts` 1 条 + `listView.spec.ts` 2 条（与基线一致）。
  用例总数 1965（基线）→ 1979（首轮）→ 1984（fix 后：+6 条 R1-1 归属用例，−1 条随 `currentStep` 删掉的用例）。
- `pnpm ... exec biome check src/ tests/`：`Checked 1074 files`，无 fix。
- `pnpm ... exec tsc --noEmit`：exit 0。
- 聚焦 4 个测试文件：`deriveGraph` 27、`specruneTask` 21、`workflowSteps` 31、`graphDerived` 23（102/102 绿）。

| 变异（fix 后重跑） | 内容 | 结果 |
|---|---|---|
| F | 去掉事件级时间过滤（`stepsFrom` 的 `time < floor`） | 3 failed（R1-1 归属用例）✓ |
| G | 去掉 `createdAt` 预过滤 | 1 failed（「创建时间早于本任务起点的子会话：不读它的日志」）✓ |
| H | 起点只用子会话自己的边界（`own ?? since`，不取 max） | 1 failed（「子会话自己的 task create 更早」）✓ |
| I | `execute` 只补第一步（`steps.slice(0, 1)`） | 6 failed（上一轮同变异 97 全绿，见 R1-2）✓ |

变异都在原工作区就地做、每次从备份恢复，恢复后 `shasum -a 256` 与变异前一致。

**未验证项**
- 没有在真实 DSH 进程里点开画布目视端到端（核查会话无法驱动 GUI；以真实日志 + 函数级复现替代）。
- 未验证旧版 DSH（0.2.0 系）是否暴露 `traceSession`；代码按可选方法处理，缺省回退有单测覆盖。
- 未评估归档任务 / 跨工作区场景下的 descendants 归属（与 R1-1 同源）。

**备注 / 观察（不作为 finding）**
- `implement.md` 12 个 checkbox 全部未勾选（0/12），与实施报告不一致；不影响验收，供主会话决定是否补勾。
- 决策提升（Promote）：无。方案 A（phase 推断）是任务内实现选择；workflow-lite 端规则不在本仓
  `.specrune/spec/` 的管辖范围，SpecRune 侧 `workflow-lite-bridge.md` 的「服务不承诺步骤进度」
  仍然成立，未发现规范漂移。
- 本轮的 green 条件不成立：存在新的 major（R1-1），且 4 条 finding 均为 `open`。

### Round 2 — 2026-12-01

Diff: `/Users/Dae/Downloads/codes/dsh-workflow-lite` 工作区 vs `HEAD` (`2de2ac5`)：仍是 8 个文件
（`src/host/{deriveGraph,workflowSteps,specruneTask}.ts`、`src/host/rpc/graph.ts`、`tests/host/{deriveGraph,graphDerived,specruneTask,workflowSteps}.spec.ts`），
`git status --porcelain` 无新增/未跟踪文件。核查前后 8 个文件 `shasum -a 256` 完全一致
（核查只在 `/tmp` 副本做变异，原工作区未动）。
Reviewer: specrune-check（第 2 轮独立核查；不采信实施报告与 Round 1 结论，全部重跑）
Candidate: green
Verdict: 由主会话记录（核查代理不写最终结论）
New: R2-1, R2-2
Verified: R1-1, R1-2, R1-3
Deferred: R1-4（确认 defer）、R2-1、R2-2

**核查范围**
- 完整重读 `prd.md` / `design.md` / `implement.md` / `review.md` / `check.jsonl` / `implement.jsonl` / `task.json`。
- 当前 diff 全文（8 文件）+ 相关源码：`workflowSteps.ts`（`taskBoundary` / `stepsFrom` /
  `readTriggeredSteps` / `childSessionIds` / `descendantSessions`）、`deriveGraph.ts`
  （`completedSteps` / `shownSteps` / `deriveDocument` 边生成）、`specruneTask.ts`（`ensure` 顺序）、
  `rpc/graph.ts`（`graph/list` / `graph/load` fallback）。
- 规范：`check.jsonl` 的 `.specrune/spec/guides/quality-guidelines.md`（新函数必须有单测）；
  `implement.jsonl` 的 `workflow-lite-bridge.md`（§zero-impact：每轮 notify、派生不落盘）与
  `dsh-plugin-conventions.md`（derived-not-persisted / prefer-peer-side）。
- 对照 harness `packages/session-query/session-query/src/tracing.ts:113-173,220-240` 的
  `traceSession` / `buildDescendants` 语义，独立实现等价血缘树。
- 真实语料 `~/.dsh/sessions/--Users-Dae-Downloads-codes-SpecRune--`（397 个会话）只读分析：
  用**改动后的** `readTriggeredSteps`（Node 直接 import `src/host/workflowSteps.ts`）跑真实日志，
  并用旧逻辑（全部 descendants + 各自 `taskBoundary`、无时间过滤）做对照。

**命令结果**（全部在 `/Users/Dae/Downloads/codes/dsh-workflow-lite`）
- `pnpm --config.verify-deps-before-run=false test` 第 1 次：`Test Files 2 failed | 142 passed (144)`，
  `Tests 3 failed | 1981 passed (1984)`；第 2 次（独立重跑，记录真实退出码）：同样
  `Test Files 2 failed | 142 passed (144)`、`Tests 3 failed | 1981 passed (1984)`、`EXIT=1`。
  失败恰为 `tests/host/watchKit.spec.ts` 1 条 + `tests/client/listView.spec.ts` 2 条。
  基线独立验证：`git archive HEAD | tar -x -C /tmp/wl-base` 导出 `2de2ac5` 原树（symlink
  `node_modules`）跑这两个文件 → 同样 3 failed / 16 passed，**非本次改动引入**。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：`Checked 1074 files.
  No fixes applied.`，`BIOME_EXIT=0`。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：`TSC_EXIT=0`。
- 聚焦 4 个测试文件：`102 passed (102)`（`deriveGraph` 27、`specruneTask` 21、`workflowSteps` 31、
  `graphDerived` 23）。
- `git -C /Users/Dae/Downloads/codes/SpecRune status --porcelain core/`：空；SpecRune 工作区只有
  新增任务目录 `.specrune/tasks/12-01-derived-graph-phase-progress/`，`plugins/` 零改动。

**变异验证**（在 `/tmp/wl-mut` 工作区副本上做，原工作区未动；每次从备份恢复后比对 sha256）
| 变异 | 内容 | 结果 |
|---|---|---|
| F | 去掉 `stepsFrom` 的事件级时间过滤（`time < floor`） | **3 failed**（「创建时间挡不住时按事件时间判」「子会话自己的 task create 更早」「没有 time 的事件证明不了归属」）✓ |
| G | 去掉 `createdAt` 预过滤（`.filter(() => true)`） | **1 failed**（「创建时间早于本任务起点的子会话：不读它的日志」）✓ |
| H | 起点只用子会话自己的边界（`own ?? since`，不取 max） | **1 failed**（「子会话自己的 task create 更早：仍按本任务起点过滤」）✓ |
| I | `execute` 只补第一步（`steps.slice(0, 1)`） | **6 failed**（deriveGraph 3 + specruneTask 1 + graphDerived 2）✓ |

恢复后 `shasum -a 256` 与核查前基线逐字一致（`workflowSteps.ts` `c5ca723e…`、
`deriveGraph.ts` `718c994c…`）。

**真实复现（独立于 R1，全部自己跑）**
- `session-72919630-b89a-4f59-922a-c283e52e0054`：主会话 10665 个事件，最近一次 `task create`
  在第 9354 个事件、`time=2026-11-17T14:09:59.166Z`；`traceSession` 等价树 29 descendants。
  新版 `readTriggeredSteps` = `['2.1']`；旧逻辑 = `['2.1','2.3']`。2.3 来源确认为
  `6de3fc19-8440-4418-9427-6a7a10e3cae6`（createdAt `2026-11-15T04:06:13.883Z`，
  `parentSession` 指向该主会话，无自己的 `task create/start`），它真实执行过
  `specrune context --mode phase --step 2.1 … --step 2.2 … --step 2.3`（一条命令三段，
  贪婪匹配取最后一个 2.3）。修复后该会话被 `createdAt` 预过滤挡掉，**2.3 不再并入**。✓
- `session-af78ba4b-4775-47e7-8e49-4793a6cbf1fd`：2 descendants，两个子会话都真实跑过
  `--step 2.2`；新版 `['2.1','2.2']`（主会话 2.1 + 子会话 2.2）→ 验收 5 的真实语料证据。✓
- `session-005a53b0-9ac2-4f90-8a67-cee5e8aa6154`：67 descendants，`readSession` 实际只调用 1 次
  （仅主会话）→ 预过滤生效。✓

**逐条复核**
- **R1-1（major）→ verified**：`stepsFrom(log, since)` 起点确为
  `max(own, since)`（`workflowSteps.ts:226-228`）；`floor !== null` 时无 `time` 事件一律不收
  （`:235`）；`childSessionIds` 的 `createdAt >= since` 预过滤存在（`:286`）。真实复现、变异 F/G/H
  全部通过。测试 6 条覆盖：换任务不并入、预过滤放行时按事件时间判、子会话边界更晚用它、边界更早
  仍用 since、创建时间早于起点不读日志、无 time 不并入（`workflowSteps.spec.ts:535-627`）。
- **R1-2（minor）→ verified**：三参数、`execute` 固定 2.1、`graph/list|load` fallback 不传
  `currentStep`、`ensure` 顺序与 HEAD 一致（见 finding 下的 R2 记录）；变异 I 6 failed。
  PRD 要求 4 的文字不同步单列为 R2-2（minor）。
- **R1-3（minor）→ verified**：预过滤 + `Promise.all` 并行读都在；实测调用数与耗时见 finding 下
  R2 记录，与 R1 fix 数据口径一致。
- **R1-4（minor）→ deferred (confirmed)**：`STEP_COMMAND` 与 HEAD 逐字相同、本 diff 未改；改语义
  要重定既有 9 条用例；与聚合是两件事。真实语料里 `taskBoundary` 的假 `task start` 命中
  （`session-1975db4b-…`、`session-8c985e80-…`）与它同源，建议合并另开任务。
- **验收 1**：finish + 空触发 → 真实 `workflow.md` 解析 14 步 + 4 资源（`task-prd/design/implement/review`）
  + **23 条边**（13 相邻链含 `2.2->2.3#fail`、`2.3->2.1` 回环、`2.2->3.2#pass`、8 条资源读写）✓
- **验收 2**：execute + 空触发 → `1.0–1.5 + 2.1`，无 2.2+ ✓（「到当前步骤」分支不可达，见 R1-2）
- **验收 3**：plan + 空触发 → `1.0–1.5`（6 步）✓
- **验收 4**：显式触发 `['2.2','1.1']` → execute / finish 都只画 `['1.1','2.2']` ✓
- **验收 5**：聚合后 `['2.1','2.2']` → 图 `['2.1','2.2']` ✓（测试 + 真实 `af78ba4b`）
- **验收 6**：既有 + 新增测试通过（基线 3 条失败除外）✓
- **回归**：`implement.md` 的 12 个 checkbox 已全部勾选（R1 备注的 0/12 已修）；R1 记录的
  「`graph/list` nodeCount 1」已随 execute 补全改为 2（`graphDerived.spec.ts:130-134`）。

**新 finding**
- **R2-1 · minor · `tests/host/workflowSteps.spec.ts:569-582`**：R1-1 的测试用「子会话自己
  `task create` 新任务」模拟「边界更晚」，并期望把该新任务的 `--step 2.2` 并入主任务，与
  design「别的会话的任务不混入」有张力；真实子代理不 `task create`，夹具应改用 `task start`。
  R2 deferred（真实场景罕见、R1-1 原始缺陷已修、改语义属判断类）。
- **R2-2 · minor · `prd.md:22` / `design.md:37-44`**：`currentStep` 参数已按 R1-2 删除，但
  `prd.md` 要求 4 与 `design.md` 签名段仍写四参数；`implement.md` 已记录偏差，任务产物未同步。
  R2 deferred（运行时无影响、核查代理不改任务产物，留给主会话 finish 前处理）。

**未验证项**
- 没有在真实 DSH 进程里点开画布目视端到端（核查会话无法驱动 GUI；以真实日志 + 函数级复现替代）。
- 未验证旧版 DSH（0.2.0 系）是否暴露 `traceSession`；代码按可选方法处理，缺省回退有单测覆盖。
- 未评估归档任务 / 跨工作区场景下的 descendants 归属。
- `taskBoundary` 在「`task create A` 后 `task start B`（不同任务）」时取 create A 的理论风险：
  真实语料里只有 2 个候选且都是 `task start` 宽松匹配的假边界（与 R1-4 同源），未构成真实复现；
  作为观察留给与 R1-4 合并的后续任务，不作为本轮 finding。
- 未检查 `readTriggeredSteps` 每次通知都 `traceSession`（harness 内部 `corpus.listSessions()` 列
  397 个会话）的固定成本；R1-3 已记录为 minor 且 fix 后剩余成本可接受。

**备注 / 观察（不作为 finding）**
- `specruneTask.ts:111` 注释「每轮每个相关会话一次」：主会话实际被读两次
  （`readTriggeredSteps` 的 `readSessionLog` + `readCurrentStep`），是 HEAD 既有行为，非本 diff 引入。
- 决策提升（Promote）：无。方案 A（phase 推断）是任务内实现选择；`workflow-lite-bridge.md` 的
  「服务不承诺步骤进度」仍成立，未发现规范漂移。
- 本轮没有改代码 / 规范 / 任务产物，只写了本 `review.md`；`Candidate: green` 的 4 个条件成立
  （fresh round、无新 blocker/major、所有 finding 终态、唯一写入是 ledger）。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-01）。R1-1/R1-2/R1-3 verified（真实语料复现：`session-72919630` 修复后只 `['2.1']`）；R1-4 deferred 确认；R2-1/R2-2 minor deferred（R2-2 的 prd/design 签名漂移已由主会话同步）。真机渲染待宿主重启后验证。

## 真机验证通过 — 2026-12-01 22:36

宿主重启（GUI 56615）后打开工作流 tab：

- **上一个任务（finish）**：`SpecRune-步骤库分类与示例修正` 的跟随图显示完整 14 步（创建任务→需求探索→调研→配置上下文→激活任务→完成标准→实现→审查…）+ 4 资源 + 步骤链/资源读写连线（黄色写边、虚线读边），不再是单个「汇总」节点。
- **当前任务（execute）**：`派生图按任务阶段补全已完成步骤` 的跟随图显示 1.0–1.5 + 2.1（实现），资源与连线齐全，未预绘 2.2+。
- 步骤库「常用步骤 5 / SpecRune 步骤 14」分组正常。

验收 1（finish 完整图 + 边）与验收 2（execute 到当前步骤）真机通过；验收 5（子代理聚合）由真实语料脚本与端到端测试验证。
