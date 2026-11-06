# 迁移、文档与端到端验证

## Goal

实现 `specrune skills migrate` 的受管技能搬移；把 README / help / 规格补齐为两种安装模式、五宿主支持矩阵、Windows 示例、`skills` 命令、`.specrune-disabled` 与 `specrune-setup`；用隔离 HOME / `DSH_HOME` 的端到端测试覆盖 global/project 安装、切换、卸载与 `doctor`。

## Confirmed Facts

- `skills install/remove/status` 已实现（子任务 1）；插件安装器已接线（子任务 2）；项目禁用已实现（子任务 3）；`specrune-setup` 已改名完成（子任务 5）。
- `skills migrate` 尚未实现；`init` 的提示已指向它。
- README 只更新了 setup 技能名，安装模式、五宿主矩阵、迁移命令仍未写。
- 旧版 Claude / Pi 的项目 `.claude/skills`、`.pi/skills` 可能残留 `specrune-spec-bootstrap` 副本；CLI 迁移只覆盖 `.agents/skills`。
- 现有 `bin/specrune.exe` 可能落后于源码，E2E 必须先重新构建。

## Requirements

- 新增 `specrune skills migrate --scope global|project [--dir] [--dry-run] [--force] [--json]`：读源 scope 清单，先写目标 scope 共享根与额外落点，更新目标清单，再删源清单内哈希匹配的文件；用户改过的保留并告警；二次执行幂等。
- `init` / `update` 检测项目与全局两处都有受管技能时只提示迁移，不自动搬。
- README / `specrune help` / `skills --help` / 五插件 README：两种模式命令、五宿主支持矩阵、`<adapter>` 是宿主适配器而非 OS、Windows 完整示例、`skills` 子命令、`.specrune-disabled`、`specrune-setup` explicit-only、迁移与模式互斥。
- 旧 `.claude/skills` / `.pi/skills` 的 `specrune-spec-bootstrap` 副本：README 给出可执行删除指引；`doctor` 对同名旧副本告警。
- 端到端测试：隔离 `HOME` / `DSH_HOME`，覆盖 global 安装（项目只有 `.specrune`）、project 安装（三者都在项目）、global↔project 切换、`uninstall` 只删目标 scope、`doctor` 报告 scope/禁用、Claude 链接失败回退复制。

## Acceptance Criteria

- [ ] `skills migrate --scope global` 只搬受管技能；用户改过的文件保留并告警；`--dry-run` 不写盘。
- [ ] 反向 migrate 与二次 migrate 幂等；`init` / `update` 检测两处受管技能时只提示。
- [ ] README / help 覆盖两种模式、五宿主矩阵、Windows 示例、`skills` / `setup` / `.specrune-disabled` / `migrate`。
- [ ] 隔离 HOME 的 E2E 跑通 global/project 安装、切换、`uninstall`、`doctor`、链接回退。
- [ ] 旧 `.claude/skills` / `.pi/skills` 副本有可执行清理指引，`doctor` 不报孤儿。

## Deliverables

- CLI `skills migrate` 与单元测试。
- README / help / 规格更新。
- 端到端测试。

## Out of Scope

- 新的安装模式、插件安装器、`specrune-setup`（前序子任务已完成）。
- 全局安装注册表。
- 自动删除用户保留的旧技能副本。

## Open Questions

无。
