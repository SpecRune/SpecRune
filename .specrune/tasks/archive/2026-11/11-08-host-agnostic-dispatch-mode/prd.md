# 宿主无关的 dispatch.mode

## Goal

让任何宿主都能通过 `.specrune/config.yaml` 选择全局或按阶段的派发模式，并让旧 `workflow.md` 自动补齐新增的面包屑块。`codex.dispatch_mode` 不再读取。

## Confirmed Facts

- `Config.CodexDispatchMode` 只读 `codex.dispatch_mode`（`core/internal/specrune/config.go:91-107`），默认 `auto`。
- `ResolveBreadcrumbKey` 只在 `platform == "codex"` 时分叉（`core/internal/specrune/workflow.go:359-366`）。
- `ResolveEffectivePlatform` 也只为 Codex 返回 `codex-sub-agent` / `codex-inline`（`core/internal/specrune/workflow.go:278-290`）。
- inline 面包屑块 `planning-inline` / `in_progress-inline` 已存在于 native 模板（`core/internal/specrune/scaffold.go:310-320, 338-348`），没有平台标记，任何宿主都能读。
- `BuildBreadcrumb` 在 `*-inline` 块缺失时回退基础块（`core/internal/specrune/workflow.go:415-418`），旧 `workflow.md` 不会崩。
- `HasSubagentPlatform` 对 `.codex` 目录看 `dispatch_mode == auto`，其他宿主目录无条件 true（`core/internal/specrune/store.go:163-179`）。
- `specrune update` 已有迁移框架（`core/internal/cli/lifecycle.go:411-436`），自动迁移可挂在这里。
- `FilterPlatform` 按平台标记切块，标记行本身从输出里去掉（`core/internal/specrune/workflow.go:194`）。
- 现有测试 `breadcrumb_taskslot_test.go` 用 `inlineCodexConfig()` 构造 Codex inline 配置，并断言 inline 变体只对 Codex 路由。
- spec `backend/injection-chain-impl.md:336` 明确写「只有 Codex」。

## Requirements

- 全局 `dispatch.mode` 支持 `auto` / `inline`，默认 `auto`。
- 按阶段覆盖：`dispatch.research` / `dispatch.implement` / `dispatch.check`，值 `inline` / `subagent`，缺省跟随 `dispatch.mode`。
- `codex.dispatch_mode` 不再读取；旧键被忽略。
- 面包屑路由：
  - `planning`：research inline 命中 `planning-inline`，subagent 命中 `planning`。
  - `in_progress`：implement / check 的四种组合分别命中 `in_progress`、`in_progress-inline`、`in_progress-implement-inline`、`in_progress-check-inline`。
- 新增 `in_progress-implement-inline` 与 `in_progress-check-inline` 两个模板块，正文分别说明 2.1 / 2.2 的执行方式。
- `ResolveEffectivePlatform` 对所有平台在 inline 时返回 `<label>-inline`；Codex subagent 保持 `codex-sub-agent`，其他平台 subagent 返回原标签。
- 新增 `specrune workflow sync`：把模板中缺失的 `[workflow-state:*]` 块追加到 `workflow.md`，幂等、不覆盖用户内容；`specrune update` 自动调用。
- `HasSubagentPlatform` 只看宿主目录，不再看 dispatch mode。
- `specrune init` 生成的 config 模板改为 Dispatch 段，含全局与按阶段注释，不含 `codex.dispatch_mode`。
- `workflow.md` 模板注释从 `codex.dispatch_mode=inline` 改为 `dispatch.mode=inline`。

## Acceptance Criteria

- [ ] `dispatch.mode: inline` 时，Claude / OpenCode / Codex 任一面包屑都命中 `*-inline` 块。
- [ ] `dispatch.mode` 为 `auto` 或未设置时，所有平台使用基础块。
- [ ] 只设置旧的 `codex.dispatch_mode: inline` 时，行为回到 `auto`，不命中 `*-inline` 块。
- [ ] `dispatch.research: inline` 时 planning 命中 `planning-inline`；`subagent` 时命中 `planning`。
- [ ] implement inline + check subagent 命中 `in_progress-implement-inline`；implement subagent + check inline 命中 `in_progress-check-inline`。
- [ ] 非 Codex 平台在 `dispatch.mode: inline` 时，`ResolveEffectivePlatform` 返回 `<label>-inline`。
- [ ] 旧 `workflow.md` 缺块时 `specrune workflow sync` 追加缺失块；再次运行不重复追加。
- [ ] `specrune init` 生成的配置模板含 `dispatch.mode` 与按阶段注释，且不含 `codex.dispatch_mode`。
- [ ] `.codex` 目录在 `dispatch.mode: inline` 下仍被 `HasSubagentPlatform` 认作宿主平台，任务创建时生成 manifests。
- [ ] `go test ./...` 通过。

## Deliverables

- `config.go` / `workflow.go` / `store.go` / `scaffold.go` 的读取、路由与模板改动。
- 两个新面包屑块与 `specrune workflow sync` 命令。
- 测试与 spec 更新：配置优先级、按阶段路由、平台标记、迁移幂等、模板断言。

## Out of Scope

- `codex.dispatch_mode` 到 `dispatch.mode` 的自动改写；旧键直接忽略。
- tdd 模板的 inline / mixed 块；tdd 保持无 inline 变体，缺块时回退基础块。
- Phase 3 的派发配置；完成阶段没有派发行为。
- 旧 `config.yaml` 的自动迁移。

## Open Questions

（空）
