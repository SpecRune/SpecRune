# session record 只收敛到 Pending 记录，不再覆盖同进程的已完成记录

## Goal

`session record` 的「重试收敛」只应覆盖**没写完**的记录（`status: Pending`）。
现在它按宿主会话标识无条件覆盖：同一个 pi 进程里先后收尾两个任务，第二次把第一条
已 Completed 的记录整篇盖掉，上一条会话记录静默丢失。改成只收敛到 Pending，Completed
的记录原样保留、另写一条。

## Confirmed Facts

- 收敛定位只看 `session`：`core/internal/specrune/sessionrecord.go:275`
  `findSessionRecordBySession(repoRoot, session string)`，命中条件 `rec.Session == session`；
  调用点 `core/internal/specrune/session.go:730`，命中的记录沿用原 `id` 与 `created`（`:732`）。
- `Pending` 只在自动提交被挡或失败时写入：`core/internal/specrune/session.go:817-823`
  （`CommitOutcomeBlocked | CommitOutcomeFailed` → 改写 `status: Pending`）。
  `--no-commit` 在 `:805-808` 直接返回，记录保持 `status: Completed`。
- 规格的重试语义：`.specrune/spec/sessions-memory.md:256-258`「已有同 `session` 的记录 →
  覆盖同一条文件」，`:262-263`「自动提交被挡住或失败时改写为 Pending，重跑同 session 覆盖并重试提交」。
  第二句才是机制的目的；第一句写宽了。
- `--idempotency-key` 只存不查：`session.go:767` 写进记录，`core/internal/cli/session.go:118`
  的帮助写「用于识别「同一笔记录」」，但查找不读它。全仓没有任何调用方传这个参数
  （`git grep idempotency-key` 只命中帮助、规格表和一份归档任务）。
- 现有测试把「同 session 覆盖」写成契约：`core/internal/specrune/session_add_test.go:70-107`
  `TestAddSessionConvergesBySession` 用 `NoCommit: true` 连写两次、断言覆盖同一条；
  `core/internal/specrune/sessionrecord_test.go:159-188` `TestFindSessionRecordBySession` 只测按 session 命中。
- 实发：2026-11-23 同一 pi 进程先收尾 `11-23-spec-appendix-migrate`（#118），再收尾
  `11-23-spec-subtraction`，第二次 `session record` 日志打
  `[RESUME] 会话标识 "pi_process_22216" 已有记录 …；覆盖同一条`，#118 被整篇覆盖；
  从 `HEAD~1` 恢复后手写了 #120。

## Requirements

- R1 收敛条件：同 `session` **且** 既有记录 `status == Pending` 才覆盖（沿用原 `id` / `created`）；
  既有记录为 `Completed` 时不动它，新生成 ID 另写一条。
- R2 同一 `session` 下既有一条 Pending 又有一条 Completed 时，只收敛到 Pending 那条；
  多条 Pending 取最新（按 `created`，再按文件名）。
- R3 `[RESUME]` 日志只在真正覆盖时打印；新写一条时不打。
- R4 `--idempotency-key` 本任务不改语义，但帮助文案去掉「用于识别「同一笔记录」」的承诺，
  改为如实描述「随记录持久化，不参与收敛」。
- R5 规格同步：`req:sessions-memory#record-write-flow-retry` 第 2 步加「且 status 为 Pending」；
  其余键集与读侧行为不变。

## Acceptance Criteria

- [x] 同 session、既有记录 Completed、再次 `AddSession` → 记录文件从 1 条变 2 条，第一条逐字节不变（`TestAddSessionCompletedRecordIsNotOverwritten`）
- [x] 同 session、既有记录 Pending、再次 `AddSession` → 仍 1 条，文件名与 `created` 沿用，标题 / 正文更新（`TestAddSessionConvergesToPendingRecord`，正文按磁盘字节断言）
- [x] 同 session 下 Pending + Completed 并存 → 只覆盖 Pending 那条（`TestAddSessionConvergesOnlyToPendingRecord`，两种先后顺序）
- [x] 不同 session 仍各写各的（`TestAddSessionCompletedRecordIsNotOverwritten` 尾段，原 `TestAddSessionConvergesBySession` 改名后保留）
- [x] `go test ./internal/specrune/ -count=1` 本任务相关用例全绿、`./internal/cli/` 全包绿；包内仅 3 个既有 `TestDoctorSharedCLI*` 红（Windows 路径 JSON 转义，干净 HEAD 同红，已登记为独立遗留）；`specs --check` 绿

## Deliverables

1. `core/internal/specrune/sessionrecord.go`（`findSessionRecordBySession` 加 status 过滤与取最新）；
   `core/internal/specrune/session.go:786-789` 的 RESUME 日志条件不变（`exists` 已只表示覆盖）
2. 测试：改 `session_add_test.go`、`sessionrecord_test.go`，补上述 3 个用例
3. `core/internal/cli/session.go:118` 帮助文案；`.specrune/spec/sessions-memory.md` 第 2 步

## Out of Scope

- 给 `--idempotency-key` 实现真正的按键覆盖（没有调用方，先不建）
- 跨进程 / 跨 worktree 的收敛（现状已按 session 隔离，不动）
- 修正历史上已被覆盖的记录（#118 已从 git 恢复）

## Open Questions

- 无

## 决策记录

**选「只收敛到 Pending」而不是别的，因为：**

| 候选 | 为什么不选 |
| --- | --- |
| session + task 做键 | 归档后 active task 解析为空，真正的重试（归档后重跑）反而收敛不到；同进程两次纯规划收尾（task 都为空）仍互相覆盖 |
| session + idempotency-key 做键（无键时退回 session） | 无键时数据丢失照旧；而有键的路径全仓无人调用，等于给不存在的调用方写代码 |
| 新增 `--replace` 显式覆盖 | 要新旗标、新帮助、新规格条目；而「覆盖已完成记录」本身没有正当场景——要改记录直接改 markdown（规格 `:240-241` 明确记录是可手改的用户数据） |
| 维持现状 + 在技能里提醒「一个进程只收尾一次」 | 把工具缺陷转嫁给使用者；今天就是这么丢的 |
