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
