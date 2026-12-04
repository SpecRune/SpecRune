# Review ledger — 12-03-init-tracker-flags

## Round 1 (fresh, 2026-12-03, runId del_mx70sv9b_j2s8)

Candidate: red

| id | severity | file | finding | status |
|---|---|---|---|---|
| R1 | blocker | `core/internal/cli/tracker.go:138` | `task tracker init` 只写平台字段、不写 `mode:`；`formatExternalTrackerSection` 在 `cfg.Mode == ""` 时跳过 mode 行，而 `TrackerMode` 把缺 mode 读成 local → setup 唯一落盘命令写完仍是 local，`adopt` 直接拒绝 | fixed |
| R2 | major | `core/internal/cli/tracker_mode.go:71-75` | `mode == ""` 的早退分支排在 `trackerFlagsMatchSection` 之前：有段时只给平台字段（如 `--tracker-owner WRONG`）不做校验，退出码 0、静默无效果 | fixed |
| R4 | minor | `core/internal/cli/tracker_mode.go:51-53` | `hasTrackerPlatformFlags` 判据是「有任一追踪旗标且 `--tracker` 取值为空」，于是 `--tracker=` 被当成「只给平台字段」推断成 online 吞掉 | fixed |

### Round 1 fixes

- R1：`trackerInit` 构造配置时显式 `Mode: tracker.ModeOnline`（不动 `formatExternalTrackerSection` 的「缺 mode 不写」分支——老仓库语义有测试锁着）。
- R2：一致性校验前移到「mode 为空就返回」之前，原块内那次调用删除。
- R4：新增 `trackerFlagGiven`；`hasTrackerPlatformFlags = !trackerFlagGiven && hasTrackerInitFlags`；`resolveTrackerInit` 顶部对「给了 `--tracker` 但取值为空」直接 `usagef("--tracker 需要一个值（local / online）")`。

回归锁：`TestTaskTrackerInitNoProbeWritesWithoutToken`（断言 `ext.IsOnline()`）、
`TestInitTrackerPlatformFlagMismatchWithoutTrackerFlag`、`TestInitTrackerRejectsEmptyModeValue`。

## Round 2

（pending）

## 第 2 轮派生修复（主会话执行，非 review 轮次）

第 2 轮 fresh check（runId `del_mx72v107_8o6a`）撞上 30 分钟硬限被 SIGTERM，报告没落盘；它在
超时前的压缩摘要里给出 `Candidate: green`（R1–R8 全部真修好）与两条与本任务相关的新发现：

| id | severity | file | finding | status |
|---|---|---|---|---|
| N1 | minor | `core/internal/cli/tracker_mode.go` `trackerFlagsMatchSection` | 段已存在时 `init --tracker-owner=`（显式空值）退出 0、config 未变——`if got == "" { continue }` 把空值当「没给」，与 R4 修 `--tracker=` 的判据不一致 | fixed |
| N2 | minor | `core/internal/cli/tracker_mode.go` `resolveTrackerInit` | `init --tracker local --tracker-type github --tracker-owner o --tracker-project r` 退出 0 且不写段，平台三件套静默丢弃 | fixed |

- N1：`resolveTrackerInit` 在 `switch mode` 之后遍历 `trackerInitFlagNames()`（排除 `tracker`，含下划线别名），`flags.raw(n)` 存在且 `TrimSpace(raw) == ""` 即 `usagef("--%s 需要一个值", n)`。`trackerFlagsMatchSection` 的 `continue` 从此只覆盖「没给」。
- N2：新增 `trackerPlatformFlagGiven(flags)`（只看平台字段是否出现），`hasTrackerPlatformFlags = !trackerFlagGiven(flags) && trackerPlatformFlagGiven(flags)`；推断块之后对「`mode == local` + 无段 + 平台字段出现过」报用法错。有段 + `--tracker local` + 一致平台字段仍放行（回滚 local 的路径）。

回归锁：`TestInitTrackerRejectsEmptyPlatformFlagValue`（三个空值旗标各 exit 2 且段不变）、
`TestInitTrackerLocalWithPlatformFlagsIsUsageError`（矛盾组合 exit 2 且无段）。实跑两条命令分别输出
`--tracker-owner 需要一个值` 与 `本地模式不写 external_tracker 段，不能同时给 --tracker-type / -owner / -project`。
