# SQLite 只读读取器（`internal/mem`）

> 从 [memory-guidelines.md](./memory-guidelines.md) 拆出的**纯搬运**（该文件触达注入预算余量线），
> 判据与语义一字未改。宿主矩阵、JSONL 契约、命中统计见 req:backend/memory-guidelines。

**范围**：任何改动 `mem/sqlite.go`、`OpenSQLiteReadOnly`、DSN 构造、指纹与重试流程的工作。

---

## 包头三段式 {#sqlite-reader}

### 三条策略（`sqlite.go:3-28`）

**前提事实**：四个平台的会话库是 SQLite 且都跑 WAL、通常**还开着写连接**。

1. **必须能看到未 checkpoint 的数据。** `immutable=1` 会**静默忽略 WAL** 返回陈旧快照。
   实测：同一时刻 `mode=ro` 读到 2 行，`immutable=1` 报「表不存在」。
2. **必须永不写源库**：不加锁、不 checkpoint、不覆写。
3. **快照必须自洽**：读前后各取指纹，不一致整轮重来（最多 **3** 次，`sqliteSnapshotAttempts`），
   再不行报「快照不稳定」。**这与「文件损坏」是两种失败**，调用方要给不同提示。

**实现取舍**：上游是手写 SQLite 解析器（含 WAL 重放，1149 行），本仓换现代驱动——真引擎天然满足
前两点，第三点用文件指纹补上。

**唯一能力落差**：源库目录不可写且无 `-shm` 时，只读连接无法自建 `-shm` 从而读不了 WAL（上游
进程内重放没这个限制）→ `openViaTempCopy`（`sqlite.go:323`）兜底，**只复制、绝不回写**。

### DSN 与转义（`sqliteReadOnlyDSN`，`sqlite.go:203`）

```go
var sqliteDSNEscaper = strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23")

func sqliteReadOnlyDSN(mainPath string) string {
    slashed := strings.ReplaceAll(mainPath, "\\", "/")
    return "file:" + sqliteDSNEscaper.Replace(slashed) + "?mode=ro"
}
```

`file:` 开头的 DSN 被**原样交给 SQLite 自己的 URI 解析器**（驱动只是透传），而 SQLite 会对路径做
百分号解码、把 `?` 当查询分隔符、`#` 当路径终止符。

| 字符 | 不转义的后果 |
|---|---|
| `#` | **实测 `hash#tag.db` 会静默打开一个叫 `hash` 的空库并报「表不存在」** |
| `%` | 百分号解码吃掉路径里合法的 `%` 序列 |
| `?` | 被当查询分隔符，后半截变成查询参数 |
| 空格 / `&` | **实测无需转义** |

### 指纹与三轮流程

`sqliteStamp{size, modTime, info}`，`sameAs` 比 size + mtime + `os.SameFile`。对应上游比较
`(size, mtimeMs, ctimeMs, dev, ino)`：Go 没有可移植 ctime，但 `os.SameFile` 覆盖了「文件被同名
替换」这一类，**比单纯比 size+mtime 更严**。

`OpenSQLiteReadOnly`（`sqlite.go:216`）：

1. 取主库指纹 → `size < 100` 拒（不是 SQLite 库的最小尺寸）
2. 验头（`validateSQLiteHeader`：魔数 `SQLite format 3` + 页大小）
3. 取 `-wal` 指纹（**可选**）
4. 开句柄；CANTOPEN 且 `-wal` 存在 → 临时副本兜底
5. 探测读 —— **真正碰到库页，把结构性损坏暴露出来**
6. 重取指纹比对 → 不一致则重来，**最多 3 次**

失败两类消息**固定**，会原样出现在用户告警里：

| 错误 | 消息 |
|---|---|
| `SQLiteSnapshotUnstableError`（`newSQLiteUnstable`，`:118`） | `SQLite main/WAL files changed while capturing a read snapshot: ` + path |
| `SQLiteParseError`（`classifySQLiteOpenError`，`:391`） | `cannot capture SQLite snapshot: ` + path |

`readStable`（`:431`）在读**之后**重新取指纹，与该句柄打开时记录的指纹比较；不一致时报「快照
不稳定」而不是「读失败」，因为两种情况**处置完全不同**。

### 写禁令（硬约束）

`mem` 包**任何位置**都不得写源库：

| 机制 | 位置 |
|---|---|
| DSN 恒带 `mode=ro` | `sqliteReadOnlyDSN` |
| 不加锁、不 checkpoint、不覆写 | 全包 |
| 临时副本**只复制不回写** | `openViaTempCopy` |
| Devin 用 `ScanTableWhere` 逐行解析 | **原始 JSON 从不留在堆上**——在跑的库光 `chat_message` 一列就有几百 MB TEXT |

---

## 校验与错误矩阵 {#validation-error-matrix}

| 条件 | 结果 | 可观测 |
|---|---|---|
| 主库 `size < 100` | 拒 | `SQLiteParseError` |
| 魔数 / 页大小不对 | 拒 | `SQLiteParseError` |
| 目录不可写且无 `-shm` | 临时副本兜底 | 静默 |
| 指纹三轮都不一致 | `SQLiteSnapshotUnstableError` | stderr |

---

## 反例 {#examples}

```text
错：file:/path/to/db?immutable=1  —— 静默忽略 WAL，返回陈旧快照。
    实测同一时刻 mode=ro 读到 2 行、immutable=1 报「表不存在」。
对：file:/path/to/db?mode=ro（sqliteReadOnlyDSN）

错：file:/data/hash#tag.db?mode=ro  → 静默打开一个叫 hash 的空库，报「表不存在」
对：sqliteReadOnlyDSN 先把 % ? # 转义再拼 DSN
```

---

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 |
|---|---|
| SQLite 三轮 | 快照不稳定时重试 ≤ 3 次并返回 `SQLiteSnapshotUnstableError`（`sqlite_test.go`） |
| DSN 转义 | 路径含 `%` / `?` / `#` 时打开的是**正确文件**（`sqlite_test.go`） |
| 写禁令 | 全程无写：`mode=ro` + 指纹不变 + 临时副本不回写（`sqlite_test.go`） |
