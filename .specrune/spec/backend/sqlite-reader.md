# SQLite 只读读取器（`internal/mem`）

> **这是 memory-guidelines 的 SQLite 子章节**：正文（三条策略、DSN 转义、指纹与三轮流程、写禁令）
> 在 req:backend/memory-guidelines#sqlite-reader，本节只承载它的**签名、校验矩阵、反例与必测项**。
> 拆开的原因是该节四块内容合起来会顶穿单文件预算，不是为了把读取器整体搬走。
> SQLite 三宿主详表见 req:backend/memory-hosts-sqlite#sqlite-hosts；跨宿主总览、JSONL 契约、命中统计见
> req:backend/memory-guidelines#sqlite-reader。

**范围**：任何改动 `mem/sqlite.go`、`OpenSQLiteReadOnly`、DSN 构造、指纹与重试流程的工作。

---

## 签名 {#signatures}

```go
// mem/sqlite.go
type SQLiteReadOnly struct{ ... }                                   // :181
type sqliteStamp struct{ size int64; modTime time.Time; info os.FileInfo } // :155
func (s sqliteStamp) sameAs(o sqliteStamp) bool                     // :169
var sqliteDSNEscaper = strings.NewReplacer("%","%25","?","%3F","#","%23") // :197
func sqliteReadOnlyDSN(mainPath string) string                      // :203
func OpenSQLiteReadOnly(mainPath string) (*SQLiteReadOnly, error)   // :216
func (db *SQLiteReadOnly) readStable(read func() error) error       // :431
func (db *SQLiteReadOnly) ScanTableWhere(table string,
    pred func(SQLiteRow) bool) ([]SQLiteRow, error)                 // :512
```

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
