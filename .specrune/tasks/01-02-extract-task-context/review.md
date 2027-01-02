# Review ledger

## Findings

### F1 · minor · .specrune/spec/task-lifecycle.md:115
Evidence: `status_predicate_test.go` 已随核心迁入 `core/internal/task/`（`core/internal/specrune/status_predicate_test.go` 删除、`core/internal/task/status_predicate_test.go` 新增），但本文件仍有两处把它列在 `specrune` 的验证命令下：`:115` 与 `:133`「验证：go test ./internal/specrune ./internal/cli（… status_predicate_test.go）」，这两行现在跑不到该测试。另外 `:86` 本轮改成 `go test ./internal/task/status_predicate_test.go`，实测 `rc=1`（`undefined: StatusCompleted/StatusDone/IsTerminalStatus…`：go test 传文件列表只编译该文件，不含包内其它源文件）；该命令形态在 HEAD 就存在（HEAD 为 `go test ./internal/specrune/status_predicate_test.go`，同样红），不是本任务引入，但本任务既已改这一行，可顺手改成 `go test ./internal/task`。
- R1 deferred: minor，非行为/构建/测试回归；check.jsonl 只要求 architecture.md 与 directory-structure.md，且 design.md 明确规格锚点最终收口归 retire 子任务。建议 retire 或本轮顺手修正（改命令形态与 115/133 的包路径）。

### F2 · minor · core/internal/task/helpers.go:200
Evidence: `repoFileExists` 与 `core/internal/specrune/doctor.go:220` 逐字重复（6 行纯谓词，只调 `disk.FileExists`）。prd.md 把它列为 `ops.go → doctor.go` 的跨上下文耦合点；design.md 允许 10 行级小助手两边各自持有，故不阻塞。若要消重可下沉 `disk`（纯路径存在性判断，不掺任务语义）。
- R1 deferred: minor，行为一致且符合 design 的小助手各自持有约定，可留待后续收敛。

### F3 · minor · .specrune/spec/breadcrumb-routing.md:236
Evidence: 仍写 `recordStartState`，实际已迁为 `core/internal/task/start.go` 的 `RecordStartState`（`disk-format.md:83` 已同步）；`.specrune/spec/sessions-memory.md:90` 同。两文件不在 check.jsonl 要求内。
- R1 deferred: minor，非 check.jsonl 范围，且 design.md 明确最终锚点收口归 retire 子任务。

## Rounds

### Round 1 — 2027-01-02
Diff: working tree vs HEAD (3f85d8cf)
Reviewer: specrune-check
Candidate: green
Verdict: green（主会话确认：无 blocker/major，F1-F3 均 minor 且已 deferred）
New: F1, F2, F3
Verified: none

Checks (read-only; only this file written):
- 薄包装逐段对照 HEAD 原文（`git show HEAD:core/internal/specrune/{store,ops,rename}.go`）：`CreateTask` / `StartTask` / `FinishTask` / `ArchiveTask` / `SetTaskStatus` / `RenameTask` / `ValidateProject` 的副作用顺序、回滚（`bindActiveTask` 的 `recordBinding`、归档 `restoreChildLinks(unlinked)` 与移动后清指针）、错误文案与 HEAD 逐字等价；核心拆分 `PrepareStart` / `RecordStartState` / `CompleteTask` / `PrepareArchive` / `ArchivePlan.Move` 未改变可观察行为（`ArchiveTask` 仅把 `config.LoadConfig` 提前到 `PrepareArchive` 之前，该函数纯读、错误两边都忽略，无可观察差异）。
- 核心无反向依赖：`core/internal/task` 非测试源码只 import `{config, disk}` 与标准库；无类型别名/转发函数（全包无 `type X = `，specrune 侧同名函数即唯一编排实现）。
- `disk` 新增：`taskjson.go`（`TaskFieldOrder`/`MarshalTaskJSON`/`WriteTaskJSON`，序列化结果与 HEAD `store.go` 逐字节一致）、`movedir.go`（`MoveDir`/`CopyTree` 与 HEAD 一致）、`paths.go` 的 `RepoRel`/`RelWithin` 与 HEAD `repoRel`/`relWithin` 逐字等价；只依赖标准库。
- `archtest`：`specrune → task`、`cli → task` 已登记，`task: {config, disk}`；`size_test.go` 豁免表已删 `core/internal/specrune/store.go`。
- 规格锚点核对：architecture.md:8（`internal/task` 与 specrune 编排包装）、directory-structure.md:19（分层加 `task`）、disk-format.md:74/83/97（`task/create.go`、`task/start.go` 的 `RecordStartState`、`task/status_predicate_test.go`）、task-lifecycle.md:131（写失败分支在 `task/finish.go`、`archive.go`、`ops.go`）均与代码一致；`TestCreateTaskInitialKeys` 仍在 `specrune/diskformat_test.go`。
- 测试计数：全仓 `func Test/Benchmark/Fuzz` 1837（与 HEAD 相同）；迁移的三个测试文件仅 `package specrune`→`package task`；cli/specrune 非测试改动去除包限定符后逐行比对只剩移动函数/重命名。
- 命令：`go build ./...` rc=0；`go vet ./internal/{task,disk,specrune,archtest,cli}` rc=0；`gofmt -l` 空；`go test -count=1 -timeout 180s ./internal/task ./internal/archtest` 绿；`go test -count=1 -timeout 180s -run 'TestTaskSetStatusCanceledUnbindsWithoutCompleting|TestCreateTaskInitialKeys|TestTaskStartRevives|TestArchive|TestRenameTask|TestTaskLifecycle|TestStart' ./internal/specrune` 绿；`go test -count=1 -timeout 180s -run 'TestTaskSetStatus|TestTaskStart|TestTaskCanceled|TestTaskDecompose|TestTaskOutputSlim' ./internal/cli` 绿；`go test ./internal/task/status_predicate_test.go` rc=1（见 F1）；`git diff --cached --name-only` 为空（无暂存文件）。
- 未复核：全量 `go test ./...`、`golangci-lint`、`task build`/`task pr`（留给主会话复核；本机 git 子进程偶发挂起）。
