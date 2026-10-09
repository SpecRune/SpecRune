# 设计：任务记录 worktree 路径

## 架构与边界

改动全部落在 `core/`，三层，各层职责不变：

```
数据层  trellis/store.go    recordStartState 增写 worktree_path（唯一写入点）
        trellis/task.go     TaskSummaryOf 增带 worktreePath（供列表/详情）
        trellis/sessionctx  BuildSessionContext 读 worktree_path 进 CurrentTask
契约层  ipc/methods.go      CurrentTask / TaskSummary 增 worktreePath 字段
展示层  trellis/sessionctx  CURRENT TASK 段增行
        cli/task.go         task show / task start 增行
```

**不新增写入面**：沿用 `recordStartState`（`store.go:790`）——它与 `branch` 的
「只填空」是同一次读写、同一个容错形态。不新开函数、不新开 CLI 子命令。

## 数据流与契约

1. `StartTask`（`store.go:693`）→ `recordStartState(taskJSON, repoRoot, label)`
   （正常路径 `:775`、降级路径 `:757` 都调用）。
2. `recordStartState` 内，与分支并列：
   - 判据：`str(data["worktree_path"]) == ""` **且** `MainWorktreeRoot(repoRoot) != ""`。
   - 值：`repoRoot`（`requireRepo` 已解析为绝对路径；`filepath.Clean` 兜底）。
   - 置 `changed = true`，随同一次 `WriteTaskJSON` 落盘。
   - 返回值新增 `worktree string`；写失败时与 `branch` 一起收回（`store.go:846-849` 同款）。
3. `StartResult`（`store.go:673`）新增 `Worktree string`；`StartTask` 两处把返回值填进 `res.Worktree`。
4. `CurrentTask`（`sessionctx.go:131`）新增 `WorktreePath string \`json:"worktreePath,omitempty"\``；
   `BuildSessionContext` 从 `t.Raw["worktree_path"]` 取值填入（`:216` 附近）。
5. `TaskSummaryOf`（`task.go:335`）在值非空时加 `summary["worktreePath"] = ...`；
   `summaryFrom`（`cli/task.go:660`）读它填进 `TaskSummary`（`:690` 同款读法）。

## 渲染与兼容

- **只在有值时输出**。未用 worktree 的任务（绝大多数、含全部归档历史）输出**逐字节不变**，
  因此 `context` default 模式「与上游逐字对齐」的契约对它们仍然成立。
- CURRENT TASK 段：在 `Source:` 行后加 `Worktree: <path>`（`appendCurrentTaskSection` `sessionctx.go:352`）。
  该段进 `default`/`volatile`/`split` 三个 mode，一处修改三处生效。
- `task show`：在「创建」行后加 `worktree:` 行（`cli/task.go:732` 附近），有值才打。
- `task start`：在「已记录分支」后加一行 `u.OK(remote.Worktree, "已记录 worktree")`（`cli/task.go:308` 附近）。
- 字段名沿用 `worktree_path`，读侧 `omitempty` 省键，老 fork（Rust 直读）遇到未知键自然跳过。

## 规范先行

- 先改 `.trellis/spec/backend/disk-format.md:106`：`worktree_path` 从「上游字段占位」
  改述为「`start` 在 linked worktree 内且为空时写入的 worktree 根绝对路径；主检出内保持 null」。
- `docs/需求规格.md` 追加 `## 49.`（只追加，不动既有编号），记行为与判据。

## 备选方案

下面逐条是「否决了什么、为什么」。

- **相对路径（相对主检出根）** ↔ 选**绝对路径**（用户裁定）。绝对路径可直接 `cd`，是唯一
  可操作的形态；相对路径基准依赖目录布局、跨机器仍要重算，可操作性弱。
- **新字段替换 `worktree_path`** ↔ 选**复用**。新字段只换来命名干净，却要改规范字段表、
  处理老文件兼容，收益为零；`worktree_path` 每份 task.json 已存在且语义吻合。
- **不检测占用** ↔ 选**维持**。无锁前提下判断「另一 worktree 是否真有人」只能靠猜，必出
  假警报，与 owner 反对的「门禁」同性质。记录只负责可发现，不负责互斥。
- **每次刷新 vs 只填空** ↔ 选**只填空**。与 `branch` 同纪律——切完 worktree 再 `start`
  不能把已有记录改掉；要改只能手工编辑（本任务不开放 `set-field worktree_path`）。

## Rollback

单提交可 `git revert`。写入是**纯新增字段值**：老代码读 `task.json` 忽略该键，
`worktree_path` 本就是既有键、无需迁移。回滚后已写入的值成为「无人读的占位」，
与改动前状态一致，无数据损坏。
