# 安装器一条命令：默认 project 并自动 init

## Goal

让 `specrune-<host> install` 成为用户唯一需要记住的安装命令：默认按 project 安装，缺 `.specrune/` 时自动初始化；已有安装自动沿用原 scope；`-g` 作为 global 的短参数。用户不需要先理解 global/project，也不需要手动跑 `specrune init`。

## Confirmed Facts

- v0.9.0 后 `specrune init` 只建 `.specrune/`，宿主插件由 `specrune-<host> install` 安装；技能由安装器调用 `specrune skills install`。
- `npm/cli/lib/installer-core.mjs` 的 `defaultRequireProject` 在 project scope 缺 `.specrune/` 时直接失败，提示用户先运行 `specrune init`。
- `parseArgs` 当前只支持 `--scope global|project`，没有 `-g`；opencode / pi / claude 没有显式 `defaultScope`，因此回落到 `global`；codex 已是 `project`，dsh 是 `global`。
- project scope 的落点当前是 `opts.dir || process.cwd()`，不向上寻找项目根，也不识别 git worktree 根。
- `runSkills` 失败时只写 warning，`install` 仍返回 0，可能留下“插件装好、技能没装”的半装状态。
- `status` / `uninstall` 没有 scope 自动识别，使用当前默认值。
- DSH 面板的项目向导先调 `init` 再装宿主；面板宿主管理区对未初始化项目有自己的前置检查。该面不在本任务范围。

## Requirements

1. **默认 project**：支持 project scope 的适配器（opencode / pi / claude / codex）在 `install` 不带 scope 时默认 project；dsh 保持 global。
2. **`-g` 别名**：`install` / `uninstall` / `status` 都接受 `-g`，等价 `--scope global`；`-g` 与 `--scope` 同时出现按用法错误退出 2。`--scope` 继续保留。
3. **项目根识别**：project scope 未显式给 `--dir` 时，按“最近的 `.specrune/` 祖先 → git worktree 根 → 当前目录”解析项目根；`--dir` 仍然优先。
4. **自动 init**：project scope 下 `.specrune/workflow.md` 缺失时，在写宿主文件前调用插件自带二进制执行 `specrune init --dir <项目根>`；安装器新增 `--developer` 透传。init 失败则整个 install 失败且不写宿主文件；`--dry-run` 只打印计划，不 init、不写盘、不提问。
5. **模式自动识别**：不带 scope 的 `install` 若已有 project 安装则升级 project；否则若已有 global 安装则沿用 global，并在当前项目补 core；两者都没有才按 project 新建。`status` / `uninstall` 不带 scope 时优先 project、其次 global；两处都装则报冲突并给出两条清理命令，不自动删除任何一边。
6. **技能失败不再静默成功**：`install` 的技能安装失败时仍写状态以保证可重跑，但退出码非 0，并输出“安装未完成 + 重跑命令”。
7. **帮助与文档**：五个安装器的 usage、根 README、插件 README、`specrune init` 帮助、相关 spec 同步新默认值与 `-g`。
8. **兼容保护不变**：用户改过的文件仍需 `--force`；global ↔ project 切换仍需显式 `uninstall` 后重装；npx 拒绝、旧 `specrune` 缺 installer-core 的提示、`.specrune-disabled` 告警保持。

## 验收标准

- [x] 全新项目根执行 `specrune-opencode install`（无参数）退出 0，生成 `.specrune/`，装上 project 插件、agents、commands 与项目技能；输出明确说明本次 scope 与自动 init 结果。
- [x] `specrune-opencode install -g` 只装全局插件与全局技能，不创建 `.specrune/`；`-g` 与 `--scope` 同时出现退出 2，`--scope global|project` 仍可用。
- [x] 已初始化项目重跑 install 幂等；在项目子目录执行时落到项目根；自动 init 失败时退出非 0、不写宿主文件，错误提示包含 `--developer`。
- [x] 已有 global 安装时，裸跑 install 在新项目只补 `.specrune/`、不重复装 project 宿主文件；`status` / `uninstall` 能自动识别已装模式；两处都装时报冲突并给出清理命令。
- [x] 技能安装失败时 install 退出非 0 且输出重跑命令；`task test`、npm/插件测试、`task lint` 通过。

## 交付物

- 共享安装核心与五个适配器的默认值、`-g`、自动 init、模式识别、技能失败语义。
- 覆盖上述行为的 installer-core 单测、适配器测试与安装模式 E2E。
- 根 README、五个插件 README、`init` 帮助与相关 spec 的同步更新。

## Out of Scope

- DSH 面板的宿主管理区与项目向导改动；由面板维护者另行讨论。
- global ↔ project 自动迁移；破坏性切换仍要求显式 `uninstall`。
- 覆盖用户改过的宿主文件；继续要求 `--force`。
- `specrune skills` 子命令的 `--scope` 默认值调整。
- npm 包结构重做、自动全局安装 `specrune` CLI、发布与版本号变更。

## Coverage

| 类别 | 处理 |
|---|---|
| Goal & scope | 一条 `install` 完成项目可用；破坏性切换与用户文件覆盖显式保留 |
| Domain & data | `.specrune/` 核心、宿主状态文件、技能清单；install 只补缺失，不重写已有 |
| Interaction & states | 全新 / 升级 / 已有 global / 双装 / 失败重跑 / dry-run / 非交互 |
| Non-functional | 无网络新增；init 子进程失败可恢复；输出一行总结 + 可执行告警 |
| Integration & dependencies | 插件自带二进制、`specrune skills`、五个适配器、Node / Windows 路径 |
| Edge cases | 子目录、git worktree、无 git、 `.specrune` 不完整、缺开发者名、技能失败、双装 |
| Constraints & trade-offs | 默认值变更是有意的破坏性变更；已有 global 用自动识别兜底 |
| Completion signals | 退码、幂等、测试与 lint、用户可见总结 |

## Implicit requirements sweep

| 条目 | 判定 |
|---|---|
| 崩溃不丢数据 / 不重复 | 应用：init 先于宿主写入；技能失败保留状态可重跑；原子写沿用 |
| 敏感 / 个人信息 | 应用：开发者名只写本地 `.developer`；`--developer` 可显式覆盖 |
| 权限与允许操作 | 应用：仍按用户身份写项目/全局目录；权限失败明确报错，不静默换 scope |
| 审计 | 不适用：安装器状态文件已记录文件清单，无新增审计要求 |
| 失败时用户看到什么 | 应用：区分用法错误（2）与运行失败（1），失败给重跑命令 |
| 依赖当前行为的人 | 应用：已有 global/project 安装自动沿用；显式 scope 仍可覆盖 |
| 无障碍 / 本地化 / 合规 | 不适用：CLI 文本沿用现有中文风格，无新增合规面 |

## Open Questions

无。
