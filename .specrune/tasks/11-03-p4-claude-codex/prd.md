# P4 specrune-claude 与 specrune-codex 安装器

## Goal

把 Claude Code 与 Codex 的适配从 CLI 迁成独立安装器包：Claude 默认装全局目录，Codex 只装项目级（现有规范不写全局 `config.toml`）。`init --claude/--codex` 只打印安装指引。

## Confirmed Facts

- Claude 资产在 `ccplatform/`：`settings.json`（事件 hook + env）、`agents/specrune-*.md`；commands 与 skills 来自共享 `assets/`。
- Claude 发现路径：全局 `~/.claude/`（agents、commands、skills、settings.json）；项目 `.claude/`。`settings.json` 是混合所有权文件，只做键级合并与擦除。
- Codex 资产在 `codexplatform/`：`hooks.json`、`agents/*.toml`；只装项目 `.codex/`，不写 `~/.codex/config.toml`（既有规范）。
- 两者都没有 npm 插件包管理器，安装形态是 `npx specrune-claude install` / `npx specrune-codex install`。
- P1–P3 已建立 `plugins/` 布局、安装器模式与 `doctor --fix` 迁移检测。
- P0 已冻结 `protocol: 1`。

## 拆分判定

父任务 + 两个可并行的子任务：

| 子任务 | 内容 | 依赖 |
|---|---|---|
| P4a `11-04-p4a-claude` | Claude 包：agents/commands/skills/settings、全局安装器、CLI 弃用、迁移 | P0 |
| P4b `11-04-p4b-codex` | Codex 包：hooks/agents、项目级安装器、CLI 弃用、迁移 | P0 |

## Requirements

1. `plugins/claude` 与 `plugins/codex` 成为各自宿主的唯一源码；Go embed 在迁移期仅作同步与 legacy 基准。
2. 安装器各自负责文件落盘、混合所有权配置的键级合并/擦除、原子写与状态文件。
3. Claude 默认全局、可回退项目级；Codex 只支持项目级，且不写全局 `config.toml`。
4. `init --claude` / `init --codex` 只打印指引并退出 2；交互勾选框不再列这两个宿主。
5. `doctor --json` 报告项目级旧文件/配置；`--fix` 只删哈希一致的文件、只擦本工具条目。
6. 每个子任务自带 Node e2e 与 Go 同步/迁移测试；`go test ./...` 与 `task plugins:test` 绿。

## 验收标准

- [ ] `specrune-claude` 与 `specrune-codex` 可独立安装，项目只留 `.specrune/` 与 `.agents/`（Codex 例外：`.codex/` 项目级）。
- [ ] Claude 全局安装写 `~/.claude/`；Codex 项目安装写 `.codex/`，不碰 `~/.codex/config.toml`。
- [ ] settings/hooks 合并只动本工具条目，用户配置保留；卸载可擦干净。
- [ ] `init --claude/--codex` 只打印指引；`doctor --fix` 能清理旧项目文件。
- [ ] 同步测试与 Node e2e 全绿。

## 交付物

- `plugins/claude` 与 `plugins/codex` 安装器包
- CLI 弃用与 legacy 迁移
- 测试与规范更新

## Out of Scope

- 不删除平台注册表（P5）。
- 不改 Claude/Codex 的 hook 协议与代理行为。
- 不做插件市场或自动更新。

## Open Questions

- 无。继承父任务 Q1–Q6。
