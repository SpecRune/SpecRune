# DSH 插件体系整体回传上游

## Goal

把 fork 与上游的全部差异作为一次回传提给上游，合并后两边一致；之后再单独发布
插件包（`specrune-dsh-host` / `specrune-panel` / `specrune-market`）。

## Confirmed Facts

### 分工与发布链路

- 上游主仓归 jsfaint，CLI 包族（`specrune` + 6 个平台包）已在 npm 上归他所有，
  fork 发不了。
- 本 fork 负责 DSH 插件方向，所有代码最终合并回上游。
- 插件包族在 npm 上不存在（`specrune-dsh-host` / `specrune-panel` /
  `specrune-market` 均 E404），可以自己发。
- 但插件包依赖 CLI：`optionalDependencies.specrune` 锁的版本必须是上游已发布的
  ——所以先回传、等上游发版，再发插件包，才能锁到含面板装配的 CLI。

### 待回传的差异（26 文件，+5597/-33）

| 组 | 文件 | 行数 |
|---|---|---|
| 面板本体 | `dshplatform/panel/lib/{client,index}.js`、`panel/package.json`、`panel/locale/*` | 4002 |
| 插件资源 | `dshplatform/fork_assets.go`、`dshplatform/package.json`、`dshplatform/locale/*` | 101 |
| 定位与跟随 | `dshplatform/locate.js`、`panel_follow.js` 及两个 `.test.mjs` | 202 |
| 装配扩展 | `dshplatform_extra.go`、`dshplatform_link.go` | 177 |
| 装后体检 | `dshplatform_health.go`、`dshplatform_health_test.go` | 515 |
| 其他测试 | `splash_sync_test.go`、`panel_template_test.go`、`reduced_motion_test.go`、`dshplatform_fork_install_test.go`、`dshplatform_splice_test.go` | 533 |
| 上游面改动 | `dshplatform_install.go` +10/-7、`dshplatform/plugin.js` +10/-7、`dshplatform_install_test.go` +33/-19、`cli/env_contract_test.go` +2 | 88 |

上游面那 4 个文件的改动已尽量压到「调用行 + 无法外移的文本」，其余逻辑都在
fork 自有文件里——这是为回传准备的形态。

## Requirements

1. 从 `upstream/master` 建分支，把上述 26 个文件的差异完整移植过去。
2. 只带 `core/` 代码与必要测试，不带 `.specrune/` 任务记录、不带 `dsh-specrune/`
   打包工作区（那是独立仓）。
3. 门禁全绿：`go build ./...`、`go vet ./...`、`gofmt -l .`、`task lint`、
   `go test ./...`、`node --test core/internal/specrune/dshplatform/*.test.mjs`。
4. 真机验证：装到临时 profile 后插件能加载、`apply` 能注册注入点、面板能打开。
5. PR 描述按组说明每块解决什么问题，并给出可拆分的建议顺序（上游若嫌大）。

## Acceptance Criteria

- [x] 分支基于 `upstream/master`，diff 只含 `core/` 下 26 个文件 + 本任务记录
      与会话记录（共 31 个）
- [x] `go test ./...` 全绿，`task lint` 0 issues，mjs 测试全过（18/18）
- [x] 临时 `DSH_HOME` 装出 14 件齐全、`plugin.js` 可加载、`apply` 注册
      `subagents` + `commands`
- [x] PR 已开（#84），描述按组说明并给出三刀拆分建议

## Out of Scope

- 不发任何 npm 包（等上游合并发版后再单独发插件包）
- 不动 `.specrune/` 任务与规格（上游有自己的记录方式）
- 不动 `dsh-specrune/`（独立仓，Harness 壳的打包工作区）
- 不改上游的 CI 配置（`ci.yml` 里挂 mjs 测试那一步已在 PR#83 合并）

## Open Questions

- 上游若要求拆分，按「面板本体 / 装配扩展 / 体检与测试」三刀切是否够？
- 面板 4002 行是一次性提，还是先提「最小可用面板」再迭代？
