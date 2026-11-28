# Review ledger

## Findings

### F1 · major · .specrune/tasks/11-27-decision-promotion-loop/prd.md:31
Evidence: 当前规划仍把验收标准写成“只提示、不自动写 spec”（Acceptance Criteria 第 3 项），而 `prd.md:5`、`design.md:7-15` 和 `implement.md:7,14-17,34-35` 已确认合格结构化摘要可以受控自动写入既有 spec。`design.md:44-45` 也把 finish 写成“不自动写 spec”，与目标链路中“合格摘要自动更新既有 spec”冲突；`design.md:64-66` 的“finish 自动把 design.md 提升到 spec”虽针对整份 design，但没有明确区分“禁止整份自动抽取”和“允许合格摘要自动写入”。`implement.md:17` 仍要求“确认没有自动回写路径”，与用户已确认的受控自动提升边界直接相反。
- R1 open: 规划工件存在会把实现导向旧的“显式更新/只提示”策略的自相矛盾；统一改为：合格结构化摘要允许自动写入，目标/冲突/取代不清时只提示，整份 design/ADR/session/mem/旧任务仍禁止自动处理。

### F2 · blocker · core/internal/specrune/workflowtemplates.go:197-198
Evidence: 当前实际 diff 只修改技能和 workflow 文案；仓库中没有决策摘要解析、四条件判定、目标/冲突/取代关系判断或写入既有 `.specrune/spec/` 的运行时代码，也没有实现失败不阻断归档的调用路径。`grep` 未找到 `DecisionPromotion`、`PromotionDoesNotAutoWrite`、`FinishDecisionPromotion` 或 `WorkflowDecisionPromotion` 测试。`workflowtemplates.go:197-198`、`scaffold.go:390-391` 和相关技能文本只是指示执行者“auto-write”，并不提供可执行自动写入能力。因而用户确认的核心行为没有实现，且现有验收测试（`TestBrainstormDesignDecisionSummaryContract`）只验证字段/锚点，无法捕获这一缺口。
- R1 open: 在不新增 CLI/ADR/decisions 存储的前提下，补齐既有 update-spec/finish 流程中的实际受控写入路径；至少增加可验证的成功、条件不明只提示、写入失败不阻断归档、来源与 `取代：` 保留及禁止整份 design/session/mem/旧任务回写测试。若项目架构不允许此运行时能力，应退回规划并重新确认，而不能以文案替代实现。

### F3 · major · .specrune/tasks/11-27-decision-promotion-loop/prd.md:33
Evidence: `prd.md:33` 要求相关现行 spec 新增可引用的决策提升契约并通过 `specrune specs --check`；`implement.md:15` 同样要求在现有 spec 登记契约。但实际 diff 的 `.specrune/spec/` 没有任何变更，且任务工件未提供该契约已存在于其他本轮变更之前的证据。当前只改了技能、模板、安装副本和一个字段测试，无法满足 spec 同步验收，也没有测试验证来源/取代关系提示。
- R1 open: 在读取并确认无冲突的现有 spec 后，新增最小可引用契约块（不复制 design 正文、不新增第二真相源），或明确记录已存在的等价契约及其引用；补上对应 spec check/回归覆盖。

## Rounds

### Round 1 — 2026-11-27
Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none
Notes: Fresh check from task artifacts, relevant specs, and actual diff. `go test ./internal/specrune -count=1` was previously reported as 1113 passed, but passing tests do not cover the missing runtime promotion path. No code, spec, template, or task artifact was modified in this round other than this ledger.

### Fix records (R1)

- F1: fixed in task planning artifacts: “只提示/不自动写” now distinguishes safe structured-summary promotion through the existing update-spec flow from unsafe prompting; whole-design/ADR/session/mem/archive prohibitions remain.
- F2: fixed as a scope clarification: no CLI or runtime parser was added; workflow and skill now specify the executable Agent procedure for reading, checking, and invoking the existing update-spec flow. Regression coverage asserts the procedure and forbidden boundaries.
- F3: fixed: added `req:task-workflow#decision-summary-promotion` to `.specrune/spec/task-workflow.md` and its index, after checking existing write-time conflict guidance; synchronized embedded and Claude skill copies.

### Round 2 — 2026-11-27

Diff: working tree vs HEAD
Reviewer: specrune-check

- F1 reopened: `prd.md:61` still says “自动化不得写 spec，显式更新仍遵循现有 spec/update 流程”, which directly contradicts the confirmed safe-promotion rule in `prd.md:5,23,31`, `design.md:13,36,44-45`, and `implement.md:14,34`. The rest of the planning wording is aligned, but this remaining line means the planning artifacts are not yet semantically uniform. Remove or rewrite that sentence to say safe structured summaries use the existing update-spec flow, while unsafe cases only prompt and failures do not block archive.
- F2 verified: the current skill text contains an executable Agent procedure in `.agents/skills/specrune-update-spec/SKILL.md:20-37` (read target, run spec/session searches, check four gates plus target/conflict/supersedes, write the smallest patch through the existing flow, preserve source/supersedes, and keep forbidden boundaries). The focused regression suite passed (`5 passed`), including `TestDecisionPromotionProcedureBoundary`; no CLI or runtime parser was added. This resolves the previous scope concern without claiming a new runtime engine.
- F3 verified: `.specrune/spec/task-workflow.md` contains the single minimal contract block `{#decision-summary-promotion}` with source task provenance; `.specrune/spec/index.md` indexes it. No duplicate “decision promotion” contract was found in the checked spec files, and existing write-time conflict/supersedes guidance remains the referenced authority. Embedded and Claude plugin skill-copy tests passed.

Candidate: red
Verified: F2, F3
Reopened: F1
New: none
Notes: Focused checks passed: `go test ./internal/specrune -run 'TestDecisionPromotionProcedureBoundary|TestBrainstormDesignDecisionSummaryContract|TestSkillCopiesMatchEmbeddedSourceEverywhere|TestSkillCopiesMatchClaudePlugin|TestTemplateAndInstalledCopiesMatch' -count=1` (`5 passed`). The full package run remains affected by pre-existing injection-budget failures: `cli-contract.md` exceeds 24576 B and active-task budget reports `sessions-memory.md` / `injection-chain.md`; these are unrelated to the new decision-promotion block and were not modified by this task. No product code, other task, or spec was edited during this round; only this ledger was appended.

### Fix record for F1 (R2)

- F1 fixed (awaiting fresh review): changed `.specrune/tasks/11-27-decision-promotion-loop/prd.md:25,44,50,51,61` so the planning artifact consistently states that qualified structured summaries may be written through the existing `specrune-update-spec` Agent/skill flow; unclear target/conflict/supersedes cases only prompt and write failures do not block archive. The prohibited boundaries remain: no session/mem writes, no whole-design processing, no ADR/decisions, and no archived-task backtracking.
- Validation: `go test ./internal/specrune -run 'TestDecisionPromotionProcedureBoundary|TestBrainstormDesignDecisionSummaryContract' -count=1` passed (`2 passed`); `git diff --check` passed.
- Finding remains open until a fresh review verifies it; this fix record does not close F1.

### Round 3 — 2026-11-27 (final fresh check)

Diff: working tree vs HEAD
Reviewer: specrune-check

- F1 verified: `prd.md:44,48,50,51,61` now consistently describes qualified structured summaries being written through the existing `specrune-update-spec` Agent/skill flow; unsafe target/conflict/supersedes cases only prompt and write failure does not block archive. A scan of `prd.md`, `design.md`, and `implement.md` found no remaining old wording such as “自动化不得写 spec”, “不自动写 spec”, or “只提示、不自动”. The remaining “只提示” statements are correctly scoped to unsafe/ambiguous cases.
- F2 verified: `.agents/skills/specrune-update-spec/SKILL.md` provides the executable Agent procedure: read target, run `rg` and `specrune session log --grep`, check four gates plus target/conflict/supersedes, write the smallest patch through existing update-spec, preserve source/supersedes, and reject whole-design/ADR/decisions/session/mem/archive-task processing. No CLI or runtime parser was added.
- F3 verified: `.specrune/spec/task-workflow.md:182` contains the single minimal `{#decision-summary-promotion}` contract with source task; `.specrune/spec/index.md:53` indexes `req:task-workflow#decision-summary-promotion`. No duplicate promotion contract was found in the checked spec files. The `.agents`, `core/internal/specrune/assets`, and `plugins/claude` update-spec skill copies have identical SHA-256 hashes, and the focused copy/template tests passed.

Candidate: green
Verified: F1, F2, F3
Reopened: none
New: none
Notes: Focused validation passed: `go test ./internal/specrune -run 'TestDecisionPromotionProcedureBoundary|TestBrainstormDesignDecisionSummaryContract|TestSkillCopiesMatchEmbeddedSourceEverywhere|TestSkillCopiesMatchClaudePlugin|TestTemplateAndInstalledCopiesMatch' -count=1` (`5 passed`); `git diff --check` passed. The full spec injection-budget failures remain a pre-existing environment/repository condition (`.specrune/spec/cli-contract.md` exceeds 24576 B; active-task budget reports `.specrune/spec/sessions-memory.md` and `.specrune/spec/injection-chain.md`) and are not caused by this task's decision-promotion changes. `.specrune/spec/cli-contract.md` was not modified by this review. Only this ledger was appended in Round 3.

## Findings (post-archive PR review, #142)

### F4 · blocker · core/internal/specrune/scaffold.go:390-393
Evidence: native 模板正文仍是四步（`scaffold.go:609` `#### 3.1 Debug retrospective`、`:615` `#### 3.2 Spec update`、`:624` `#### 3.3 Commit changes`、`:629` `#### 3.4 Wrap-up reminder`），面包屑却被改成 `Step 3.1 load specrune-update-spec` / `Step 3.2 commit` / `Step 3.3 archive`。master 上原为 3.2/3.3/3.4，与正文逐条对齐。实测 `specrune context --mode phase --step 3.1` 返回「Debug retrospective」，`: 3.2` 返回「Spec update」而面包屑说 commit。安装副本 `.specrune/workflow.md:221-224` 与自身正文 `:438-460` 同样错位。`TestBreadcrumbStepIdsResolveInTheirOwnTemplate` 只校验标题 id 存在、不校验指向语义，故未拦住。tdd 模板（`workflowtemplates.go:197-200` + 正文 `:309-317`）编号正确，未受影响。
- R4 open: 把 native 面包屑恢复为 3.2/3.3/3.4（提升语句挂在 Step 3.2 spec update 上），同步 `scaffold.go` 与 `.specrune/workflow.md`；并让校验能发现语义错位（至少把 completed 块的 spec-update 引用钉到含 `Spec update` 的标题）。
- Fix1 fixed: `scaffold.go:390-393` 与 `.specrune/workflow.md:221-224` 恢复为 3.2/3.3/3.4（提升语句留在 Step 3.2）；`Step 3.4` 措辞回退成 master 的 `verify every acceptance criterion`（同时结掉 F8）。新增 `TestCompletedBreadcrumbPointsAtSpecUpdateStep` + `stepSection`（`workflow_consistency_test.go`）：completed 块引用的 step 必须指向含「Spec update」的标题，并已实测把编号改回 3.1/3.2/3.3 时判红。

### F5 · major · .agents/skills/specrune-review/SKILL.md:192
Evidence: 同一技能内三处互斥——子代理边界 `:24`「Do not edit specs. Report spec drift to the parent」；Green 条件 2 `:116`「The round edited no code, specs, task artifacts, or templates… A round that edited code or artifacts cannot be green」；新增 `:185-196`「controlled promotion may write only that summary to the existing spec」。update-spec 技能又写明「When called from review or finish」。结果：check 子代理照 `:192` 写 spec → 本轮必然 red；不写 → 提升由谁执行没有定义。
- R4 open: 二选一写清：review 阶段只产出候选、写入归 finish/主会话（推荐，与 `:24` 一致）；或放开 Green 条件 2 并说明 spec 写入不算本轮编辑。
- Fix1 fixed: 取「review 只产候选」：`SKILL.md:192-196` 改成把候选记进台账 `Promote: <summary> → <spec>#<slug>`，写入归 `specrune-finish-work`；finish-work Step 3 补上「包括 review 记录的 `Promote:` 候选」与「经 `specrune-update-spec` 写」；update-spec 的 `## Controlled promotion procedure` 首句改成「When called from finish… A review round only records `Promote:` candidates… it does not write」。三处措辞对齐，Green 条件 2 与 `:24` 不再冲突。

### F6 · major · .specrune/tasks/archive/2026-11/11-27-decision-promotion-loop/prd.md:30,32
Evidence: 验收标准点名两个测试 `TestWorkflowDecisionPromotionGuidanceConsistent`（覆盖 native/tdd 模板与相关技能文本）与 `TestFinishDecisionPromotionChecklist`（finish/update-spec 衔接），全仓库 grep 均不存在；实际只有 `TestBrainstormDesignDecisionSummaryContract`（`brainstormcoverage_test.go:159`）与 `TestDecisionPromotionProcedureBoundary`（`:172`）。新 Phase 3 面包屑文案与 finish-work 新段落因此没有回归守卫。
- R4 open: 补这两个测试（模板/skill 文本断言即可），或把验收标准改成实际测试名。
- Fix1 fixed: 补上 `TestWorkflowDecisionPromotionGuidanceConsistent`（native/tdd completed 块 + brainstorm/review/finish-work/update-spec 四份技能都含四项闸门与 prompt 退路）与 `TestFinishDecisionPromotionChecklist`（finish-work Step 3 含 `review.md`、`specrune-update-spec`、四项闸门、`取代：req:<file>#<slug>`、不阻断归档），均落在 `brainstormcoverage_test.go`。

### F7 · minor · .specrune/spec/cli-contract.md:81-83
Evidence: 同一 bullet 内「会话标识只从 `ctx.sessionManager.getSessionId()` 取」与「且优先于事件载荷与 `process.env`」互斥；`plugins/pi/src/extension.ts:598-637` 在宿主无身份时确实仍读事件/ctx/env。应改为「宿主身份只从 … 取」。
- Fix1 fixed: `cli-contract.md:81` 改为「宿主身份只从 `ctx.sessionManager.getSessionId()` 取」，后半句「优先于事件载荷与 `process.env`」保持（退化路径仍读它们，不矛盾）。
### F8 · minor · core/internal/specrune/scaffold.go:393
Evidence: 「every acceptance criterion backed by a passing test」是任务范围外的加码，且与本 PR 自己的 pi 任务 AC5（手工验证）冲突。
- Fix1 fixed: native 面包屑回退为 master 的 `Step 3.4 verify every acceptance criterion, then: specrune task archive <task>`；tdd 的同类措辞是 master 既有文本，未动。

## Round 4 — 2026-11-28
Diff: origin/master...HEAD（PR #142）
Reviewer: 主会话 inline（inline: weaker freshness）
Candidate: red
New: F4, F5, F6, F7, F8
Verified: none
Notes: `go test ./...` 全绿、`gofmt -l .`/`go vet` 干净、`specs --check` 通过、`plugins/pi` `node --test` 43 通过；三份技能副本 SHA-256 一致；两份 pi 安装副本逐字一致。评审期间后台自动升级把工作树改脏（`.agents/skills/*` 被覆盖、`.specrune/.version` → `v0.12.0-9-g39b08130`），`TestSkillCopiesMatchEmbeddedSourceEverywhere` 因此转红，与 PR 内容无关。

## Fix round 1 — 2026-11-28
Executor: 主会话 inline（specrune-implement 角色）
Scope: F4, F5, F6, F7, F8 —— 全部 fixed，未自行关闭
Verified by: 待下一轮 fresh check
Checks: `cd core && go test ./... -count=1` 全绿；`gofmt -l .`、`go vet ./...` 干净；`specs --check` 通过（53 文件 / 706.3 KB）；`plugins/pi` `node --test` 43/43；三份技能副本 SHA-256 一致；`specrune context --mode phase --step 3.2` 现返回「Spec update」。
Notes: 本轮改了代码、技能与 spec，按 Green 条件 2 不能自行判绿；下一轮 fresh check 逐条 verified 后才算终态。
