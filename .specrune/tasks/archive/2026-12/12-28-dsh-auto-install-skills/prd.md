# DSH 插件激活时自动安装共享技能

## Goal

DSH 插件激活时用随包 CLI 自动执行 skills install --adapter dsh，使共享技能和斜杠命令无需手工步骤即可用；CLI 本体由发布包 dependencies.specrune 自动安装。失败不阻断插件启动。

## Confirmed Facts

- 正式发布包由 `npm/stage.mjs` 注入精确版本 `dependencies.specrune`，CLI 随插件落入 DSH profile；`locate.js` 优先按依赖树定位。
- `specrune skills install --adapter dsh --scope global --skills-dir <DSH_HOME>/skills` 幂等：内容一致跳过，用户改过的文件保留并告警。
- DSH 插件 `apply` 在宿主启动时执行一次；现有 `quarantineLegacy` 配置走同一入口。

## Requirements

- 插件激活时默认调用随包 CLI 安装共享技能：目标为 `~/.agents/skills/` 与 `<DSH_HOME>/skills/`。
- 显式传 `--skills-dir`，不依赖宿主进程是否设置 `DSH_HOME`。
- 失败（spawn 错误、非零退出、非法 JSON）只告警，不抛异常、不阻断插件注册；支持配置 `autoInstallSkills: false` 关闭。
- Windows `.cmd` 覆盖路径经 `cmd.exe` 包装，与现有 CLI 调用一致。

## Acceptance Criteria

- [x] 插件激活默认执行 `skills install --adapter dsh --scope global --json --skills-dir <DSH_HOME>/skills`，安装结果与告警进入日志。
- [x] 自动安装失败只告警，插件其余注册照常完成；`autoInstallSkills: false` 时完全不调用 CLI。
- [x] 单元/接线测试覆盖参数、`.cmd` 包装、失败降级与开关，`node --test`（plugins/dsh）通过。
- [x] README 与 `.specrune/spec/skills-commands.md` 同步自动安装与关闭方式。

## Out of Scope

- 不把 `specrune` CLI 暴露到用户全局 PATH；只保证 DSH profile 内随依赖可用。
- 不改 Go CLI 的 `skills` 子命令语义与技能清单格式。
- 不处理 npm 发布与市场条目提交。

## Open Questions

（无）
