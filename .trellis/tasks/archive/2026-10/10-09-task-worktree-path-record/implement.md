# 执行计划：任务记录 worktree 路径

> 所有 `go` 命令在 `core/` 下执行。规范先行——先改 `disk-format.md` 再动代码。

## Pre-start checks

- [ ] 确认 `requireRepo` 返回的是绝对路径（`cli/cli.go` 的 `repoRoot`/`requireRepo`）；
      否则 `recordStartState` 内需补 `filepath.Abs`。锚点在此，动手前先核。
- [ ] 确认 `context`（default）当前输出基线：挑一个未用 worktree 的任务跑一遍，
      作为「逐字不变」回归的对照。

## Ordered checklist

1. [ ] **改规范**：`.trellis/spec/backend/disk-format.md:106` 的 `worktree_path` 语义改写；
       视需要补一句「只填空、主检出不写、写失败不阻断 start」。
2. [ ] **追加需求规格**：`docs/需求规格.md` 末尾追加 `## 49.`，内容含行为、判据、锚点
       （§N 只追加不重排）。
3. [ ] **数据层**：`recordStartState`（`core/internal/trellis/store.go:790`）增写 `worktree_path`，
       返回 `worktree`；`StartResult`（`:673`）加 `Worktree`；`StartTask` 两处（`:757`/`:775`）填值。
4. [ ] **契约层**：`core/internal/ipc/methods.go` 的 `CurrentTask`（`:131`）与
       `TaskSummary`（`:100`）加 `WorktreePath string json:"worktreePath,omitempty"`。
5. [ ] **数据层展示源**：`BuildSessionContext`（`core/internal/trellis/sessionctx.go:216`）读
       `t.Raw["worktree_path"]` 填 `CurrentTask.WorktreePath`；`TaskSummaryOf`
       （`core/internal/trellis/task.go:335`）值非空时加 `worktreePath`。
6. [ ] **渲染**：`appendCurrentTaskSection`（`sessionctx.go:352`）加 `Worktree:` 行（有值才打）。
7. [ ] **CLI**：`summaryFrom`（`cli/task.go:660`）读回 `worktreePath`；`task show`（`:732` 附近）
       加行；`task start`（`:308` 附近）加反馈行。
8. [ ] **测试**（见下）。
9. [ ] 全量验证 + `specrune spec check`。

## Tests / 断言点

| 测试 | 断言点 |
|---|---|
| `recordStartState`/`StartTask`（trellis 包）| worktree 内 + 空字段 → 写入绝对路径；非空 → 不变；主检出 → 保持 null；写失败 → Warnings 且字段未变（用只读目录或桩） |
| `CurrentTask` 渲染（sessionctx）| 有值 → `Worktree:` 行存在；无值 → 输出逐字等于基线（含 `split`/`volatile` 两段） |
| `task show` / `--json`（cli）| 有值 → 文本行 + `worktreePath` 键；无值 → 无行、无键 |
| help/JSON 风格回归 | 新分支走 `ui.Env`；`--json` 输出零 ANSI（`json_style_test.go` 若覆盖相关命令需纳入） |

worktree 测试用 `t.TempDir` + `git worktree add`（参照 `worktree_test.go` 现有 `TestMainWorktreeRoot`
的搭法），确保 `MainWorktreeRoot` 真命中。

## Validation

```
cd core
go build ./...
go vet ./...
go test ./...
```
```
specrune spec check        # 仓库根
```
手工冒烟（可选）：真 worktree 内 `specrune task create` 一个临时任务 → `specrune task start` →
检查 `task.json.worktree_path` 与 `specrune context` / `task show` 输出 → 删除临时任务与 worktree。

## Risky files / rollback

- `core/internal/trellis/store.go`（唯一写入点，改动影响所有 start 路径，含降级）。
- `core/internal/trellis/sessionctx.go`（default 输出对齐契约；务必「只在有值时」增行）。
- 回滚：单提交 `git revert`；纯新增字段值，无迁移。
