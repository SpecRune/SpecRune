# 设计：逐轮会话快照

## 1. 目标

OpenCode / Pi 两个宿主的逐轮注入稳定段（`RenderSessionStable`）获得**字节稳定可观测性**：
仅当稳定段字节发生变化时，落一份「会话快照」，供 `snapshot list/show/diff` 与看板回放。

## 2. 边界（非目标）

- 不改宿主 TS（`plugin.ts` / `extension.ts`）——快照在 Go 侧生成，宿主无需知晓。
- 不改子代理 `context.compile` 快照语义（既有 Kind=subagent 路径原样保留）。
- 不做逐轮无条件落盘（D1：仅字节变化时写）。
- 不引入常驻状态/缓存（§26.3/§26.4 无常驻状态）。

## 3. 方案

### 3.1 数据模型

`SnapshotMeta` 增字段 `Kind string \`json:"kind,omitempty"\``：

| Kind 取值 | 来源 | 含义 |
|---|---|---|
| `"session"` | 本任务新增 | 逐轮稳定段快照 |
| `"subagent"` | `context.compile` | 子代理派发快照 |
| 空字符串 | 升级前的旧记录 | 视为 subagent（向后兼容，不重写旧文件） |

会话快照字段取值：
- `ID = NewSnapshotID()`；`Kind = "session"`；`ContextKey = <会话键>`
- `TaskRef / TaskName` 取自当轮 `ctx.CurrentTask`（可空）
- `Agent = ""`（会话快照无角色）；`Bytes = len(stable)`；`Hash = sha256(stable)` hex
- `Stable = false`（记录是「变化事件」，本就是相对上一份发生了变化）
- `EntryCount = 0`；`DroppedCount = 0`
- `SnapshotRecord.Block = stable 全文`；`Entries / Dropped / Limits` 空

索引键 `latestKey` 扩为 kind 感知（`core/internal/trellis/snapshot.go:139`）：

```
session  →  "session|" + contextKey        // 会话快照独立命名空间
其余      →  taskRef + "|" + agent          // 键形不变，升级后旧键仍可达
```

会话身份用 `contextKey`（OpenCode 为 `opencode_<sessionID>`，Pi 由宿主给出），足以区分会话。

### 3.2 落点与触发（共用 Go `session.context`，D2）

在 `localSessionContext`（`core/internal/cli/context.go:100`）完成 `renderSessionMode` 之后：

- `mode == "stable"` → 快照文本 = `res.Text`
- `mode == "split"` → 快照文本 = `res.Stable`
- 其他 mode（default/volatile/record/packages/phase）**不记录**

```
stableText ──sha256──▶ hash
                        │
prev = LoadLatestSessionSnapshotMeta(root, contextKey)
                        │
        prev != nil && prev.Hash == hash ? 跳过（不写盘）
                                          : SaveSessionSnapshot(...)
```

CLI 直调与 hook-serve 桥共用 `localSessionContext`，因此两个宿主同时覆盖，渲染/记录语义只有一份。

### 3.3 保留与索引（D3：共用索引 + 类型标记）

会话快照与子代理快照共用 `.trellis/.specrune/snapshots/` 的 `index.json` 与 50 份上限。
变化门使写盘低频，实际不易挤占；两类 Latest 键分属不同命名空间，互不污染 Stable 比较。

### 3.4 CLI 与看板

- `specrune snapshot list`：增「类型」列（`会话` / `子代理`）。
- `snapshot show` / `diff`：不变，复用 `Block`（diff）与 `Hash`（快速路径）。
- 看板：`web/src/types.ts` 增 `kind?`；`app.ts` 行内加类型徽章；重建 `webroot` 产物。
- 会话快照 `Stable=false`，看板「稳定」计数自然只算子代理的逐字节重复编译。

### 3.5 失败与降级

- 记录失败**静默 best-effort**：观测缺失绝不能升级成注入失败（§26.5 绝不阻塞推理循环）。
  不在热路径写 stderr（变化门失败会每轮重复，避免刷屏）。
- 热路径成本：每轮 +1 次 `index.json` 读（≤50 条小文件）；仅变化时 +1 次原子写。
  必须落在 `session.context` 的 800ms 档内（§26.2）；写是小文件，风险低，但超预算会丢整帧响应，故记录逻辑保持廉价。

## 4. 契约与兼容

- 新增字段与新增文件均**追加型**：旧 `SnapshotRecord` 无 `kind` 时按 subagent 处理，看板/CLI 不因未知字段出错。
- `DiffSnapshots` 不校验两类是否同类，跨类 diff 不会崩（语义上无意义，用户自负）。
- `context compile` 的单行 JSON 契约（role/task/context/snapshotId）不变。

## 5. 规格改动（改行为先改规格）

- **追加 §27「逐轮会话快照（2026-09-28 追加）」**：定义上述新行为、保留策略、降级与守护。
- **§23.2-5 就地标注**「已由 §27 改写」——原文保留，不重排编号。
- **§4.4 加一行指针**指向 §27（不重排）。
- **§26.6 非目标的 carve-out**：本任务新增的 trellis 函数（会话快照）属 §27 授权的新增领域逻辑。

## 6. 已知风险 / 取舍

| 风险 | 说明 | 处置 |
|---|---|---|
| 多进程索引并发写 | per-call 子进程间无跨进程锁，read-modify-write 可能丢更新 | 变化门使写罕见，窗口极小；本期不加文件锁，记录为已知限制 |
| 热路径新增 I/O | 每轮多一次 index 读 + 偶发写 | 小文件、次数受限；由既有 800ms 档与 hook-serve 往返测试守护 |
| 会话快照 `Stable` 恒 false | 变化门使每份都是变化事件 | 语义诚实；看板用 Kind 区分，不误读为「子代理不稳定」 |
| 50 份共享上限 | 多会话各自基线可能挤占 | 观测数据可丢弃；如后续证伪再引入分类额度（D3 曾列为备选） |

## 7. 回滚

移除 `localSessionContext` 中的记录调用即回到现状；`Kind` 字段与旧记录兼容，无需数据迁移。
