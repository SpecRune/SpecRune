# 项目级禁用：自动检测与 .specrune-disabled 标记

## Goal

没有 `.specrune/` 的项目自动完全不激活（不注册 hook、不 spawn 注入桥、不写 stderr）；已初始化项目在根目录放 `.specrune-disabled` 空文件即禁用全部自动注入与宿主插件，删除即恢复；五宿主与 Claude/Codex hook 统一语义；`doctor` 报告禁用状态；显式 CLI 命令不受影响。

## Confirmed Facts

- 当前非项目行为是「半静默」：OpenCode 插件仍加载并每轮 spawn 注入桥（桥返回非项目后注入消失）；Pi 入口检查 `isSpecruneProject` 后不注入但扩展仍加载；Claude 找不到 `.specrune` 会向 stderr 打降级告警；Codex / DSH 已静默返回。
- `FindRepoRoot` 从 cwd 向上查找 `.specrune` 目录，monorepo 子目录会命中祖先项目。
- 显式 CLI 命令（`task` / `context` / `session`）由用户主动调用，不属于「自动打扰」。
- `config.yaml` 是项目配置（通常提交、由 `update` 合并）；`prompt_injection.skip_keyword` 只做单轮跳过，不是项目级禁用。

## Requirements

- 统一判据：`disabled(root) := !isDir(root/.specrune) || exists(root/.specrune-disabled)`。
- OpenCode `plugin.ts` 的 `setup`：禁用时直接 return，不注册任何 SpecRune hook。
- Pi `extension.ts` 扩展入口：注册 hook 前判断；禁用时返回空扩展。
- DSH `plugin.js` 的 `repoRootFor`：禁用时返回 undefined。
- Claude `hookclaude.go` 与 Codex `codex_hook.go`：禁用时静默 `return nil`，不再写 stderr。
- `doctor` 报告 `disabled` 状态与原因；`init` 在 `.specrune-disabled` 存在时提示「初始化后仍禁用」。
- 显式 CLI 命令不受禁用影响。
- 除 `specrune-setup` 外的 9 个执行型技能正文开头加统一停止规则；`specrune-next` 只加一行指路；`specrune-setup` 是初始化入口，不受停止规则限制；三处副本逐字节一致。

## Acceptance Criteria

- [ ] 在没有 `.specrune/` 的项目打开任一宿主：不注册 SpecRune hook、不 spawn 注入桥、stderr 无 SpecRune 告警。
- [ ] 已初始化项目放 `.specrune-disabled` 后同样不激活；删除文件后恢复。
- [ ] `doctor` 报告 `disabled` 状态与原因；`init` 在标记存在时提示。
- [ ] 显式 `task` / `context` / `session` 命令仍正常工作。
- [ ] 五宿主与 Claude/Codex hook 的测试覆盖禁用与恢复。
- [ ] 除 setup 外的 9 个执行型技能含停止规则；next 只加一行指路；setup 不受限制；三处副本一致。

## Deliverables

- 统一禁用判据与 Go 辅助函数（`ProjectDisabled`）。
- 五宿主入口与 Claude/Codex hook 的禁用接线。
- 9 个执行型技能的停止规则、next 指路与 setup 例外，三处副本同步。
- 测试与文档（帮助、README、`doctor` 输出）。

## Out of Scope

- 单轮 `no-specrune` 提示词跳过（已有机制）。
- `config.yaml` 的 `enabled` 开关。
- 环境变量级全局禁用（本任务只做项目级文件标记）。

## Open Questions

无。
