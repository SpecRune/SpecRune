# npm 安装形态识别

## Goal

让 CLI 与两个宿主插件知道 SpecRune 是 npm 安装还是独立二进制：npm 下拒绝自更新，npx 下拒绝 init，Windows 上能找到 `.cmd` 并跑通 `hook-serve`。

## Confirmed Facts

- 启动器注入 `SPECRUNE_LAUNCHER=npm`（`npm/cli/lib/launcher.js`）。
- npm 全局安装的 Windows bin 只有 `specrune.cmd`，没有 `.exe`；`spawn` 不能直接执行 `.cmd`（本机探针见父任务 research）。
- `upgrade` 会 rename 替换当前 exe；npm 安装后该文件属于 npm。
- OpenCode 与 Pi 插件当前在 win32 下写死 `specrune.exe`。
- `doctor` 是 CLI 的安装/任务健康检查入口，已有 `DoctorResult` 结构。

## Requirements

- **R1** `trellis` 提供安装渠道判定：`SPECRUNE_LAUNCHER=npm` 或 exe 路径含 `/node_modules/` → npm；否则 standalone。
- **R2** `upgrade` 在任何网络请求前拒绝 npm 安装，提示 `npm i -g specrune@latest`；`--check` 同样拒绝。
- **R3** `init` 在 npm 的 `_npx` 临时目录下拒绝执行，提示先全局安装。
- **R4** `doctor` 输出安装渠道（人读与 `--json`）。
- **R5** OpenCode 与 Pi 在 win32 下按 `SPECRUNE_BIN` → `.exe` → `.cmd` 解析；`.cmd` 经 `cmd.exe /d /s /c` 拉起，超时用 `taskkill /T` 杀进程树。

## Acceptance Criteria

- [ ] `SPECRUNE_LAUNCHER=npm` 时 `upgrade` 不发起 HTTP，退出非零，错误含 `npm i -g specrune@latest`。
- [ ] exe 路径位于 `node_modules` 时 `upgrade` 同样拒绝。
- [ ] `_npx` 路径下 `init` 拒绝并给出全局安装指引。
- [ ] `doctor` 人读输出与 `--json` 都带安装渠道，取值 `npm` / `standalone`。
- [ ] Windows 插件能定位 `.cmd` 并经 `cmd.exe` 起桥；直接 `.exe` 与 `SPECRUNE_BIN` 路径不回归。

## Out of Scope

- 项目内安装支持。
- 自动把 npm 安装迁移成独立二进制。
- 非 Windows 系统的 `.cmd` 处理。

## Open Questions

- 无。
