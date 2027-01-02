# 抽出 internal/workflow 与 internal/session 上下文包

## Goal

把工作流模板/绑定/回执/进度/账本/完整性/审核/同步收进 `internal/workflow`；把会话身份与活跃任务、会话记录、上下文编译、时间线、研究导航、注入快照、派发底单收进 `internal/session`。两包互相只允许 `session → workflow` 单向边，调用点（含 `cli`、`ipc`、`mem`）改限定符，注入文本与快照字节不变。

## Confirmed Facts（2027-01-02，HEAD 含 task 拆包改动）

- workflow 候选（非测试源）：`workflow.go` 748、`workflow_binding.go` 321、`workflow_store.go` 322、`workflow_receipts.go` 407、`workflow_progress.go` 186、`workflow_ledger.go` 233、`workflow_integrity.go` 100、`workflow_review.go` 35、`workflowtemplates.go` 391、`workflowsync.go` 153、`workflow_id_{unix,windows}.go` 36，合计 2932 行；加上改归 workflow 的 `session_pending.go`（49）共 2981 行。
- session 候选：`active.go` 964、`session.go` 808、`sessionrecord.go` 369、`sessionctx.go` 785、`context.go` 1128、`timeline.go` 377、`research_navigation.go` 191、`snapshot.go` 605，合计 5227 行。全部单文件 ≤1200（`context.go` 1128 最大），**无需拆文件**；旧 prd 记的 active/context 1025/1055 已过时。
- workflow ∩ session 互指：`workflow_binding.go` 用 `active.go` 的 `SessionPath`/`keyPlatform`/`keyCurrentTask`/`keyContextHash`/`keyWorkflowBinding`/`keyWorkflowTaskHash`/`platformFromContextKey`（`active.go:44-49`、`:509`、`:952`）与 `session_pending.go` 的 `sessionPending`；`workflow.go:400/422` 的 `DeriveWorkflowStatus*` 吃 `ActiveTask` 类型；`dispatch.go:97` 用 `context.go` 的 `CompileContext`/`CompileParams`。反向：`active.go:629/637` 用 `workflowStartBinding` 与 `recordWorkflowTask`，`context.go:339` 用 `latestDispatchPriority`（dispatch.go），`sessionctx.go` 用 `DeriveWorkflowStatus`、`workflow.go`；`workflow_review.go` 仅被 `workflow_*` 内部引用。
- session → 仍在 `specrune` 的文件：`sessionctx.go:339/360` 调 `RenderPackagesSection`（`packages.go:169`，依赖 `PackagesInfo`）；`session.go:199` 用 `journalTrailingRe`（`legacyjournal.go:28`）；`context.go:596` 用 `firstNonEmpty`（`specrune/helpers.go:16`）。
- 方向表（`core/internal/archtest/direction_test.go`）现状：`workflow: {config,disk}`、`session: {config,disk}`、`specrune: {config,disk,fslock,jscompat,spec,task,tracker}`、`cli` 含 `spec`/`task` 但无 `workflow`/`session`、`ipc: {specrune}`、`mem: {jscompat,specrune}`。
- 跨包调用面：`cli` 13 文件引用 workflow 符号、22 文件引用 session 符号；`ipc/methods.go` 引用 `Workflow`/`SessionRecordOptions`/`SessionRecordResult`/`SnapshotEntry`/`DroppedEntry`；`mem/platform_dsh.go` 引用 `TrimInjectionSentinelPrefix`；`spec`/`task`/`disk`/`config`/`archtest` 不引用。
- `specrune` 余下 116 个测试文件中 19 个触 workflow 符号、42 个触 session 符号（6 个两者都触）。
- `internal/specrune` 现有 27 个非测试源文件（含 `task_lifecycle.go`/`ops.go`/`rename.go`/`helpers.go` 的薄包装与 install/project/doctor 文件），task 拆包后 specrune 已 import `task`；`specrune→session/workflow` 会成为向上边。
- 当前分支 `refactor/extract-task-context`（PR #249 未合并，链 #247→#248→#249）。

## Requirements

- 建 `core/internal/workflow`：上述 12 个 `workflow*.go` + `session_pending.go`（改导出 `SessionPending`）；依赖 `{config, disk, fslock, task}`，**不得 import session/specrune 等上层**。
- 建 `core/internal/session`：`active.go`、`session.go`、`sessionrecord.go`、`sessionctx.go`、`context.go`、`timeline.go`、`research_navigation.go`、`snapshot.go`、`dispatch.go`，加迁入的三块：`DeriveWorkflowStatus*`（从 `workflow.go`）、`packages.go` 的包扫描/渲染族（`ScanSpecLayers`/`PackageInfo`/`PackagesInfo`/`PackageScopeUsesSession`/`resolveScopeSet`/`hasPkg`/`setOf`/`ReadActiveTaskPackage`/`RenderPackagesSection`/`GetPackagesText`，从 `packages.go:15-250` 切出）、`journalTrailingRe`（从 `legacyjournal.go`）；依赖 `{config, disk, jscompat, spec, task, workflow}`。
- 断环下沉：`SessionPath`、会话 JSON 键常量（`keyCurrentTask`/`keyContextHash`/`keyWorkflowBinding`/`keyWorkflowTaskHash`/`keyPlatform` 等）与 `platformFromContextKey` 从 `active.go` 移到 `disk`（会话文件磁盘契约）；`firstNonEmpty` 从 `specrune/helpers.go` 移到 `disk` 或各自包内持有（不与 session 成环）。`session → workflow` 是唯一跨包方向。
- 方向表按实际边登记：`workflow → {config,disk,fslock,task}`、`session → {config,disk,jscompat,spec,task,workflow}`、`specrune → {…,session,workflow}`、`cli → {…,session,workflow}`、`ipc → {session,workflow}`、`mem → {jscompat,session}`；`TestInternalImportDirection` 绿，负例实测 `workflow` 临时 import `session` 会红。
- `specrune` 余留编排包装（`CreateTask`/`StartTask`/`FinishTask`/`ArchiveTask`/`SetTaskStatus`/`RenameTask`/`ValidateProject`）改为调用 `session.*`/`workflow.*`，导出名与全部副作用、错误文案逐字不变；`cli`/`ipc`/`mem` 调用点改限定符，`specrune` 不再声明已迁出的导出符号，无兼容别名。
- 包规模：两包均 ≤7000 行、无 >1200 文件；测试按归属迁移或改限定符，全仓测试函数数不减；注入文本、快照与 JSON 字节不变。

## Acceptance Criteria

- [ ] `core/internal/workflow` 与 `core/internal/session` 建立，`go list` 依赖与上面清单一致；无环；两包非测试源均 ≤7000 行且无 >1200 文件（session 若逼近 7000，先把 `context.go`/`packages` 按主题拆文件而不是塞进别的包）。
- [ ] `archtest` 方向表按实际边更新且 `TestInternalImportDirection`、`TestSourceFileSizeLimit` 绿；负例实测 `workflow` 临时 import `session` 红。
- [ ] `cli`/`ipc`/`mem`/`specrune` 调用点改写完成，`specrune` 不再声明已迁出符号，无别名；包装副作用顺序、回滚与文案逐字不变（对照 HEAD）。
- [ ] 测试不丢：全仓测试函数数 ≥1837；注入上下文/会话记录/前缀缓存相关断言全过。
- [ ] `cd core; go test ./...; go vet ./...; gofmt -l .` 与 `task pr` 全绿（本机 `npm:test`/`plugins:test` 既有 Windows 环境失败除外）。

## Out of Scope

- workflow 状态机语义、注入内容与预算档位变更、磁盘/JSON 格式变更。
- install/project/doctor 相关文件与 `specrune` 最终退役（后续子任务）。
- 新建共享 testutil 包。
