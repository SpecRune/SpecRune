# Codex 安装预检

## Goal
让已安装 SpecRune Codex 接入的用户通过 doctor 发现 Hook 接线与当前 PATH 的问题，并明确静态检查和宿主信任的区别。按用户已批准的逐项方案，本项完成后独立提交验收，再处理 dispatch 一致性。

## Confirmed Facts
- doctor 仅在扫描 tasks 后检查共享技能；tasks 不存在时提前返回（core/internal/trellis/doctor.go:29-52）。
- Codex 受管命令以去首尾空白后的精确命令判断（core/internal/trellis/codexplatform_install.go:214-219）；混合用户命令应保留。
- ConfiguredPlatforms 按清单中的当前模板键识别平台，不按目录猜测（core/internal/trellis/managedpaths.go:184-216）。
- 三个事件及 matcher 已有内嵌权威模板（core/internal/trellis/codexplatform/hooks.json:1-37）。
- 官方文档说明项目层与当前 Hook 定义需要信任，UserPromptSubmit 不使用 matcher；本预检仅报告模板漂移，不实现宿主正则解释器：https://learn.chatgpt.com/docs/hooks 。

## Requirements
遵循 req:subagents#codex-install-preflight。自动识别已配置或含自有命令的项目；检查必要 JSON 结构、三个事件、自有 handler type、matcher 漂移、重复/额外自有注册与当前 PATH。预检不运行命令，不读取全局配置，不自动修改安装物。复用现有 doctor 输出形态。

## Acceptance Criteria
- [x] 正常模板只产生静态检查/宿主信任提示，退出 0；无 Codex 安装时不新增噪声。
- [x] 缺失 hooks、非法 JSON/必要结构、缺失三个事件任一、错误 handler type、PATH 缺命令都定位 errors，退出 1。
- [x] matcher 漂移、重复和额外自有注册告警；用户邻接命令不误计。
- [x] 缺 tasks 目录仍检查 Codex；清单缺失但存在自有 Hook 仍检查；纯用户 .codex 文件跳过。
- [x] 文本/JSON 同码；--fix 不修改 hooks/清单；PATH 探测不执行二进制。
- [x] 聚焦回归、全量 Go 测试、规格检查和 lint 通过；保留真实 CLI 冒烟证据。

## Out of Scope
角色 TOML 正文、其他平台安装诊断、安装器重构、新 CLI flags、自动信任/修复、版本兼容探测、任意用户 shell wrapper 的解析、全局/inline TOML Hook 诊断、第三项 dispatch 一致性。不把静态通过描述为宿主接入已可用。

## Open Questions
无。用户“继续”确认进入已批准顺序的第二项；本项沿用独立提交、不推送、不建 PR 的边界。

## Coverage taxonomy
目标/范围 covered；领域/数据 covered（只读项目 JSON/清单与 PATH）；交互/状态 covered（现有 errors/warnings）；质量 covered（无子进程、确定顺序）；集成 covered（复用所有权和模板）；边界/失败 covered（验收矩阵）；约束/取舍 covered（matcher 仅漂移检查）；完成信号 covered（测试与 CLI 冒烟）。

## Implicit requirements sweep
持久性 not-applying（预检不写）；敏感信息 applied（不读取全局配置/提示原始内容）；权限 applied（不执行命令或变更信任）；审计 applied（任务、测试与提交）；失败展示 applied（路径+事件+原因）；兼容 applied（既有输出/退出码）；可访问性/本地化 applied（沿用中文纯文本/JSON，无额外 UI）。
