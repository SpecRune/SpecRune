# P1: mem/task/specs/context 的 brief 模式与输出预算

## Goal

给检索/列表类命令加 brief 默认输出与 4KB 输出预算，压掉长尾；业务正文不截断。

## Confirmed Facts

- `mem search` p50 666 tok、p90 2,863 tok；本机 30 次调用放大 5.0M。
- `task list` p90 453 tok、max 6,243 tok；113 次调用放大 2.1M。
- `specs` 105 次调用，完整列表 1,690 tok；`context` p90 446 tok。
- 4KB cap 模拟：`specs --check` 66%、`mem search` 41%、`task list` 37% 的输出可被截掉。

## Requirements

- R1 `mem search` 默认 brief：会话行 + top 3 条 200 字摘录；`--full` 看全部。
- R2 `task list` 默认只列活跃任务，`--all` 含归档；超过 20 条显示计数。
- R3 `specs` 默认路径+标题；`--verbose` 保留字节/密度/index refs。
- R4 `context` 增加 `--mode current`（只打当前任务+状态）。
- R5 通用输出预算：非 compile 命令超过 4KB 时写 `.specrune/.runtime/reports/` 并打印摘要+路径；`--json`/`--full` 绕过。
- R6 更新 skill/命令文案，教 agent 使用 brief 默认值。

## Acceptance Criteria

- [x] mem search / task list / specs 默认输出在典型仓库下降 ≥40%（实测 90.6% / 55.6% / 46.9%）；context 新增 `--mode current` ≤50 B，原模式字节稳定。
- [x] 超过 4KB 的输出有落盘文件与路径提示。
- [x] `--json`、`--full`、`--verbose` 行为与文档一致。
- [x] 加输出体积回归测试。
- [x] `go test ./...` 全绿。

## Out of Scope

- 不截断 `context compile` 的 payload。
- 不改 `mem` 的检索评分算法。

## Open Questions

- 4KB 预算是否对所有命令统一？compile 例外，其余统一。
