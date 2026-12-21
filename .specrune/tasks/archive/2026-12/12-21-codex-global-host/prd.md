# Codex 宿主支持用户级 Hooks 和子代理

## Goal

让同一用户的多个 SpecRune 项目共享一份 Codex Hooks 和子代理，保留单个项目独立安装的方式。

## Confirmed Facts

- Codex 从用户目录和项目目录加载 Hooks 与子代理，两处同时注册会重复触发。参见 [Hooks](https://developers.openai.com/codex/hooks/) 和 [Subagents](https://developers.openai.com/codex/subagents/)。
- 原适配器在 `plugins/codex/src/install.mjs` 的 actualScope 将 global 纠正为 project。共享安装器 `npm/cli/lib/installer-core.mjs` 已支持选择范围和按范围管理技能。
- Codex 事件处理从工作目录解析项目，缺少 .specrune 或项目禁用时跳过注入。

## Requirements

- 支持 install、status 和 uninstall 的 `-g` 与 `--scope global`，遵循 CODEX_HOME 和显式 --dir。未安装时保留默认项目安装。
- 两种范围共用三种事件、三个角色和技能安装流程。安装后提示在 Codex 审阅 Hooks。
- 阻止无意的重复安装。只管理对应范围的资产，保留用户配置。

## Acceptance Criteria

- [x] 全局安装写入用户级 Hooks、子代理和独立清单，技能使用 global，不初始化当前项目。
- [x] 全局预览无写入，重复安装无重复事件，状态、卸载与自定义目录可用。
- [x] 两种范围的安装冲突都有提示，卸载不误删用户配置或另一范围的文件。
- [x] 项目默认值、旧清单与项目安装行为兼容，帮助与文档和实测一致。

## Out of Scope

不自动授权 Hooks，不扫描或迁移其他仓库，不更改宿主面板、事件协议和项目启用条件。

## Open Questions

无。
