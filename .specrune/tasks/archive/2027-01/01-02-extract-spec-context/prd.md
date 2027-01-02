# 抽出 internal/spec 上下文包

## Goal

把规范树相关的索引、校验、修复、断言、验证、影响面、术语、模板与附录切分集中到 `core/internal/spec`，让规范领域有可独立测试、边界明确的包。行为、JSON 契约、CLI 输出与磁盘格式零变更。

## Confirmed Facts（2027-01-02，HEAD 含 01-02-extract-base-packages 改动）

- 候选规模（`core/internal/specrune` 非测试源，行数）：`spec.go` 482、`speccheck.go` 1100、`specfix.go` 724、`specassert.go` 370、`specverify.go` 102、`specimpact.go` 185、`spectemplates.go` 482、`terms.go` 104、`appendix.go` 133，合计 3682 行，最大文件 1100 行，**未超 1200 上限，不需要拆 `speccheck.go`**（旧 prd 记的 1046 行也不超限，原「拆文件」前提不成立）。
- 候选已只依赖 `disk`/`config` 与标准库：`specassert.go`/`specverify.go`/`terms.go` 用 `config`，其余再用 `disk`，无 `fslock`/`jscompat`/`tracker` 依赖。
- 候选引用的非候选符号只有 4 个：`ListSpecs`（`packages.go:250`，只依赖 `disk` + `LoadSpecFile`）、`SnapshotAppendix` 类型（`snapshot.go:72`，被 `appendix.go`、`context.go:172`、`snapshot.go:67` 用）、`fileExists`（`task.go:620`）、`repoRelative`（`session.go:179`）。`truncateNotice`、`AnalyzeChanges`、`PruneOrphanManifestKeys`、`InitProject` 只出现在注释里。
- `templatehash.go`（436 行）不属 spec：它只依赖 `disk`，声明 `TemplateHashes`/`LoadHashes`/`InitializeHashes`/`WriteRecorder` 等，被 30 个剩余 specrune 文件 125 处引用（`updater.go`、`manifestprune.go`、`skillsinstall.go`、`scaffold.go`、`assets_install.go` 及测试），cli 也有 10 个文件引用；与规范校验无调用关系，归后续 install/project 子任务。
- 调用面：`cli` 4 个文件 34 处（`context.go` 18、`init_preview.go` 12、`init_preview_test.go` 2、`misc.go` 2）；`specrune` 其余源中 `packages.go`（3）、`scaffold.go`（6）、`context.go`（2）、`initbootstrap_prd.go`（2）等引用 spec 导出符号；`mem`/`tracker`/`decisions`/`ipc`/`ui`/`jscompat` 不引用。
- 17 个 `specrune` 测试文件引用 spec 符号：12 个是规范自身测试（`spec_test`、`speccheck_test` 2188、`specfix_test`、`specassert_test`、`specverify_test`、`specimpact_test`、`spectemplates_test`、`terms_test`、`appendix_test`、`specdensity_test`、`speccheck_gate_test`、`compile_appendix_test`），5 个是跨切面门禁（`agents_consistency_test`、`agenttext_gate_test`、`retro_rename_test`、`review_mutation_gate_test`、`host_runtime_matrix_test`，各只 1-2 个符号）。
- 夹具共享实况：`writeSpecFile`（`compile_admission_test.go:49`）、`writeFileT`（`monorepo_test.go:10`）、`installedBlocks`（`breadcrumb_content_test.go:60`）、`installedWorkflowMD`（`workflow_consistency_test.go:988`）定义在留在 `specrune` 的测试文件里，也被要迁走的 spec 测试用；`speccheck_gate_test.go:200` 直接调未导出的 `splitAppendix`；`compile_appendix_test.go` 测的是 `context.go` 的注入链（`materializeFile`），不是 spec 本体。
- 方向表（`core/internal/archtest/direction_test.go:23`）已预登记 `spec: {"config","disk"}`；`specrune`（`{config,disk,fslock,jscompat,tracker}`）与 `cli` 尚未登记 `spec` 边。尺寸门禁已生效：单文件 ≤1200、单包 ≤7000（非测试 `.go`），豁免表含 `specrune`、`cli` 两包与 6 个文件。
- 当前分支 `refactor/extract-base-packages`，其 PR #247 未合并；本任务依赖它的代码。

## Requirements

- 新建 `core/internal/spec`：迁入上面 9 个文件，并迁入 `ListSpecs`（从 `packages.go` 到 spec）与 `SnapshotAppendix` 类型（从 `snapshot.go` 到 spec）；`spec` 只允许依赖 `{config, disk}`。
- `repoRelative` 与 `fileExists` 下沉 `internal/disk`（导出为 `disk.RepoRelative`、`disk.FileExists`），避免 spec 依赖 session/task；`task.go`、`session.go`、`context.go` 及所有调用点随之改限定符。
- `templatehash.go` 留在 `specrune`，不在本任务迁移。
- 方向表登记 `specrune → spec`、`cli → spec`（`spec` 自身条目已存在且无新增边）；不留兼容别名或转发函数。
- 10 个规范测试迁入 `package spec`（`spectemplates_test.go` 拆为两部分：5 个纯模板测试迁入，6 个依赖 `InitProject`/`EnsureMonorepoConfig` 的 init 集成测试留在 specrune）。`speccheck_gate_test.go` 依赖 `specrune/assets` 且锁住 Taskfile 的 `go test -run '^TestSpecCheckGate' ./internal/specrune/` 闸门，与 `compile_appendix_test.go`、5 个跨切面门禁一起留在 `specrune`，改调 `spec.*`（按需导出最小内部集合，如 `FenceState`/`FenceLine`/`IsGateExcluded`/`SpecRefCandidates`/`FileHasAnchor`/`ReqAnyRe`）；不改 Taskfile 闸门契约。为 spec 测试在包内自备所需小夹具（如 `writeSpecFile` 副本），不新建共享 testutil 包。
- 工作分支从 `refactor/extract-base-packages` 切出（stacked），实现提交与纯移动分开；不改任何校验语义、JSON tag 与文案。

## Acceptance Criteria

- [ ] `core/internal/spec` 建立，含 9 个源文件 + `ListSpecs` + `SnapshotAppendix`，总行数 ≤7000 且包内无 >1200 行的源文件；`go list` 显示其只 import `specrune/internal/{config,disk}` 与标准库。
- [ ] `archtest` 方向表新增 `specrune → spec`、`cli → spec`，`TestInternalImportDirection` 与 `TestSourceFileSizeLimit` 绿；负例实测：`spec` 临时 import 一个上下文包会红。
- [ ] `cli` 4 个文件 34 处与 `specrune` 其余源中的 spec 符号引用全部改为 `spec.*`；`specrune` 不再声明已迁出的导出符号，无类型别名或转发函数。
- [ ] 测试不丢：`internal/spec` 含 11 个 `_test.go`（10 个迁入测试 + `fixtures_test.go` 夹具），`internal/specrune` 119 个 + `internal/archtest` 3 个 + `internal/cli` 87 个；全仓测试函数数 1837 不减且规范相关测试全过；Taskfile 的 `TestSpecCheckGate` 闸门路径不变且绿。
- [ ] `cd core; go test ./...; go vet ./...; gofmt -l .` 与仓库根 `task pr` 全绿（本机 `npm:test`/`plugins:test` 的既有 Windows 环境失败除外，HEAD 同样失败）。

## Out of Scope

- `templatehash.go` 与 install/project 上下文的其他文件（后续子任务）。
- 规范校验/修复/断言的语义、错误文案、JSON tag 与 CLI 输出变更。
- 新建共享 testutil 包；改架构测试表里与本任务无关的条目（如 `decisions → specrune` 残留边）。
- live spec 的最终收口（留下 5 处旧路径由 `01-02-retire-specrune-package` 统一处理）。
