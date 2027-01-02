# 抽出 internal/install、internal/project、internal/doctor 上下文包

## Goal

把剩余三个上下文各自立包：技能/资产安装、迁移、退休清理、清单裁剪与自动升级归 `internal/install`；init 脚手架、旧根迁移、导入备份、消融事务、monorepo 探测归 `internal/project`；体检与提示面统计归 `internal/doctor`。技能嵌入资产包 `core/internal/specrune/assets` 一并迁到 `core/internal/install/assets`。行为、磁盘格式与输出零变更。

## Confirmed Facts（2027-01-02，HEAD 含 workflow/session 拆包改动）

- `core/internal/specrune` 现有 33 个非测试源文件、91 个测试文件。
- 分组与实测行数：
  - **install（13 文件 6378 行）**：`skillsinstall.go` 1994、`updater.go` 1375、`skillslink.go` 782、`manifestprune.go` 498、`templatehash.go` 436、`managedremoval.go` 306、`skillsmigrate_native.go` 241、`retiredskills.go` 211、`managedpaths.go` 181、`skillsmigrate.go` 166、`installchannel.go` 86、`assets_install.go` 56、`skills_probe.go` 46。超过 1200 行的只有 `skillsinstall.go` 与 `updater.go`。
  - **project（12 文件 3822 行）**：`ablationstore.go` 1061、`scaffold.go` 732、`legacyjournal.go` 431、`importbackup.go` 330、`legacymigrate.go` 316、`monorepo.go` 214、`legacycleanup.go` 200、`initbootstrap.go` 193、`packages.go` 127、`initbootstrap_prd.go` 96、`legacyroot.go` 95、`legacyupstream.go` 27。
  - **doctor（4 文件 895 行）**：`doctor_skills.go` 326、`doctor.go` 238、`doctor_cli.go` 190、`prompt_surface.go` 141（注释写明「供 doctor 报告与减法评估使用」）。
  - **留在 specrune 的薄包装（4 文件 310 行）**：`task_lifecycle.go` 208、`ops.go` 64、`rename.go` 25、`helpers.go` 13（7 个编排包装，随最终退役迁到上层）。
- 嵌入资产：`core/internal/specrune/assets/embed.go`（`//go:embed skills/**`），被 install/project/doctor 源文件与 18 个 specrune 测试、4 个 cli 测试引用；留在 `specrune` 会让新包出现 `→specrune` 上行边。
- install 与 project 当前互指：
  - install → project：`managedpaths.go:54` 用 `DefaultConfigYAML()`（`scaffold.go:23`，纯静态字符串，无依赖）；`manifestprune.go` 用 `LegacyUpstreamPrefix`/`legacyAgentFileName`（`legacyupstream.go` 27 行纯常量）。
  - project → install（多且深）：`scaffold.go` 用 `LoadSkillsManifest`/`MergeConfigForForce`/`ManagedSkillsScopes`/`ProjectSkillsManifestPath`/`hasLegacyProjectSkills`；`ablationstore.go`/`importbackup.go`/`legacycleanup.go`/`legacyroot.go` 用 `ValidateManagedRelativePath`/`AssertSafeManagedPath`/`AllManagedDirs`/`IsWindows`/`withinPath` 等。
  - 其余：`managedpaths.go:59` 用 `workflow.DefaultWorkflowMD()`（install → workflow）；`legacyjournal.go` 用 `session.*`；`initbootstrap.go` 用 `task.*`；`scaffold.go` 用 `spec`/`workflow`；`doctor.go` 用 `session`/`task`；`prompt_surface.go` 用 `workflow`。
- 方向表现状：`install: {config,disk}`、`project: {config,disk}`、`doctor: {config,disk}`、`cli` 无 `install`/`project`/`doctor`、`specrune: {config,disk,fslock,session,spec,task,tracker,workflow}`（实际只剩 `{config,disk,session,task,workflow}`）。
- `archtest` 尺寸豁免表当前含 `skillsinstall.go`、`updater.go` 两个文件；`scaffold.go` 在上一步已移出。

## Requirements

- 建 `core/internal/install`：上述 13 文件 + 把 `core/internal/specrune/assets` 整体迁为 `core/internal/install/assets`；`skillsinstall.go`、`updater.go` 按主题拆到 ≤1200 行；包总行数 ≤7000（实测 6378，余量 622）；依赖 `{config, disk, workflow}` + 自身 assets 子包。
- 建 `core/internal/doctor`：4 文件；依赖 `{config, disk, install, session, task, workflow}`。
- 建 `core/internal/project`：12 文件去掉 `legacyupstream.go`（下沉 disk）；依赖 `{config, disk, fslock, install, session, spec, task, workflow}`。
- 断 install↔project 环：`DefaultConfigYAML()` 与 `DefaultGitignore()` 从 `scaffold.go` 迁入 `config`；`legacyupstream.go` 常量迁入 `disk`；`specrune/helpers.go` 的 `pathExists` 归 project 自持；此后方向只留 `project → install`。
- 方向表按实际边更新：`install: {config,disk,workflow}`、`doctor: {config,disk,install,session,task,workflow}`、`project: {config,disk,fslock,install,session,spec,task,workflow}`、`cli` 加 `install`/`doctor`/`project`；`specrune` 可收窄到实际 import；负例实测 `install` 临时 import `project` 会红。
- 尺寸豁免表删 `skillsinstall.go`、`updater.go`（拆完后回限内，否则反向断言红）；`specrune` 余 4 个包装文件仍 ≤1200。
- 调用点（`cli`、`ipc`、`mem`、`specrune` 剩余包装、测试）改限定符与 assets 导入路径；无兼容别名；保留在 `specrune` 的 7 个包装（`CreateTask`/`StartTask`/`FinishTask`/`ArchiveTask`/`SetTaskStatus`/`RenameTask`/`ValidateProject`）行为与文案不变。
- 测试按归属迁移或改限定符，全仓测试函数数不减；`cli` 4 个引用 assets 的测试改导入路径。

## Acceptance Criteria

- [ ] 三个包建立，`go list` 依赖与上面清单一致，无环；`internal/install` ≤7000 行且包内无 >1200 行文件（`skillsinstall`/`updater` 已拆）；`internal/project`、`internal/doctor` 同样满足上限。
- [ ] `core/internal/install/assets` 承接 `//go:embed skills/**`，旧 `core/internal/specrune/assets` 已删除，所有引用改路径。
- [ ] `archtest` 方向表更新并绿（含 `TestSourceFileSizeLimit` 且豁免表已删 `skillsinstall.go`/`updater.go`）；负例实测 `install` 临时 import `project` 红。
- [ ] `DefaultConfigYAML`/`DefaultGitignore` 在 `config`、`legacyupstream` 常量在 `disk`；`specrune` 只剩 3 个包装文件（+测试）；无兼容别名，包装行为与文案逐字不变。
- [ ] `cd core; go test ./...; go vet ./...; gofmt -l .` 与 `task pr` 全绿（本机 `npm:test`/`plugins:test` 既有 Windows 环境失败除外）；全仓测试函数数 ≥1837。

## Out of Scope

- 安装渠道、升级策略、迁移/消融/体检行为的语义变更。
- `specrune` 剩余包装迁到上层与包删除（`01-02-retire-specrune-package`）。
- `core/internal/cli` 内部拆分。
- 新建共享 testutil 包。
