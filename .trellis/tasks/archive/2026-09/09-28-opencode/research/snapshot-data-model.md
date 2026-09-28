# 快照数据模型与落盘点

只读结论，证据均为 `file:line`。

## 1. 结构体字段语义

全部定义在 `core/internal/trellis/snapshot.go`。

### SnapshotEntry（被选中并注入的条目）— snapshot.go:44-52
| 字段 | JSON | 语义 |
|---|---|---|
| `File` | `file` | 仓库相对 POSIX 路径 |
| `Reason` | `reason` | 为何被选中 |
| `Source` | `source` | 来源：`manifest \| artifact \| scope \| guide \| directory` |
| `Bytes` | `bytes` | 注入的实际字节数 |
| `Truncated` | `truncated,omitempty` | 是否因单文件上限被截断 |

### DroppedEntry（被裁掉的候选）— snapshot.go:58-63
| 字段 | JSON | 语义 |
|---|---|---|
| `File` | `file` | 路径 |
| `Reason` | `reason` | **被裁原因**（本项目的核心差异化） |
| `Source` | `source` | 来源 |
| `Bytes` | `bytes` | 原始字节数 |

注意：与 `SnapshotEntry` 相比没有 `Truncated`。`Dropped` 有两个产生点：
- 候选整体未能物化 → `context.go:320-326`（`Bytes=0`，`Reason=c.Reason`）
- 物化成功但 `Inlined=false`（二进制 / 总预算耗尽仅保留索引行）→ `context.go:329-336`（`Bytes=m.Original`，`Reason=m.DropReason`）

### SnapshotMeta（元信息，不含正文）— snapshot.go:66-81
| 字段 | JSON | 语义 |
|---|---|---|
| `ID` | `id` | `NewSnapshotID()`：UTC 时间戳 + 3 字节随机 hex（snapshot.go:120-124），字典序≈时间序 |
| `RepoRoot` | `repoRoot` | 仓库根 |
| `TaskRef` | `taskRef,omitempty` | 任务引用（可为空） |
| `TaskName` | `taskName,omitempty` | 任务标题 |
| `Agent` | `agent,omitempty` | 角色：implement/check/research |
| `ContextKey` | `contextKey,omitempty` | 会话身份键 |
| `CreatedAt` | `createdAt` | RFC3339 UTC |
| `Bytes` | `bytes` | 注入块总字节 |
| `EntryCount` | `entryCount` | `len(Entries)` |
| `DroppedCount` | `droppedCount` | `len(Dropped)` |
| `Stable` | `stable` | 与上一轮（同 taskRef+agent）逐字节相同 |
| `Hash` | `hash` | 注入块 `sha256` 的 hex（跨会话比较字节稳定） |

### SnapshotRecord（完整快照）— snapshot.go:101-108
| 字段 | JSON | 语义 |
|---|---|---|
| `Meta` | `meta` | 上面的元信息 |
| `Block` | `block` | **逐字节注入原文**（diff / 看板复用的核心） |
| `Entries` | `entries` | 命中清单 |
| `Dropped` | `dropped` | 被裁清单 |
| `Limits` | `limits,omitempty` | 三个预算上限：`maxFileBytes` / `maxArtifactBytes` / `maxTotalBytes`（context.go:396-400） |

### 索引 snapshotIndex — snapshot.go:110-115
`Version` / `Latest: map[string]string` / `Items []SnapshotMeta`。

## 2. SaveSnapshot 的完整调用上下文

`SaveSnapshot`（snapshot.go:147-195）做四件事：
1. 校验 `rec.Meta.ID` 非空（:148-150）
2. `EnsureSpecruneDirs` 后 `WriteFileAtomic` 写 `<id>.json`（:154-163）
3. 更新索引 `idx.Latest[latestKey(TaskRef, Agent)] = rec.Meta.ID`（:170），新条目插在最前（:173-179），索引裁到 `MaxSnapshotIndex=50` 并删被裁文件（:181-186），`pruneSnapshotFiles` 再裁磁盘到 50（:188，:263-284）
4. 原子写 `index.json`（:190-194）

**唯一产品调用点**：`CompileContext` 末尾，context.go:377-406。流程是：
- 计算 `Hash`（:367-368）
- 读上一次同任务同角色快照，算 `Stable` 与 `PreviousSnapshotID`（:371-375）
- 组装 `SnapshotRecord`（:377-401）
- `SaveSnapshot` 失败只记 `Warnings`，返回的 `res.Snapshot` 保持 nil（:402-406）

**除 `context.compile` 外没有别的写快照入口**。全仓 `SaveSnapshot` 调用点只有 `context.go:402` 与测试（`snapshot_test.go:35,80`）。`CompileContext` 的调用点也只有 `cli/context.go:208`（`context compile` 直调）与测试 `context_budget_test.go:54`。

**关键**：`hook-serve` 的 `hookDispatch`（hookserve.go:152-193）只映射 `session.context` 与 `workflow.state`，**不调用 `CompileContext`，因此逐轮注入路径当前完全不产生快照**——与 §23.2-5 一致（见 spec-constraints.md）。

## 3. latestKey 构成

snapshot.go:139-144：
```go
func latestKey(taskRef, agent string) string {
	if taskRef == "" { taskRef = "-" }
	return taskRef + "|" + agent
}
```
即 `"<taskRef>|<agent>"`；空 taskRef 规范化为 `"-"`。`LoadLatestSnapshotMeta`（snapshot.go:229-246）用同一个 key 取“上一份”，用于算 `Stable`。注意 agent 不做空值规范化，空 agent 得到 `"<taskRef>|"`。
