# npm 打包骨架与启动器

## Goal

生成父包 `specrune` 与 6 个平台包，提供可用的 Node 启动器，并在本地完成打包与安装冒烟。

## Confirmed Facts

- 6 个平台产物由 `task release` 生成，命名 `specrune_<tag>_<goos>_<goarch>[.exe]`。
- npm 的 bin 链接在 Windows 生成 `.cmd`，不生成 `.exe`。
- Yarn PnP 下 zip 内的原生二进制不能执行，平台包需 `preferUnplugged: true`。
- 7 个包名在 registry 均未占用（2026-10-28）。

## Requirements

- **R1** 父包 `npm/cli` 声明 `bin`、`files`、`engines.node >= 18`、`repository`、`license: UNLICENSED`。
- **R2** 平台包只含一个二进制，声明 `os` / `cpu` / `preferUnplugged`，版本由 stage 注入。
- **R3** `npm/stage.mjs` 接收 tag 与产物目录，产出 `dist/npm/` 下 7 个包；缺任一产物必须失败。
- **R4** 启动器按平台解析包、spawn 原生二进制、透传 stdio / 信号 / 退出码，并注入 `SPECRUNE_LAUNCHER=npm`。
- **R5** 缺平台包或版本不一致时给出可操作报错，不以堆栈收场。

## Acceptance Criteria

- [ ] 用 6 个假产物跑 stage，得到 7 个包目录，版本、os、cpu、optionalDependencies 全部正确。
- [ ] 启动器能运行当前平台二进制，参数与退出码逐字透传。
- [ ] 缺平台包时打印 `--omit=optional` 等排查项并退出 1。
- [ ] `node --test npm/stage.test.mjs` 全绿。
- [ ] 本地 `npm i -g` 父包与当前平台包后，`specrune version` 可运行。

## Out of Scope

- npm 发布与 CI 接线（下一个子任务）。
- Go 侧安装形态识别。
- 项目内安装。

## Open Questions

- 无。
