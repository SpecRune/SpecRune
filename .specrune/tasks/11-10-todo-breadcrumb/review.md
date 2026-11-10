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

### F6 · minor · .specrune/spec/task-workflow.md:31（引用形态表例句失真）
Evidence: R1 不变量引用形态表的「单点」行,实例列写 `Step 2.2 dispatch a fresh specrune-check; findings go to review.md`,出处列写「两份模板的 base 块」。0773214d 后该例句在两份 base 块中均不存在——native base 块改为区间写法 `Steps 2.2-2.3 dispatch a fresh specrune-check (findings go to review.md), …`(分号也改成了括号),tdd base 块的单点写法编号是 2.4 不是 2.2。单点写法本身仍在(两份 base 块的 `Step 2.1` / tdd 的 `Step 2.4`),citesStep 行为不受影响,纯文档失真;但「实际出处」列成了假话,照例句 grep 模板找不到。同文件 404 行已用新写法 `Steps 2.2-2.3`,仅 31 行漏同步。
- R3 open: spec 属任务工件外文件,check 子代理按职责不修,报主会话走 specrune-update-spec 同步例句。

### F7 · minor · core/internal/specrune/tdd_dispatch_test.go:107-128（tdd base 块行数断言缺口）
Evidence: 本次改动的 7 块中,tdd `in_progress` base 块(workflowtemplates.go:158-165,本次加了 todo 行并合并 green/full-text)没有任何行数断言——TestTDDInlineBlocksKeepCheckInTheMainSession 的 6 行断言只覆盖 `in_progress-inline` / `in_progress-check-inline` 两个 inline 块,TestTDDPhase2BreadcrumbsCarryReviewLoop 只查关键词不查行数。native 侧 TestBreadcrumbBlocksStayShort 遍历全部 10 块,守护不对称。当前该块 6 行恰好合规;若后续有人给它加一行,无测试会红。
- R3 open: 补一行把 StatusInProgress 加进 tdd 行数断言循环即可;本轮只读不修。

### F8 · minor · 新增 todo 指令行无测试守护（全仓 *_test.go 0 命中）
Evidence: grep `todo_write|TodoWrite|Track these steps` 在 core/internal 全部测试文件中 0 命中。7 个 in_progress 块新增的 todo 跟踪指令行(R1-R4 的核心交付)删除后不会有任何测试失败——TestBreadcrumbBlocksStayShort 只数行数,TestInProgressBlocksCarryReviewLoop/TestTDDPhase2BreadcrumbsCarryReviewLoop 只查 review 闭环关键词。与既有守护先例(后者注释明言「文案丢了就静默退回旧行为」)同类缺口:逐轮注入的文案同样会静默丢。
- R3 open: 建议在 TestInProgressBlocksCarryReviewLoop 与 tdd 对应断言中加 `Track these steps` / `todo_write` 关键词;本轮只读不修。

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

### Round 3 — 2026-11-10（对抗性复审,立足前两轮遗漏）
Diff: commit 0773214d（已提交）vs 0773214d^
Reviewer: specrune-check
Candidate: red
New: F6, F7, F8
Verified: F1/F2/F3/F4/F5 状态复核无变动(F4 verified、F1/F5 deferred、F2/F3 rejected,均 terminal)
Notes:
- 检查点 1（隐性语义损失/全仓引用）:grep `Inline reads spec files directly`、`lint and tests are the check pass`、`repeat 2.2-2.3`、`Step 2.2 dispatch a fresh`、`Full text: specrune context`、`Green: no new blocker`——被删原句在文档/CLI 帮助/其他模板中除 spec:31(见 F6)外无引用。validate_workflow_test.go:486 的例句 "Step 2.2 dispatch the check agent" 是手工构造用例非模板转抄,无漂移。合并行 "Steps 2.2-2.3 dispatch a fresh specrune-check (findings go to review.md)" 语义无损(fresh/review.md/specrune-check/fix 均在)。
- 检查点 2（双语/翻译）:README.md、docs/ 不引用这些块内容,无中文翻译文件需同步。
- 检查点 3（step id 对齐）:"Steps 2.2-2.3" 与 workflow.md `#### 2.2 Review` / `#### 2.3 Fix findings` 对齐;citesStep 生产校验器区间展开使 2.2/2.3 可达性成立(测试全绿佐证);"repeat until green" 替代 "repeat 2.2-2.3" 闭环语义不变;`--step N.N` 为占位符,`specrune context` 解析的是 workflow.md 标题(本次未改)。
- 检查点 4（块数覆盖）:native 模板 10 块 = 安装副本 10 块,`len(tpl)!=10` 硬断言 + 全量逐字循环吻合;TestBreadcrumbBlocksStayShort 遍历全部 10 块无覆盖外块。缺口在 tdd 侧:tdd base in_progress 块无行数断言(F7);tdd 9 块不参与安装副本比较属设计(tdd 变体不装到 .specrune/workflow.md)。
- 验证:`go test ./internal/specrune/ ./internal/cli/ -count=1` 全绿(45s/113s,exit 0)。
- Candidate: red 因 F6(spec 漂移,需主会话决定是否 specrune-update-spec)与 F7/F8(测试守护缺口)——均为 minor 不阻塞行为正确性,但本轮为只读轮,交主会话裁决后需 fresh round 验证。

### F9 · nit · core/internal/specrune/sessionctx_budget_test.go:61（G1 改动遗留的陈旧注释）
Evidence: 常量已 350→400 且常量处注释同步更新（22-24 行），但 `TestActiveTaskInjectionStaysUnderBudget` 的函数注释仍写「钉住有当前任务时的每轮体量 ≤350 tok」，同文件自相矛盾。纯注释失真，断言本身用常量，行为无影响。
- R4 deferred: 本轮只许写 review.md 无法修；一词之差，留主会话顺手把 350 改 400（或随下轮提交带上）。

## Rounds（续）

### Round 4 — 2026-11-10（最终 fresh check，验证 F7/F8/G1/G2 修复轮）
Diff: working tree vs HEAD（F6 spec 例句、F7/F8 测试、G1 预算 350→400、G2 括号补 todowrite——scaffold.go 4 块 + workflowtemplates.go 3 块 + .specrune/workflow.md 4 安装副本 + spec/task-workflow.md）
Reviewer: specrune-check
Candidate: green
New: F9
Verified: F6, F7, F8
Notes:
- F6 verified：spec/task-workflow.md:31 例句改为 `Step 2.1 load specrune-before-dev, dispatch specrune-implement`，出处列同步改写；grep 模板确认该句在 native base 块逐字存在，失真消除。
- F7 verified：TestTDDInlineBlocksKeepCheckInTheMainSession 拆成两层循环——外层行数断言遍历 in_progress / in_progress-inline / in_progress-check-inline 三个块（补上 base 块），内层 must 列表仍只查两个 inline 块，语义正确（base 块派发 specrune-check，不满足 inline must 列表）。
- F8 verified：新增 TestInProgressBlocksTrackWithHostTodoTool——native 4 块 + tdd 3 块正向断言 `todo tool when it has one`，6 个非 in_progress 块负向断言不得含 `todo tool`（防泄漏到 planning/终态/delegated）。断言不含括号内容，G2 改名后仍绿（实测通过）。todo 指令行删除即红，守护缺口补上。
- **G1 性质核实（本轮重点）**：grep 全仓 `activeTaskInjectionTokens` 仅 4 处命中，全部在 sessionctx_budget_test.go（定义 + budgetBytes 换算 + 断言 + 报错文案）——**纯测试闸门，不是产品代码里的真实预算**。产品注入链（RenderSessionVolatile/BuildBreadcrumb）无任何逐轮 token/字节预算或截断逻辑，面包屑多长送多长；仓库唯一的运行时截断是 TruncateUTF8，仅用于 context.go 的文件读取路径，与逐轮注入无关。15KB 上限（maxInjectedBytes）同样在 injection_invariants_test.go 测试层，管 stable+volatile（不含面包屑）。因此 350→400 只放宽「该多小」的目标断言，不会掩盖任何产品层截断行为——不存在可被掩盖的行为。单位语义：400 是 token，经 charsPerToken=3.6 换算 1440 字节，与常量注释一致，仍远低于 15KB 防事故线。遗留 F9（测试函数注释仍写 ≤350）。
- G2 verified：7 块括号全部为三名字版 `(todo_write / TodoWrite / todowrite)`——scaffold.go 4 native 块、workflowtemplates.go 3 tdd 块、.specrune/workflow.md 4 安装副本逐字一致（TestTemplateAndInstalledCopiesMatch 通过）；块正文仍 6 行（TestBreadcrumbBlocksStayShort + F7 的 tdd 行数断言通过）；research 卡风险点 2（opencode 名字差一字符）落地解决。
- 全量验证：`go test ./... -count=1` 全绿（cli 112s、specrune 45s，exit 0）；`go vet ./...` 通过；`gofmt -l core/` 仅报 cli/help_test.go 与 prompt.go（F5 预存，deferred，非本轮发现）。
- F1-F5 状态复核：F1 deferred / F2 rejected / F3 rejected / F4 verified / F5 deferred，diff 无相关变动，状态不变，terminal。
- 本轮未编辑任何代码/规格/任务工件（仅写 review.md），无新 blocker/major；F9 为 deferred nit。Candidate: green。

### Round 5 — 2026-11-10（合并交互对抗性复审：e2ccf7e2 = bd8bd598 + c7fdeaa5）
Diff: merge commit e2ccf7e2 vs 两父（本地 0773214d/bd8bd598 vs 上游 6 提交）
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1-F9 状态复核无变动（均 terminal，本轮 diff 不触及）
Notes:
- 检查点 1（install-one-command vs DSH 承诺）：dsh adapter 的 actualScope 纠正保留（plugins/dsh/src/install.mjs:857-863，显式 project 仍纠正为 global 并告警）；installer-core 的自动 init 双分支均不可达 DSH——project 分支要求 targets.scope==="project"（dsh 恒 global），global 继承分支带 `scopeSupported(adapter,"project")` 守卫（npm/cli/lib/installer-core.mjs:1466），dsh 的 actualScope 使其为 false 并有注释「只支持 global 的适配器（dsh）没有项目级安装，不补 .specrune/」。`--developer` 选项 DSH 显式忽略（README 与 usage 均注明）。skills 子命令的 dsh project→global 纠正在 core/internal/cli/skills.go，上游未触碰。
- 检查点 2（--force 备份 vs workflow.md）：c7fdeaa5 的 core 侧改动全部在 skillsinstall.go（技能文件路径，backupSkillFile 仅技能 install 覆盖时调用）；.specrune/workflow.md 的更新走 updater.go，上游 6 提交未触碰。installer-core 侧 .bak 只作用于宿主中立目录文件（~/.dsh/specrune/ 下），不在项目 .specrune/ 内。legacy .template-hashes.json 兜底仅 project scope 读取（skillsinstall.go: `t.Scope == SkillsScopeProject`），DSH global 安装不读项目文件。无共用路径交叉。
- 检查点 3（todo 7 块 vs 上游模板改动）：`git diff bd8bd598..e2ccf7e2 -- core/` 仅 misc.go（帮助文本）、skillsinstall.go、skillsinstall_test.go 三文件，全部上游侧；上游 6 提交未触碰 scaffold.go/workflowtemplates.go/validate_workflow*。合并树中 scaffold.go/workflowtemplates.go 相对上游侧的差异恰为本地 todo 改动（15 行），无冲突无覆盖。
- 检查点 4（版本/定位链）：plugins/dsh/locate.js 五档定位未动，npm/cli/lib/launcher.js（TARGETS 唯一处）不在上游 diff 中，镜像仍同步；publish.mjs 改动（78fbff58/f053d042）仅发布流程，不经本地安装链路。installer-core API 版本闸门：dsh REQUIRED_CORE_VERSION=1，上游大改后 INSTALLER_CORE_VERSION 仍为 1，未 bump——兼容性由测试背书：plugins/dsh 全部 41 个 node 测试通过，npm/cli installer-core 36 个测试通过。
- 验证：合并 commit 干净 worktree（临时 git worktree）上 `go test ./internal/specrune/` 仅 TestInstallSkillsUpdatesUnmodifiedOutdatedFile 与 TestInstallSkillsKeepsUserModifiedFile 失败，两者均为 /private/var symlink 路径模式（kept/skipped 列表记 /private/var 前缀、断言用 /var 前缀 abs），上游纯净树 c7fdeaa5 同样失败，环境固有非合并引入（后者不在主会话给的已知清单，但同类模式，建议并入已知清单）。`go test ./internal/cli/` 全绿（110s）。
- ⚠ 工作区状态知会（非 finding，不属合并交互）：主工作区有大量未 staged 删除（git status ` D` 的 .agents/skills/specrune-*），导致主树跑 specrune 包会多失败 6 个（TestSkillCopiesMatchEmbeddedSourceEverywhere、TestBrainstormSkillEmbeddedSourceMatchesInstalledCopy、TestSetupSkillHasCodexPolicy、TestCodexResearchStrictDispatchContract、TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 等）；干净树全部通过。主会话在本工作区跑测试前需先处置这批删除。
- 本轮只读（仅写 review.md），无新 blocker/major → Candidate: green。

### Verdict — 2026-11-10 (main session)
Verdict: green
Round 2 为 green 候选，主会话确认：全部发现 terminal（F1 deferred / F2-F3 rejected / F4 verified / F5 deferred 预存 gofmt 另行处理），验收标准满足，测试全绿。F5 不随本任务处理——修复会触发新一轮检查，收益不值当，留待仓库整体 gofmt 清理时一并解决。
