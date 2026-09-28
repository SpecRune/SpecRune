# 逐轮会话上下文的产出

## 1. BuildSessionContext 产出什么

`core/internal/trellis/sessionctx.go:156-237` 返回 `*SessionContext`（结构见 :88-102）：

- `Developer` / `RepoRoot` / `ProjectVer` / `NotInit` / `SchemaMarker`
- `Git GitInfo`（:21-30：Branch / IsClean / UncommittedChanges / StatusShort / RecentCommits）
- `PackageGit []GitInfo`（独立仓库的包）
- `Tasks ContextTasks`（:104-108，`Active []TaskBrief` + `Directory`）
- `Journal ContextJournal`（:120-125，File / Lines / NearLimit，阈值 `lines > 1800` :231）
- `CurrentTask *CurrentTask`（:127-139，含 `HasPRD` / `Stale`）
- `MyTasks []MyTask`（:141-151，分配给当前开发者且非 done）
- `Source` / `Status`（来自 `ResolveActiveTask` 与 `DeriveWorkflowStatus`）

一次遍历收集，避免多次扫描 git（函数注释 :153-155）。

## 2. 三个渲染函数

均定义在 sessionctx.go：

| 函数 | 位置 | 输出 | 用途 |
|---|---|---|---|
| `RenderSessionText` | :240-256 | 标题 `SESSION CONTEXT` + DEVELOPER + GIT + CURRENT TASK + ACTIVE TASKS + MY TASKS + JOURNAL + PACKAGES + PATHS | default 模式，逐字节对齐上游 `get_context.py` |
| `RenderSessionStable` | :263-274 | 标题 `SESSION CONTEXT (STABLE)` + DEVELOPER + PACKAGES + PATHS | 会话内不变的身份/包/路径 → 宿主 systemPrompt 段（前缀缓存安全，§4.3-1） |
| `RenderSessionVolatile` | :278-290 | 标题 `SESSION CONTEXT (VOLATILE)` + GIT + CURRENT TASK + ACTIVE TASKS + MY TASKS + JOURNAL | 逐轮会变的 git/任务/journal → append-only 消息（§4.3-1） |

边界由测试锁死：stable 不含 GIT/CURRENT TASK/ACTIVE TASKS/MY TASKS/JOURNAL，volatile 不含 DEVELOPER/PATHS/PACKAGES（sessionctx_render_test.go:67-93）。

`RenderRecordModeText`（:475-521）是第三种模式（会话收尾），非逐轮。

## 3. session.context 的 RPC 契约

### 返回结构 ipc.SessionContextResult — core/internal/ipc/methods.go:27-42
| 字段 | JSON | 语义 |
|---|---|---|
| `Mode` | `mode` | 请求模式回显 |
| `Text` | `text` | 单段文本（stable/volatile/record/packages/phase/default 模式） |
| `JSON` | `json,omitempty` | `--json` 时的结构化 `SessionContext` |
| `Stable` | `stable,omitempty` | `mode="split"` 的稳定段 |
| `Volatile` | `volatile,omitempty` | `mode="split"` 的易变段 |
| `Source` | `source,omitempty` | 形如 `session:<key>` / `none` |
| `Status` | `status,omitempty` | 面包屑状态标识（no_task/planning/...） |

`mode="split"` 的注释明确：拆两个字段而非两次调用，是因为 `BuildSessionContext` 每次跑 git，两次调用把 git 成本翻倍，而逐轮预算只有 200ms（methods.go:31-35；注：该 200ms 表述已被 §25.2/§26.2 改为 800ms）。

### 模式与渲染分派
- CLI：`cli/context.go:16-66`（`cmdContext`），mode 缺省 `default`（:27-30）
- split 的**唯一实现**：`renderSessionMode`，cli/context.go:124-156
  - `stable`→`RenderSessionStable`（:128）；`volatile`→`RenderSessionVolatile`（:131）
  - `split`→同时填 `Stable`+`Volatile`（:135-136）
  - `record` / `packages` / `phase` / default（:137-153）
- CLI 在 mode=split 且 Text 为空时把两段拼起来打印（:58-60），避免“成功但无输出”。

### hook-serve 侧
`hookDispatch` 的 `session.context` 分支（hookserve.go:154-172）解析 `repoRoot/mode/contextKey`，调用 `localSessionContext`，回填 `Text/Stable/Volatile/Status`。响应结构 `hookResponse`（:136-145）字段按方法互斥使用。

## 4. 有没有 hash / 字节稳定标记？

**没有。** 逐轮会话上下文这条链上完全没有哈希或字节稳定标记：
- `SessionContext` / `ctx` 无 hash 字段（sessionctx.go:88-102）
- `SessionContextResult` 无 hash 字段（methods.go:27-42）
- `hookResponse` 无 hash 字段（hookserve.go:136-145）
- 字节稳定只在 `CompileContext` 内被计算并写进 `SnapshotRecord.Meta.Hash/Stable`（context.go:367-375）

`Stable` 的比较基准来自“同 taskRef+agent 的上一份快照”（`LoadLatestSnapshotMeta`），而逐轮路径不落快照，所以**逐轮注入目前没有任何字节稳定可观测性**——这正是本任务要补的缺口。
