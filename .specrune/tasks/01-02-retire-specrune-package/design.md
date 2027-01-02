# 设计：退役 internal/specrune 包

## 关键决策

### 1. 包装与测试一起归 cli

`specrune` 剩下的 3 个源文件是跨上下文编排包装（会话指针/工作流账本/hooks 顺序），唯一生产调用方是 `cli`；57 个测试文件也都是编排与跨切面门禁测试。把它们全部迁入 `core/internal/cli`（同一 package）：包装的导出名不变（`cli` 内部用无妨），`cli/task.go` 等调用点去掉 `specrune.` 前缀即可；测试函数名与 cli 现有 689 个无重名，仅有 3 个私有助手（`readPluginFile`/`sectionBetween`/`writeTrackerConfig`）需要合并或改名。放弃把测试分散回各上下文包：这些测试测的是跨包集成与门禁，放 cli 与包装同包最省改动，也符合「cli 是顶层装配」。

### 2. Taskfile 闸门随测试走

`TestSpecCheckGate*` 在 `speccheck_gate_test.go`，迁入 cli 后 `Taskfile.yml:97` 的 `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` 与 `TestSpecCheckGateNamesMatchRunnerRegex`（读 Taskfile 锁路径）同时改成 `./internal/cli/`，否则 task test 闸门会指向已删除的包。

### 3. 尺寸门禁保持 cli 豁免

父任务 Out of Scope 明确本轮不动 cli 内部拆分，且 base-packages 裁决已确定 `cli` 包与 `cli/task.go`（1909 行）/`cli/lifecycle.go`（1675 行）留在豁免表。退役只删 `specrune` 的条目，**不再给 cli 新增任何豁免**；父任务 AC#3 的「core/ 下无超 1200 行」补注 cli 例外，避免把已裁决的例外留在矛盾里。

### 4. 规格一次性收口

234 处 `go test ./internal/specrune` 的替换不能盲改：按命令里点名的测试函数找实际所在包（多数随本轮迁入 `./internal/cli`，其余按 `grep -rl "^func Test<Name>" core/internal` 的结果改到 install/project/doctor/session/workflow/spec/task）。同时清掉前几个子任务 deferred 的锚点：`breadcrumb-routing.md`（`DefaultWorkflowMD` → `workflow/workflowtemplates.go`、`recordStartState` → `task.RecordStartState`）、`sessions-memory.md`、`task-lifecycle.md` 的 `status_predicate_test.go` 路径、`workflow-surface-consistency.md` 验证行、`task-workflow.md` 的 `io.go`/`DefaultPRDContent`、`cli-contract.md` 的 `paths.go`/`platform.go`，以及 `reinit_baseline_test.go` 的双 import 块。`architecture.md` 与 `directory-structure.md` 改写为 9 包 + `install/assets`，不再出现 `specrune` 包。

### 5. 最终验证脚本化

`go test ./...`/vet/gofmt/golangci-lint/`task build`/`task release` 六目标 + 产物体积区间（11.95MB ±15%）+ `TestDispatchCoversEveryRootCommand` + `specs --check`。方向门禁负例：临时在 `core/internal/` 下重建一个未登记包目录（或给某包加未登记 import）跑 `TestInternalImportDirection` 应为红，跑完删除。

### 6. 分支与父任务收尾

从 `refactor/extract-install-project-doctor`（PR #252）切 `refactor/retire-specrune-package`，PR base 指向 `refactor/extract-install-project-doctor`。子任务归档后核对父任务验收并更新父 prd（AC#3 cli 例外），把父任务标完成归档。

## 备选方案

- **测试分散迁回各上下文包**：否决，57 个测试是集成/门禁性质，依赖多包导出 API；分散要逐个判归属与改 helpers，收益只是文件分布好看，且 cli 才是它们实际测的装配层。
- **保留一个只剩 3 文件的 `internal/specrune` 包**：否决，父任务验收明确要求目录删除，且空壳包会继续被误认为上下文。
- **顺手拆 cli/task.go 与 lifecycle.go 清豁免**：否决，Out of Scope，且会让本来纯机械的退役提交变成 3600 行重排；另立任务。
- **盲替换 `./internal/specrune` → `./internal/cli`**：否决，点名的测试有不少早已在 install/project/doctor/session/workflow/spec，盲改会产生错误验证命令。

## 提交序列

1. 包装 3 文件 + 57 测试文件迁入 cli，删除 `core/internal/specrune`，去 `specrune.*` 限定符；Taskfile 与 `TestSpecCheckGateNamesMatchRunnerRegex` 改路径；archtest 表去 `specrune` 条目。
2. live spec 全量收口（234 处验证命令按测试实际包改、旧路径/旧符号锚点清零、architecture/directory-structure 9 包结构、父 prd AC#3 补 cli 例外）。
3. 最终验证（全量检查 + 六目标交叉编译 + 体积 + 根命令 + specs --check + 门禁负例）并修掉发现的任何陈旧引用。

## 风险与回滚

- 风险点：234 处规格验证命令改错包（用 `grep -rl "^func Test<Name>"` 逐条核对）；cli 包新增 57 个测试文件后编译面变大，3 个重名助手要合并干净；`Taskfile.yml` 与 runner 正则测试必须同一次改。
- 回滚：每步一次提交，`git revert` 回上一绿。
- 不触碰：任何功能/输出/磁盘格式；不拆 cli 源文件。
