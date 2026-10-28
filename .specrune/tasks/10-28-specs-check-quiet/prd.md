# P0: specs --check 默认只报真错误

## Goal

让 `specs --check` 在干净仓库只输出一行摘要；文档示例走 `--verbose`，真错误仍然逐条打印。预计省 5-6M。

## Confirmed Facts

- `core/internal/cli/context.go:391` 当前遍历所有 problems 并逐条打印，包括 `IsExampleRef` 的 path-example。
- 本仓干净态实测 5,103 B ≈ 1,418 tok；本机 576 次调用，p90 1,078 tok。
- `--json` 输出与退出码逻辑不受影响（退出码判定在 `:374`）。

## Requirements

- R1 默认只打印真错误（`!IsExampleRef`）；文档示例只打计数与 `--verbose` 提示。
- R2 新增 `--verbose` 打印全量；`--json` 保持现有字段。
- R3 输出末尾保留 spec 体积基线。
- R4 加回归测试：干净 fixture 的默认输出 ≤300 B，`--verbose` 仍包含示例。

## Acceptance Criteria

- [x] `specs --check` 干净态默认输出 ≤300 B，退出码不变。
- [x] 有真错误时逐条列出，退出码 1。
- [x] `--verbose` 输出与当前全量一致。
- [x] `go test ./...` 全绿。

## Out of Scope

- 不改引用检查算法与分类规则。
- 不改 `--json` 结构。

## Open Questions

- 无。
