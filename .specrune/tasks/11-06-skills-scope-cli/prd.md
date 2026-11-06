# CLI skills 子命令与 scope 落点

## Goal

实现 `specrune skills install/remove/status`，按 `--adapter` / `--scope` 把 11 个 `specrune-*` 技能落到全局共享 `~/.agents/skills` 或项目 `.agents/skills`；Claude / DSH 额外落点用链接优先、复制回退；受管清单记录所有权；`init` 不再安装 skills；`update` / `doctor` / `uninstall` 识别实际 scope。

## Confirmed Facts

- 现有 `InstallSharedSkills` 只写项目 `.agents/skills`，`UpdateTemplateSet` 无条件把技能纳入模板集合。
- 五个适配器：`opencode` / `pi` / `claude` / `codex` / `dsh`。
- 全局共享 `~/.agents/skills` 覆盖 OpenCode / Codex / Pi；Claude 读 `~/.claude/skills`；DSH 读自己的全局技能目录。
- 项目 `.agents/skills` 覆盖 OpenCode / Codex / Pi；Claude 读项目 `.claude/skills`。
- 技能资产在 `core/internal/specrune/assets/skills`；安装副本在仓库根 `.agents/skills` 与 `plugins/claude/skills`。
- 受管清单：项目 `.specrune/.state/skills.json`；全局 `~/.agents/skills/.specrune-managed.json`。

## Requirements

- 新增 `specrune skills install` / `remove` / `status` 子命令，支持 `--adapter` / `--scope global|project` / `--dir` / `--dry-run` / `--force` / `--json`。
- scope 解析与落点矩阵：global 共享根 `~/.agents/skills`；project 共享根 `<dir>/.agents/skills`；Claude / DSH 额外落点链接优先、复制回退。
- 受管清单 + 原子写；只删除清单内且哈希匹配的文件，用户改过的保留并告警。
- `init` 不再调用 `InstallSharedSkills`；`update` 只在项目清单存在且 scope=project 时更新技能；`doctor` 检查两 scope；`uninstall` / `ablate` 只处理项目受管路径。
- `--json` 稳定字段：`adapter` `scope` `sharedRoot` `extraRoots[]` `created[]` `updated[]` `skipped[]` `removed[]` `warnings[]`。

## Acceptance Criteria

- [ ] `skills install --adapter opencode --scope global` 在隔离 HOME 下写 `~/.agents/skills` 的 11 个技能，项目内无 `.agents/skills`。
- [ ] `skills install --adapter opencode --scope project --dir <项目>` 写项目 `.agents/skills`，不写全局。
- [ ] Claude 额外落点优先链接，失败回退复制；`status --json` 报告 `mode=symlink|copy`。
- [ ] 清单只删哈希匹配文件；用户改过的文件保留并告警。
- [ ] `init` 不再创建 `.agents/skills`；`update` 在无项目清单时跳过技能；`uninstall` 不碰全局清单。

## Deliverables

- CLI `skills` 子命令与 scope / 落点 / 清单实现。
- `init` / `update` / `doctor` / `uninstall` 的 scope 感知改造。
- 单元测试。

## Out of Scope

- `skills migrate`（迁移子任务）。
- 插件安装器接线（子任务 2）。
- 项目级禁用（子任务 3）。

## Open Questions

无。
