# 激活后自动闭环：从 human-in-the-loop 到 human-on-the-loop

## Goal

任务经用户在 `task start` 处确认开始实施之后，Phase 2（implement / review / fix）与 Phase 3（update spec / commit / PR / session record / finish / archive）无需再向用户确认、一路自动跑完；review 发现问题自动回到 implement，反复直到 green。用户从「每一步都被询问、在环里点头」变成「在环外观察、有疑问可随时打断」。

## Confirmed Facts

- `.specrune/workflow.md` 与 `DefaultWorkflowMD()`（`core/internal/specrune/scaffold.go`）当前逐字一致；它和 tdd 模板（`workflowtemplates.go` 的 `tddWorkflowMD`）在这些地方要求停下问用户：Phase 2.2/2.3「3 轮仍 red 就把账本交给用户」、blocker/major 的 rejected/deferred「需要用户同意」、Phase 3 spec 提升条件不清时 `otherwise prompt`。
- 共享技能源在 `core/internal/specrune/assets/skills/`，安装副本在 `.agents/skills/`（测试要求逐字节一致）。`specrune-review` 重复同一组停点：R3 `needs the user's agreement`、Round cap `hands the ledger to the user`、Decision promotion check `prompt`、Step 6 越界修复 `say so and stop`。
- `specrune-finish-work` 要求 Step 1 对其它已完成任务 `ask once`、Step 2 对不确定 dirty path `ask once`、Step 3 提升不清 `prompt`；`specrune-update-spec` Step 2 模糊时 `stop and prompt`；`specrune-brainstorm` 的 design.md 约定也写 `otherwise only prompt`。
- DSH 宿主自带 `specrune-goal` 技能（`plugins/dsh/skills/specrune-goal/SKILL.md`）把无人值守做成需用户主动要求的例外，并重复「3 轮 handed the ledger」「blocker/major needs the user's agreement」等停点；`plugins/dsh/test/goal-host-contract.test.mjs` 钉住了这些句子及 review 技能的 `Default: **3 review rounds**`。
- 明确保留的人工闸门：Phase 1.4 `task start` 前 `Ask the user before running` 确认（req:workflow-surface-consistency#contract R6）、合并是用户动作（req:task-lifecycle#wrapup-rides-the-pr）、破坏性操作先取得同意（模板 Core Principles）、check 子代理把 design/judgment 交回主会话（子代理边界，不是问用户）。
- `.agents/skills/**/*.md` 有体积棘轮：总量预算 106496 B，当前 106256 B（余量 240 B），技能文案改动必须把净增控制在余量内（`core/internal/specrune/agenttext_gate_test.go` 的 `TestAgentTextBudgets`）。
- 相关守护：`workflow_consistency_test.go`（`TestPhase2ReviewLoopContract`、`TestPhase2BreadcrumbsCarryReviewLoop`、`TestConfirmationGateLivesInTruthLayer`、`TestWorkflowDecisionPromotionGuidanceConsistent` 等）、`agents_consistency_test.go`（`TestReviewSkillSupportsCheckSubagent`）、`brainstormcoverage_test.go`、`plugins/dsh/test/goal-host-contract.test.mjs`。
- 本仓库 `.specrune/config.yaml` 的 `external_tracker.mode` 已按用户要求从 online 改为 local，任务正文使用任务目录下的 `prd.md` / `design.md` / `implement.md`。

## Requirements

1. **唯一人工闸门是 `task start`**：模板与技能明确 `task start` 是最后一次向用户确认；激活后 Phase 2/3 不再停下询问，commit、push、开 PR、session record、finish、archive 自动完成；merge 仍归用户，禁止 push base。
2. **review 循环无人工停点**：green 判据不变（fresh、零新增 blocker/major、全部 finding 终态）；blocker/major 不得 rejected/deferred，只能修复并由下一轮 fresh check 标 `verified`；minor/nit 可带理由 defer。「3 轮仍红」改为**策略检查点**：重读需求/规范/账本、换思路、可回滚错误方案、补 manifest 后继续 fresh 轮，不再把账本交给用户。只有硬死锁（互斥的验收标准、缺凭据/权限）才停：把证据写入 `review.md` 与会话记录并报告，不得改验收标准强行变绿。
3. **Phase 3 的 spec 更新可判定**：若现有 spec 句子会因本次改动变错（命令/flag/输出契约、字段格式或边界、错误语义、注入/安装链行为）就必须更新；否则跳过并在会话记录写明「no spec sentence goes stale」。决策摘要/`Promote:` 候选不满足提升条件时留在任务记录并写入会话记录，不再 prompt、不阻断归档。
4. **finish-work 与 update-spec 去掉 ask/prompt**：其它已完成任务不再询问，只归档绑定任务并在报告/会话记录列出；不确定是否本任务的 dirty path 按无关处理（不提交、留记录）；提升不清留在记录；归档前验证验收标准的现有规则保留。
5. **DSH goal 技能与新默认对齐**：`task start` 的人类确认即授权在同一人类轮内为绑定任务创建 goal，默认无人值守跑到底；去掉「3 轮交账本」「blocker/major 需用户同意」；`ask_user_question` 只留给工作流无法自行决定的硬死锁或用户自有决策；评审策略检查点与 `specrune-review` 一致，并同步其契约测试。
6. **规范与守护同步**：更新 `.specrune/spec/phase2-review.md`、`.specrune/spec/task-workflow.md`（新增「激活后自动闭环」契约块）与 `subagents.md` 等引用；更新两套模板、两份安装副本与相关守护测试，并同步 `.specrune/.template-hashes.json`。

## 交付物

- 两套 workflow 模板（`DefaultWorkflowMD`、`tddWorkflowMD`）与 `.specrune/workflow.md` 安装副本的自动闭环文案
- 共享技能（review / finish-work / update-spec / brainstorm 及 `.agents/skills` 安装副本）与 DSH `specrune-goal` 技能
- 规范更新、守护测试与 `.specrune/.template-hashes.json`

## 验收标准

- [x] 两套模板的 Phase 2 面包屑与正文都不再出现「3 轮后把账本交给用户」「blocker/major 需用户同意」，改为策略检查点 + 硬死锁规则；`TestPhase2ReviewLoopContract` 与 `TestPhase2BreadcrumbsCarryReviewLoop` 按新契约断言并通过。
- [x] 两套模板的 Phase 1.4 仍保留 `Ask the user before running` 确认闸门，且写明确认后 Phase 2/3 自动跑到底；`TestConfirmationGateLivesInTruthLayer` 通过。
- [x] 共享技能与 `completed` 面包屑不再出现 `ask once` / `stop and prompt` / `otherwise prompt` / `needs the user's agreement`；提升不清时写会话记录，`TestWorkflowDecisionPromotionGuidanceConsistent`、`TestFinishDecisionPromotionChecklist`、`TestReviewSkillSupportsCheckSubagent` 按新契约通过。
- [x] `specrune-goal` 技能写明 `task start` 确认后默认创建 goal、评审策略检查点与 `specrune-review` 一致且不再 3 轮交账本；`node --test plugins/dsh/test/*.mjs` 通过。
- [x] `.specrune/spec/phase2-review.md`、`task-workflow.md`（新增 `#autonomous-after-start` 块）与 `subagents.md` 反映新契约，`specrune specs --check`、`go test ./internal/specrune ./internal/cli` 通过。
- [x] `.agents/skills` 与嵌入源逐字节一致且 `TestAgentTextBudgets` 通过（技能总字节 ≤ 106496）；`.specrune/.template-hashes.json` 与改动后的模板/配置/技能同步。

## Out of Scope

- 不改 `task start` 的确认闸门与 Phase 1 的规划交互（用户明确「已确认开始实施之后」才全自动）。
- 不改 merge 归属：代理只 push 与开 PR，不合并 PR、不 push base。
- 不改 task schema / CLI 命令面 / 不新增 `task finish` 的 review 硬闸门。
- 不引入新的宿主循环机制或后台进程；DSH 复用既有 goal 驱动，且不改 DSH 宿主实现。
- 不重做 phase2-review 的账本格式、Proof 规则、fresh check 判定与 check/implement 子代理职责。

## Open Questions

（无）用户已明确：确认开始实施后全自动、review 失败自动重新进入 implement 直到全绿，有疑问会自行打断；tracker 改为本地。
