# P1 specrune-opencode 全局插件与安装器

## Goal

把 OpenCode 插件从 CLI 的 Go embed 资产迁成独立 npm 包 `specrune-opencode`，默认装进宿主全局目录。项目只留 `.specrune/` 与 `.agents/`；`specrune init --opencode` 退化为弃用提示。

## Confirmed Facts

- OpenCode 全局目录：`~/.config/opencode/plugins/`、`agents/`、`commands/`；项目目录：`.opencode/plugins/`、`agents/`、`commands/`。全局与项目同名插件会重复加载。
- 现有安装：`InstallOpencodePlatform` 写 `.opencode/plugins/specrune.ts` + `.opencode/agents/specrune-*.md` + `.opencode/commands/specrune/*.md`；`ocPlatform.Templates()` 供 update/uninstall。
- 插件运行时依赖 `hook-serve` 帧协议；P0 已冻结 `protocol: 1` 与命令面（`.specrune/spec/backend/agent-plugin-contract.md`）。
- `InitProject` 当前拒绝空平台列表（`scaffold.go` 的「平台列表为空」分支）。
- npm 包名沿用现有约定，不加 scope。
- 迁移期 Go embed 仍是旧模板的哈希基准；P5 才删除 registry 与 embed。

## Requirements

1. 新建 `plugins/opencode/`：`package.json`（`specrune-opencode`）、`src/plugin.ts`、`agents/`、`commands/`、`bin/specrune-opencode.mjs`。
2. 安装器：`install` / `uninstall` / `status`，支持 `--scope global|project`、`--dir`、`--dry-run`、`--force`。全局写 `~/.config/opencode/`，项目写 `.opencode/`；原子写；状态文件记录 `{protocol, version, files}`。
3. 迁移与重复检测：`specrune doctor --json` 报告项目级旧插件；`specrune doctor --fix` 按旧模板哈希删除一致文件；改过的保留并告警；`--force` 才覆盖。
4. CLI 收敛：`init --opencode` 只打印安装指引并退出 2；`InitProject` 允许显式空平台列表，只建核心。
5. 资产同步：迁移期 `plugins/opencode/src/plugin.ts`、agents、commands 与 Go embed 源逐字节一致，由测试守；P5 删除 embed。

## 验收标准

- [ ] `plugins/opencode` 包可独立安装；`install --scope global` 写 `~/.config/opencode/`，`--scope project` 写 `.opencode/`；`uninstall` 清干净。
- [ ] 全局/项目安装都有状态文件与 `--dry-run`；写盘原子化，崩溃不留半截文件。
- [ ] `doctor --json` 报告项目级旧插件；`doctor --fix` 删除哈希一致的文件，改过的保留并告警。
- [ ] `init --opencode` 只打印指引并退出 2；`init` 显式空平台列表只建核心，不再强制选平台。
- [ ] Node e2e 覆盖全新安装、旧文件迁移、改过文件保留；Go 回归（init / flag / help / 同步）全绿。

## 交付物

- `plugins/opencode` 包（插件 + 安装器）
- CLI 弃用与空平台 init
- Node e2e 与 Go 回归测试

## Out of Scope

- 不迁移 pi / dsh / claude / codex（P2–P4）。
- 不删除平台注册表与 Go embed（P5）。
- 不改 OpenCode 插件的运行逻辑，只搬位置与安装方式。

## Open Questions

- 无。继承父任务 Q1–Q6 的裁决。
