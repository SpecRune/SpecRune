# 抽底层包 internal/disk 与 internal/config 并扩门禁

## Goal

先立地基：把导入方向门禁从待拆的 `specrune` 包迁到独立架构测试包并扩成全包表；抽出所有上下文都依赖的两个底层包 `internal/disk`（路径/IO/Git/平台/子进程/锁）与 `internal/config`（yaml、`config.yaml`、用户配置、模式开关），顺带把尺寸门禁（单文件 ≤1200 行、单包 ≤7000 行）立起来。行为、CLI 表面、磁盘格式零变更。

## Confirmed Facts

- 门禁：`core/internal/specrune/dirstructure_test.go:16` 的 `internalAllowedImports` 表 + `:30` `TestInternalImportDirection` + `:69` `TestOnlyOneGoModule`；表外的新包直接让测试失败，当前 `specrune` 允许边只有 `{fslock, jscompat, tracker}`。
- 规模（`core/internal/*` 非测试源，2027-01-02 实测）：`specrune` 85 文件 31505 行（129 个测试文件 34023 行）；`cli` 37 文件 16898 行（87 个测试文件 27243 行）；`mem` 5330、`tracker` 1127、`decisions` 1071、`ui` 632、`jscompat` 396、`ipc` 304、`fslock` 88。
- 超过 1200 行的非测试源文件共 6 个：`skillsinstall.go` 1993、`store.go` 1609、`updater.go` 1372、`scaffold.go` 1280、`cli/task.go` 1909、`cli/lifecycle.go` 1675；超过 7000 行的包 2 个：`specrune` 31505、`cli` 16898。尺寸断言在本子任务落地必须带存量豁免表，否则基线不绿。
- 只算非测试源；测试文件也超 1200（`speccheck_test.go` 2186、`lifecycle_test.go` 1720、`cli/autoupdate_test.go` 1302），本轮不计入尺寸门禁。
- 调用面：disk∪config 候选文件导出 148 个符号，被 `core/internal` 下 298 个文件引用（`specrune` 其余源 360 个标识符、`specrune` 测试 341、`cli` 源 153、`cli` 测试 233、其余包约 57）。
- disk 候选对「上下文包」的耦合只有两处：`platform.go:116` 起的 env key 辅助（`envKeyTable`/`envSessionKeys`/`envTranscriptKeys`/`envConversationKeys`/`knownPlatforms`/`contextKeyFor`/`contextKeyPlatformAliases`/`SanitizeKey`）定义在 `active.go:94+`；`hooks.go:35` `RunTaskHooks(..., cfg *Config)` 直接吃配置类型并在 `cfg` 空时 `LoadConfig`（`config.go:44`）。`prepareHookCmd`/`runHookCommand` 依赖同批的 `hookproc_*.go`。
- config 候选依赖 paths/io：`config.go:45` 用 `WorkflowDir`/`FileConfig`，`FileProjectDisabled`/`FileVersion` 同源；`config.go:443/482/560` 用 `WriteFileAtomic`（`io.go`）；另用已独立的 `specrune/internal/tracker`。
- `filelock.go` 只依赖 `fslock`；`git.go`/`gitignore.go`/`worktree.go`/`protocol.go`/`childproc_*.go` 只依赖标准库。
- 测试夹具现状：`specrune` 129 个测试文件里 240 个私有辅助函数，`cli` 87 个里 219 个，跨包同名只有 3 个（`readPluginFile`、`sectionBetween`、`writeTrackerConfig`），没有成规模的重复夹具。

## Requirements

- 门禁迁到 `core/internal/archtest`（纯 `_test.go` 包），`internalAllowedImports` 覆盖 `core/internal/*` 全部包并预登记 9 个目标包名（`disk`、`config`、`spec`、`task`、`workflow`、`session`、`install`、`project`、`doctor`）；未登记包、未登记边都失败；`TestOnlyOneGoModule` 一并迁过去。
- 尺寸断言与门禁同包：只统计 `core/` 下非测试 `.go`（与实测口径一致），单文件 ≤1200 行、单包 ≤7000 行；带存量豁免表（`specrune`、`cli` 两个包 + 上面 6 个超限文件），豁免项已回到限内即测试失败，防止豁免变成永久后门。
- 建 `internal/disk`：`paths.go`、`io.go`、`git.go`、`gitignore.go`、`platform.go` 及其 env key 辅助（从 `active.go` 抽出，随平台解析走）、`childproc_*.go`、`hookproc_*.go`、`worktree.go`、`filelock.go`、`protocol.go`。
- 建 `internal/config`：`config.go`、`yaml.go`、`user_config.go`、`decisions_config.go`、`mode.go`、`projectdisabled.go`、`hooks.go`。
- 依赖方向：`disk → {fslock, jscompat}`，`config → {disk, tracker}`；两包都不得 import 任何上下文包，且互不成环。
- 不留兼容别名与转发函数；`cli`、`decisions`、`mem`、`ipc`、`specrune` 未迁文件及其测试一律改成新包限定符。
- 纯移动提交（`git mv` + `package` 行 + 导入/限定符）与断言提交分开；测试文件数与断言数不减少。
- 不新建共享 testutil 包：实测跨包重复夹具不成规模，等真出现重复再建。

## Acceptance Criteria

- [ ] `core/internal/archtest` 存在且无生产 `.go` 文件；表覆盖 `core/internal/*` 全部包；负例实测一次——临时加一个未登记包、临时加一条未登记反向边，都能让该测试失败。
- [ ] 尺寸断言生效：当前基线通过，豁免表只含 `specrune`/`cli` 两个包与 6 个超限文件；把任一非豁免非测试源文件写到 1201 行会失败（`cli` 同样受限）。
- [ ] `core/internal/disk`、`core/internal/config` 文件归属与清单一致；两包均不 import 任何上下文包；表里 `disk: {fslock, jscompat}`、`config: {disk, tracker}`，无环。
- [ ] 被移动符号的调用点全部改到新包限定符（`specrune` 里不再残留已迁走的导出符号引用），无类型别名或转发函数。
- [ ] `cd core; go test ./...; go vet ./...; gofmt -l .` 全绿，仓库根 `task pr` 绿；测试不丢：`internal/specrune` 保留 128 个（原 129 减被迁出的 `dirstructure_test.go`）+ `internal/archtest` 3 个，`internal/cli` 87 个，全仓测试函数总数不减少。

## Out of Scope

- 其他上下文包（`spec`/`task`/`workflow`/`session`/`install`/`project`/`doctor`）的搬迁。
- `store.go` 拆分、任何行为/文案/磁盘格式改动、新依赖。
- 共享 testutil 包。
- 测试文件行数上限（另议）。
- `directory-structure.md`/`architecture.md` 的最终收口（收尾子任务统一改；本步只改门禁迁出后必须同步的锚点）。
