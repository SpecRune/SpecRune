# 看板消费面：复用 `SnapshotRecord` 需要什么字段形状

## 1. 后端消费

`core/internal/console/console.go`：
- 路由：`/api/snapshots` → `handleSnapshots`（:71,291-302）；`/api/snapshot` → `handleSnapshot`（:72,304-317）。
- `handleSnapshots`：`trellis.ListSnapshots(root)`（读索引 `index.json`），返回 `{"snapshots": []SnapshotMeta}`（:297-301）。
- `handleSnapshot`：`trellis.LoadSnapshot(root,id)`（读单文件 `<id>.json`），直接返回 `*SnapshotRecord`（:311-316）。
- `collect`（:171-188）：`/api/status` 的载荷里 `Snapshots = trellis.ListSnapshots(root)`（:179），空则 `[]SnapshotMeta{}`（:184-186）。
- 结构 `console.Snapshot`（:160-165）：`repos / snapshots / serverTime`。
- **没有任何按 `agent`/`taskRef` 过滤的逻辑**：看板读的是全仓库索引。

CLI（`core/internal/cli/misc.go:289-438`，`cmdSnapshot`）：
- `list` → `ListSnapshots`（:312）
- `show` → `LoadSnapshot`（:345）
- `diff` → `LoadSnapshot` 两份 → `DiffSnapshots`（:399-407）

## 2. 前端消费

`web/src/types.ts`（字段名严格对齐 Go struct tag，:1-5）：
- `SnapshotMeta` :20-33 —— `id, repoRoot, taskRef?, taskName?, agent?, contextKey?, createdAt, bytes, entryCount, droppedCount, stable, hash`
- `SnapshotEntry` :35-41 —— `file, reason, source, bytes, truncated?`
- `DroppedEntry` :43-48 —— `file, reason, source, bytes`
- `SnapshotRecord` :50-56 —— `meta, block, entries, dropped, limits?`
- `StatusSnapshot` :136-140 / `SnapshotsResponse` :149-151 —— `snapshots: SnapshotMeta[]`

`web/src/app.ts`：
- 列表/统计只读 `SnapshotMeta`：`stable`（:239,284-287,736-742,756）、`bytes`/`entryCount`/`droppedCount`（:757-759）、`createdAt`（:759）、`agent`/`taskRef`/`id`（:751-754）。
- 展开详情 `loadSnapshotBody`（:768-803）读 `rec.meta`（`taskName/taskRef/agent/hash/contextKey`，:775-780）、`rec.dropped`（:781-797）、`rec.block`（:798）。
- diff（`renderDiff` :856-904）：取两份 `rec.block`，用 `web/src/diff.ts` 的 `diffLines(a.block, b.block)` 做行级 LCS（:870）；`identical` 时显示“逐字节相同”（:875-878）。
- `renderSnapToolbar`（:726-743）：`stable !== false` 计稳定数。

## 3. 复用现有看板 / `snapshot diff` 所需的字段形状

要让「逐轮会话快照」被现有看板与 `snapshot diff` 原样复用（无需改前端），落盘的 `SnapshotRecord` 必须满足：

1. **走同一索引**：经 `SaveSnapshot` 写 `<id>.json` + `index.json`，否则 `ListSnapshots` 看不见。
2. **`Meta` 必备字段**（缺失会破坏列表/diff 的渲染或比较）：
   - `ID`（非空，`SaveSnapshot` 强校验 :148-150；也决定文件名）
   - `CreatedAt`（RFC3339，看板 `ago()` 与排序用；`ListSnapshots` 按它倒序 :253）
   - `Hash`（**diff 的快速路径依赖它**：`DiffSnapshots` 在 :337-341 用 `from.Meta.Hash == to.Meta.Hash` 直接判 `Identical`；空 Hash 会跳过快速路径但仍能走 LCS）
   - `Stable`、`Bytes`、`EntryCount`、`DroppedCount`（列表徽章 / stable 计数）
   - `Agent`、`TaskRef`、`TaskName`、`ContextKey`（行内标签；可为空，空则不渲染）
3. **`Block`**：`snapshot diff` 与详情正文的**唯一**内容来源（`DiffSnapshots` :312-313；前端 :798,870）。必须是逐字节注入原文。
4. `Entries` / `Dropped`：可为空切片，前端与 CLI 都能处理空（详情只在 len>0 时渲染）。逐轮上下文若没有“候选取舍”概念，留空即可被复用，但会丢失 §4.4 的“为什么没注入”价值。
5. `Limits`：可选（`omitempty`），CLI show 只在非空时打印（misc.go:361-368）。
6. **`snapshot diff` 的语义是“两份注入块的逐行差异”**，不校验 `Agent`/`TaskRef` 是否同类——任何两份 `SnapshotRecord` 都能 diff。因此新增一类逐轮快照**不会破坏 diff**，但也意味着它可能与 `context.compile` 快照混在同一列表里（看板无过滤）。

## 4. 潜在冲突点（只读提示）

- `latestKey = taskRef|agent`（snapshot.go:139-144）：逐轮快照若无任务（agent 空）会落在 `"-|"`；`context.compile` 的 research 角色也可能 taskRef 为空但 agent="research"，两者 key 不同，互不覆盖。若两者共用同一 `agent`+空 `taskRef`，`Stable` 比较会跨类串味。
- `Latest` 索引与看板都是“全仓库一份”（无平台/会话维度），不同 OpenCode 会话（`contextKey` 不同）的逐轮快照会互相覆盖 `Latest` 并挤占 50 条上限。
