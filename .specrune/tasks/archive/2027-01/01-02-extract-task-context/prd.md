# 抽出 internal/task 上下文包并切开 store.go

## Goal

把任务状态机、任务文档、拆解/改名/字段操作与依赖图收进 `internal/task`，把 `store.go` 的通用 JSON/目录读写下沉 `disk`，把依赖会话指针与工作流账本的编排留在上层薄包装，消除 `store.go` 一文件同时承载状态机与通用读写的混放。行为、任务 JSON 字段、磁盘格式与 CLI 输出零变更。

## Confirmed Facts（2027-01-02，HEAD 含 spec 拆包改动）

- 候选规模（`core/internal/specrune` 非测试源）：`store.go` 1612、`task.go` 624、`taskdoc.go` 340、`ops.go` 602、`decompose.go` 445、`rename.go` 389，合计 4012 行；`store.go`、`ops.go` 超 1200 门禁，必须在拆分中落到成多个文件。
- 候选只 import `config`/`disk`；`timeline.go`（377 行）依赖 `sessionrecord.go`/`legacyjournal.go`，`research_navigation.go`（191 行）依赖 `context.go` 的编译助手（`TruncateUTF8`/`interleaveGroups`/`pkgGroup`/`readContained`/`resolveContained`），`snapshot.go`（605 行）是注入上下文快照（`context.go`/`cli`/`ipc` 用），三者应归后续 session 子任务，本任务不搬。
- **跨上下文调用（真正的耦合）**只出现在这些点：
  - `store.go:631` `SetActiveTask`、`:734` `bindActiveTask`、`:895-896` `observeWorkflowSession`/`ResolveActiveTask`、`:964` `recordWorkflowTask`、`:1122/1139/1140` `workflowTarget`/`ClearTaskFromSessions`/`recordWorkflowClosed`；
  - `ops.go:246-249` 同组（`SetTaskStatus` 的清指针尾段）、`:422-430` `LoadWorkflow`/`ValidateWorkflow`/`ResolveActiveTask`（`ValidateProject`）、`repoFileExists`（`doctor.go`）；
  - `rename.go:380` `RepointTaskInSessions`（`RenameTask` 尾段）；
  - `store.go:1540` 只用 `active.go` 的纯函数 `CanonicalTaskRef`（`RelativeTaskRef`/`taskRefsMatch`/`sameFileish` 同为纯函数）。
- 反向耦合同样存在：剩余 `specrune` 文件大量引用任务侧导出符号（`LoadTask`/`TaskInfo`/`Status*`/`TimelineEntry` 等），`sessionctx.go` 15 处、`context.go` 13 处、`session.go`/`workflow.go` 各 4 处。`task` 若直接调 session/workflow（或反过来让 session 依赖 task 同时 task 依赖它）就成环。
- `ops.go` 的 `SetTaskStatus` 写盘（含 `completedAt`/notes 规则）与 `ValidateProject` 的任务清单/依赖检查是纯 task 逻辑，只有尾段清指针/账本与 workflow 校验是跨上下文。
- 方向表（`core/internal/archtest/direction_test.go:20`）已预登记 `task: {"config","disk"}`；`specrune`、`cli` 尚未登记 `task` 边。尺寸门禁已生效：豁免表含 `specrune`/`cli` 两包与 `store.go` 等 6 个超限文件（`store.go` 拆完必须在豁免表里回到限内否则门禁红——这正好是反向断言要求删豁免项）。
- 当前分支 `refactor/extract-spec-context`（PR #248 未合并，叠加在 #247 上），本任务代码依赖它。

## Requirements

- 新建 `core/internal/task`：迁入 `task.go`、`taskdoc.go`、`decompose.go`、`rename.go` 与 `ops.go`/`store.go` 的纯任务核心（状态机、任务文档、字段/清单/拆解/依赖图、`SetTaskStatus` 写盘核心、`ValidateProject` 的任务侧检查、`ArchiveDestinationFor`/`ResolveTaskDir`/`FindTaskByName`/`PendingChildren`/`validateBranchMetadata` 等），只依赖 `{config, disk}`。
- `disk` 收通用存储与目录搬迁：`MarshalTaskJSON`/`WriteTaskJSON`、`moveDir`/`copyTree`（`ReadJSONMap` 已在）；不掺任务语义。
- 纯任务引用函数 `CanonicalTaskRef`/`RelativeTaskRef`/`taskRefsMatch`/`sameFileish` 从 `active.go` 迁入 `task`（`active.go` 改调 `task.*`）。
- 跨上下文副作用不搬进 `task`：`CreateTask`/`StartTask`/`FinishTask`/`ArchiveTask`/`SetTaskStatus`/`RenameTask`/`ValidateProject` 的会话指针、工作流账本、hook 调用顺序与回滚语义由留在 `specrune` 的薄编排包装保持（导出名不变），待 workflow/session 子任务后随最终退役迁到上层；不得改变副作用顺序与错误处理。
- `store.go`、`ops.go` 拆成 ≤1200 行的多个文件，`store.go` 不再同时承载状态机与通用读写；`store.go` 从 `archtest` 尺寸豁免表移除。
- 方向表登记 `specrune → task`、`cli → task`（若 cli 经由 specrune 包装调用则按实际 import 登记）；不留兼容别名或转发函数（保留的包装是唯一实现，不是转发）。
- 任务相关测试全过、全仓测试函数数不减；`timeline.go`、`research_navigation.go`、`snapshot.go` 留在 `specrune`。

## Acceptance Criteria

- [ ] `core/internal/task` 建立，只 import `{config, disk}` 与标准库；包内无 >1200 行源文件、总行数 ≤7000。
- [ ] `store.go` 已拆开且名字不再以单文件同时含状态机与通用读写；`disk` 收 `MarshalTaskJSON`/`WriteTaskJSON`/`moveDir`/`copyTree`；`archtest` 豁免表已移除 `core/internal/specrune/store.go` 且 `TestSourceFileSizeLimit` 绿。
- [ ] 方向表新增 `specrune → task`（及实际存在的 `cli → task`），`TestInternalImportDirection` 绿；负例实测：`task` 临时 import 一个上下文包会红。
- [ ] 调用点改限定符，`specrune` 侧编排包装的导出名与行为不变（副作用顺序、回滚、错误文案逐字保留），无兼容别名。
- [ ] `cd core; go test ./...; go vet ./...; gofmt -l .` 与仓库根 `task pr` 全绿（本机 `npm:test`/`plugins:test` 既有 Windows 环境失败除外）；全仓测试函数数 ≥ 1837。

## Out of Scope

- `timeline.go`、`research_navigation.go`、`snapshot.go`（归 session 子任务）与 `templatehash.go`（归 install）。
- workflow/session 上下文搬迁；把编排包装迁到 cli（最终退役子任务）。
- 任务工作流语义、任务 JSON 字段、错误文案、CLI 输出与退出码变更。
- 新建共享 testutil 包。
