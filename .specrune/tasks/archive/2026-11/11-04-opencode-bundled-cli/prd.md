# OpenCode 插件自带 specrune 依赖

## Goal

让用户只安装 `specrune-opencode` 就能用：插件包依赖 `specrune`，安装器解析平台二进制并注入插件，运行时不再依赖手动安装的 CLI。

## Confirmed Facts

- `plugins/opencode/package.json` 目前没有 `dependencies`；`src/plugin.ts` 的 `locateSpecruneBinary` 只查 `SPECRUNE_BIN` 与 PATH。
- `specrune` 父包通过 optionalDependencies 拉 6 个平台包；平台包二进制在 `bin/specrune[.exe]`。
- 安装器 `src/install.mjs` 把 `src/plugin.ts` 原样写入 `.opencode/plugins/specrune.ts`（全局或项目）。
- `npx specrune-opencode install` 的临时目录会被清理，运行期不可依赖；应改为 `npm i -g specrune-opencode` + `specrune-opencode install`。
- 当前 tag v0.8.3；stage 注入插件版本，但不注入依赖范围。
- DSH 的 `locate.js` 已有 npm 平台包定位档，可复用 os/arch 映射表。

## Requirements

1. `plugins/opencode/package.json` 加 `dependencies.specrune`（源码用当前兼容范围，stage 重写为 `^<tag>`）。
2. 安装器从自身依赖树解析 `specrune-<os>-<arch>/bin/specrune[.exe]`，把绝对路径注入 `plugin.ts` 的占位符；缺失依赖时告警并保持未注入（回退 PATH）。
3. `plugin.ts` 定位顺序：`SPECRUNE_BIN` → 注入路径 → npm 平台包向上查找 → PATH；Windows `.exe` / `.cmd` 兼容。
4. 文档/帮助改为 `npm i -g specrune-opencode` + `specrune-opencode install`；说明 `npx` 一次性安装不会持久化 CLI。CLI 的 OpenCode 指引同步。
5. 测试：定位顺序、安装器注入、缺失依赖回退、stage 依赖范围重写；`task plugins:test`、`task npm:test`、Go 回归。

## 验收标准

- [ ] `npm i -g specrune-opencode` 后，`specrune-opencode install` 写出的插件包含解析到的二进制路径；无需手动 `npm i -g specrune`。
- [ ] 缺失依赖时安装器告警、插件回退 PATH；不产生不可用路径。
- [ ] 插件定位顺序为 `SPECRUNE_BIN` → 注入路径 → npm 平台包 → PATH；Windows exe/cmd 正确。
- [ ] stage 后的 `specrune-opencode` 依赖范围与 tag 版本一致；`task npm:test` 覆盖。
- [ ] README/CLI 指引改为全局安装；`task plugins:test` 与 Go 回归全绿。

## 交付物

- 插件依赖 + 安装器注入
- 运行时定位链
- 测试与文档

## Out of Scope

- 不迁移 Pi / DSH / Claude / Codex（试点通过后再推广）。
- 不实际发布 npm 包。
- 不改 OpenCode 插件的注入逻辑。

## Open Questions

- 无。
