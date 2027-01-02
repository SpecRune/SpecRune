# Review ledger

## Findings

### F1 · major · .specrune/spec/architecture.md:8
Evidence: 组件描述仍写「`core/internal/specrune/` 是规范索引、技能安装、doctor 与任务/会话生命周期的跨上下文编排包装」，且全文未出现 `internal/install`/`internal/project`/`internal/doctor`（`grep -n "internal/install\|internal/project\|internal/doctor\|internal/specrune" .specrune/spec/architecture.md` 只命中第 8 行对 specrune 的描述）。本任务后 specrune 只剩 3 个包装文件（`task_lifecycle.go`/`ops.go`/`rename.go`，297 行），不再承担技能安装与 doctor；`.specrune/spec/core/directory-structure.md:19` 同样只列 `specrune`、`task`、`workflow`、`session`、`decisions`、`mem`、`tracker`，未列三个新包。check.jsonl 明确要求核对 architecture.md「包边界与组件描述是否同步」与 directory-structure.md「目录约定」；design.md 提交序列第 3 步要求同步本任务直接涉及的规格锚点。`git status --short .specrune/spec/architecture.md` 为空（未改）。
- R1 open: 需在规格同步步骤更新两处包边界描述（列出 install/project/doctor 并收窄 specrune 为编排包装），或在会话记录里显式声明留给 `01-02-retire-specrune-package` 收口；本轮为只读审查，不改规格。
- R2 verified: architecture.md:8 与 directory-structure.md:19 均已改写——列出 `install`/`project`/`doctor` 三包职责，`specrune` 收窄为「只剩任务/会话生命周期的跨上下文编排包装（3 个源文件、7 个入口）」，directory-structure.md:19 另加「`project → install` 是两者间唯一方向」。依赖描述与实现逐项复核一致：`go list -f '{{join .Imports " "}}'` 得 install={config,disk,install/assets,workflow}、project={config,disk,fslock,install,session,spec,task,workflow}、doctor={config,disk,install,install/assets,session,task,workflow}、specrune={config,disk,session,task,workflow}。改后 `specrune specs --check` 通过（无悬空引用、无重复锚点、无孤儿规范）。

### F2 · minor · .specrune/spec/breadcrumb-routing.md:268
Evidence: 该行仍写「`core/internal/specrune/scaffold.go` 的 `DefaultWorkflowMD()`」；`core/internal/specrune/scaffold.go` 已迁到 `core/internal/project/scaffold.go`（HEAD 时该路径存在，属本任务引入的悬空锚点）。同类：`.specrune/spec/workflow-surface-consistency.md:42` 仍写 `core/internal/specrune/workflow_consistency_test.go`，实际已迁到 `core/internal/project/workflow_consistency_test.go`。
- R1 open: 规格锚点路径随搬迁失效，建议随规格同步一并改到新路径（或显式留给 retire 子任务）。
- R2 rejected（部分）: workflow-surface-consistency.md:42 已 verified——`core/internal/project/workflow_consistency_test.go` 存在，`TestInstalledCanceledBlockMatchesTemplates` 等断言确在其中。但 breadcrumb-routing.md:268 改成 `core/internal/project/scaffold.go` 的 `DefaultWorkflowMD()` 仍是错锚点：`DefaultWorkflowMD()` 实际在 `core/internal/workflow/workflowtemplates.go:404`（`grep -rn "func DefaultWorkflowMD" internal/` 唯一命中；project 侧测试也是 `workflow.DefaultWorkflowMD()`，见 project/workflow_consistency_test.go:140），workflow-templates.md:13 亦写 `core/internal/workflow/workflowtemplates.go`。且 HEAD 的 `core/internal/specrune/scaffold.go` 从未定义过该函数（HEAD 该文件只有 DefaultConfigYAML/DefaultGitignore/InitProject 等），故这处锚点在 HEAD 即已陈旧、非本任务引入，但本轮把它改成了另一个错锚点。半修的一半转记 F6。

### F3 · minor · .specrune/spec/core/directory-structure.md:45
Evidence: 修改过的规格里多条「验证：go test ./internal/specrune（…）」指向已迁走的测试：directory-structure.md:45 技能落点/清单归属断言现在 `internal/install`；manifest-diff.md:9/35 的 `TestAnalyzeChangesReportsUndistributedPaths` 在 `core/internal/install/undistributed_test.go`；storage-guidelines.md:27 消融锁断言在 `core/internal/project/ablationstore_test.go`、:63 同批路径重写在 `internal/install/migrationapply.go` 对应测试；workflow-templates.md:110 `TestBreadcrumbSurfaceBudget`/`TestSkillMainDocsBudget` 在 `core/internal/doctor/prompt_surface_test.go`。这些文件本轮都改过锚点路径，但验证行未同步。
- R1 open: 可随 F1 一并更新，或在会话记录声明留到 `01-02-retire-specrune-package` 统一收口。
- R2 verified: 逐条复核——directory-structure.md:45 `go test ./internal/install ./internal/cli`（技能落点/清单归属断言在 install，`TestSkillCopiesMatchEmbeddedSourceEverywhere` 在 `install/projectdisabled_skills_test.go`）；manifest-diff.md:9/15/23/29/35/41 六处全部由 `./internal/specrune` 改为 `./internal/install`（`TestAnalyzeChangesReportsUndistributedPaths` 在 `install/undistributed_test.go`），实现锚点同步改为 `install/manifestprune.go`/`updater.go`；storage-guidelines.md:23 标题改为 `core/internal/project/ablationstore.go`、:25 验证改为 `./internal/fslock ./internal/project`（消融锁断言在 `project/ablationstore_test.go`）、:35/:55/:59/:63/:75/:83 改为 `./internal/install`，:63 实现锚点改为 `install/migrationapply.go`，:73 改为 `install/templatehash.go`；workflow-templates.md:98 改为 `doctor/prompt_surface.go`、:110 改为 `./internal/doctor ./internal/specrune`（`TestBreadcrumbSurfaceBudget`/`TestSkillMainDocsBudget` 在 doctor、`TestAgentTextBudgets` 仍在 specrune）、:166/:169 改为 `./internal/specrune ./internal/project`（`ValidateWorkflow` 必测项与 `terminal_reachable_test.go` 仍在 specrune，`workflow_consistency_test.go` 在 project）；npm-distribution.md:43/:45 改为 `install/installchannel.go` + `./internal/install ./internal/cli`（`TestInstallChannelForMatchesNodeModules` 在 `install/installchannel_test.go`）；skill-docs-package.md:3/:29 改为 `install/assets/skills/` + `./internal/specrune ./internal/install`。全部命中真实存在的包与测试文件。剩余同类项记 F7。

### F4 · nit · core/internal/install/manifestprune.go:442
Evidence: 注释仍写「import 的保护面独立在 specrune.LegacyRootCleanup 里」，但 `LegacyRootCleanup` 已迁到 `core/internal/project/legacyroot.go:53`，cli 调用点为 `core/internal/cli/import_flow.go:318` 的 `project.LegacyRootCleanup`。注释与实际符号不一致（无行为影响）。
- R1 open
- R2 verified: core/internal/install/manifestprune.go:442 现写「import 的保护面独立在 project.LegacyRootCleanup 里（坏块时保留整树）」，与 `core/internal/project/legacyroot.go:53` 的 `func LegacyRootCleanup` 及 `core/internal/cli/import_flow.go:318` 的 `project.LegacyRootCleanup(root, retained)` 一致。纯注释改动，`gofmt -l .` 无输出、`go vet ./internal/install` 通过。

### F5 · nit · core/internal/project/ablation_roundtrip_test.go:3
Evidence: 文件里有两个连续 `import (...)` 块（`os/path/filepath/strings/testing` 与 `disk/install` 分两块），是迁移合并留下的痕迹；`gofmt -l` 不报（gofmt 允许），但风格与同仓其它测试文件不一致。
- R1 open
- R2 verified: core/internal/project/ablation_roundtrip_test.go:3-12 已合并为单个 `import ("os" / "path/filepath" / "strings" / "testing" / 空行 / "specrune/internal/disk" / "specrune/internal/install")`，标准库与仓内包分组保留，无导入丢失（`go test ./internal/project` 全绿）。同类残留记 F8。

### F6 · minor · .specrune/spec/breadcrumb-routing.md:268
Evidence: 该行现写「`core/internal/project/scaffold.go` 的 `DefaultWorkflowMD()`」，但 `DefaultWorkflowMD()` 唯一定义在 `core/internal/workflow/workflowtemplates.go:404`；`core/internal/project/scaffold.go` 里没有该函数（该文件只有 migrateLegacyWorkspaceIndex/ensureDefaultGitignoreRules/RemoveJournalMergeRule/mergeConfigWrite/InitProject/sortStrings）。同仓 workflow-templates.md:13 写的正是 `core/internal/workflow/workflowtemplates.go`。HEAD 的 `core/internal/specrune/scaffold.go` 同样没有该函数，所以这是既有陈旧锚点，但本轮 F2 修复把它改成了另一个错锚点（既没修好，又让「已同步」的说法失实）。属 F2 复发。
- R2 deferred（minor）: 应改为 `core/internal/workflow/workflowtemplates.go` 的 `DefaultWorkflowMD()`。本轮为只读审查，不改规格；不改不构成回归（HEAD 同样错，且不属 check.jsonl 两项核对对象，`specrune specs --check` 不校验 Go 源路径），建议父会话在本任务规格同步里顺手改，或随 `01-02-retire-specrune-package` 收口。

### F7 · minor · .specrune/spec/workflow-surface-consistency.md:44,48
Evidence: F2 已把 :42 的守护锚点改成 `core/internal/project/workflow_consistency_test.go`，但紧邻的 :44 与 :48 两条验证行仍只写 `go test ./internal/specrune ./internal/cli（工作流模板与流程表面一致性测试）`，缺 `./internal/project`。守护清单里的「breadcrumb 断言按模板参数化」「每个 breadcrumb 中的 step 引用必须在当前模板存在对应标题」「每个模板 Phase 3 编号连续无洞」「源码模板与安装副本块正文逐字一致」由 `TestEveryTemplateMeetsBreadcrumbStandard`、`TestBreadcrumbStepIdsResolveInTheirOwnTemplate`、`TestEveryTemplatePhase3NumberingHasNoHoles`、`TestInstalledCanceledBlockMatchesTemplates`（均在 `internal/project/workflow_consistency_test.go`）断言。属 F3 同类复发：锚点改了、验证行没跟上。
- R2 deferred（minor）: 验证行应补 `./internal/project`。理由同上：不构成行为回归，只影响验证命令的完整性；建议与 F6 同批收口。

### F8 · nit · core/internal/project/reinit_baseline_test.go:3
Evidence: 与 F5 同型的迁移残留——文件里有两个连续 `import (...)` 块（`path/filepath`+`testing`+`specrune/internal/install/assets` 一块，`disk`/`install`/`workflow` 另一块）。`gofmt -l` 不报；`internal/install`/`internal/project`/`internal/doctor`/`internal/specrune` 四包内只剩这一处。
- R2 deferred（nit）: 风格残留，无行为影响；`gofmt`/`go vet` 均通过，可随下一次触碰该文件时合并。

## Rounds

### Round 1 — 2027-01-02
Diff: working tree vs HEAD (e36b6bbd)
Reviewer: specrune-check
Candidate: red
Verdict: red（主会话确认：F1 major 需修复；F2-F5 随修复轮一并处理）
New: F1, F2, F3, F4, F5
Verified: none

检查记录（只读轮，唯一写入本文件）:
- 依赖与方向：`go list -f '{{join .Imports "\n"}}'` 得 install={config,disk,install/assets,workflow}、project={config,disk,fslock,install,session,spec,task,workflow}、doctor={config,disk,install,install/assets,session,task,workflow}、specrune={config,disk,session,task,workflow}；`archtest/direction_test.go` 表与 PRD 清单逐项一致，无环；`packageImports` 只扫非测试 `*.go`，install→project 负例会被 `TestInternalImportDirection` 拒绝（静态确认，未做变异）。测试专用边：install[test]→session（pathcontainment_test.go）、doctor[test]→project（sharedhelpers_test.go），方向表按既有设计不覆盖测试文件，无环。
- 行为/文案零变更：对 33 个 HEAD 非测试文件与迁后文件做归一化 diff（包名、限定符、import 路径），除限定符/注释外无逻辑差异；`DefaultConfigYAML`/`DefaultGitignore` 与 HEAD 逐字节相同（5575/969 字节），`disk/legacyupstream.go` 与 HEAD `legacyupstream.go` 仅包名与 `legacyAgentFileName`→`LegacyAgentFileName` 差异；assets 36 个文件路径一一对应且 `embed.go` 逐字节相同；非测试源文件字符串字面量多重集对比 HEAD 1501 个 = 新四包 1492 + 迁入 config/disk 的 9 个，无新增/丢失；拆分文件（skillsinstall/skillsmanage/updater/updaterconfig/migrationapply）全部顶层声明与 HEAD 逐条相同（11 个导出改名函数归一化后完全一致），无新增声明；`specrune` 3 个包装文件与 HEAD 逐字节相同，7 个导出包装函数不变，无兼容别名/转发。
- 尺寸与测试数：install 16 源文件 6410 行（最大 skillsinstall.go 1131）、project 11 文件 3612 行、doctor 4 文件 898 行、specrune 3 文件 297 行；豁免表只余 cli 两项。HEAD 测试函数 1837 = 现 1837；91 个 HEAD 测试文件全部按同名迁移，测试函数名集合无增无减。
- 测试迁移：lifecycle_test.go 移出的 9 个用例（3 个 reinit + 5 个 ablation/fingerprint + 2 个 helper 共 11 个声明）在 project/reinit_baseline_test.go 与 project/ablation_roundtrip_test.go 中函数体归一化后逐条一致（仅 withinPath→WithinPath）。install 测试避环改动仅：`skillsTestProject` 由 `InitProject` 改为 `MkdirAll(.specrune/)`（25 处调用）、manifest_state_test.go 两个用例改用该 helper；断言未删改，两个用例自身写入清单与哈希，不依赖 init 产物。cli 30 个文件归一化 diff 只有 import 与限定符/`config.DefaultGitignore` 变更。
- 执行的验证命令：`go test -count=1 -timeout 180s ./internal/archtest ./internal/install ./internal/doctor ./internal/project`（全 ok，16.1s/3.4s/9.9s/1.4s）；`go test -count=1 -timeout 180s ./internal/specrune`（ok 49.3s）；`go test -count=1 -timeout 180s -run 'TestInstallChannel|TestDoctor|TestInit' ./internal/cli`（ok 12.6s）；`go test -count=1 -timeout 120s -run 'TestEnvReadsAreContracted|TestDynamicEnvReadsStayContracted|TestTsEnvReadsAreContracted' ./internal/cli`（ok）；`go vet ./...`（0 错）、`go build ./...`（0 错）、`gofmt -l .`（无输出）；`go test ./internal/config ./internal/disk`（无测试文件）。未跑全量 `go test ./...`（cli 253s）与 `task pr`，留给主会话复核。

### Round 2 — 2027-01-02
Diff: working tree vs HEAD（e36b6bbd）
Reviewer: specrune-check
Candidate: green
Verdict: green（主会话确认：Round 1 的 F1/F3/F4/F5 verified、F2 终态 rejected 转 F6；新 F6/F7/F8 均 minor/nit 已 deferred 给 retire 子任务）
New: F6, F7, F8
Verified: F1, F3, F4, F5；F2 一半 verified、一半 rejected（转 F6）
Rejected: F2（breadcrumb-routing.md:268 那一半）
Deferred: F6（minor）、F7（minor）、F8（nit）

本轮为只读 fresh check，唯一写入本文件。修复方未在 ledger 里追加 `FixN fixed:` 事件，故 F1–F5 的修复均按当前 diff 逐条重验，不引用修复方自述。

F1–F5 结论：
- F1 verified：architecture.md:8 / directory-structure.md:19 均列出 install/project/doctor 并把 specrune 收窄；依赖描述与 `go list` 实测逐项一致。
- F2 部分 verified：workflow-surface-consistency.md:42 锚点已指向真实存在的 `project/workflow_consistency_test.go`；breadcrumb-routing.md:268 改成了另一个错锚点（`DefaultWorkflowMD()` 在 `core/internal/workflow/workflowtemplates.go:404`）→ F6。
- F3 verified：directory-structure/manifest-diff/storage-guidelines/workflow-templates/npm-distribution/skill-docs-package 共 20 余处验证行与实现锚点逐条命中真实包与测试文件（逐个 `grep -rl "^func Test<Name>" internal/` 核实）；剩余同类项 → F7。
- F4 verified：install/manifestprune.go:442 注释已改为 `project.LegacyRootCleanup`，与 project/legacyroot.go:53、cli/import_flow.go:318 一致。
- F5 verified：project/ablation_roundtrip_test.go 已合并为单 import 块，无导入丢失；同类残留 → F8。

新问题排查（修复轮是否引入）：
- 规格闸门：`specrune specs --check` 通过（EXIT=0，无悬空引用/无孤儿规范/无重复锚点；57 文件 521.5 KB 6426 行，无体积回涨异常）；`specrune specs --verify` 只报 task-workflow.md:L99/L123 两条缺失（该文件本任务未动，HEAD 既有）。
- 规格段落：逐条读完 10 个改动文件共 33 行 diff，均为单行就地替换，无重复段落、无新增空标题、无锚点冲突；`core/internal/spec` 测试全绿（25.9s）。
- 行尾：10 个改动规格文件全为 LF，无 CRLF 混入。
- 越界：git diff 范围内除规格与 `.specrune/tasks/01-02-extract-install-project-doctor/` 外，修复轮只动了两处 Go（install/manifestprune.go 注释、project/ablation_roundtrip_test.go import 块），无行为变更、无新文件。
- 未发现 blocker/major。

执行的命令（均在 `core/` 下，输出重定向文件，无管道长跑）：
- `gofmt -l .` → 无输出
- `go vet ./internal/install ./internal/project ./internal/doctor ./internal/specrune` → EXIT=0
- `go test -count=1 -timeout 180s ./internal/archtest ./internal/install ./internal/doctor ./internal/project` → 全 ok（0.097s / 12.751s / 1.880s / 7.196s）
- `go test -count=1 -timeout 180s -run 'TestSpecCheckGate|TestSpecEnforcement|TestSpecDocsAreLF|TestGofmtGate|TestAgentText|TestSpecDocsNeverOverwrite' ./internal/specrune` → ok
- `go test -count=1 -timeout 180s ./internal/spec` → ok（25.956s）
- `specrune specs --check` → EXIT=0；`specrune specs --verify` → EXIT=1（两条均在本任务未动的 task-workflow.md，非本次改动引入）
- `specrune context compile --role check --task .specrune/tasks/01-02-extract-install-project-doctor --json` → 18.7 KB context（architecture.md + directory-structure.md + prd.md + design.md）
未跑全量 `go test ./...` 与 `task pr`（环境提醒 + 主会话复核）。
