# Review ledger — 12-03-installer-tracker-passthrough

## Round 1 (fresh, 2026-12-03, runId del_mx70sv9b_j2s8)

Candidate: red（红的来源是兄弟任务的两条：R1 blocker / R2 major；本任务四条 minor 一并修）

| id | severity | file | finding | status |
|---|---|---|---|---|
| R3 | minor | `npm/cli/lib/installer-core.mjs:1149` | 已初始化仓库上重跑安装器带追踪旗标 → 退出 0、无告警、段不存在 | fixed |
| R5 | minor | 同上 `validateTrackerOptions` | mode 判定区分大小写，`--tracker Online` 在安装器退出 2、在 `init` 成功 | fixed |
| R6 | minor | 同上 `initHint` | 自动 init 失败的提示丢掉追踪旗标，照提示重跑得到 local 项目 | fixed |
| R7 | nit | 四份插件 README 与五个 `USAGE` 用法行 | 只列前三个追踪旗标，漏 `--tracker-token-env` / `--tracker-base-url` | fixed |
| R8 | nit | `npm/cli/test/installer-core.test.mjs` | 注释承诺「逐成员枚举」，实际只有一条 case | fixed |

### Round 1 fixes

- R3：`ensureProjectCore` 在 `workflow.md` 存在且本次带了追踪旗标时，往 `ctx.warnings`
  写一行「追踪旗标本次未生效」+ 两条补救命令。选告警不选退出 2：install 必须可重复执行。
- R5：取值判定归一为 `String(opts.tracker || "").trim().toLowerCase()`；取值本身仍原样透传。
- R6：`initHint(root, developer, opts)` 用与自动 init 同一个 `trackerInitArgs(opts)` 拼参。
- R7：`plugins/{claude,codex,opencode,pi}` 的 `USAGE` 与 README 用法行补两个旗标。
- R8：case 表补 `["--tracker-owner","o"]`、`["--tracker-project","r"]`。

回归锁：`tracker：已初始化仓库上追踪旗标落空但有告警`、`tracker：大小写与 init 一致`、
`tracker：自动 init 失败的提示带上追踪旗标`。

## 第 2 轮派生修复（主会话执行，非 review 轮次）

第 2 轮 fresh check（runId `del_mx72v107_8o6a`）撞上 30 分钟硬限被 SIGTERM；它超时前的压缩摘要
给出 `Candidate: green`（R3/R5/R6/R7/R8 全部真修好），另报三条与本任务相关的新发现：

| id | severity | file | finding | status |
|---|---|---|---|---|
| N3 | minor | `npm/cli/lib/installer-core.mjs` `validateTrackerOptions` | `--tracker-token-env MY_TOKEN` 单给一个平台字段时，`wantsOnline` 只看 type/owner/project → 安装器放行、init 报缺三件套、整体退出 1（不是形态错的 2） | fixed |
| N4 | nit | `npm/cli/lib/installer-core.mjs` `parseArgs` | `status --tracker local` / `uninstall --tracker local` 静默无效果、无告警 | fixed |
| N5 | nit | `dist/npm/specrune-claude/skills/specrune-setup/SKILL.md` | 副本 sha 与三份源不同 | 不处理：`dist/` 被 `.gitignore:13:/dist/` 忽略，是 `npm/stage.mjs` 的产物，重新 stage 即刷新 |

- N3：`wantsOnline` 的字段数组扩到五个（`trackerType` / `trackerOwner` / `trackerProject` / `trackerTokenEnv` / `trackerBaseUrl`），单给 token-env 也在安装器就退出 2。
- N4：`trackerInitArgs(opts).length > 0 && opts.command !== "install"` → `failUsage("追踪旗标只对 install 生效，<command> 不初始化项目核心")`。

回归锁：`tracker：只给 token-env 也在安装器挡下，退出 2`、`tracker：status / uninstall 带追踪旗标是用法错`。
实跑三条都是退出 2：`install --dir <空目录> --tracker-token-env MY_TOKEN`（且未建 `.specrune/`）、
`status --tracker local`、`uninstall --tracker local`。
