# 设计：抽出 internal/workflow 与 internal/session

## 关键决策

### 1. 两包方向：只允许 session → workflow

workflow 与 session 当前互指（workflow_binding 读会话文件键/`SessionPath`/`sessionPending`，`workflow.go` 吃 `ActiveTask`，`dispatch.go` 调 `CompileContext`；反向 `active.go` 调 `workflowStartBinding`/`recordWorkflowTask`，`sessionctx.go` 调 `DeriveWorkflowStatus`）。直接搬两包成环。逐条断开 workflow → session：

- **会话文件磁盘契约下沉 `disk`**：`SessionPath`、会话 JSON 键常量、`platformFromContextKey` 移到 `disk/sessionfile.go`（路径与键是磁盘格式，双包都要用，放最低层最自然）。
- **`DeriveWorkflowStatus*`（`workflow.go:400/422`）迁入 session**：它吃 `ActiveTask`（会话状态），调用方是 `sessionctx.go` 与 `cli/context.go`；迁走后 `workflow` 不再认识 `ActiveTask`。
- **`dispatch.go` 归 session**：`Dispatch` 与 `latestDispatchPriority` 服务于上下文编译（调 `CompileContext`），只有 session/cli 使用。
- **`session_pending.go` 归 workflow**（改导出 `SessionPending`）：它读的是工作流 pending 账本（`workflowBytes`/`receiptID`/`workflowFileID`），唯一反向调用点 `active.go:543` 属 session → workflow 方向。
- 结果：`workflow → {config, disk, fslock, task}`；`session → {config, disk, fslock, jscompat, spec, task, workflow}`（`snapshot.go` 用 `fslock.ErrBusy`，HEAD 即存在），无环。

### 2. 包扫描/渲染族归 session

`sessionctx.go:339/360` 要 `RenderPackagesSection`，它依赖 `PackagesInfo`（`packages.go:47`），而 `packages.go` 是 future project 上下文；留在 specrune 会让 session→specrune 成环。把 `packages.go:15-250` 的扫描/渲染族（`ScanSpecLayers`/`PackageInfo`/`PackagesInfo`/`PackageScopeUsesSession`/`resolveScopeSet`/`hasPkg`/`setOf`/`ReadActiveTaskPackage`/`RenderPackagesSection`/`GetPackagesText`）整体划给 session：它们本来就依赖 `ResolveActiveTask`/`task.LoadTask`（会话状态），是上下文编译的一部分。`EnsureMonorepoConfig`/`SubmodulePaths` 等 init 辅助留在 specrune。父任务 design 把 `packages.go` 列在 project 名下，按实际依赖调整；未来 project 按需 import session（向上边）。

同理：`journalTrailingRe`（`legacyjournal.go:28`，被 `session.go:199` 用）迁 session，legacyjournal 改引 session；`firstNonEmpty`（`specrune/helpers.go:16`）下沉 `disk`。

### 3. 不拆文件

实测全部候选 <1200 行（max `context.go` 1128），旧 prd 的「active.go 1025/context.go 1055 超 1200」已过时。session 总行数约 5700（含迁入三块），在 7000 以内；只有真超限时才按主题拆文件。

### 4. 上游包装与改限定符

`specrune` 剩余 7 个编排包装改调 `session.*`/`workflow.*`（保持导出名、副作用顺序、回滚、错误文案逐字不变），`specrune` 允许向上依赖两新包。`cli`/`ipc`/`mem` 直接改限定符；`mem/platform_dsh.go` 的 `TrimInjectionSentinelPrefix` 随 `context.go` 归 session；`ipc/methods.go` 的 `Workflow`/`SessionRecord*`/`Snapshot*` 分别改 `workflow.*`/`session.*`。

### 5. 测试迁移

按测试对象的归属迁到 `workflow`/`session` 包；跨切面门禁（装好的资产、`cli` 端到端、跨包集成）留 specrune 或 cli 改限定符。需要的小夹具按包自备（沿用前两个任务的做法，不建 testutil 包）。

### 6. 分支

从 `refactor/extract-task-context`（PR #249）切 `refactor/extract-workflow-session`，PR base 指向 `refactor/extract-task-context`（链 #247→#248→#249→本任务）。

## 备选方案

- **workflow 依赖 session（或双向登记）**：否决，`sessionctx` 与上下文编译天然需要 workflow 状态，反向依赖会成环，方向表也不会接受互指。
- **把 `packages.go` 留给未来 project 包，sessionctx 通过参数接收渲染好的段落**：否决，`RenderPackagesSection` 在 `sessionctx.go` 内部两处按条件调用，改签名会波及 `CompileParams` 与大量上下文测试/快照断言（字节稳定性风险）。
- **把会话 JSON 键常量复制两份**：否决，两包读同一个 `.specrune/sessions/*.json`，复制键名迟早漂移；下沉 `disk` 是单一事实来源。
- **拆 `context.go` 顺手瘦身**：否决，1128 < 1200 不触发门禁，拆文件只制造 diff 噪音、破坏 `git blame`。

## 提交序列

1. `disk` 收会话文件契约（`SessionPath`/键常量/`platformFromContextKey`）与 `FirstNonEmpty`；建 `workflow`（含 `SessionPending`）与 `session`（含 `DeriveWorkflowStatus*`、包扫描/渲染族、`journalTrailingRe`、`Dispatch`）；方向表补全部实际边；`specrune` 包装、`cli`、`ipc`、`mem` 改限定符。
2. 测试按归属迁移/改限定符，全仓测试函数数不减；`go test ./...`、`go vet`、`gofmt` 全绿。
3. 同步本任务直接涉及的规格锚点（最终收口仍归 retire 子任务）。

## 风险与回滚

- 风险集中在 `cli`（35 个文件触两包导出符号）与两包之间的编辑依赖，编译器兜底；`context.go` 注入文本与快照断言是字节稳定性的红线，迁移只改限定符与包名。
- 回滚：每步一次提交，`git revert` 回上一绿；纯移动提交与规格同步分开。
- 不触碰：注入内容与预算档位、workflow 语义、任务/会话 JSON 字段、磁盘格式。
