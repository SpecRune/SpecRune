# init 放行追踪旗标并支持免探测落盘

## Goal

让 `specrune init` 的重初始化菜单把 `--tracker*` 视为显式意图；给 `task tracker init`
加 `--no-probe`，使追踪配置可以先落盘、连通性后验。

## Confirmed Facts

- `core/internal/cli/misc.go` 的重初始化菜单判据原先只覆盖 `--developer` / `--package` /
  `--type` / `--json`，`--tracker*` 不在其中；而 `cmdInit` 的追踪解析
  `a.resolveTrackerInit` 在菜单**之后**，菜单先返回就永远走不到追踪落盘。
- `core/internal/cli/tracker_mode.go` 的 `:71-75`：非交互或 `--json` 且没给 `--tracker`
  时 `return nil, nil`——非交互入口（安装器、agent）只有平台字段可给，静默忽略会让调用方
  拿着退出码 0 却什么都没配。
- `core/internal/cli/tracker.go` 的 `trackerInit` 原先写完段立刻 `p.Probe(ctx)`，探测失败
  命令返回错误；缺 token 时 `trackerPlatform` 直接报 `env 变量 … 未设置`，连段都写不进去。
- `core/internal/cli/help_flags_test.go` 按**文件**对账「代码 flag ↔ 帮助文本」，旗标与
  帮助必须落在同一个文件；`--no-probe` 因此在 `tracker.go` 的 `trackerHelp()` 里登记。

## Requirements

1. 抽出 `shouldPromptReinit(initializedWithTasks, interactive, force, jsonFlag, developer,
   typeFlag string, packages map[string]string, flags *argSet) bool`：`interactive` 由调用方
   传入而不是在函数里读 stdin，才能在没有终端的单测里逐个枚举「哪种旗标算意图」。
2. `tracker_mode.go` 提供 `trackerInitFlagNames()` 一张表 + `hasTrackerInitFlags` /
   `hasTrackerPlatformFlags`；菜单放行、online 意图推断、段一致性校验三处共用同一份清单。
   判据是「旗标出现过」而不是「取值非空」：`init --tracker=` 写错也得算显式意图，否则菜单
   抢在用法校验之前弹出来。
3. 无段 + 只给平台字段 → 按 online 处理；有段时不做此推断，`--tracker-owner o` 不得把已切到
   local 的仓库默默改回 online（改 mode 只认 `--tracker` 本体）。
4. `task tracker init` 新增 `--no-probe`：写完段就停，不建平台客户端、不要求 token、不联网；
   `--json` 载荷的 `probed` 如实反射。不带 `--no-probe` 时行为逐字不变。
5. 帮助文本与 `--json` 说明同步更新（`trackerHelp` 与 `trackerModeHelp`）。

## Acceptance Criteria

- [x] 已初始化且有任务的仓库执行 `init --tracker online …`（非 `--force`、非 `--json`）不再
      弹重初始化菜单，直接走追踪解析；不带追踪旗标时菜单照旧弹出。
      —— `TestShouldPromptReinit` 逐成员枚举六种旗标都放行、无旗标时弹。
- [x] 只给平台字段（`--tracker-type/-owner/-project`）不弹问、直接落 `mode: online`。
      —— `TestInitTrackerPlatformFlagsImplyOnline`；实跑 `specrune init --dir <空仓>
      --developer Ada --tracker-type github --tracker-owner o --tracker-project r`
      输出「追踪模式: online（github:o/r，token 读 $GITHUB_TOKEN）」并写入段。
- [x] 段已存在时平台字段只做一致性校验，不改 mode。
      —— `TestInitTrackerPlatformFlagsDoNotRewriteExistingMode`（online → `--tracker local`
      → 再给 `--tracker-owner o`，`TrackerMode` 仍是 local）。
- [x] `task tracker init --type github --owner o --project r --no-probe` 在 token 缺失时退出码 0
      并写入配置段，不联网。—— `TestTaskTrackerInitNoProbeWritesWithoutToken`；实跑（job 内把
      `GITHUB_TOKEN` 清成空串）输出「external_tracker 已写入」+「未探测连通性（--no-probe）」，
      退出码 0。
- [x] 去掉 `--no-probe` 时行为不变：先写段，再探测，失败即报错（段保留，与既有语义一致）。
      —— `TestTaskTrackerInitWithoutNoProbeStillRequiresToken`；实跑两种失败：无 token 时
      `env 变量 GITHUB_TOKEN 未设置`，有 token 且仓库不存在时 `GitHub 返回 404`，都是退出码 1。
- [x] 首次配置写出的段**显式带 `mode: online`**：只写平台字段、漏 `mode:` 时命令按 local 读，
      `task tracker adopt` 随即报「只用于在线模式」，等于落盘零效果。
      —— `TestTaskTrackerInitNoProbeWritesWithoutToken` 断言 `ext.IsOnline()`；实跑写入
      `external_tracker:\n  mode: online`。
- [x] 段已存在时**没给 `--tracker`** 也要做一致性校验：`init --tracker-owner WRONG` 退出 2 并
      点明冲突值，不再落进「mode 为空就返回」的早退分支。
      —— `TestInitTrackerPlatformFlagMismatchWithoutTrackerFlag`；实跑输出
      `--tracker-owner=WRONG 与 config.yaml 的 external_tracker.owner（o）不一致`，退出码 2。
- [x] `--tracker` 给了但没值（`--tracker=`、裸 `--tracker`）是用法错，不被推断成 online 吞掉。
      —— `TestInitTrackerRejectsEmptyModeValue`；实跑 `init --tracker=` 输出
      `--tracker 需要一个值（local / online）`，退出码 2。
- [x] `--json` 的 `probed` 与是否探测一致。—— `TestTrackerInitNoProbeJSONReportsUnprobed`。
- [x] 平台字段写成空值（`--tracker-owner=` / `--tracker-type=` / `--tracker-base-url=`）是用法错，
      不再退出 0 而段不变。—— `TestInitTrackerRejectsEmptyPlatformFlagValue`；实跑
      `init --developer Ada --tracker-owner=` 输出 `--tracker-owner 需要一个值`，退出码 2。
- [x] `--tracker local` 配上平台字段（无段）是用法错，平台三件套不被静默丢弃。
      —— `TestInitTrackerLocalWithPlatformFlagsIsUsageError`；实跑输出
      `本地模式不写 external_tracker 段，不能同时给 --tracker-type / -owner / -project`，退出码 2，
      config 里无段。
- [x] 平台字段**裸用**（`--tracker-owner` 末尾无取值，被解析成布尔）也是用法错，不静默 exit 0。
      —— `TestInitTrackerRejectsBarePlatformFlag`。
- [x] `cd core && go test ./... -count=1`、`task lint`、`task pr` 全绿。

## Out of Scope

- 平台适配本身（push / pull / adopt / comment）与 `tracker.Config` 的语义校验。
- setup 技能正文与安装器透传：分别由 `12-03-setup-skill-tracker-stage` 与
  `12-03-installer-tracker-passthrough` 承担。

## Open Questions

（已关闭）追踪配置是否必须 token 就位才能落盘：**否**。token 是机器级凭证，缺它不阻塞项目级
决策；代价是可能出现「配了但用不了」的中间态，缓解是成功输出明说「未探测，首次使用时会联网
校验」。
