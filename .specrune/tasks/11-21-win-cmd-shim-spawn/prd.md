# 修复 Windows 上安装器调用 npm.cmd 时 %~dp0 退化为当前目录

## Goal

Windows 上 `specrune-<adapter> install` 升级共享 CLI 时崩溃：安装器以 `cmd /d /s /c` 执行被引号包住的 `.cmd` 命令名，cmd 不展开经 PATH 解析的裸命令名，`%~dp0` 退化为当前工作目录，npm.cmd 去 `<cwd>/node_modules/npm/bin` 找 npm 本体并以 MODULE_NOT_FOUND 失败。修复安装器共享核心的 spawn 路径解析，并让 `npm i -g` 之后的探测能认嵌套布局。

## Confirmed Facts

- 报错尾部：`Error: Cannot find module 'C:\Users\jiasui\Documents\Repos\SpecRune\node_modules\npm\bin\npm-prefix.js'`，随后 `Node.js v26.13.1`；手工 `npm i -g @specrune/cli@0.11.0` 成功。
- 环境：Windows / Node v26.13.1 / npm 11.20.0；npm 是 scoop 版 shim `C:\Users\jiasui\scoop\apps\nodejs\current\npm.cmd`，靠 `%~dp0\node_modules\npm\bin\npm-prefix.js` 定位本体。
- 对照实验：`""npm.cmd" "install" ...` 失败；绝对路径、裸名不加引号、`shell:true` 均成功。
- `npm i -g` 的默认布局是嵌套：平台包位于 `<prefix>/node_modules/specrune/node_modules/specrune-windows-x64/`，不在 `<prefix>/node_modules/` 同级；launcher 用 `require.resolve('<pkg>/package.json', { paths: [fromDir] })` 兼容两种布局。
- Go 侧自动升级走 `exec.LookPath` 得到的绝对路径，不受影响。

## Requirements

1. win32 上拼 `cmd /d /s /c` 命令行前，把经 PATH 解析的裸 `.cmd/.bat` 命令名解析成绝对路径；已带路径分隔符或绝对路径的保持原样；解析不到时行为不变。
2. 该解析覆盖安装器核心里所有拼 cmd 行的地方（`spawnCapture`、`runInitCli`、`runSkillsCli`）。
3. `resolveGlobalCli` 的 npm 全局档同时识别提升与嵌套两种平台包布局。
4. 两条路径各补回归测试，且不引入新依赖。

## Acceptance Criteria

- [x] `node --test npm/cli/test/global-cli.test.mjs npm/cli/test/installer-core.test.mjs` 全过（68/68）。
- [x] `task npm:test` 全过（101 pass / 1 skip）。
- [x] 真实链路 e2e：PATH 只留 node 目录、`npm_config_prefix` 指向临时目录，`ensureGlobalCli("0.11.0", ctx)` 完成真实 `npm i -g` 并从嵌套布局返回 `specrune.exe`。
- [x] 发布版安装器仍含旧核心，确认必须发补丁版后用户机器才会生效（`specrune-pi/lib/installer-core.mjs` 无 `windowsCmdTarget`）。

## Out of Scope

- 插件运行期调用二进制的 spawn 路径（只调用绝对路径或其 spec 自带路径）。
- Go 侧 autoupdate 的 windows 命令行拼装。

## Open Questions

- 无。
