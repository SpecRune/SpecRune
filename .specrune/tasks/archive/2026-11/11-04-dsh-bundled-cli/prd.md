# DSH 插件自带 specrune 依赖

## Goal

`specrune-dsh-host` 依赖 `specrune`；安装器把平台二进制落到中立目录，`locate.js` 与面板优先命中它。用户只装插件、不手动装 CLI。

## Confirmed Facts

- `plugins/dsh/locate.js` 现有五档：`SPECRUNE_BIN_APP` → `SPECRUNE_BIN` → npm 平台包 → `$DSH_HOME/specrune/bin` → PATH。
- 面板 `panel/lib/index.js` 的 `specruneExe` 有同款档位（含 `DSH_HOME` 与 npm 平台包）。
- `plugins/dsh/package.json` 目前没有 `dependencies`；安装器只写中立目录的 JS/locale/agents/panel，没有二进制。
- `plugin.js` 从 `<neutral>` 运行（或经 profile symlink），npm 平台包档在真实宿主里不一定能看到 profile 的 `node_modules`；把二进制复制到 `<neutral>/bin` 是最稳的自包含方案。
- `npm/stage.mjs` 已对声明 `dependencies.specrune` 的插件包重写为 `^<tag>`。
- 当前 tag v0.8.3；OpenCode/Pi 试点已通过。

## Requirements

1. `plugins/dsh/package.json` 加 `dependencies.specrune`（源码 `^0.8.3`，stage 重写 `^<tag>`）。
2. 安装器解析平台二进制（`SPECRUNE_BIN` → `createRequire` 锚定 specrune → 嵌套布局 → fs 兜底），复制到 `<neutral>/bin/specrune[.exe]` 并设可执行位；缺失时告警并跳过；`--dry-run` 打印路径。
3. `locate.js` 新增「同目录 `bin/specrune[.exe]`」档，排在 `SPECRUNE_BIN` 之后、npm 平台包之前；面板 `specruneExe` 增加 `../../bin/specrune[.exe]` 档。
4. 文档/CLI：README 改为 `npm i -g specrune-dsh-host` + `specrune-dsh install`；CLI 的 DSH 指引同步；说明 `npx` 不持久化。
5. 测试：安装器二进制复制/缺失/dry-run/状态哈希；locate 与面板的定位档源码断言；stage 依赖范围；现有 DSH 安装/卸载测试不回归。

## 验收标准

- `npm i -g specrune-dsh-host` 后，`specrune-dsh install` 把二进制落到 `<neutral>/bin`；无需手动装 CLI。
- [ ] 缺失依赖时告警、不写 bin；locate 回退到 npm 平台包/PATH。
- [ ] `locate.js` 与面板优先命中中立目录的 bin；Windows exe/cmd 正确。
- [ ] stage 后的 `specrune-dsh-host` 依赖范围与 tag 一致。
- [ ] README/CLI 指引同步；Node e2e、`task npm:test`、Go 回归全绿。

## 交付物

- 插件依赖 + 二进制落盘
- locate/panel 定位档
- 测试与文档

## Out of Scope

- 不迁移 Claude / Codex。
- 不实际发布 npm 包。
- 不改 DSH 插件/面板的产品行为。

## Open Questions

- 无。
