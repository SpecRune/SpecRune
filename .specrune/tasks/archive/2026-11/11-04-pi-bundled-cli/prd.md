# Pi 插件自带 specrune 依赖

## Goal

复用 OpenCode 试点：`specrune-pi` 依赖 `specrune`，安装器解析平台二进制并注入扩展，用户只装插件、不手动装 CLI。

## Confirmed Facts

- `plugins/pi/package.json` 目前没有 `dependencies`；`src/extension.ts` 的 `locateSpecruneBinary` 只查 `SPECRUNE_BIN` 与 PATH。
- 安装器 `src/install.mjs` 把 `src/extension.ts` 原样写入 `.pi/extensions/specrune/index.ts`（全局或项目）。
- OpenCode 试点已交付：占位符 `__SPECRUNE_BUNDLED_BIN__`、平台映射、`createRequire` + fs 兜底、`.cmd` shim 判定；本任务复用同一模式。
- `npm/stage.mjs` 已对声明 `dependencies.specrune` 的插件包重写为 `^<tag>`；Pi 加上依赖后自动覆盖。
- 当前 tag v0.8.3；stage 注入插件版本与依赖范围。

## Requirements

1. `plugins/pi/package.json` 加 `dependencies.specrune`（源码 `^0.8.3`，stage 重写为 `^<tag>`）。
2. 安装器从自身依赖树解析 `specrune-<os>-<arch>/bin/specrune[.exe]`，注入 `extension.ts` 占位符；缺失时注入 `""` 并告警；`--dry-run` 打印路径；状态哈希基于注入后内容。
3. `extension.ts` 定位顺序：`SPECRUNE_BIN` → 注入路径 → npm 平台包向上查找 → PATH；Windows `.exe` / `.cmd` 按扩展名判定。
4. 文档/CLI：README 改为 `npm i -g specrune-pi` + `specrune-pi install`；CLI 的 Pi 指引同步；说明 `npx` 不持久化。
5. 测试：注入/缺失/dry-run、定位顺序、stage 依赖范围、现有 Pi 安装器与 settings 合并回归。

## 验收标准

- [ ] `npm i -g specrune-pi` 后，`specrune-pi install` 写出的扩展包含解析到的二进制路径；无需手动装 CLI。
- [ ] 缺失依赖时告警并回退 PATH；不产生不可用路径。
- [ ] 定位顺序为 `SPECRUNE_BIN` → 注入路径 → npm 平台包 → PATH；Windows exe/cmd 正确。
- [ ] stage 后的 `specrune-pi` 依赖范围与 tag 一致。
- [ ] README/CLI 指引同步；`task plugins:test`、`task npm:test`、Go 回归全绿。

## 交付物

- 插件依赖 + 安装器注入
- 运行时定位链
- 测试与文档

## Out of Scope

- 不迁移 DSH / Claude / Codex。
- 不实际发布 npm 包。
- 不改 Pi 扩展的注入与子代理逻辑。

## Open Questions

- 无。
