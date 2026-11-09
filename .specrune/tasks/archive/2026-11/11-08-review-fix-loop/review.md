# Review ledger

## Findings

### F1 · blocker · .agents/skills/specrune-review/SKILL.md:112
Evidence: green 判定第 2 条要求「The round edited no files」，但同一契约又要求本轮把 findings 写进任务目录的 `review.md`（本文件 ledger 段「The first round creates it」；五个 check agent 模板「record new findings」）。默认路径下 check 子代理每轮都会创建或追加 `review.md`，按字面读，任何一轮都「编辑了文件」，green 永远不可达，循环必然撞上 3 轮上限。`core/internal/specrune/scaffold.go:579`、`.specrune/spec/task-workflow.md:368` 同样写「edited files / 编辑任何文件」。需要明确豁免账本本身（如「no files other than review.md」/「no code, spec or task edits」），否则 AC1/AC2 的 green 定义自相矛盾。
- R1 open: 新发现；未修改任何 diff 文件，由父会话的 fix 轮处理。
- Fix1 fixed: green 规则改为「The round edited no code, specs, task artifacts, or templates. The only permitted write is `review.md`; writing the ledger does not make the round red.」；同步更新 `specrune-review` 三副本、`scaffold.go` native 2.2/2.3、`workflowtemplates.go` tdd 2.4/2.5、`.specrune/workflow.md`、`.specrune/spec/task-workflow.md` R3、任务 `prd.md`/`design.md`、五宿主 check 模板及安装副本。测试：`TestPhase2ReviewLoopContract` 新增 `only permitted write`/`does not make the round red` 并拒绝旧句 `The round edited no files`；`TestCheckAgentsCarryReviewLoopContract`、`TestReviewSkillSupportsCheckSubagent` 同步锁豁免句。待下轮 fresh check 验证。
- R2 verified: 三份 `specrune-review` 副本 SHA256 一致；native 2.2 / tdd 2.4、`.specrune/workflow.md` 与 `.specrune/spec/task-workflow.md` R3 均含「only permitted write / does not make the round red」豁免；全仓 grep 只剩测试的拒绝字面量与账本证据；`TestPhase2ReviewLoopContract`、`TestImplementInlineBlockFixesInSession`、`TestReviewSkillSupportsCheckSubagent` 通过。
- R4 verified: 三份 `specrune-review` 副本 SHA256 仍一致（75D1CE17…）；green 第 2 条仍是「The only permitted write is `review.md` / does not make the round red」；`scaffold.go` native 2.2、`workflowtemplates.go` tdd 2.4、`.specrune/workflow.md:411`、`task-workflow.md:368-370`、五宿主源与 `.opencode`/`.pi`/`.codex` 安装副本均保留豁免句；`TestPhase2ReviewLoopContract`、`TestReviewSkillSupportsCheckSubagent`、`TestCheckAgentsCarryReviewLoopContract` 通过。

### F2 · major · core/internal/specrune/scaffold.go:367
Evidence: `in_progress-implement-inline` 在 `dispatch.implement=inline` 时被选中（`core/internal/specrune/dispatch_mode_test.go:116`），Step 2.1 明确「implement in this session」，Step 2.3 却写「dispatch specrune-implement to fix open findings」。该模式存在的意义就是不派发 implement，fix 轮应由主会话执行；这也违反本任务同步改的 `.specrune/spec/breadcrumb-routing.md:158`「2.5 的 fix 轮按 `dispatch.implement` 决定，全 inline 时同样由主会话执行」的同一原则。安装副本 `.specrune/workflow.md:196` 同文。现有守护只断言 `review.md`/fresh/green/closed 等关键词，不检查该变体的执行者，故不会拦住这个矛盾。
- R1 open: 建议改为 `Step 2.3 fix open findings yourself, then repeat 2.2-2.3.`；未直接改，涉及角色边界判断，交父会话 fix 轮。
- Fix1 fixed: `in_progress-implement-inline` 的 Step 2.3 改为 `Step 2.3 fix open findings yourself, then repeat 2.2-2.3.`（保持 6 行）；native generic 2.3 与 tdd 2.5 正文补 `dispatch.implement=inline` 时由主会话就地修；`.specrune/workflow.md` 由 `specrune workflow --template native --force` 刷新并更新模板哈希。新增 `TestImplementInlineBlockFixesInSession`：断言该块声明主会话执行且不得出现 `dispatch specrune-implement`。待下轮 fresh check 验证。
- R2 verified: `in_progress-implement-inline` 的 2.3 为 `Step 2.3 fix open findings yourself, then repeat 2.2-2.3`，块内无 `dispatch specrune-implement`；native 2.3 与 tdd 2.5 均写 `dispatch.implement=inline` 时由主会话就地修；`TestImplementInlineBlockFixesInSession`、`TestTDDPhase2BreadcrumbsCarryReviewLoop` 通过。
- R4 verified: `in_progress-implement-inline` 的 2.3 仍为 `fix open findings yourself, then repeat 2.2-2.3`（`scaffold.go` 与 `.specrune/workflow.md:196`），块内无 `dispatch specrune-implement`；native 2.3 与 tdd 2.5 均写 `dispatch.implement=inline` 时主会话就地修；`TestImplementInlineBlockFixesInSession` 通过。

### F3 · major · plugins/claude/agents/specrune-check.md:42
Evidence: PRD R3 与验收标准 AC3 要求五宿主模板写明 check 子代理「不自行宣布绿」，`.specrune/spec/subagents.md:408` 也写「不自行宣布 green」；但五份模板实际只写「do not declare green after editing」，即在没有编辑文件时允许自行宣布绿。与此同时 `specrune-review` 的 green 第 5 条要求本轮在 `Round N` 写 `Verdict: green`，三处对「谁宣布绿」不一致：check agent 可能自行判绿，也可能因不敢判绿而永远红。需要明确拆分——check 子代理只记录本轮 verdict，任务级 green/final 由主会话判定（或反向改 spec/PRD）。`core/internal/specrune/agents_consistency_test.go` 的新守护只锁了较弱的「after editing」措辞。
- R1 open: 涉及契约措辞取舍，交父会话 fix 轮统一三处（PRD/spec、skill、五宿主模板）并补断言。
- Fix1 fixed: 拆分「check 报候选 / 主会话定最终」——check agent 只记 `Candidate: green|red`，不写最终 `Verdict`、不宣布任务 green/finished、不运行 `specrune task finish`；主会话确认后写 `Verdict` 并决定收尾。更新 `specrune-review` 三副本（ledger 示例加 Candidate/Verdict、green 第 5 条改为候选/确认）、五宿主模板 + 三份安装副本、`.specrune/spec/subagents.md`、`.specrune/spec/task-workflow.md` R3/R4、任务 `prd.md`/`design.md`。`TestCheckAgentsCarryReviewLoopContract` 改为锁 `Candidate:`/`Verdict:` 分工、`never run specrune task finish`，并拒绝旧弱句；`TestReviewSkillSupportsCheckSubagent` 同步收紧。Round 1 已追加主会话确认行（旧 `Verdict: red` 不改）。待下轮 fresh check 验证。
- R2 verified: 五宿主源 + 三份安装副本均含 `Candidate: green|red`、`never record the final Verdict`、`never declare the task green or finished`、`never run specrune task finish`、`main session owns that call`；skill 的 Candidate/Verdict 分工与 `.specrune/spec/task-workflow.md` R3/R4、PRD R3、design 一致；`TestCheckAgentsCarryReviewLoopContract`、`TestReviewSkillSupportsCheckSubagent`、`TestAgentInstallCopiesMatchPluginSources` 通过。F5 另行记录该项之外的 `verified` 状态矛盾。
- R4 verified: 五宿主源 + 三安装副本均含 `Candidate: green|red`、`never record the final Verdict`、`never declare the task green or finished`、`never run specrune task finish`、`main session owns that call`；`subagents.md:409-410`、`task-workflow.md:373-378`、PRD R3 与 design 一致；`TestCheckAgentsCarryReviewLoopContract`、`TestAgentInstallCopiesMatchPluginSources` 通过。

### F4 · minor · .specrune/spec/task-workflow.md:31
Evidence: 引用写法表的「实例」列仍把 `Step 2.2 dispatch the specrune-check agent` 标为「两份模板的 base 块」的实际出处，但 base 块现在写的是 `Step 2.2 dispatch a fresh specrune-check; findings go to review.md`（`core/internal/specrune/scaffold.go:342`、`.specrune/workflow.md:171`）。引用语法未变，只有示例文字过期；不影响 ValidateWorkflow 判据。
- R1 deferred: 仅为说明性示例，不改变契约；下次编辑该规范块时顺带刷新。
- Fix1 fixed: `.specrune/spec/task-workflow.md:31` 的示例改为 `Step 2.2 dispatch a fresh specrune-check; findings go to review.md`，与当前 base 块一致。纯文案，待下轮 fresh check 复核。
- R2 verified: `.specrune/spec/task-workflow.md:31` 的示例已是 `Step 2.2 dispatch a fresh specrune-check; findings go to review.md`，与 `scaffold.go:342` / `.specrune/workflow.md:171` 的 native base 块逐字一致；`workflow sync --check`、`specs --check` 通过。
- R4 verified: `task-workflow.md:31` 的示例仍是 `Step 2.2 dispatch a fresh specrune-check; findings go to review.md`，与 `scaffold.go` / `.specrune/workflow.md:171` 的 native base 块逐字一致；`workflow sync --check`、`specs --check` 通过。

### F5 · major · .specrune/spec/subagents.md:409
Evidence: 该行把 check 子代理的边界写成「不标 `verified`」，但同一句的下一分句说「旧 finding 由下一轮 fresh check 关闭」——下一轮 fresh check 正是一个 check 子代理。`.agents/skills/specrune-review/SKILL.md:101-103` 要求每轮把 `open` / `fixed` finding 标为 `verified`（或 reopen / carry forward），`.specrune/spec/task-workflow.md:349-351` 的状态机是 `fixed → verified（fresh 轮确认）`，`design.md:59` 明确 `open` / `fixed` 仍算未关闭。按本条字面执行，`fixed` 永远无法转 `verified`，green 条件 4 不可达——F1 修掉的同一类死锁从另一处回来。
- R2 open: 建议删除「不标 `verified`」，或限定为「不在同一轮把自己刚修的 finding 标为 verified」；「旧 finding 由下一轮 fresh check 关闭」应保留并明确该轮 check 写 `R2 verified`。涉及规范措辞，交父会话 fix 轮，未改规范。
- Fix2 fixed: `.specrune/spec/subagents.md` 的 check 子代理边界删去「不标 `verified`」，改为「验证旧 finding：当轮 diff 上确认修好的标 `verified`（finding 级验证），修不完整的标 `reopened`（回到 `open`）；旧 finding 由下一轮 fresh check 关闭」，并保留候选/最终分工（不写最终 `Verdict`、不宣布 green/finished、不运行 `task finish`；主会话确认候选、记录最终 `Verdict`、负责收尾）。同文件其余段落无同类「不标 verified」表述。待下轮 fresh check 验证：该段不再出现「不标 `verified`」，且 verified/reopened 职责与 `specrune-review`「Every round」第 1 条、`.specrune/spec/task-workflow.md` 状态机一致。
- R4 verified: `subagents.md:403-410` 要求 check 先逐条验证旧 `open` / `fixed`、确认修好标 `verified`、修不完整标 `reopened`，全文已无「不标 `verified`」；候选/最终分工保留（只报 Candidate、不写最终 Verdict、不宣布 green/finished、不运行 task finish），与 skill「Every round」第 1 条及 `task-workflow.md:373-378` 一致。

### F6 · major · .specrune/tasks/11-08-review-fix-loop/prd.md:5
Evidence: Goal 把 green 的门写成「旧 finding 全部处置（fixed / rejected / deferred）」，把 `fixed` 当成终态；这与同文件 R4「下一轮 fresh check 才能关闭」（`prd.md:28`）、`design.md:59`（`open` / `fixed` 仍算未关闭）、`specrune-review` green 第 4 条（`fixed` 未完成）以及 `.specrune/spec/task-workflow.md:372-375`（终态仅 `verified` / `rejected` / `deferred`）直接矛盾。按 Goal 字面，fix 轮一标 `fixed` 就能 `task finish`，绕开 fresh 复审——正是本任务要消灭的行为。
- R2 open: 建议把 Goal 的 `fixed / rejected / deferred` 改为 `verified / rejected / deferred`，与 R4 / design / spec 对齐。涉及任务工件，交父会话 fix 轮，未改任务工件。
- Fix2 fixed: `.specrune/tasks/11-08-review-fix-loop/prd.md:5` 的 Goal 改为「旧 finding 全部 closed（verified / rejected / deferred；fixed 只是待验证的中间态）」，其余 Goal 文字未动。同文件验收标准/R1/R4 与 `design.md` green 第 4 条已使用 closed/终态表述（`fixed` 仍算未关闭），无需再改。待下轮 fresh check 验证：Goal 不再把 `fixed` 列为终态，且与 R4、`design.md:59`、`.specrune/spec/task-workflow.md:372` 一致。
- R4 verified: `prd.md:5` 的 Goal 为「旧 finding 全部 closed（verified / rejected / deferred；fixed 只是待验证的中间态）」，不再把 `fixed` 列为终态；与同文件 R4、`design.md:59`、`task-workflow.md:372` 一致。

### F7 · blocker · .specrune/spec/subagents.md:398
Evidence: Fix2 在本文件末尾新增的 22 行「check 子代理的 review 轮次与账本边界」使文件达到 32871 B，超过注入预算上限 32768 B（`core/internal/specrune/config.go:18` 的 `DefaultContextInjectionMaxFileBytes`）。`cd core && go test ./... -count=1 -timeout 900s` 因此失败：`TestSpecCheckGateSpecFilesFitMaxFileBytes` 报 `spec\subagents.md 32871 B（触顶 32768 B）`，`TestSpecCheckGateActiveManifestsFitBudget` 报同一文件经本任务 `implement.jsonl` / `check.jsonl` 注入时超限；子代理注入会截断该节，且直接违反验收标准 AC5「`go test ./...` 通过」。修复方向：精简或移出新段（例如细节留在 `task-workflow.md#phase2-review-loop`，这里只留一句指针），把文件压回 32768 B 以下。涉及规范文件，check 角色不改，交主会话 fix 轮。
- R3 open: 新发现（Fix2 引入的回归）；本轮未修改任何代码/规范/任务工件。
- Fix3 fixed: 压缩 `.specrune/spec/subagents.md` 末尾 `## check 子代理的 review 轮次与账本边界` 段（原 21 行 → 15 行），把账本/状态机/green/3 轮细节改为指针 `req:task-workflow#phase2-review-loop`，保留角色边界：先验证旧 `open`/`fixed`、新 finding 写 `review.md`（不能写时返回主会话）、只修 mechanical/local 并标 `fixed`（待验证）、改过代码/规范/任务工件的一轮不能判绿（写 `review.md` 豁免）、修好标 `verified` / 修不完整标 `reopened`、只报 `Candidate: green|red`（不写最终 `Verdict`、不宣布 green/finished、不运行 `specrune task finish`，主会话确认并收尾），以及五宿主模板一致性句。文件从 32871 B 降到 32427 B（上限 32768 B，余量 341 B）。验证通过：`cd core && go test ./internal/specrune -run "TestSpecCheckGateSpecFilesFitMaxFileBytes|TestSpecCheckGateActiveManifestsFitBudget" -count=1`（4 passed）、`specrune specs --check`、`specrune task validate 11-08-review-fix-loop`、`git diff --check`。待下一轮 fresh check 验证：字节数 < 32768 且两个 gate 测试通过；该段仍含上述边界与 `req:task-workflow#phase2-review-loop` 指针，且未把 `fixed` 当终态。
- R4 verified: `.specrune/spec/subagents.md` 当前 32427 B < 32768 B（`config.go:18`），余量 341 B；`TestSpecCheckGateSpecFilesFitMaxFileBytes`、`TestSpecCheckGateActiveManifestsFitBudget`（含两份 `_Fixture`）4 passed；`subagents.md:398-412` 保留 `req:task-workflow#phase2-review-loop` 指针与全部角色边界（先验旧 finding、写账本/不能写返回主会话、只修 mechanical/local 标 `fixed`、改过工件不得判绿且账本豁免、`verified`/`reopened`、只报 Candidate、不写最终 Verdict、不宣布 green/finished、不运行 task finish、主会话收尾）。

## Rounds

### Round 1 — 2026-11-08
Diff: working tree vs HEAD（branch `feature/review-fix-loop`，25 个已跟踪文件 + 本任务目录）
Reviewer: specrune-check
Verdict: red
New: F1, F2, F3, F4
Verified: none
Notes: 未修改任何 diff 文件（仅创建本账本）。验证通过：`cd core && go test ./... -count=1`（2107 passed / 8 packages）、`go vet ./...`、`go build ./...`、`specrune task validate 11-08-review-fix-loop`、`specrune workflow sync --check`、`specrune specs --check`、`git diff --check`；`.specrune/.template-hashes.json` 的 workflow.md 哈希与实际文件一致；`specrune-review` 三份副本 SHA256 相同；五宿主源与 `.opencode`/`.pi`/`.codex` 安装副本由现有测试和本次人工抽查确认一致。手动渲染 `context --mode phase --step 2.2/2.3` 均含 fresh、review.md、green、3 轮文案。
Confirmation: main session confirms round 1 red — candidate accepted; F1-F4 carried into Fix1.

### Round 2 — 2026-11-08
Diff: working tree vs HEAD（25 个已跟踪文件 + 本任务目录）
Reviewer: specrune-check
Candidate: red
New: F5, F6
Verified: F1, F2, F3, F4
Notes: 本轮未修改代码/规范/任务工件（仅追加本账本），red 来自新增 F5/F6。验证通过：`cd core && go test ./... -count=1 -timeout 900s`（全部包 ok）、`go vet ./...`、`go build ./...`、`specrune task validate 11-08-review-fix-loop`、`specrune workflow sync --check`、`specrune specs --check`、`git diff --check`；`.specrune/.template-hashes.json` 的 workflow.md 哈希与实际文件一致；三份 `specrune-review` 副本 SHA256 一致；五宿主源与 `.opencode`/`.pi`/`.codex` 安装副本由 `TestAgentInstallCopiesMatchPluginSources` 与 `TestCheckAgentsCarryReviewLoopContract` 覆盖。

### Round 3 — 2026-11-08
Diff: working tree vs HEAD（25 个已跟踪文件 + 本任务目录）
Reviewer: specrune-check
Candidate: red
New: F7
Verified: F1, F2, F3, F4, F5, F6
Notes: 本轮未修改代码/规范/任务工件（仅追加本账本），red 来自新增 F7（Fix2 把 `subagents.md` 推过注入预算，`go test ./...` 失败）。F5 在 `.specrune/spec/subagents.md:409-413` 已改为 check 子代理做 finding 级验证（`verified` / `reopened`），并保留候选/最终分工；F6 在 `prd.md:5` 已把 `fixed` 明确为待验证中间态；F1-F4 复核仍成立。验证通过：`go vet ./...`、`go build ./...`、`specrune task validate 11-08-review-fix-loop`、`specrune workflow sync --check`、`specrune specs --check`、`git diff --check`；三份 `specrune-review` 副本 SHA256 相同；五宿主源与 `.opencode`/`.pi`/`.codex` 安装副本哈希一致；`.specrune/.template-hashes.json` 的 workflow.md 哈希与实际文件一致。失败：`cd core && go test ./... -count=1 -timeout 900s`，`TestSpecCheckGateSpecFilesFitMaxFileBytes` 与 `TestSpecCheckGateActiveManifestsFitBudget` 报 `subagents.md` 为 32871 B（上限 32768 B）。
Verdict: red
Cap: round 3 red — default 3-round budget exhausted; ledger handed to the user for an explicit extend/accept/defer/split decision.
Budget: user authorized +1 review round (round 4) on 2026-11-08; the loop continues with F7 as the only open finding.

### Round 4 — 2026-11-08
Diff: working tree vs HEAD（25 个已跟踪文件 + 本任务目录；相对 Round 3 的增量是 Fix3 的 `subagents.md` 压缩与 F6 的 `prd.md` Goal 文案）
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4, F5, F6, F7
Notes: 本轮未修改任何代码、规范、任务工件或模板（仅追加本账本，符合 green 第 2 条），无新 blocker/major。全量 `cd core && go test ./... -count=1 -timeout 900s` 通过（`cli` / `ipc` / `jscompat` / `mem` / `specrune` / `ui` 全部 ok，exit 0）；`go vet ./...`、`go build ./...` 通过；`specrune task validate 11-08-review-fix-loop`、`specrune workflow sync --check`、`specrune specs --check`、`git diff --check` 均 exit 0。`.specrune/workflow.md` 实际 SHA256 与 `.template-hashes.json` 记录一致（4683c3a5…）；三份 `specrune-review` 副本 SHA256 相同（75D1CE17…）。F7 重点复核：`subagents.md` 32427 B < 32768 B，两个 size gate（含 fixture）4 passed；新增段保留 `req:task-workflow#phase2-review-loop` 指针与全部角色边界。F1-F6 在当前文件上逐项复核仍成立。全部 finding 已终态（verified），无 open/fixed 遗留。
Verdict: green
Confirmation: main session confirmed Round 4 candidate green — F1-F7 verified, no open findings, no code/spec/task edits in the round; the task may proceed to Phase 3.
