# P4a specrune-claude 全局安装器

## Goal

把 Claude Code 的 agents、commands、skills 与 settings hooks 迁成独立安装器包 `specrune-claude`，默认装全局目录；`init --claude` 退化为弃用提示，旧项目文件由 `doctor --fix` 清理。

## Confirmed Facts

- Claude 全局：`~/.claude/`（agents、commands、skills、settings.json）；项目：`.claude/`。两处会同时加载，重复安装会重复挂 hook。
- 资产：`core/internal/specrune/ccplatform/agents/*.md`、`ccplatform/settings.json`；commands 来自 `core/internal/specrune/assets/commands/*.md`（安装时加 `specrune-` 前缀并套 `ccplatform.CommandFile` 的 frontmatter）；skills 来自 `assets/skills/**`，Claude 只扫 `.claude/skills/`。
- `settings.json` 是混合所有权文件：事件 hook（spawn `specrune hook-claude`）与 env 键；安装走键级合并，卸载只擦本工具条目（`mergeClaudeSettings` / `ScrubClaudeSettings`）。
- P1–P3 已建立安装器模式与 `doctor --json` 的 `legacyPlugins`；P0 已冻结 `protocol: 1`。
- `init --opencode/--pi/--dsh` 的弃用模式可复用：只打印指引、退出 2、零写盘。

## Requirements

1. 新建 `plugins/claude/`：`package.json`（`specrune-claude`）、`agents/`、`commands/`、`skills/`、`settings.json`、`bin/specrune-claude.mjs`。
2. 安装器：`install/uninstall/status`，`--scope global|project`、`--dir`、`--dry-run`、`--force`。全局写 `~/.claude/`，项目写 `.claude/`；原子写；状态文件记录 `{protocol, version, files}`。
3. settings 合并：只增删本工具的 hook 与 env 条目，用户键保留；非法 JSON 不动并告警；uninstall 只擦本工具条目。
4. CLI 收敛：`init --claude` / `--platform claude` 只打印 `npx specrune-claude install` 指引并退出 2；交互勾选框不再列 Claude。
5. 迁移与同步：`doctor --json` 报告项目级旧 Claude 文件与 settings 挂载；`--fix` 只删哈希一致的文件、只擦本工具条目；包内资产与 Go embed 逐字节一致（迁移期）。
6. 测试：Node e2e 覆盖全局/项目安装、settings 合并与擦除、非法 JSON、dry-run、旧文件迁移；Go 同步与 init/help 回归全绿。

## 验收标准

- [ ] `plugins/claude` 包可独立安装；`install --scope global` 写 `~/.claude/`，`--scope project` 写 `.claude/`，`uninstall` 清干净。
- [ ] settings 合并只动本工具条目，用户 hooks/env 保留；非法 JSON 不被覆盖。
- [ ] `doctor --json` 报告旧 Claude 文件/挂载；`--fix` 只删哈希一致的，改过的保留并告警。
- [ ] `init --claude` 只打印指引并退出 2；交互不再列 Claude。
- [ ] Node e2e 与 `task plugins:test`、Go 同步/回归全绿。

## 交付物

- `plugins/claude` 包
- CLI 弃用与 legacy 迁移
- Node e2e 与 Go 同步测试

## Out of Scope

- 不迁移 Codex（P4b）。
- 不删除 Go embed 或平台注册表（P5）。
- 不改 Claude 的 hook 协议与代理行为。

## Open Questions

- 无。继承父任务。
