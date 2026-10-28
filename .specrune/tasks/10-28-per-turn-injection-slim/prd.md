# P0: 每轮注入瘦身（volatile + 面包屑 + stable）

## Goal

把每轮注入从 363 tok（no_task）压到 ≤200 tok，有任务时 ≤350 tok；不丢 skill 名、step id 与当前任务关键信息。

## Confirmed Facts

- `core/internal/trellis/sessionctx.go:461` 的 `appendGitContext` 每轮打印 branch、clean/dirty、最多 10 条 status、5 条 recent commits。
- `appendActiveTasksSection` 与 `appendMyTasksSection` 在多数项目里重复列出同一批任务；本会话已出现两份 7 任务列表。
- 本会话实测 volatile 677 B ≈ 188 tok + 面包屑 630 B ≈ 175 tok = 363 tok/轮。
- OpenCode 的 volatile 不能做逐字节去重（`ocplatform/plugin.ts:399` 注释），只能压缩内容。

## Requirements

- R1 移除 `RECENT COMMITS`；`GIT STATUS` 只保留 branch + 变更数，dirty 时最多 5 条。
- R2 `ACTIVE TASKS` 与 `MY TASKS` 合并；空状态压成一行。
- R3 `CURRENT TASK` 的 Description 截断到 200 字符；任务列表超过 10 条时显示 `...N more`。
- R4 `workflow.md` 的 no_task/planning/in_progress/completed/canceled/delegated 块各 ≤6 行，保留 skill 名与 step id。
- R5 stable 段只保留 1 条最近会话或移除；paths 保持 4 行。
- R6 同步 `DefaultWorkflowMD()` 与 `.specrune/workflow.md`，更新守护测试。

## Acceptance Criteria

- [ ] no_task 状态实测每轮注入 ≤200 tok；有任务状态 ≤350 tok。
- [ ] 面包屑仍包含对应 skill 名、step id、`task finish` 入口。
- [ ] `workflow_test.go` 的块内容/行数/双份同步断言全绿。
- [ ] `go test ./...` 全绿。

## Out of Scope

- 不改变 OpenCode `session/context` 的注入协议。
- 不删除 stable 段中的开发者身份与路径。

## Open Questions

- stable 的 recent sessions 是留 1 条还是整段移除？默认留 1 条。
