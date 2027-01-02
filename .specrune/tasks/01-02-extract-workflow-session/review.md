# Review ledger

任务：01-02-extract-workflow-session
基线：HEAD 5e8d3c05（01-02-extract-task-context 归档提交）；全部改动在工作区。

## Findings

### F1 · minor · .specrune/spec/breadcrumb-routing.md:268
Evidence: 「R7 双份同步」仍写 `` `core/internal/specrune/scaffold.go` 的 `DefaultWorkflowMD()` ``，但本任务把 `DefaultWorkflowMD` 从 `core/internal/specrune/scaffold.go` 移到了 `core/internal/workflow/workflowtemplates.go`（`git diff HEAD -- core/internal/specrune/scaffold.go` 为 `2 insertions(+), 554 deletions(-)`；`grep -n 'func DefaultWorkflowMD' core/internal/workflow/workflowtemplates.go` 命中，specrune 下已无该函数）。该锚点在本任务前是对的，属于本次改动新引入的漂移。
- R1 open: 复核代码确认 `DefaultWorkflowMD` 只存在于 `core/internal/workflow/workflowtemplates.go`；spec 同步属父会话（check 轮不得改 spec）。建议把该锚点改到 `core/internal/workflow/workflowtemplates.go`。
- R1 deferred: 非 blocker/major（文档锚点，无运行时行为影响），且 design.md「提交序列 3」把规格收口留给 retire 子任务；交给父会话决定本轮改还是随 retire 任务收口。

### F2 · minor · .specrune/spec/cli-commands.md:19、.specrune/spec/injection-chain.md:116、.specrune/spec/core/disk-format.md:137,143
Evidence: 这三处「验证：go test ./internal/specrune（`TestX`）」引用的测试函数已随文件迁到 `internal/session`，命令前缀不再覆盖它们：
- `TestWorkflowStepBoundaries` / `TestWorkflowStepHeadings` → `core/internal/session/workflow_project_source_test.go`（spec 行仍写 `./internal/cli ./internal/specrune`）
- `TestInterleaveGroupsPureRoundRobin` → `core/internal/session/compile_research_priority_test.go`
- `TestSnapshotRetentionMatchesSpec` → `core/internal/session/snapshot_test.go`
（`grep -rl "func TestX(" --include=*_test.go core/internal` 逐个确认；`internal/specrune` 下已无同名函数。）
- R1 open: 已确认三处包名漂移；本任务只同步了 `injection-chain-impl.md` 里的同族锚点，遗漏这三处。
- R1 deferred: minor（文档命令指向错包，不影响代码行为）；与 F1 同属「规格锚点收口」，交给父会话/retire 任务一并处理。

### F3 · minor · .specrune/tasks/01-02-extract-workflow-session/prd.md:21、design.md:17
Evidence: prd/design 把 session 依赖写成 `{config, disk, jscompat, spec, task, workflow}`，实际 `go list -f '{{join .Imports "\n"}}' ./internal/session` 还含 `specrune/internal/fslock`（`core/internal/session/snapshot.go` 用 `fslock.ErrBusy`，HEAD 的 `specrune/snapshot.go:18` 即已 import fslock，属搬运既有依赖而非新增）。方向表已按实际边登记（`direction_test.go` session 行含 `fslock`），`TestInternalImportDirection` 绿，无环（`fslock` 不 import 任何 internal 包）。
- R1 open: 实际边与任务文档清单不一致；实现子代理已在自报里列为偏差。
- R1 deferred: minor（方向正确、无环、测试绿；仅任务文档需补记 `fslock`）。建议父会话在 design.md 的依赖清单里补上 `fslock` 以消除验收条款「go list 依赖与清单一致」的字面偏差。

### F4 · nit · core/internal/session/evidence.go:86
Evidence: `HeadRevision` 是本任务新导出的符号（HEAD 为小写 `headRevision`，定义在 `specrune/doctor.go:320`），但全仓只被 `internal/session` 自己引用（`context.go:403`、`evidence.go:96` 与同包测试），`grep -rn 'HeadRevision' --include=*.go core` 无跨包引用；`internal/session/*_test.go` 全部是 `package session`（25 个文件，0 个 `package session_test`），不需要导出。
- R1 deferred: nit（导出面多开一个符号，无行为影响）。

### F5 · nit · .specrune/spec/task-workflow.md:196
Evidence: 本任务改写了这一句的后半段（把 `specrune/scaffold.go` + `specrune/workflowtemplates.go` 改为 `core/internal/workflow/workflowtemplates.go`（`DefaultWorkflowMD` / `TDDWorkflowMD`）），但同句前半段仍写 ``骨架 `DefaultPRDContent`（`core/internal/specrune/io.go`）``，实际定义在 `core/internal/disk/io.go:146`。该漂移在 HEAD 已存在，非本次引入，只是本次编辑同一句时未顺手修正。
- R1 deferred: nit（既有漂移，超出本任务改动面）。

## 核对结论（无 finding，供下一轮参考）

- 断环与方向：`go list` 实测 workflow → {config,disk,fslock,task}；session → {config,disk,fslock,jscompat,spec,task,workflow}；无 `workflow → session`、无 `session → specrune`、无环；`direction_test.go` 允许表与实测边逐条一致（含 cli/ipc/mem/specrune 的新边）；`TestInternalImportDirection` 的实现对未登记边直接 `t.Errorf`，`workflow` 若 import `session` 必红（逻辑已读码确认，未修改源码做负例）。
- 字节等价：对 13 个 workflow 源文件与 12 个 session 源文件逐个做「去包名/去限定符/标识符大小写折叠/保留字符串字面量」的规范化 diff：`context.go`、`timeline.go`、`research_navigation.go`、`snapshot.go`、`dispatch.go`、`workflowsync.go` 零差异；其余差异全部是重命名（`workflowStore`→`Store`、`workflowTarget`→`ResolveTarget`、`workflowFileID`→`FileID`、`workflowEvidence`→`Evidence`、`journalTrailingRe`→`JournalTrailingRe` 等）或纯函数搬迁（`DeriveWorkflowStatus*`→`session/workflowstatus.go`、`parseEvidenceCard` 族→`session/evidence.go`、`journalTrailingRe`→`session/session.go`、`packages.go` 前半→`session/packages.go`，后者与 HEAD 前缀逐行一致、零 replace/insert hunk）。字符串字面量无一改动。
- 落盘格式：`disk/sessionfile.go` 的 15 个键常量值与 HEAD `active.go` 的 `key*` 常量逐字相同；`SessionPath`/`PlatformFromContextKey`/`FirstNonEmpty` 实现与 HEAD `active.go`、`specrune/helpers.go` 等价；`Store.progress` 保持未导出（新增只读方法 `ProgressEvidence()`），`workflowLinks`/`WorkflowWindow` 内嵌与 JSON tag 不变；`workflowTask`/`workflowObservation` 无 json tag 且不落盘。
- 包装等价：`specrune/ops.go`、`task_lifecycle.go`、`rename.go` 规范化 diff 仅剩限定符与 `workflowTarget`→`workflow.ResolveTarget` 等改名；`specrune` 导出函数全集仅剩 7 个编排包装（CreateTask/StartTask/FinishTask/ArchiveTask/SetTaskStatus/RenameTask/ValidateProject）加 install/project/doctor 等未迁文件，HEAD 的 121 个导出符号已全部移出、无新增、无 `type X = …` / `var X = …` 兼容别名。
- 测试：`^func Test` 全仓 1837（HEAD 1837），净数不变；工作区实测 `archtest`、`workflow`、`session`、`specrune`、`ipc`、`mem`、`cli`（`-run TestContextCompile|TestDispatch`）全绿；`go build ./...`、`go vet ./...`、`gofmt -l internal cmd` 全清。
- 规格断言：`workflow-templates.md` 的 3 条 `has-count`（`[workflow-state:no_task]` 2、`[/workflow-state:` 18、`<task>` 17）与 `breadcrumb-task-placeholder.md` 的 `{task}` 14 均与代码实测计数一致（14 = HEAD scaffold 8 + workflowtemplates 6）；`TestSpecCheckGate*` 绿。
- 规格与代码锚点：`architecture.md` 组件段、`directory-structure.md` 包职责与运行态段、`cli-contract.md`、`core/disk-format.md`、`core/storage-guidelines.md`、`core/injection-chain-impl.md` 改后的路径/文件名均实测存在。

## Rounds

### Round 1 — 2027-01-02
Diff: working tree vs HEAD（5e8d3c05）
Reviewer: specrune-check
Candidate: green
Verdict: green（主会话确认：无 blocker/major，F1–F5 均 minor/nit 且已 deferred；F3 已补记进 design.md）
New: F1, F2, F3, F4, F5
Verified: none（首轮）
Notes: 无 blocker/major；F1–F5 均为 minor/nit 并已 deferred（F1/F2/F5 为规格锚点收口，check 轮不得改 spec；F3 为任务文档需补记 fslock 边；F4 为可收窄的导出符号）。本轮未编辑任何代码、规格、任务文档或模板，唯一写入是本文件。
