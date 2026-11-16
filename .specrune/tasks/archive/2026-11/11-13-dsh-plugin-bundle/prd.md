# 规范 DSH 插件：specrune-dsh-host 改成组合包

## Goal

让 `specrune-dsh-host` 按 DSH 的组合包规范交付：由 `dsh.bundle.patch` 声明自己的 5 条插件行，安装器把包登记进 profile 的 `dsh.profile.bundles`，而不是往 profile 的 `cordis.patch.yml` 写一段 `insert` 块。这样 DSH 插件面板会把 5 条显示成该包的「包含的组件 共 5 个」，而不是散落在全局插件列表里的 5 个孤立条目；同时产出可本地安装的完整插件包（tarball）。

## Confirmed Facts

- DSH 规范（`@deepseek-ai/dsh-plugin-manager` README）：`listBundles` 的 rows = 组合包 `dsh.bundle.patch` 声明的行 + 其存活条目；组合包由 profile 的 `dsh.profile.bundles` 选择，层顺序在 profile 自己的 patch 之前。
- 现状：`plugins/dsh/package.json` 没有 `dsh.bundle`；`plugins/dsh/src/install.mjs` 把 5 条 `insert`（`specrune` / `specrune-subagent-implement` / `-check` / `-research` / `specrune-panel`）写进 `<profile>/cordis.patch.yml` 的 `# --- specrune managed ---` 受管块。
- 后果（2026-11-13 实测）：面板把这 5 条当全局插件散条，`SpecRune 宿主桥` 没有「包含的组件」区；本机手工改成组合包后，面板显示「共 5 个 · 5 运行中」，5 条全部运行。
- 受管块与组合包层**不能并存**：同一 id 会被插两次（`insert` 是追加，不覆盖），所以迁移必须先摘块再登记。
- 相关规范：`.specrune/spec/dsh-host.md`（插件自带技能的发现链接与受管块的历史）、`subagents.md#dsh-host-integration`。
- 现有测试锁着受管块的写入/清理行为：`plugins/dsh/test/install.test.mjs`（BLOCK_START/BLOCK_END、半块报错、用户条目保留）。

## Requirements

- R1：`plugins/dsh/package.json` 声明 `dsh.bundle.patch`，patch 文件与包同目录。
- R2：patch 文件恰好声明现状的 5 条 `insert`，id 与 config 与旧受管块逐字一致（含 3 个 subagent 的 provider/toolName/maxDepth）。
- R3：`specrune-dsh install` 把包名登记进 `<profile>/package.json` 的 `dsh.profile.bundles`（幂等、追加到末尾），并保证 profile `cordis.patch.yml` 里没有受管块。
- R4：旧装配迁移——已存在受管块的 profile，重装时摘块 + 登记 bundle，结果无重复 id、无残留注释块。
- R5：`specrune-dsh uninstall` 同时取消 bundle 登记、清掉遗留受管块、移除 node_modules 链接。
- R6：`status` 能报告组合包形态（bundle 已登记 / 受管块残留），供 `--json` 消费。
- R7：产出可本地安装的完整包：`npm pack` 出 tarball，装进 `desktop` profile 后 5 条组件运行、面板显示「共 5 个」。

## 验收标准

- [ ] `plugins/dsh/package.json` 有 `dsh.bundle.patch` 指向同目录 patch 文件，该文件恰好 5 条 `insert`，id 为 `specrune`、`specrune-subagent-implement`、`specrune-subagent-check`、`specrune-subagent-research`、`specrune-panel`。
- [ ] 全新安装：`specrune-dsh install --profile <p>` 后 profile `package.json` 的 `dsh.profile.bundles` 含 `specrune-dsh-host`，且 profile `cordis.patch.yml` 不含 `# --- specrune managed`；连跑两次结果不变（幂等）。
- [ ] 旧装配迁移：预先写入受管块的 profile 重装后，块被摘除、bundle 被登记，profile patch 里 `specrune` 相关 id 不再出现。
- [ ] `specrune-dsh uninstall --profile <p>` 后 `dsh.profile.bundles` 不含该包、受管块不存在、`node_modules/specrune-dsh-host` 链接移除；`node --test plugins/dsh/test/` 全绿。
- [ ] 本地安装产物：`npm pack` 生成的 tarball 安装进 `desktop` profile 后，DSH 插件面板把该包显示为「包含的组件 共 5 个 · 5 运行中」（安装命令输出 + 面板截图/loader 入口为证）。

## 交付物

- `plugins/dsh/cordis.patch.yml` 与 `plugins/dsh/package.json` 的 `dsh.bundle` 声明
- `plugins/dsh/src/install.mjs` 的 bundle 登记/迁移/卸载逻辑，以及 `plugins/dsh/test/install.test.mjs` 的配套用例
- 可安装产物：`npm pack` 的 tarball + 装进 `desktop` profile 的执行记录

## Out of Scope

- 不改 DSH 本体（面板、plugin-manager、listBundles 逻辑）。
- 不改 `specrune-dsh` 的中立目录布局、技能链接、二进制分发。
- 不做 npm 发布（只产出本地可安装的 tarball）。
- 不迁移 `desktop1`/`desktop2`/`web` 这几个历史 profile（只保证 `desktop`）。

## Open Questions

- 无（DSH 侧行为已用本机实测确认：组合包行会显示为「包含的组件」，5 条运行正常）。
