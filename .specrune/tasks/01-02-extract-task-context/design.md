# 设计：抽出 internal/task

## 关键决策

### 1. 任务依赖图与打包边界

`task` 的依赖不是只有底层包：生命周期动作会碰会话指针（`SetActiveTask`/`bindActiveTask`/`ClearTaskFromSessions`/`RepointTaskInSessions`/`ResolveActiveTask`）与工作流账本（`observeWorkflowSession`/`workflowTarget`/`recordWorkflowClosed`/`recordWorkflowTask`/`LoadWorkflow`/`ValidateWorkflow`），而剩余 `specrune`（未来的 session/workflow）又大量引用 `LoadTask`/`TaskInfo`/`Status*`。两边互指 → 直接搬包必成环。

选择「**纯核心进 task，跨上下文编排留上层薄包装**」：

- `internal/task`：任务状态机、任务文档、字段/清单/拆解/依赖图/改名核心、任务引用纯函数、`SetTaskStatus` 的写盘核心、`ValidateProject` 的任务侧检查。只依赖 `{config, disk}`。
- `internal/disk`：`MarshalTaskJSON`/`WriteTaskJSON`、`moveDir`/`copyTree` 等通用 JSON 与目录搬迁。
- `internal/specrune`（本轮仍在）：`CreateTask`/`StartTask`/`FinishTask`/`ArchiveTask`/`SetTaskStatus`/`RenameTask`/`ValidateProject` 作为编排包装，保留原导出名与全部副作用顺序；调用 `task.*` 核心，必要时把核心拆成「前置解析 → 核心动作 → 收尾结果」以便包装保持原有顺序、回滚（`bindActiveTask` 返回的 rollback）与错误文案逐字不变。`cli` 不改调用点。
- 最终退役子任务把编排包装迁到 `cli`（或上层装配处）；本任务不提前做。

### 2. 为什么不让 task 反向 import specrune 或把 session/workflow 文件并进 task

- `task → specrune`：方向表直接拒绝（`task: {config, disk}`），且 specrune 早晚要删。
- 把 `active.go`、`workflow_binding.go`、`workflow_receipts.go` 并进 task：语义上把会话身份解析与工作流账本塞进任务领域，后续 session/workflow 包反而要依赖 task 拿这些文件，边界更乱。
- 调整子任务顺序（先 session/workflow）：不解决环——它们也依赖 `LoadTask`/`TaskInfo`。

### 3. 回调/全局钩子方案被否决

在 `task` 里定义包级函数变量由上层 `init()` 注入——测试与 `cli` 依赖隐式全局注入顺序，漏注入时副作用静默消失（活跃指针/账本不写，最难看的那种失真）。薄包装是显式的，编译器保证装配存在。

### 4. 不搬的三份文件

- `timeline.go`：读会话记录（`sessionrecord.go`/`legacyjournal.go`）→ session 子任务。
- `research_navigation.go`：用编译期分组/截断助手（`context.go`）→ session 子任务。
- `snapshot.go`：注入上下文快照，被 `context.go`/`cli`/`ipc` 用 → session 子任务。
父任务 design 把三者列在 task 名下，此处按实际依赖归属调整，不制造上行边。

### 5. store.go / ops.go 拆分

- `store.go` 1612 行：通用读写去 `disk`；生命周期核心按主题拆到 `task`（创建、启动、完成/归档、分支元数据、辅助）；编排尾段回 `specrune` 包装文件。`archtest` 的 `store.go` 豁免项必须在同一提交删掉，否则反向断言直接红（这是免费的自检）。
- `ops.go` 602 行：纯字段/清单/链接/依赖图进 `task`；`SetTaskStatus` 包装与 `ValidateProject` 留 `specrune`。

### 6. 测试归属

随纯核心迁入 `internal/task` 的测试：只测任务数据结构/文档/依赖图/拆解/改名核心且不写会话指针或工作流账本的用例。调 `CreateTask`/`StartTask`/`FinishTask`/`ArchiveTask`/`SetTaskStatus`/`RenameTask`/`ValidateProject` 编排入口的集成测试留 `specrune`（它们断言的会话绑定与账本副作用仍由包装产生）。必要的 10 行级夹具在两边各自持有，不建 testutil 包。

### 7. 分支

从 `refactor/extract-spec-context`（PR #248）切出 `refactor/extract-task-context`，PR base 指向 `refactor/extract-spec-context`（叠加链：#247 → #248 → 本任务）。

## 备选方案

- **把会话指针与工作流账本一起塞进 task**：见决策 2，边界更乱且后续 session/workflow 要反向依赖 task。
- **在 task 里留包级钩子由 specrune init 注入**：见决策 3，隐式全局、漏装配静默降级。
- **把编排副作用上移到 cli（本轮就做）**：否决，需要重写大量 `specrune` 集成测试的调用路径才能保住断言，等 workflow/session 抽出后一次性迁移更稳。
- **只搬 task.go/taskdoc.go，不动 store.go**：否决，`store.go` 仍超 1200 门禁、状态机与通用读写仍混放，违反父任务验收。
- **把 timeline/research_navigation/snapshot 硬搬进 task 并下沉它们的依赖助手**：否决，助手属于编译管线/注入快照，下沉是把领域概念污染到 disk 换一时省事。

## 提交序列

1. `disk` 收 `MarshalTaskJSON`/`WriteTaskJSON`/`moveDir`/`copyTree`；建 `internal/task` 并迁入纯核心与引用函数；`specrune` 留编排包装；方向表加 `specrune → task`（及实际 `cli → task`）；`archtest` 豁免表删 `store.go`。
2. 调用点与测试按归属改限定符/迁移；`go test ./...`、`go vet`、`gofmt` 全绿。
3. 同步本任务直接涉及的规格锚点（最终收口仍归 retire 子任务）。

## 风险与回滚

- 最高风险：`CreateTask`/`StartTask`/`ArchiveTask` 的副作用顺序、回滚与错误文案。核心函数返回值必须带足信息让包装保持原顺序；逐段对照 HEAD 原文确认。
- `store.go` 是任务生命周期测试的主要入口：包装保留原签名可让绝大多数测试只改限定符。
- 回滚：每步一次提交；纯移动与拆分逻辑分开，`git revert` 回到上一绿状态。
- 不触碰：任务 JSON 字段、错误文案、磁盘格式、CLI 输出与退出码。
