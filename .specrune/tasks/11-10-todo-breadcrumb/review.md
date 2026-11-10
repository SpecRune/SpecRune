# Review ledger

## Findings

### F1 · minor · core/internal/specrune/scaffold.go:352-355（in_progress-inline 块）
Evidence: 压缩删除了 "Inline reads spec files directly; lint and tests are the check pass."。前半句的语义由同文件 planning-inline 块承载（"Inline mode reads spec files directly instead of via jsonl manifests"，scaffold.go:326），但 planning-inline 是 Phase 1 状态注入的块，in_progress 状态逐轮注入时不可见；后半句 "lint and tests are the check pass" 在模板源、安装副本与 workflow.md step 2.2 正文中均无同义表达（grep 确认），inline 模式下「check 手段是什么」的提示丢失。缓解：spec 审计钉住的关键锚点 `check.jsonl` 保留（`TestInProgressInlineKeepsCheckManifest` 通过），check 手段的完整要求由 check.jsonl 引用的 spec（engineering.md、quality-guidelines）承载，块仍指向它。
- R1 deferred: 6 行预算内无法同时容纳 todo 指令与该句；关键锚点未丢，语义弱化属可接受取舍。若后续轮次预算松动可恢复一句 "lint and tests are the check pass"。

### F2 · nit · .specrune/tasks/11-10-todo-breadcrumb/prd.md:17,26（PRD 清单漏列）
Evidence: PRD R1 与验收标准写「native 3 个变体 / 共 6 块」，但 native 模板实际有 4 个 in_progress 变体（含 `in_progress-implement-inline`），实现改了 7 块。7 块覆盖与 PRD Goal「全部 in_progress 面包屑变体」及 spec breadcrumb-routing R1 契约表（列 4 个 native 变体）一致，是 PRD 清单笔误而非实现超范围。
- R1 rejected: 实现方向正确，不改代码；PRD 属任务工件，留给主会话知悉即可。

### F3 · nit · core/internal/specrune/scaffold.go:344 等 7 处 todo 指令行
Evidence: 指令行写 "replace the whole list at each dispatch and each completion"，纯 inline 块（in_progress-inline）中无 dispatch 场景；但行首条件式 "when it has one" 与 "each completion" 兜底，语义仍可达。不阻塞。
- R1 rejected: 措辞是三种派发模式的公共行，为模板一致性刻意共用，改写反而引入 7 处分叉。

### F4 · minor · core/internal/specrune/skillsinstall.go:1291（预存，非本任务引入）
Evidence: HEAD 版本文件尾多一个空行（`gofmt -l` 在 HEAD 即报），与本任务无关。已确认工作区此前无该文件改动。
- Fix1 fixed: 删除文件尾多余空行（diff 仅 1 行删除）；`gofmt -l internal/specrune/` 转空，`go build ./...` 通过。needs a fresh round（本轮编辑了代码，按规则不能判 green）。
- R2 verified: 当前 diff 中 skillsinstall.go 改动确认为仅删文件尾 1 空行；`gofmt -l core/internal/specrune/` 为空。

### F5 · nit · core/internal/cli/help_test.go、core/internal/cli/prompt.go（预存，非本任务引入）
Evidence: `gofmt -l core/` 报这两个文件未格式化；git stash 验证 HEAD 版本同样报出，属仓库预存问题，不在本任务 diff（git status 两文件无改动）。
- R2 deferred: 与本任务无关，且本轮职责禁止修代码；留给主会话决定是否另开顺手修复（修复轮会再次触发 fresh-check 要求）。

## Rounds

### Round 1 — 2026-11-10
Diff: working tree vs HEAD（.specrune/workflow.md、core/internal/specrune/scaffold.go、workflowtemplates.go，另加本轮 F4 修复）
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4
Verified: none
Notes:
- PRD 验收逐条：7 个 in_progress 块（native 4 + tdd 3）均含 todo 跟踪指令行，措辞条件式（"when it has one"），点名 todo_write / TodoWrite 两个通用工具名，无 DSH/DeepSeek 专名（grep 确认）；整表替换语义（"replace the whole list at each dispatch and each completion"，R4）在句中。
- 逐块对照 `git show HEAD:` 基线：in_progress 块 2.2/2.3 两行合并未丢关键词（fresh / review.md / fix open findings / repeat 均在）；`TestInProgressBlocksCarryReviewLoop` 的全部关键词（review.md、fresh、green、no new blocker/major、closed、specrune task finish）逐块仍在。
- 每块行数 ≤6：native 4 块与 tdd 3 块的块正文均为 6 行（含新增 todo 行），`TestBreadcrumbBlocksStayShort` 通过。
- 模板/安装副本一致性：`TestTemplateAndInstalledCopiesMatch`（10 块逐字一致）通过。
- R6：`go test ./... -count=1` 全绿（exit 0）、`go vet ./...` 通过、`gofmt -l` 修复 F4 后转空。
- Candidate: red 仅因本轮编辑了 skillsinstall.go（F4 预存 gofmt 问题，按主会话指示顺手修复）；任务本身无 blocker/major 发现。下一轮 fresh check 验证 F4 后即可判 green 候选。

### Round 2 — 2026-11-10
Diff: working tree vs HEAD（.specrune/workflow.md、core/internal/specrune/scaffold.go、skillsinstall.go、workflowtemplates.go）
Reviewer: specrune-check
Candidate: green
New: F5
Verified: F4
Notes:
- F4 verified：skillsinstall.go 的 diff 仅为删除文件尾 1 空行（@@ -1288,4 +1288,3 @@ 单行删除），无其他污染；`gofmt -l core/internal/specrune/` 为空。
- F1（minor, deferred）、F2（nit, rejected）、F3（nit, rejected）状态复核：diff 中 in_progress-inline 块措辞与轮 1 记录一致（"lint and tests are the check pass" 仍不在），状态不需变动，均为 terminal。
- 任务本体复核：7 个 in_progress 块（scaffold.go 4 native + workflowtemplates.go 3 tdd，workflow.md 为同 4 块安装副本）的 todo 指令行逐字在 diff 中；grep 确认新增行无 DSH/DeepSeek/orca 等宿主专名；块内关键词（fresh / review.md / green / no new blocker/major / specrune task finish）未动。
- 验证：`go vet ./...` 通过；`go test ./... -count=1` 全部 ok（cli 117s、specrune 45s 等，exit 0）。
- `gofmt -l core/` 非 空：报 core/internal/cli/help_test.go 与 prompt.go —— git stash 验证为 HEAD 预存，不在本任务 diff，记 F5（nit, deferred），不阻塞 green。
- 本轮未编辑任何代码/规格/任务工件（仅写 review.md），无新 blocker/major，全部发现 terminal → Candidate: green。

### Verdict — 2026-11-10 (main session)
Verdict: green
Round 2 为 green 候选，主会话确认：全部发现 terminal（F1 deferred / F2-F3 rejected / F4 verified / F5 deferred 预存 gofmt 另行处理），验收标准满足，测试全绿。F5 不随本任务处理——修复会触发新一轮检查，收益不值当，留待仓库整体 gofmt 清理时一并解决。
