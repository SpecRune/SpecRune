# 插件安装器接线与 scope 纠正

## Goal

五个宿主安装器在 `install` / `uninstall` / `status` 时调用自带 CLI 的 `skills` 子命令，让一次安装同时落插件与 skills；按宿主能力自动纠正 scope（Codex global→project、DSH project→global）并输出实际 scope；状态文件记录 skills 落点与 `cli: global`；global/project 互斥检测覆盖插件入口、settings/hooks、agents/commands；project 模式不复制 CLI 二进制。

## Confirmed Facts

- 子任务 1 已实现 `specrune skills install/remove/status` 与全局/项目落点。
- 安装器位置：`plugins/opencode/src/install.mjs`、`plugins/pi/src/install.mjs`、`plugins/claude/src/install.mjs`、`plugins/codex/src/install.mjs`、`plugins/dsh/src/install.mjs`。
- 现有 scope：OpenCode / Pi / Claude 支持 `global|project`；Codex 只 project；DSH 机器级。
- 状态文件：global 在宿主根；project 在 `.specrune/.state/plugins/<adapter>.json`。
- 现有 `warnDuplicateLoad` / `warnDuplicateProjectPlugin` 只查插件文件与部分 settings；需要扩展到 agents/commands。
- Claude / Codex 当前会把平台二进制复制到宿主目录；project 模式按「CLI 全局唯一」改为引用全局 CLI。

## Requirements

- 五个安装器的 `install` 调 `specrune skills install --adapter <adapter> --scope <actual> [--dir]`；`uninstall` 调 `skills remove`；`status` 合并 skills 状态。
- scope 纠正：Codex 传 global 自动按 project；DSH 传 project 自动按 global；输出 `! 已按 <actual> 安装`。
- project scope 前置检查目标目录存在 `.specrune/`；缺失 fail-closed 并提示 `specrune init`。
- 互斥检测覆盖插件入口、settings/hooks、agents、commands；默认拒绝，`--force` 才继续并打印重复加载警告。
- Claude / Codex 的 project 安装器不再复制 CLI 二进制；hook 指向全局 CLI（npm 解析路径或 PATH）；状态记录 `cli: global`。
- skills 安装失败时插件安装仍成功，stderr 告警并给出重跑命令。

## Acceptance Criteria

- [ ] OpenCode / Pi / Claude `install` 默认 global：插件在宿主根、skills 在 `~/.agents/skills`；`--scope project`：项目插件 + 项目 `.agents/skills`。
- [ ] Codex `install --scope global` 自动按 project 并打印纠正；DSH `install --scope project` 自动按 global。
- [ ] project 模式缺少 `.specrune/` 时拒绝；已有 global 安装时 project 默认拒绝，`--force` 才继续并警告。
- [ ] Claude / Codex 的 project 安装不再复制 CLI 二进制；hook 指向全局 CLI；`status` 显示 `cli: global`。
- [ ] skills 安装失败时插件安装仍成功，并给出重跑命令。

## Deliverables

- 五个安装器的 install/uninstall/status 接线与 scope 纠正。
- 互斥检测（settings/hooks/agents/commands）与 CLI 全局唯一。
- `node --test` 覆盖。

## Out of Scope

- CLI skills 实现（子任务 1 已完成）。
- `skills migrate`、`specrune-setup`、项目级禁用。
- 全局安装注册表。

## Open Questions

无。
