# 修复任务生命周期：finish 越界、父子链与归档顺序

## 目标

修复任务生命周期的四处缺陷：

1. `task finish` 对会话指针里的引用未做仓库包含校验——被篡改/陈旧的引用可让它在仓库外写 task.json；
2. `task add-subtask` 把已有父任务的子任务挂到第二个父时，旧父的 children 保留陈旧条目，随后归档旧父会误清该子任务的真实父指针；
3. 归档在移动目录**之前**清会话指针，且子任务解除链接后若移动失败不回滚——失败路径丢指针、留悬空引用；
4. `uninstall --yes` 的脏数据闸门漏了 `.specrune/sessions`（会话记录）——有未提交记忆时仍会被无备份删除。

## 确认事实（2026-10-10 审计 + 2026-10-11 复核）

- `core/internal/trellis/store.go:898` FinishTask：`filepath.Join(repoRoot, filepath.FromSlash(active.TaskRef), FileTaskJSON)`——`active.TaskRef` 来自会话指针文件，未经 `ResolveTaskDir` 收敛。审计复现：指针写成 `.specrune/tasks/../../../outside` 时 finish 在仓库外创建/改写了 task.json。`start`/`archive` 都走 `ResolveTaskDir`，只有 finish 裸奔。
- `core/internal/trellis/ops.go:78-130` LinkSubtask：`link=true` 时无条件 `childData["parent"] = parentName`（:95），不检查旧父、不清旧父的 children。`store.go:1050` ArchiveTask 对每个 children 项无条件 `childData["parent"] = nil`——复合场景（c 先属 a、再挂到 b、归档 a）会把 c 的 parent（指向 b）清掉。
- `store.go:1067-1078` ArchiveTask：`ClearTaskFromSessions`（:1071）在 `MkdirAll`/`moveDir`（:1073/:1076）之前；移动失败时指针已清、子任务已解除链接（:1051-1061 的 `restoreChildLinks` 只覆盖子任务写入失败，不覆盖移动失败）。
- `store.go:1117-1119` validateBranchMetadata：「branch 已记录但本地不存在」的警告被 `_ = branch` 丢弃，归档结果里看不到。
- `core/internal/cli/lifecycle.go:854-883` collectUncommittedTrellisData 的 targets 只有 spec/tasks/workspace（:858-862）；`.specrune/sessions`（`paths.go:61` `DirSessions`）不在内。闸门判据在 :833（`--yes` 且脏数据且无 `TRELLIS_ALLOW_DIRTY_UNINSTALL=1` 时失败关闭）。
- 规范锚点：`requirements/task-lifecycle.md`（终态/归档）、`backend/disk-format.md`（task.json 与会话指针落盘）、`requirements/sessions-memory.md`（记录是用户数据）。

## 需求

1. `FinishTask` 解析引用必须走 `ResolveTaskDir`（既有唯一收敛点）：越界/逃逸引用返回错误且不做任何写入；正常引用行为不变（「指针陈旧」错误文案语义保持）。
2. `LinkSubtask(link=true)`：子任务已有**不同**的非空 parent 时拒绝，并给出可执行指引（先 `remove-subtask` 再挂新父）；同父重复挂载保持幂等成功。
3. `ArchiveTask`：
   a. 解除子任务链接只清「parent 指向本任务」的条目；指向他处的指针保留不动；
   b. `MkdirAll` 与 `moveDir` 失败时回滚已解除的子任务链接（复用 restoreChildLinks），会话指针保持不动；
   c. `ClearTaskFromSessions` 移到**移动成功之后**执行（引用归一仍用 `CanonicalTaskRefOrRaw`；需先确认其在目录已不存在时仍产出词法 ref，否则改为移动前预计算 ref、移动后清理）。
4. `validateBranchMetadata` 的「分支已记录但本地不存在」警告进入 `ArchiveResult.Warnings`。
5. `collectUncommittedTrellisData` 的 targets 加入 `.specrune/sessions`；警告文案与注释同步更新。
6. 测试：四处各有回归测试；现有套件不回归。

## 验收标准（可复核）

- [ ] finish 越界：会话指针指向 `.specrune/tasks/../../outside` 时 `FinishTask` 报错、仓库外无文件写入；正常任务 finish 行为不变（含陈旧指针错误文案）。
- [ ] add-subtask：c 已属 a 时 `add-subtask b c` 报错并提示 remove-subtask；c.parent 与 b.children 均未变；`add-subtask a c`（同父）幂等成功。
- [ ] 归档：a.children 含 c（c.parent==b）时归档 a，c.parent 仍为 b；模拟移动失败（把归档月份目录路径占位成文件，令 `MkdirAll` 失败）时归档报错、子任务链接与会话指针均未变；正常归档仍清指针、解链接。
- [ ] branch 警告：归档一个 branch 已记录但本地不存在的任务，`ArchiveResult.Warnings` 含该警告。
- [ ] uninstall 闸门：存在未提交 `.specrune/sessions/` 文件时 `uninstall --yes` 失败关闭（错误提及 sessions）；`TRELLIS_ALLOW_DIRTY_UNINSTALL=1` 可覆盖；无脏数据不受影响。
- [ ] `cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue。

## 不在范围

- 会话指针的存储格式与 `.runtime` 目录语义
- 归档的两段式（finish/archive）流程重设计
- LinkSubtask 的「自动换父」语义（本任务明确拒绝）

## 开放问题

（无）
