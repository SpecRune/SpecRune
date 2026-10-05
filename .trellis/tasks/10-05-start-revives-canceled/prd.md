# task start 直接捡回 canceled 任务并留痕

父任务 `10-05-closed-loop-fixes` 的 N10（用户 2026-10-05 裁决选 **B**）。

## Goal

捡回一个被放弃的任务，目前要两条命令的特定组合，且这个组合**没人记得住**。把它变成
`task start` 一条命令，同时**不丢掉** §35 立 `canceled` 时刻意要保的那条记录。

## 已核实的事实

### F1 `task start` 打在 canceled 任务上：绑指针，但不翻状态

`StartTask`（`store.go:690`）先 `SetActiveTask` 绑指针（`:743`），再调
`recordStartState`。而后者只翻一个状态：

```go
if str(data["status"]) == StatusPlanning {   // store.go:769
    data["status"] = StatusInProgress
```

`canceled` 落不进这个分支 → 状态仍是 `canceled`，但**指针已经绑上了**。

### F2 因此 `task finish` 随后被挡死

`FinishTask`（`store.go:851`）对 `canceled` 直接报错：「它已被标为 canceled（已放弃），
不是『做完了』」。于是 `start` →干活 → `finish` 这条自然路径被封死。这就是 N9 记录的
「主动有害」的根源，也是现在必须给两条命令的原因。

### F3 单给 `set-status in_progress` 也不够

`SetTaskStatus`（`ops.go:240`）写完状态后，若 `IsUnboundStatus(status)` 才清指针。
翻成 `in_progress` 不触发解绑，但它**只改状态不绑指针**——面包屑仍按 `DeriveWorkflowStatus`
的指针读，结果还是 `no_task`。所以两条命令**各解决一半**，缺一不可。

### F4 `canceled` 块给出的指引在本任务后将变陈旧

两份模板的 `canceled` 块都写着「To really pick it up again you need both, in either
order —— task start alone leaves it canceled...」并列出两条命令。`task start` 一条就够
之后，这段指引会**主动有害**：它把用户领去执行一条多余的命令。

### F5 上下文分四层，第 4 层没有任何记录机制

| 层 | 存在哪 | cancel 时 | 翻回后 |
|---|---|---|---|
| 会话指针 | `.runtime/sessions/*.json` | 被清（`ops.go:240`，`IsUnboundStatus` 只认 canceled，`task.go:81`） | ✅ `task start` 本就绑 |
| MY TASKS 清单 | 逐轮注入 | 消失（`IsActiveTask` 排除 canceled，`task.go:110`） | ✅ 翻回即自动回来 |
| 任务产物文件 | `prd.md` / jsonl / `research/` | **从不删**（`SetTaskStatus` 只写 `task.json`） | ✅ 一直在 |
| **Phase 内进度** | **无字段** | 无记录 | ❌ **恢复不了** |

仓库里**没有** resume / progress / lastStep 一类字段（已 grep 确认）。

### F6 `notes` 是唯一现成的追加式留痕载体

`SetTaskStatus --note` 走 `noteLine`（`ops.go:249`）生成 `- [YYYY-MM-DD] <text>`，
`appendNote`（`ops.go:254`）只往后追加、已有内容逐字节保留。这正是 B 选它的原因。

### F7 父任务进度不会因翻回而失真

`ChildrenProgress`（`task.go:298`）把「不在活跃集合」或 `IsTerminalStatus` 记为 done。
`canceled` **不是**终态（`IsTerminalStatus` = completed ∨ done），所以一个仍在活跃树里的
canceled 子任务本来就不计入 done；翻成 `in_progress` 后同样不计入。**无变化。**
（只有已归档的 canceled 子任务才按 done 计，那是 §38 既定行为，与本任务无关。）

## Requirements

### R1 `task start` 翻状态

`recordStartState` 增加一条分支：状态为 `canceled` 时翻到 `in_progress`。与
`planning → in_progress` 同一个写入路径，不新开旁路。

### R2 自动追加一条留痕

翻回时**自动**往 `notes` 追加一行，形如
`- [YYYY-MM-DD] 从 canceled 捡回`。

理由：翻回 `in_progress` 会覆盖状态，而 `notes` 是追加式的。自动记一笔，「放弃过、
又捡回来了」这条历史就留在盘上——**等于把 §35 想保的东西换个更牢的载体存着，而不是
丢掉**。这正是用户选 B 而非 A 的理由。

### R3 提示补一句进度（不自动猜）

翻回后面包屑说的是 Phase 起点（如 `Step 2.1`），而 F5 证明第 4 层无记录机制。因此
`task start` 必须提示用 `--note` 说明当前进度到哪。

**不自动推断进度**——自动猜测必然不准，且不准时不报错（这正是 §39 修掉的 D3 那类缺陷）。

少了这条提示，B 会退化成 A：能走，但静默走错。

### R4 更新两份模板的 `canceled` 块

F4 那段「需要两条命令」的指引在 R1 落地后变陈旧且主动有害，必须改写为一条命令 +
留痕说明。**两份模板都要改**（`.trellis/workflow.md` + `tddWorkflowMD()`），
并保持与 `scaffold.go` 的块正文逐字一致。

### R5 规格先行

`docs/需求规格.md` 新增 §41。行为变更（`task start` 的状态转换集合扩大）必须先改规格。

## Acceptance Criteria

- [ ] `task start` 作用在 `canceled` 任务上 → 状态变 `in_progress`、指针已绑、MY TASKS 重新出现
- [ ] `notes` 自动追加一行「从 canceled 捡回」，已有 notes 内容逐字节保留
- [ ] `task start` 输出提示补 `--note` 说明进度
- [ ] `start` → 干活 → `finish` 全程畅通，`finish` 不再报「已被标为 canceled」
- [ ] 两份模板的 `canceled` 块不再要求两条命令，且与 `scaffold.go` 逐字一致
- [ ] `planning → in_progress` 的既有行为无回归；`completed` 任务不受影响（不被翻）
- [ ] 父任务进度数字不因翻回而变化（F7）
- [ ] `go build ./...`、`go test ./...`、`task lint` 全绿
- [ ] `docs/需求规格.md` §41 存在

## Non-Goals

- 不给 `task.json` 加 resume / lastStep 字段——那是独立设计，且需要更多用户输入
- 不改 `FinishTask` 对 `canceled` 的拒绝：**取消后不做 finish 仍然是对的**，
  本任务只解决「捡回」，不解决「假装做完」
- 不改 C5/C4 的任何文件（`ValidateWorkflow`、面包屑块编号、共享命令）

## Notes

- 与 C5 无代码交集（C5 碰 `workflow.go` 的 `ValidateWorkflow`，本任务碰
  `store.go` 的 `StartTask`/`recordStartState`），但两者**都改 `scaffold.go` 的块正文**，
  并行做会撞车——这是建议串行的原因，不是必须。