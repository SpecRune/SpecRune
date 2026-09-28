# 修复 styled 锚点测试的 profile 环境依赖

## Goal

TestFeedbackLines/styled锚点 硬断言 TrueColor 序列，但 lipgloss 出口的 profile 由进程环境决定：CI(Linux, 无 COLORTERM) 落 ANSI 16 色导致断言失败。测试内钉死 COLORTERM=truecolor，使断言与平台无关

## Requirements

- R1: `TestFeedbackLines/styled锚点` 不得依赖运行机器的终端 profile 探测结果——断言在 Windows / Linux / CI（无 TERM、无 COLORTERM）三类环境下必须得到同一结论。
- R2: 保留该测试原有意图：styled 档出口经 lipgloss 落地时序列不被剥掉，且语义色落在 `seqOkDark` / `seqDangerDark` 的真彩值上（色值对被改动时测试先红）。
- R3: 不改产品代码（`core/internal/ui/env.go` 的降级矩阵行为正确），只消除测试的环境敏感性。

## Acceptance Criteria

- [x] AC1: `env -u COLORTERM -u WT_SESSION go test ./...`（Linux/WSL，模拟 CI）全绿。
- [x] AC2: 本地 Windows `go test ./...` 全绿。
- [x] AC3: 人为改动 `colDarkOK` 色值时该测试仍会红（断言强度未被削弱）。

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
