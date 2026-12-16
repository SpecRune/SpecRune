# SQLite 只读读取器（`internal/mem`）

> **这是 memory-guidelines 的 SQLite 子章节**：正文（三条策略、指纹与三轮流程、写禁令）
> 在 req:core/memory-guidelines#sqlite-reader，本节只承载它的**签名、协议、校验矩阵、反例与必测项**。
> 拆开的原因是该节四块内容合起来会顶穿单文件预算，不是为了把读取器整体搬走。
> SQLite 三宿主详表见 req:core/memory-hosts-sqlite#sqlite-hosts；跨宿主总览、JSONL 契约、命中统计见
> req:core/memory-guidelines#sqlite-reader。

**范围**：任何改动 `mem/sqlite.go`、`mem/sqlite_bridge.go`、`mem/sqlite_bridge.mjs`、
`OpenSQLiteReadOnly`、Node 探测、指纹与重试流程的工作。

---

## 签名 {#signatures}

```go
// mem/sqlite.go
type SQLiteReadOnly struct{ ... }
type sqliteStamp struct{ size int64; modTime time.Time; info os.FileInfo }
func (s sqliteStamp) sameAs(o sqliteStamp) bool
func OpenSQLiteReadOnly(mainPath string) (*SQLiteReadOnly, error)
func (db *SQLiteReadOnly) readStable(read func() error) error
func (db *SQLiteReadOnly) ScanTableWhere(table string,
    pred func(SQLiteRow) bool) ([]SQLiteRow, error)

// mem/sqlite_bridge.go
var sqliteNodeProbe = sync.OnceValue(detectSQLiteNode)
func AsSQLiteNodeUnavailable(err error) bool
type sqliteBridgeError struct{ code int; errstr, message string } // 实现 Code() int
const sqliteNodeUnavailableWarningCode = "sqlite-node-unavailable"
```

---

## Node 桥接契约 {#bridge-contract}

- 引擎在 Node 侧：`sqlite_bridge.mjs` 经 `//go:embed` 编进二进制，运行时由
  `node` 加载；脚本以 `DatabaseSync(path, {readOnly: true})` 打开源库（临时副本用读写模式），
  只执行 `sqlite_master` 表清单与 `SELECT * FROM "<table>"`，按 JSON-lines 流式返回行。
- Go 侧只保留引擎绑定之外的逻辑：头校验、指纹与三轮重试、临时副本兜底、行值归一化、
  schema 校验、错误分类与全部适配器解析。行值协议：NULL→nil，INTEGER/REAL→`float64`（与 JS
  number 一致，超 2^53 丢精度），TEXT→string，BLOB→`{"$blob":"<base64>"}`，非有限浮点用
  `{"$float":...}`；Node 的 `errcode` 低 8 位作为 `sqliteBridgeError.Code()` 喂回既有分类器。
- 路径按原样传给 `DatabaseSync`（不经 `file:` URI/DSN），含 `#` / `%` 的路径直接可用。
- **Node 能力探测**：`exec.LookPath("node")` + 一次特性探测（能加载 `node:sqlite` 且语句具备
  流式 `iterate`），`sync.OnceValue` 缓存；不解析版本号。需求版本 Node 22.13+。不可用时
  `OpenSQLiteReadOnly` 返回 `sqliteNodeUnavailableError`，`WithSQLiteDB` 记一条去重的
  `sqlite-node-unavailable` 告警并降级；JSONL 五家不经过这条路径。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 条件 | 结果 | 可观测 |
|---|---|---|
| Node 缺失 / 缺 `node:sqlite` | 跳过 SQLite 宿主 | `sqlite-node-unavailable` 告警（每命令去重） |
| 主库 `size < 100` | 拒 | `SQLiteParseError` |
| 魔数 / 页大小不对 | 拒 | `SQLiteParseError` |
| 目录不可写且无 `-shm` | 临时副本兜底（副本以读写模式打开） | 静默 |
| 探针/扫描返回 BUSY、LOCKED | 归快照不稳定 | `SQLiteSnapshotUnstableError`（可重试） |
| 返回 CORRUPT / NOTADB / CANTOPEN / READONLY / IOERR / ERROR | 归读不了；CANTOPEN 且有 WAL 先试副本 | 平台 unreadable 告警 |
| 指纹三轮都不一致 | 拒 | `SQLiteSnapshotUnstableError` / stderr |

---

## 反例 {#examples}

```text
错：打开时用 immutable=1  —— 静默忽略 WAL，返回陈旧快照。
对：node:sqlite DatabaseSync({readOnly: true})（能看到未 checkpoint 的 WAL）

错：为了路径好看把路径拼成 file: URI 再传 —— # / % / ? 会被 URI 解析吞掉。
对：原始路径直接作为字符串传给 DatabaseSync，桥接用表名转义标识符。

错：把三家适配器的 schema/解析也翻译进 JS —— 两套实现必然漂移。
对：JS 只做行级操作，Go 保留全部平台逻辑与 parity 夹具。
```

---

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 |
|---|---|
| SQLite 三轮 | 快照不稳定时重试 ≤ 3 次并返回 `SQLiteSnapshotUnstableError`（`sqlite_test.go`） |
| 路径原样传递 | 路径含 `#` / `%` / `?`（平台允许时）时打开的是**正确文件**（`sqlite_test.go`） |
| 写禁令 | 全程无写：源库只读打开 + 指纹不变 + 临时副本只开副本不回写（`sqlite_test.go`） |
| 值类型 | INTEGER/REAL→float64、BLOB→[]byte、大整数按 JS number 丢精度（`sqlite_test.go`） |
| Node 缺失告警 | 模拟不可用时 `sqlite-node-unavailable` 每命令去重一次且降级（`sqlite_test.go`） |
| Node 工具链缺失 | SQLite 夹具测试显式 `t.Skip`，JSONL 测试照常（`sqlite_testutil_test.go`） |
