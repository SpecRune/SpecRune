# Review ledger

## Findings

### F1 · blocker · core/internal/specrune/goal_document.go:31

Evidence: 验收 3。核心把 `<pre>` 内的示例当成正文。将 `Verdict: red\n\n<pre>\nVerdict: green\n</pre>\n` 送入 `task goal-input review --stdin --json`，得到 `approved: true`。把步骤 2.1 的唯一标题放在同样的示例中，`workflow` 仍返回 `valid: true`。原生守卫直接采信这两个结果。

- R1 open: 示例内的裁决、复验事件和步骤标题不能充当有效依据，无法判定边界时停止。
- Fix1 fixed: 复用验收扫描器过滤 HTML 示例中的裁决、复验、操作号和步骤，拒绝未闭合的原样块。
  Proof: core/internal/specrune/goal_document.go:59 TestGoalHTMLExamples 修复前报 pre example approved review 和 pre example supplied step 2.1，修复后五种 HTML 示例、正文与未闭合反例均通过。
- R2 verified: `goal_document.go:59` 复用 HTML 块判断。实际 CLI 拒绝示例内的裁决、复验和步骤，正文中有效的裁决可用。

### F2 · blocker · core/internal/specrune/goal_review.go:293

Evidence: 验收 3，req:phase2-review#phase2-review-contract R1。在 `TestGoalReviewApprovedFindings` 的 verified 例子和最终裁决之间插入一条 R3 reopened，说明中用反引号引用 HTML 注释开闭符。实际返回通过，删掉说明中的注释符则拒绝。被判为 ambiguous 后整条事件跳过，后续裁决覆盖临时失效状态。

- R1 open: 明确的重新打开事件不能漏读。无法判断的事件拒绝通过，普通说明后仍可出现新裁决。
- Fix1 fixed: 保留含行内注释符的重开事件，跨行边界不明时同时检查原行和可见正文。
  Proof: core/internal/specrune/goal_review.go:338 TestGoalReviewApprovedFindings/reopened_literal 修复前带反引号的 R3 重开仍获通过，修复后拒绝。跨行示例、未闭合反引号和重新修复后复验也符合预期。
- R2 verified: `goal_review.go:338` 保留带反引号注释符的重开事件。R3 重开时拒绝，追加 Fix3 及 R4 复验后通过。

### F3 · blocker · core/internal/specrune/goal_review.go:313

Evidence: req:phase2-review#phase2-review-contract R3。原生简写 `### F1\n- R1 major calc.py:2 open. Wrong sign\n- R1 deferred: later\nVerdict: green` 被接受，去掉标题则拒绝。先用 F1 简写报告问题，再用正式标题声明 blocker 后延期，同样误放行。只在初次遇到编号时读取级别，后续级别丢失。

- R1 open: 按同一编号核实级别。未知级别不能自行当作可延期的轻微问题，冲突时停止。
- Fix1 fixed: 标题和事件共同确定同一编号的级别，冲突时停止。仅明确的 minor 和 nit 可附理由延期或驳回。
  Proof: core/internal/specrune/goal_review.go:284 TestGoalReviewApprovedFindings/event_severity 修复前带 F1 标题的 major 可直接延期，修复后拒绝。后补级别、未知或冲突级别和合法 minor 对照通过。
- R2 verified: `goal_review.go:284` 按编号核实级别。事件声明的 major 和后补 blocker 均不能延期。合法 minor 对照及未知和冲突级别回归通过。

### F4 · blocker · core/internal/specrune/workflow.go:687

Evidence: 验收 3，req:task-workflow#validate-workflow-contract。配对状态块只提供 2.1、2.2 两个标题。`Step 2.1.2`、`Step 2.1b` 与 `Steps 2.1, 2.2, and 2.3` 均被接受。去掉 and 前的逗号后才报告缺 2.3。核心只解析了可识别的编号前缀。

- R1 open: 核实完整数字引用及并列项，保留句末标点、常规并列与跨阶段区间只核对端点的语义。
- Fix1 fixed: 正向校验与反向可达性共用完整编号和并列项，拒绝残缺编号、缺上界及倒序区间，保留句末标点和跨阶段端点。
  Proof: core/internal/specrune/workflow.go:38 TestWorkflowStepReferenceBoundaries 修复前在 workflow_test.go:22 误收 Step 2.1.2 和 Step 2.1b，第 32 行未发现缺少 2.3，反向断言也失败。修复后全部通过。
- R2 verified: `workflow.go:38` 拒绝不完整编号及缺少末项的并列引用，补齐后通过。核实反向可达性与跨阶段端点。

### F5 · blocker · core/internal/specrune/goal_review.go:330

Evidence: req:phase2-review#phase2-review-contract R1、R3。明确声明 F1 为 major 时，R1 open 后直接写 R1 verified、候选通过及裁决通过，实际被接受。最后一次赋值覆盖了未解决事件。

- R1 open: 有明确发现编号和轮次时不允许同轮关闭仍待修复的重大问题。保留无操作号旧式简写中用 R1 表示问题代号的语义。
- Fix1 fixed: 重大问题打开或重开后先修复，有明确轮次时在后续轮次复验。保留原生简写用 R1 表示问题代号的语义。
  Proof: core/internal/specrune/goal_review.go:298 TestGoalReviewApprovedFindings/same_round_major 修复前同轮打开后直接复验获通过，修复后拒绝。同轮修复和复验、重开后缺少修复、简写缺少修复均被拒绝，有效旧式复验仍通过。
- R2 verified: `goal_review.go:298` 拒绝重大问题未修复直接复验和同轮关闭，接受后续复验与合法原生简写。严格操作号回放通过，错配和覆盖被拒。

## Rounds

### Round 1 — 2026-12-29

Diff: 集成基线树 `34703e4d` 至暂存树 `1bb42e15`
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1, F2, F3, F4, F5
Verified: none

核对 14 份派发材料、上游意见和完整门禁。独立复跑核心、Codex 进程及 102 项 Node 定向测试，既有用例通过。五项未覆盖的反例均以真实 CLI 复现。带操作号的严格账本正例通过，不一致和额外覆盖被拒绝。本轮只读，主会话据返回记录判定并落盘。

### Round 2 — 2026-12-29

Diff: 集成基线树 `34703e4d` 至暂存树 `c02b92ce6395500b605d91e66c0f8613d3e95918`
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: F1, F2, F3, F4, F5

新检查者只读核实了五项失败断言、修复位置和守卫进程对照。独立复跑核心、CLI 和 Codex 守卫定向用例，Node 122 项通过，零跳过。候选包 20 个直接输入均符合预期。主会话在相同树上完成完整门禁和独立副本检测，确认没有未决问题。约定已同步到现有四份规范。
