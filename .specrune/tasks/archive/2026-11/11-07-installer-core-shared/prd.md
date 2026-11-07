# 安装器共享核心：消除五份重复编排

## Goal

把五个插件安装器的共同编排抽到 `specrune` 包内的共享核心 `npm/cli/lib/installer-core.mjs`；五个 `plugins/*/src/install.mjs` 只保留 adapter 差异（落点、模板、settings/hooks 合并、scope 能力）。入口、参数、输出、状态格式、安装布局全部不变。

## Confirmed Facts

- 五个 `install.mjs` 合计 6314 行（Claude 1482 / Codex 1457 / DSH 1327 / Pi 1125 / OpenCode 923）。
- 同名函数在五份文件里各有一份：`locateBundledBinary`、`contentHash`、`loadState`、`atomicWriteFile`、`runSkills`、`querySkillsStatus`、`requireProject`、`detectOtherScope`、`parse`/`main`。
- `npm/cli` 就是 `specrune` 父包，`files` 已包含 `lib`；五个插件包已依赖 `specrune`，`npm/stage.mjs` 会把依赖改写为 `^<tag>`。
- 平台特有点：OpenCode 无混合 settings；Pi 的 `settings.json` 挂载合并；Claude 的 `settings.json` hooks/env 合并；Codex 的 `hooks.json` 键级合并/擦除；DSH 的 Cordis profile 受管块 + pnpm 链接 + 中立目录。
- `npm/stage.test.mjs` 断言插件依赖恰好 `{specrune: "^<tag>"}`；把共享核心放进父包不改变该断言，也不需要新增包或改发布顺序。

## Requirements

- 新增 `npm/cli/lib/installer-core.mjs`：导出 `createInstaller(adapter)`，统一实现参数解析、CLI 定位、状态/哈希/原子写、scope 纠正、互斥检测、`skills install/remove/status` 调用、`install`/`uninstall`/`status` 流程、fail-open 与输出。
- Adapter 接口：`name`、`resolveTargets`、`templateFiles`、`mergeOwnedConfig`/`scrubOwnedConfig`（可选）、`detectOtherScope`（可选）、`actualScope`（可选）、`requireProject`（可选）、`legacyWarnings`（可选）。
- 五个 `install.mjs` 改为 adapter 定义 + `createInstaller(adapter).main()`；保留现有导出，避免测试与外部调用断裂。
- 不改变 CLI 参数、人读/JSON 输出、退出码、状态文件格式、安装布局。
- 插件通过 `specrune/lib/installer-core.mjs` 导入；共享核心随 `specrune` 父包发布，不新增 npm 包、不改发布顺序。
- 核心单测用 fake adapter 覆盖通用流程；五插件现有测试全过；`npm/stage.test.mjs` / `publish.test.mjs` 保持通过。

## 验收标准

- [ ] 五个 `install.mjs` 只保留 adapter 差异；通用编排只存在于 `installer-core.mjs` 一份，重复函数消失。
- [ ] 五插件 `npm test` 全过；CLI 参数、输出、退出码、状态格式与重构前一致。
- [ ] 核心单测覆盖 scope 纠正、互斥拒绝/`--force`、skills fail-open、状态所有权、链接/复制。
- [ ] stage 产物中存在 `specrune/lib/installer-core.mjs`，插件导入可解析；`npm/stage.test.mjs` 与 `npm/publish.test.mjs` 通过。
- [ ] README 说明「共享核心随 CLI 包、插件只带 adapter 差异」的分工。

## 交付物

- `npm/cli/lib/installer-core.mjs` + 核心单测。
- 五个安装器改为 adapter 薄壳 + 测试适配。
- README / 规格更新。

## Out of Scope

- 改成 Go CLI 子命令（`specrune install --adapter`）。
- 新增独立 npm 包（`specrune-installer-core`）。
- 改变宿主运行时插件、安装行为、scope 语义或状态格式。

## Open Questions

无。
