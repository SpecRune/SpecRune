# 修复自动升级跨 CLI 版本互搏

## Goal

同一项目上同时存在两个 CLI 版本时（本仓库：PATH 首选的 dev 构建 `v0.12.0-9-g39b08130`
与 npm 全局 `v0.11.4`），自动升级的去重记录会被较旧的一方覆写，导致每轮会话重新
spawn `update --yes` 与适配器安装器，日志持续膨胀、`auto-update.json` 停在 `started`。
本次把去重改成单调语义、把完成判定从「适配器包版本对齐」解绑，并在安装器自身版本
无法推进时给出可操作提示。

## Confirmed Facts

- `core/internal/cli/autoupdate.go:161` 早退判据是字符串相等
  `state.LastCheckedVersion == cliVersion`：两个 CLI 版本交替运行时，后跑的一方永远
  命中不了对方写的记录，等于每轮都要重扫。
- `core/internal/cli/autoupdate.go:186` 在「项目与插件都不落后」时直接 `return`，
  不写状态；只有真正触发时才覆写 `lastCheckedVersion`（`autoupdate.go:339-357`）。
- `core/internal/cli/autoupdate.go:263` 用 `autoUpdateNeeded(cliVersion, installed.Version)`
  判断插件落后，把**适配器包版本**和 **CLI 版本**当成同一版本序列。本机
  `.specrune/.state/plugins/pi.json` 的 `version` 是 `0.11.2`（`specrune-pi` 包自身版本），
  npm CLI 是 `0.11.4`，于是恒判落后；而安装器自己就是 0.11.2，跑多少次都写回
  `0.11.2`，永不收敛。
- `core/internal/cli/autoupdate.go:383` 的 `reconcileAutoUpdateState` 只在
  「项目对齐 **且** 插件全部对齐」时把 `started` 补成 `completed`；插件永久落后
  ⇒ 状态永远停在 `started`。
- `core/internal/cli/lifecycle.go:416` 与 `:585`：非占位符构建的 `update` 会写
  `.version = cliVersion`。实测临时项目 `v0.9.3` → `bin/specrune.exe update --yes`
  → `.version` 变为 `v0.12.0-9-g39b08130`，说明项目骨架能自愈，本次抖动与项目版本无关。
- 实测日志 `.specrune/.state/auto-update.log`：08:44 dev、08:57 npm、08:59 dev 三轮
  交替，同一个 dev 版本 `v0.12.0-9-g39b08130` 触发了两次，违反
  `.specrune/spec/upgrade-contract.md:79`「每项目每 CLI 版本最多触发一次」。
- `specrune.CompareVersions`（`core/internal/specrune/updater.go:1097`）在第一个 `-`
  处截断，`0.12.0-9-g39b08130` 与 `0.12.0` 版本序相等；`IsPlaceholderVersion`
  （`core/internal/specrune/manifestprune.go:505`）只认 `*-dev` / `unknown` / 空串，
  git describe 版本不是占位符。
- 当前环境：`bin/specrune.exe` = `v0.12.0-9-g39b08130`（PATH 首选），npm 全局
  `specrune.CMD` = `v0.11.4`，`specrune-pi` = `0.11.2`。

## Requirements

1. **单调去重**：记录里的 `lastCheckedVersion` 在版本序上严格新于当前 CLI 时，当前
   CLI 不得重扫项目与插件、不得覆写状态、不得 spawn；但允许把上一次的 `started`
   补成 `completed`。版本序相等但字符串不同（dev 构建与同号发布版）不算「更旧」，
   仍走全量检测，保证发布版能推进 `.version`。
2. **完成判定解绑适配器包版本**：`started → completed` 只看项目骨架是否推进到记录的
   `lastCheckedVersion`；适配器包版本不参与判定（npm 全局适配器不随 CLI 升级，
   会永久落后）。`started` 分支不再每轮扫描插件目录。
3. **安装器无法推进版本时可见**：为某适配器 spawn 安装器时，若该适配器上一轮的
   `from` 与本次相同（安装器版本没动），在 `auto-update.log` 追加一行提示，指出需要
   `npm i -g specrune-<adapter>@latest`。状态文件 schema 不变。
4. **契约同步**：`.specrune/spec/upgrade-contract.md` 的「触发判据」「动作与幂等」
   按上述口径更新，并写清 dev 构建与发布版版本序相等时的行为。

## Acceptance Criteria

- [ ] 单测：记录 `0.9.5`、项目 `0.9.5`、CLI `0.9.4` 运行时 0 spawn，且
  `auto-update.json` 逐字节不变（`lastCheckedVersion` 仍为 `0.9.5`）。
- [ ] 单测：记录 `0.9.5`/`started`、项目 `.version` 已到 `0.9.5`、插件 `pi` 仍为
  `0.9.2`、CLI `0.9.4` 运行时补成 `completed`（`lastRunVersion=0.9.5`），插件落后
  不阻塞。
- [ ] 单测：记录 `0.12.0-9-g39b08130`、项目 `0.11.4`、CLI `0.12.0` 运行时仍全量
  检测并 spawn `update --yes`（版本序相等不算更旧）。
- [ ] 单测：同一适配器连续两轮 `from` 相同 → 日志出现 `npm i -g specrune-<adapter>@latest`
  提示；`from` 变化时不出现。
- [ ] 验证：`go test ./core/internal/cli -run AutoUpdate` 全过、`go vet ./...` 无输出、
  `gofmt -l` 空、`specrune specs --check` 通过，且 `.specrune/spec/upgrade-contract.md`
  与实现一致；本仓库连续两次 `session.context` 只 spawn 一次。

## Out of Scope

- npm 全局包自升级：不自动执行 `npm i -g`，只给提示（沿用
  `.specrune/spec/upgrade-contract.md#upgrade-known-limits` 的边界）。
- 不改适配器安装器（pi / opencode / claude / codex）代码，不新增安装器 `--version`
  协议，不改 `.state/plugins/<adapter>.json` 的 schema。
- 不新增 CLI 命令，不改 `update` / `doctor` 主流程，不改 hook 响应与注入提示文案。
- 不清理既有 `auto-update.log` 历史内容。

## Open Questions

（无）
