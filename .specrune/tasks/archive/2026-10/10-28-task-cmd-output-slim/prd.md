# P0: 任务命令输出精简与 add-context 批量

## Goal

把高频任务命令的确认输出压到一行，减少 `task create/start/add-context/finish/archive` 在长会话里的缓存放大。

## Confirmed Facts

- `core/internal/cli/task.go:278` 的 create 输出包含 6-8 行“下一步”提示；`:386` 的 start 输出含“逐轮钩子...”结尾。
- 本机 196 次 create、207 次 start、190 次 add-context；单次 70-85 tok，放大后合计约 5M。
- `task add-context` 当前一次只能加一个文件（`taskAddContext`）。

## Requirements

- R1 create/start/finish/archive 默认只打一行结果 + warnings；详细提示移到 `--verbose` 或帮助。
- R2 `task add-context` 支持一次多个文件（位置参数或重复 `--file`），一次写入多条。
- R3 `--json` 输出不变。
- R4 更新受影响的测试与 help 文案。

## Acceptance Criteria

- [x] create/start/finish/archive 默认输出 ≤2 行（warnings 除外）。
- [x] add-context 一次可添加 ≥2 个文件，清单行数与顺序正确。
- [x] `--json` 字段不变。
- [x] `go test ./...` 全绿。

## Out of Scope

- 不改任务状态机与归档逻辑。
- 不合并 create 与 start（规划/激活仍是两步）。

## Open Questions

- 详细提示放 `--verbose` 还是只留 help？默认 `--verbose`。
