# 终态语义重构：done 合并 + 解绑解耦

父任务 `10-05-closed-loop-fixes` 的 C1（根任务）。

## Goal

让 `[workflow-state:completed]` 面包屑**真正可达**，从而 Phase 3 收尾指引（3.3 spec update /
3.4 commit）恢复自动驱动；同时把只写不读的 `done` 状态并入 `completed`，收敛词表。

背景证据：`.trellis/tasks/archive/2026-10/10-05-skill-loop-audit/research/closed-loop-report.md` 第一节。

## 现状（已核实）

| 事实 | 位置 |
|---|---|
| status 变 `completed` 的两条 CLI 路径都在**同一次调用内**清掉会话指针 | `store.go:914→966`（archive）、`ops.go:201→234`（set-status） |
| 面包屑 status **只从会话指针得出** | `active.go:1048-1059` → `workflow.go:335-346` |
| 因此 `completed` 块结构性不可达 | 死块，非回归 |
| `done` 零生产写入、仓库 47 个任务零使用、所有谓词与 `completed` 同行为 | `cli.go:468` / `task.go:58` / 无 `== "done"` 分支 |
| `FinishTask` **从未转过状态**，只清指针 | `store.go:818-828`，自初始提交 `6974d40` |

## Requirements

### R1 `done` 写侧删除、读侧保留

- `ValidTaskStatus` 白名单去掉 `done` → `set-status done` 报用法错误（退出码 2），错误文本列出全部合法状态
- `IsTerminalStatus` **保留** `done` → 老仓库含 `done` 的 `task.json` 进度计数与「算完成」判定不变
- `statusLabel` **保留** `done` 分支 → 老文件展示仍是 `completed`，不报错

### R2 解绑与终态解耦

- `IsUnboundStatus` 收窄为**仅 `canceled`**
- `IsTerminalStatus`（算完成）不变，仍含 `done`
- 理由：`task.go:61-67` 注释已指出该谓词被迫同时表达两件事；本次正式拆开

### R3 `task finish` 转状态且保留指针

- `FinishTask` 把当前任务 `status` 写为 `completed`（并写 `completedAt`）
- **不清除会话指针** —— 指针存活才有 `completed` 面包屑
- **幂等**：重复调用不得覆盖已有 `completedAt`

### R4 `task archive` 保留首次完成日期

当前 `archive` 用 `if !IsUnboundStatus(status)` 决定是否重写 `completedAt`（`store.go:913-915`）。
R2 改谓词后，已 `completed` 的任务归档会把首次完成日期覆盖成今天 —— **这是本次改动引入的回归，必须防**。
判据改为「`completedAt` 已有值就不动」。

### R5 规格先行

`docs/需求规格.md` 新增 §36（下一个空闲编号；现有最大为 §35），落地上述全部语义与存量交代。
§36 只追加不重排。

## Acceptance Criteria

- [ ] `specrune task set-status <task> done` 退出码 2，错误文本含全部合法状态且**不含** `done`
- [ ] 含 `status: "done"` 的 `task.json`：`task list` 正常显示为 `completed`、父任务 `[n/m done]` 计数不倒退
- [ ] `task finish` 后：`task.json` 的 `status == "completed"` 且 `completedAt` 非空
- [ ] `task finish` 后**会话指针仍在**（`task current` 仍报该任务）
- [ ] `task finish` 后逐轮注入的 breadcrumb 为 `[workflow-state:completed]`（有断言守护，不能只测函数返回）
- [ ] `task finish` 连跑两次，`completedAt` 与第一次相同
- [ ] `task finish` 在 `task.json` 写入失败时报错退出，**不静默成功**
- [ ] `task archive` 一个已 `completed` 且带 `completedAt` 的任务：目录移走、指针清除、`completedAt` **保持原值**
- [ ] `set-status canceled` 仍立即清除指针
- [ ] `set-status completed` 不再清除指针
- [ ] `go build ./...` 与 `go test ./...` 全绿
- [ ] `docs/需求规格.md` §36 存在，且与上述每条 AC 一致

## Notes

- **不留 workaround**：`done` 不做别名映射、不做写入兼容层。读侧兼容是**读**，不是把 `done` 留在写路径上
- 本任务只改终态语义与指针生命周期。面包屑**内容**（补 skill 名等）属 C3，`ValidateWorkflow` 属 C5
- `finish-work.md` 是 session 级命令，本任务**不动它** —— 3.3 的指引由恢复可达的 `completed` 面包屑承载