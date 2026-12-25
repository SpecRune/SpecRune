# SQLite 只读读取器（`internal/mem`）

> **这是 memory-guidelines 的 SQLite 子章节**：正文（三条策略、指纹与三轮流程、写禁令）在 req:core/memory-guidelines#sqlite-reader，本文件承载其协议、校验矩阵、反例与必测项。SQLite 宿主详表见 req:core/memory-hosts-sqlite#sqlite-hosts。

**范围**：任何改动 `sqlite` 读取器、Node 桥接、Node 探测、指纹与重试流程的工作。

---

## 签名 {#signatures}

只读读取器的类型、打开与稳定读取、按条件扫描、Node 不可用判定与桥接错误分类集中在 `core/internal/mem/sqlite.go` 与 `core/internal/mem/sqlite_bridge.go`；签名以源码为准，本块不复述。

验证：go test ./internal/mem（`TestSQLiteSeesUncheckpointedWAL` 等读取器契约测试）。

---

## Node 桥接契约 {#bridge-contract}

- 引擎在 Node 侧：桥脚本编译进二进制，运行时由 `node` 加载，以只读模式打开源库（临时副本用读写模式），只做表清单与全表扫描，按 JSON-lines 流式返回行。
- Go 侧保留引擎绑定之外的全部逻辑：头校验、指纹与三轮重试、临时副本兜底、行值归一化、schema 校验、错误分类与适配器解析；JS 只做行级操作，行值协议把 NULL/数字/文本/BLOB/非有限浮点映射成可区分形态，Node 的错误码低 8 位喂回既有分类器。
- 路径按原样传给驱动（不经 `file:` URI/DSN），含 `#` / `%` / `?` 的路径直接可用。
- Node 能力探测按能力不按版本号（能加载内置 sqlite 且有流式迭代），结果缓存一次；不可用时跳过 SQLite 宿主并记一条每命令去重的 `sqlite-node-unavailable` 告警降级；JSONL 三家不走这条路径。

验证：go test ./internal/mem（`TestSQLiteScanTableValueTypes`、`TestWithSQLiteDBDegradesAndWarnsOnce` 等桥接断言）。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 条件 | 结果 | 可观测 |
|---|---|---|
| Node 缺失 / 缺内置 sqlite | 跳过 SQLite 宿主 | `sqlite-node-unavailable` 告警（每命令去重） |
| 主库过小、魔数或页大小不对 | 拒 | `SQLiteParseError` |
| 目录不可写且无 `-shm` | 临时副本兜底（副本以读写模式打开） | 静默 |
| 探针/扫描返回忙或锁 | 归快照不稳定 | `SQLiteSnapshotUnstableError`（可重试） |
| 返回损坏/不可打开/只读/IO 错等 | 归读不了；有 WAL 先试副本 | 平台 unreadable 告警 |
| 指纹三轮都不一致 | 拒 | `SQLiteSnapshotUnstableError` / stderr |

验证：go test ./internal/mem（错误分类与降级断言）。

---

## 反例 {#examples}

错：打开时用 immutable，会静默忽略 WAL 返回陈旧快照；对：以只读模式打开让未 checkpoint 的 WAL 可见。错：把路径拼成 `file:` URI 再传，`#` / `%` / `?` 会被吞掉；对：原样字符串传路径，标识符由桥转义。错：把适配器的 schema/解析也翻译进 JS，两套实现必然漂移；对：JS 只做行级操作，Go 保留全部平台逻辑与 parity 夹具。

验证：go test ./internal/mem（反例对应的回归断言）。

---

## 必测项与断言点 {#test-assertions}

覆盖：快照不稳定时重试 ≤ 3 次并返回不稳定错误；含特殊字符路径打开到正确文件；全程无写（源库只读打开 + 指纹不变）；行值类型映射与大整数精度；Node 不可用告警每命令去重；Node 工具链缺失时 SQLite 夹具显式 skip 而 JSONL 测试照常。测试清单以 `core/internal/mem/sqlite*test.go` 为准。

验证：go test ./internal/mem。
