# P4b specrune-codex 项目级安装器

## Goal

把 Codex 的 hooks 与 agents 迁成独立安装器包 `specrune-codex`，只装项目级；`init --codex` 退化为弃用提示，旧项目文件由 `doctor --fix` 清理。

## Confirmed Facts

- Codex 资产：`codexplatform/hooks.json`（事件 hook）与 `codexplatform/agents/*.toml`。
- 落位只有项目级：`.codex/hooks.json`、`.codex/agents/*.toml`；现有规范明确**不写全局** `~/.codex/config.toml`，也不推断已信任状态。
- `hooks.json` 是混合所有权文件：安装只替换本工具的 hook 组，用户组保留；卸载只摘本工具组（`mergeCodexHooks` / `CodexHooksUpdateTemplate` / `ScrubCodexHooks`）。
- P1–P4a 已建立安装器模式、`doctor --json` 的 `legacyPlugins` 与 CLI 弃用模式；P0 已冻结 `protocol: 1`。

## Requirements

1. 新建 `plugins/codex/`：`package.json`（`specrune-codex`）、`agents/specrune-{implement,check,research}.toml`、`hooks.json`、`bin/specrune-codex.mjs`。
2. 安装器：只支持 `--scope project`（默认即项目级）、`--dir`、`--dry-run`、`--force`；写 `.codex/agents/*.toml` 并合并 `.codex/hooks.json`；原子写；状态文件 `.specrune/.state/plugins/codex.json`。
3. hooks 合并：只替换本工具的 hook 组，用户组保留；非法 JSON 不动并告警；uninstall 只摘本工具组，空组/空事件删键。
4. CLI 收敛：`init --codex` / `--platform codex` 只打印 `npx specrune-codex install` 指引并退出 2；交互勾选框不再列 Codex。
5. 迁移与同步：`doctor --json` 报告项目级旧 Codex 文件与 hooks；`--fix` 只删哈希一致的 agents、只摘本工具 hook 组；包内资产与 Go embed 逐字节一致。
6. 测试：Node e2e 覆盖项目安装、hooks 合并/擦除、用户组保留、非法 JSON、dry-run、旧文件迁移；Go 同步与 init/help 回归全绿。

## 验收标准

- [ ] `plugins/codex` 包可独立安装；只写 `.codex/`，不碰 `~/.codex/config.toml`。
- [ ] hooks 合并只动本工具组，用户组保留；非法 JSON 不被覆盖；uninstall 擦干净。
- [ ] `doctor --json` 报告旧 Codex 文件/组；`--fix` 只删/擦本工具的，改过的保留并告警。
- [ ] `init --codex` 只打印指引并退出 2；交互不再列 Codex。
- [ ] Node e2e 与 `task plugins:test`、Go 同步/回归全绿。

## 交付物

- `plugins/codex` 包
- CLI 弃用与 legacy 迁移
- Node e2e 与 Go 同步测试

## Out of Scope

- 不迁移 Claude（P4a）。
- 不删除 Go embed 或平台注册表（P5）。
- 不写全局 Codex 配置，不推断 hooks 信任状态。

## Open Questions

- 无。继承父任务。
