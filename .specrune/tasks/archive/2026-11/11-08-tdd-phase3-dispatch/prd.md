# 补齐 tdd 与 Phase 3 的派发配置

## Goal

让 tdd 模板在 `dispatch.check: inline` 或 `dispatch.mode: inline` 下给出正确的 2.4 指引；明确 Phase 3 没有派发配置，`dispatch.finish` 等未知键由 `doctor` 警告。

## Confirmed Facts

- tdd 模板的 Phase 2 已经是「主会话写失败测试 → 主会话实现 → 主会话重构」，只有 2.4 `specrune-check` 是子代理派发（`core/internal/specrune/workflowtemplates.go:157-165, 236-256`）。
- tdd 模板只有 `no_task` / `delegated` / `planning` / `in_progress` / `completed` / `canceled` 六个状态块，没有 `*-inline` 变体。
- `ResolveBreadcrumbKey` 对 `planning` / `in_progress` 按 `dispatch` 配置选块；`completed` / `canceled` 原样返回（`core/internal/specrune/workflow.go:394-418`）。
- `Config.DispatchPhase` 只识别 `research` / `implement` / `check`，未知 phase 不被读取（`core/internal/specrune/config.go:113-137`）。
- Phase 3 的正文（native / tdd）只有 spec 更新、commit、archive，没有子代理派发。
- 配置模板当前只有 `dispatch.mode` / `research` / `implement` / `check`，没有 `finish`。
- tdd 项目配置 `dispatch.mode: inline` 时，`BuildBreadcrumb` 因缺 `in_progress-inline` 回退到基础块，基础块仍要求 `dispatch specrune-check`，与 inline 配置矛盾。
- `doctor` 的 warnings 不拦退出码（`core/internal/cli/doctor.go:36-41, 76-81`）。

## Requirements

- tdd 模板新增 `in_progress-inline` 与 `in_progress-check-inline` 两个块；不加 `planning-inline` 与 `in_progress-implement-inline`。
- 两个块的正文说明 2.1-2.3 仍由主会话执行，2.4 由主会话自己跑完整 check，不派 `specrune-check` 子代理。
- `Config.UnknownDispatchPhases()` 返回 `dispatch` 下不在 `mode` / `research` / `implement` / `check` 的键，按字典序排序。
- `specrune doctor` 对未知 `dispatch.*` 键输出警告，提示 Phase 3 没有派发行为。
- 配置模板的 `dispatch` 段加注释：Phase 3 没有派发行为，未知键会被 `doctor` 警告。
- spec 更新：`breadcrumb-routing.md` 的 R1b 补 tdd 的 check 侧路由，`backend/workflow-templates.md` 的 tdd 块数从 6 改为 8，`cli-commands.md` 补 doctor 的 dispatch 警告。

## Acceptance Criteria

- [ ] tdd + `dispatch.mode: inline` 时，in_progress 命中 `in_progress-inline`，正文要求主会话自己跑 check。
- [ ] tdd + `dispatch.check: inline` + `dispatch.implement: subagent` 时，命中 `in_progress-check-inline`。
- [ ] tdd + 默认配置时，仍命中 `in_progress` 基础块，2.4 派 `specrune-check`。
- [ ] tdd 模板不含 `planning-inline` 与 `in_progress-implement-inline`。
- [ ] `dispatch.finish` 被 `Config.UnknownDispatchPhases()` 识别，`doctor` 输出警告且退出码仍为 0。
- [ ] `go test ./...` 通过。

## Deliverables

- `core/internal/specrune/workflowtemplates.go` 的两个 tdd 块。
- `core/internal/specrune/config.go` 的未知 phase 检测与 `core/internal/cli/doctor.go` 的警告接线。
- 测试与 spec/配置模板更新：tdd 路由、doctor 警告、块数与命令面。

## Out of Scope

- tdd 的 `planning-inline` 与 `in_progress-implement-inline`；tdd 的 implement 本来就是主会话执行。
- `dispatch.finish` 的实际行为；只做未知键警告，不新增配置项。
- 新增 `specrune-finish` 子代理。

## Open Questions

（空）
