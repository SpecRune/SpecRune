# 退役 internal/specrune 包并同步规格与最终验证

## Goal

把 `core/internal/specrune` 剩下最后 3 个跨上下文编排包装与 57 个测试文件迁到 `core/internal/cli`，删除整个 `specrune` 包，移除方向表与尺寸门禁里的 `specrune` 痕迹，把 live spec 里所有旧路径/旧验证命令统一收口到 9 包结构，并完成父任务的最终验证（全量检查 + 六目标交叉编译 + 体积 + 根命令不变）。

## Confirmed Facts（2027-01-02，HEAD 含 install/project/doctor 拆包改动）

- `core/internal/specrune` 现存：3 个源文件 297 行（`task_lifecycle.go` 208、`ops.go` 64、`rename.go` 25，导出 7 个包装：`CreateTask`/`StartTask`/`FinishTask`/`ArchiveTask`/`SetTaskStatus`/`RenameTask`/`ValidateProject`）+ 57 个 `_test.go`（含 2 个测试助手文件 `helpers_test.go`、`sharedhelpers_test.go`）。
- 外部只有 `cli` 引用 `specrune` 包：源文件 `cli/task.go`（调 6 个包装，另 `cli/taskdoc.go` 里 `specrune.TaskCachedBody` 实际定义已在 `internal/task/taskdoc.go:91`，属残留限定符），测试 7 个文件（`help_contract_test.go`、`lifecycle_test.go`、`session_routing_test.go`、`tracker_doc_test.go`、`tracker_mode_test.go`、`tracker_test.go`、`workflow_receipts_test.go`）。
- 将 57 个测试文件并入 `core/internal/cli` 时：测试函数名与 cli 现有 689 个无重名（合计 1837 个测试函数）；私有助手重名 3 个（`readPluginFile`、`sectionBetween`、`writeTrackerConfig`），需合并/改名。
- `Taskfile.yml:97` 的闸门命令 `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` 及 `speccheck_gate_test.go` 内 `TestSpecCheckGateNamesMatchRunnerRegex`（锁死该运行路径）必须随测试迁到 `./internal/cli/` 同步修改。
- 方向表（`archtest/direction_test.go`）仍登记 `specrune` 包与 `cli` 的 `specrune` 边；尺寸门禁当前豁免：`exemptPackageLines {cli}`、`exemptFileLines {cli/task.go, cli/lifecycle.go}`（`cli/task.go` 1909 行、`cli/lifecycle.go` 1675 行，父任务 Out of Scope 明确本轮不拆 cli，由 base-packages 裁决保留豁免）。
- live spec（`.specrune/spec/`）里仍有 234 处 `go test ./internal/specrune`、5 处 `core/internal/specrune/{paths,platform,io}.go` 之类的旧路径，以及前几个子任务 deferred 的锚点残留：`breadcrumb-routing.md:268`（`DefaultWorkflowMD()` 实际在 `workflow/workflowtemplates.go`）、`breadcrumb-routing.md:236` 与 `sessions-memory.md:90`（`recordStartState` → `task.RecordStartState`）、`task-lifecycle.md:115/133`（`status_predicate_test.go` 在 `internal/task`）、`workflow-surface-consistency.md:44/48`（验证行缺 `project`）、`task-workflow.md:194/196`（`io.go`→`disk/io.go`、`DefaultPRDContent` 在 `disk/io.go`）、`cli-contract.md:34/36/52`（`paths.go`/`platform.go` 在 `disk`）。
- 当前二进制 `bin/specrune.exe` = 11,952,640 字节（约 11.4 MiB）；`TestDispatchCoversEveryRootCommand` 在 `cli/parity_test.go:124`；`task release` 按 windows/linux/darwin × amd64/arm64 交叉编译 6 个产物。
- 父任务 `01-02-split-specrune-package` AC#3 写「core/ 下没有任何源文件超过 1200 行」，与 Out of Scope「cli 内部拆分本轮不动」及既有裁决冲突：cli 保留豁免，需在父任务 prd 里写明该例外。
- 当前分支 `refactor/extract-install-project-doctor`（PR #252 未合并，链 #247→#248→#249→#251→#252）。

## Requirements

- 把 `specrune` 的 3 个包装源文件迁入 `cli`（保留导出名与行为/文案），`cli/task.go` 与 7 个 cli 测试里的 `specrune.*` 限定符去掉或改实际包；删除 `core/internal/specrune` 整个目录。
- 57 个 `specrune` 测试文件迁入 `cli`（`package cli`），3 个重名助手合并/改名；全仓测试函数数保持 1837 不减少。
- `Taskfile.yml` 的 `TestSpecCheckGate` 闸门与 `TestSpecCheckGateNamesMatchRunnerRegex` 同步改到 `./internal/cli/`。
- `archtest/direction_test.go` 删 `specrune` 条目与 `cli→specrune` 边；`size_test.go` 豁免保持 `cli` 两项文件 + cli 包（Out of Scope，不拆 cli），并在测试注释/规格里写明这是后续任务。
- live spec 统一收口：`architecture.md`、`core/directory-structure.md` 改成 9 包结构（+`install/assets`）且不再提 `specrune`；所有 `go test ./internal/specrune`、`core/internal/specrune/*`、旧符号引用（上列 deferred 项）改到实际包/文件；`specrune specs --check` 与 `TestSpecCheckGate*` 绿，规格篇幅不超预算。
- 父任务 prd 的 AC#3 补注 cli 豁免例外，与实际裁决一致。
- 最终验证：`cd core; go test ./...; go vet ./...; gofmt -l .`、`golangci-lint run ./...`、`task build`、`task release`（6 目标）、产物体积在 11.95MB 的 ±15%（10.2–13.7MB）、`TestDispatchCoversEveryRootCommand` 绿、`specrune --help` 根命令清单与 HEAD 一致。

## Acceptance Criteria

- [ ] `core/internal/specrune` 目录已删除；`specrune` 包名与 `specrune.` 限定符在 `core/internal` 源文件中零残留（`install/assets` 的 import 路径除外）；7 个包装在 `cli` 中行为与文案逐字不变。
- [ ] `cli` 现有 87 + 迁入 57 共 140 个 `_test.go`（4 个与 cli 同名文件：3 个合并、1 个只含重复助手无测试函数删除），全仓测试函数数 1837 不减少；`Taskfile.yml` 与 `TestSpecCheckGateNamesMatchRunnerRegex` 均指向 `./internal/cli/` 且 `task test` 闸门跑得到。
- [ ] `archtest` 方向表已无 `specrune` 条目（`cli` 不再允许 `specrune` 边），`TestInternalImportDirection` 与 `TestSourceFileSizeLimit` 绿；负例实测一次（临时重建 `core/internal/specrune` 目录或有未登记 import 会红）。
- [ ] `specrune specs --check` EXIT=0、`TestSpecCheckGate*` 绿、规格中不再出现旧 `specrune` 路径/验证命令（`grep` 计数 0）；`architecture.md`/`directory-structure.md` 描述 9 包结构与实际依赖一致。
- [ ] 最终验证全绿：`go test -count=1 ./...`、`go vet`、`gofmt -l .`、`golangci-lint` 0 issues、`task build`、`task release` 六目标构建成功且体积在 ±15% 区间、`TestDispatchCoversEveryRootCommand` 绿。

## Out of Scope

- `core/internal/cli` 内部拆分（`cli/task.go`、`cli/lifecycle.go` 仍超 1200 行，保留尺寸豁免，另立任务）。
- 任何功能、CLI 输出、退出码、磁盘格式变更。
- 新建共享 testutil 包。
