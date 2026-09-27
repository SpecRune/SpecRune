package mem

// =============================================================================
// 只读 SQLite 读取器
// =============================================================================
//
// 三个平台的会话库是 SQLite（OpenCode / ZCode / Devin CLI），而且都跑在 WAL
// 模式下、通常**还开着一个写连接**。这决定了读取策略：
//
//   - **必须能看到未 checkpoint 的数据**。WAL 里可能躺着刚提交的整段对话，
//     此刻 `-wal` 还没合并回主库。用 `immutable=1` 会静默忽略 WAL、返回陈旧
//     快照（实测：同一时刻 `mode=ro` 读到 2 行，`immutable=1` 直接报「表不存在」），
//     所以这里一律用 `mode=ro`。
//
//   - **必须永不写源库**。不给源库加锁、不做 checkpoint、不覆写。
//
//   - **快照必须自洽**。读之前/之后分别取主库与 `-wal` 的文件指纹，不一致就
//     整轮重来（最多 3 次），再不行就报「快照不稳定」——这与「文件损坏」是
//     两种不同的失败，调用方要给出不同的提示（一个是「稍后重试」，一个是
//     「读不了」）。
//
// 上游是手写 SQLite 文件格式解析器（含 WAL 重放，1149 行）来实现这三点。这里
// 换成现代 SQLite 驱动，理由是行为等价而上游的解析器是纯粹的实现负担：真正的
// SQLite 引擎天然满足前两点，第三点用文件指纹补上。
//
// 唯一的能力落差：源库所在目录不可写、又没有 `-shm` 时，只读连接无法自建
// `-shm` 从而读不了 WAL。上游的进程内重放没有这个限制。为此留了临时副本兜底
// （见 openViaTempCopy）——只复制、绝不回写。

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SQLite 原始结果码（sqlite3.h 的稳定 ABI）。扩展码的低 8 位是主码。
const (
	sqlitePrimaryError      = 1  // SQLITE_ERROR
	sqlitePrimaryBusy       = 5  // SQLITE_BUSY
	sqlitePrimaryLocked     = 6  // SQLITE_LOCKED
	sqlitePrimaryReadonly   = 8  // SQLITE_READONLY
	sqlitePrimaryIOErr      = 10 // SQLITE_IOERR
	sqlitePrimaryCorrupt    = 11 // SQLITE_CORRUPT
	sqlitePrimaryCantOpen   = 14 // SQLITE_CANTOPEN
	sqlitePrimaryNotADB     = 26 // SQLITE_NOTADB
	sqlitePrimaryCodeMask   = 0xff
	sqliteSnapshotAttempts  = 3
	sqliteDBHeaderSize      = 100
	sqliteHeaderMagicPrefix = "SQLite format 3"
)

// SQLiteRow 是一行，按列名取值。
//
// 值的形态与上游保持一致：NULL → nil，INTEGER / REAL → float64（对应 JS 的
// `number`），TEXT → string，BLOB → []byte。
type SQLiteRow = map[string]any

// SQLiteTableInfo 是一张表在 sqlite_master 里的登记项。
type SQLiteTableInfo struct {
	Name     string
	RootPgno int
	// SQL 是原始的 `CREATE TABLE` 语句，用来判断某列是否存在。
	SQL string
}

// SQLiteParseError 是所有 mem SQLite 失败的基础类型：文件结构不对、读不了、
// 快照不稳。
//
// 适配器应当接住它并降级成空结果，而不是让整条命令崩掉。
type SQLiteParseError struct {
	Message string
	Cause   error
}

func (e *SQLiteParseError) Error() string { return e.Message }
func (e *SQLiteParseError) Unwrap() error { return e.Cause }

// SQLiteSnapshotUnstableError 表示三轮快照都无法确认一致性。
//
// 与「库损坏」刻意区分开：调用方不能解析一个自己无法验证一致性的快照。
type SQLiteSnapshotUnstableError struct {
	*SQLiteParseError
}

// Unwrap 显式指向内嵌的解析错误。
//
// 必须手写：匿名字段会把 `(*SQLiteParseError).Unwrap` 一起提升上来，于是
// `errors.As(err, **SQLiteParseError)` 会走成 `e.Cause` 而**永远匹配不到**
// 内嵌的那个解析错误本身——子类型就退不出父类型了。显式声明同名方法覆盖掉
// 提升的那一个，链条才是 [unstable → parse → cause]。
func (e *SQLiteSnapshotUnstableError) Unwrap() error { return e.SQLiteParseError }

// SQLiteSchemaError 表示表或列与预期不符（不是文件截断，而是版本不匹配）。
type SQLiteSchemaError struct {
	*SQLiteParseError
}

// Unwrap 显式指向内嵌的解析错误，理由同 SQLiteSnapshotUnstableError。
func (e *SQLiteSchemaError) Unwrap() error { return e.SQLiteParseError }

// 这三个构造器把消息文本固定下来——它们会原样出现在用户看到的告警里。

func newSQLiteParse(msg string) *SQLiteParseError {
	return &SQLiteParseError{Message: msg}
}

func newSQLiteParseCause(msg string, cause error) *SQLiteParseError {
	return &SQLiteParseError{Message: msg, Cause: cause}
}

func newSQLiteUnstable(mainPath string) *SQLiteSnapshotUnstableError {
	return &SQLiteSnapshotUnstableError{&SQLiteParseError{
		Message: "SQLite main/WAL files changed while capturing a read snapshot: " + mainPath,
	}}
}

func newSQLiteSchema(msg string) *SQLiteSchemaError {
	return &SQLiteSchemaError{&SQLiteParseError{Message: msg}}
}

// AsSQLiteUnstable 报告 err 是否为「快照不稳定」。
func AsSQLiteUnstable(err error) bool {
	var target *SQLiteSnapshotUnstableError
	return errors.As(err, &target)
}

// AsSQLiteSchema 报告 err 是否为「表/列不匹配」。
func AsSQLiteSchema(err error) bool {
	var target *SQLiteSchemaError
	return errors.As(err, &target)
}

// AsSQLiteParse 报告 err 是否属于 mem 的 SQLite 失败族。
func AsSQLiteParse(err error) bool {
	var target *SQLiteParseError
	return errors.As(err, &target)
}

// -----------------------------------------------------------------------------
// 文件指纹
// -----------------------------------------------------------------------------

// sqliteStamp 是判断「读的过程中文件有没有被动过」的依据。
//
// 对应上游比较的 (size, mtimeMs, ctimeMs, dev, ino)。Go 没有可移植的 ctime，
// 但 `os.SameFile` 在 Unix 上比 dev+ino、在 Windows 上比卷序列号+文件索引，
// 覆盖了「文件被同名替换」这一类，比单纯比 size+mtime 更严。
type sqliteStamp struct {
	size    int64
	modTime time.Time
	info    os.FileInfo
}

func statSQLiteStamp(path string) (sqliteStamp, bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return sqliteStamp{}, false
	}
	return sqliteStamp{size: fi.Size(), modTime: fi.ModTime(), info: fi}, true
}

func (s sqliteStamp) sameAs(o sqliteStamp) bool {
	if s.info == nil || o.info == nil {
		return s.info == nil && o.info == nil
	}
	return s.size == o.size && s.modTime.Equal(o.modTime) && os.SameFile(s.info, o.info)
}

// -----------------------------------------------------------------------------
// 打开
// -----------------------------------------------------------------------------

// SQLiteReadOnly 是一个只读的 SQLite 句柄。
type SQLiteReadOnly struct {
	db     *sql.DB
	dbPath string
	closed bool
	stamp  sqliteStamp
	// cleanup 在临时副本兜底时负责删除副本目录。
	cleanup func()
}

// DSN 里需要转义的字符。
//
// `file:` 开头的 DSN 会被原样交给 SQLite 自己的 URI 解析器（驱动只是把整串透传），
// 而 SQLite 会对路径做百分号解码，并把 `?` 当查询分隔符、`#` 当路径终止符。
// 所以 `%` `?` `#` 必须转义，否则含这些字符的路径会指向别的文件——实测
// `hash#tag.db` 不转义时会静默打开一个叫 `hash` 的空库并报「表不存在」。
// 空格与 `&` 实测无需转义。
var sqliteDSNEscaper = strings.NewReplacer(
	"%", "%25",
	"?", "%3F",
	"#", "%23",
)

func sqliteReadOnlyDSN(mainPath string) string {
	slashed := strings.ReplaceAll(mainPath, "\\", "/")
	return "file:" + sqliteDSNEscaper.Replace(slashed) + "?mode=ro"
}

// OpenSQLiteReadOnly 以只读方式打开一个 SQLite 文件。
//
// 打开前先自己校验文件头：非 SQLite 文件、0 字节文件、被截断的文件都在这里
// 就被归为「读不了」，而不是等驱动报一句 `no such table` 再被误判成「表结构
// 不支持」——上游的解析器也是先看头 100 字节。
//
// 三轮尝试：每轮取文件指纹 → 打开 → 强制读一次 sqlite_master（顺带把
// 结构性损坏暴露出来）→ 再取指纹，不一致就重开。
func OpenSQLiteReadOnly(mainPath string) (*SQLiteReadOnly, error) {
	walPath := mainPath + "-wal"

	var lastErr error
	for range sqliteSnapshotAttempts {
		before, ok := statSQLiteStamp(mainPath)
		if !ok {
			return nil, newSQLiteParse("cannot read db file: " + mainPath)
		}
		if before.size < sqliteDBHeaderSize {
			return nil, newSQLiteParse("db file too small: " + mainPath)
		}
		if err := validateSQLiteHeader(mainPath); err != nil {
			return nil, err
		}
		walBefore, _ := statSQLiteStamp(walPath)

		db, cleanup, err := openSQLiteHandle(mainPath)
		if err != nil {
			// 打不开有两种可能：源目录不可写导致读不了 WAL（上游的进程内
			// 重放没有这个限制），或文件本身有问题。前者用临时副本兜底。
			if primaryCodeOf(err) == sqlitePrimaryCantOpen && fileExists(walPath) {
				db, cleanup, err = openViaTempCopy(mainPath)
			}
			if err != nil {
				return nil, classifySQLiteOpenError(mainPath, err)
			}
		}

		// 这次读会真正碰到库页：文件损坏（SQLITE_CORRUPT / NOTADB）在这里暴露。
		var probe int
		probeErr := db.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&probe)
		if probeErr != nil {
			cleanup()
			mapped := classifySQLiteOpenError(mainPath, probeErr)
			if AsSQLiteUnstable(mapped) {
				lastErr = mapped
				continue
			}
			return nil, mapped
		}

		after, ok := statSQLiteStamp(mainPath)
		walAfter, _ := statSQLiteStamp(walPath)
		if !ok || !before.sameAs(after) || !walBefore.sameAs(walAfter) {
			cleanup()
			lastErr = newSQLiteUnstable(mainPath)
			continue
		}

		return &SQLiteReadOnly{db: db, dbPath: mainPath, stamp: after, cleanup: cleanup}, nil
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return nil, newSQLiteParse("cannot capture SQLite snapshot: " + mainPath)
}

func validateSQLiteHeader(mainPath string) error {
	f, err := os.Open(mainPath)
	if err != nil {
		return newSQLiteParseCause("cannot read db file: "+mainPath, err)
	}
	defer func() { _ = f.Close() }()

	head := make([]byte, sqliteDBHeaderSize)
	if _, err := io.ReadFull(f, head); err != nil {
		return newSQLiteParseCause("cannot read db file: "+mainPath, err)
	}
	// 魔数 "SQLite format 3\0"：注意第 4 个字母是小写 i。
	if string(head[:len(sqliteHeaderMagicPrefix)]) != sqliteHeaderMagicPrefix {
		return newSQLiteParse("not a SQLite database (bad magic)")
	}
	if head[15] != 0 {
		return newSQLiteParse("not a SQLite database (bad magic)")
	}
	// 页大小：0x0001 表示 65536，其余必须是 512..32768 的 2 的幂。
	ps := int(head[16])<<8 | int(head[17])
	pageSize := ps
	if ps == 1 {
		pageSize = 65536
	}
	if pageSize < 512 || pageSize&(pageSize-1) != 0 {
		return newSQLiteParse(fmt.Sprintf("invalid page size %d", pageSize))
	}
	return nil
}

func openSQLiteHandle(mainPath string) (*sql.DB, func(), error) {
	db, err := sql.Open("sqlite", sqliteReadOnlyDSN(mainPath))
	if err != nil {
		return nil, nil, err
	}
	// 一个连接足够，也让「同一个句柄内」的读都落在同一份快照上。
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return db, func() { _ = db.Close() }, nil
}

// openViaTempCopy 把 db/-wal/-shm 复制到临时目录后再只读打开。
//
// 只在「源目录不可写 + 存在未合并的 WAL」时才会走到这里：那种情况下 SQLite
// 建不出 `-shm`，读不到 WAL 里的新数据。复制的是副本，源库一律不动。
func openViaTempCopy(mainPath string) (*sql.DB, func(), error) {
	dir, err := os.MkdirTemp("", "specrune-mem-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }

	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := mainPath + suffix
		if !fileExists(src) {
			continue
		}
		if err := copyFileTo(filepath.Join(dir, "snapshot.db"+suffix), src); err != nil {
			cleanup()
			return nil, nil, err
		}
	}

	// 副本目录可写，用普通读写模式打开即可（依然不会碰源库）。
	copied := filepath.Join(dir, "snapshot.db")
	db, err := sql.Open("sqlite", copied)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		cleanup()
		return nil, nil, err
	}
	return db, func() {
		_ = db.Close()
		cleanup()
	}, nil
}

func copyFileTo(dst, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// primaryCodeOf 取 SQLite 错误的主结果码；不是 SQLite 错误时返回 -1。
// 不能换成 errors.AsType：它约束 T 满足 error，而这里只关心 Code()。
func primaryCodeOf(err error) int {
	var se interface{ Code() int }
	if errors.As(err, &se) {
		return se.Code() & sqlitePrimaryCodeMask
	}
	return -1
}

// classifySQLiteOpenError 把驱动错误翻译成 mem 的错误族。
//
// BUSY / LOCKED 归为「快照不稳定」——库正被写，稍后重试即可，这不是损坏。
// 其余（损坏、不是库、打不开、IO 错）都归为「读不了」。
func classifySQLiteOpenError(mainPath string, err error) error {
	code := primaryCodeOf(err)
	switch code {
	case sqlitePrimaryBusy, sqlitePrimaryLocked:
		return &SQLiteSnapshotUnstableError{&SQLiteParseError{
			Message: "SQLite main/WAL files changed while capturing a read snapshot: " + mainPath,
			Cause:   err,
		}}
	case sqlitePrimaryCorrupt, sqlitePrimaryNotADB, sqlitePrimaryCantOpen,
		sqlitePrimaryReadonly, sqlitePrimaryIOErr, sqlitePrimaryError:
		return newSQLiteParseCause("cannot read db file: "+mainPath, err)
	default:
		if err == nil {
			return nil
		}
		return newSQLiteParseCause("cannot read db file: "+mainPath, err)
	}
}

// -----------------------------------------------------------------------------
// 读取
// -----------------------------------------------------------------------------

// DBPath 返回该读取器打开的文件路径。
func (db *SQLiteReadOnly) DBPath() string { return db.dbPath }

// Close 释放句柄（含临时副本的清理）。
func (db *SQLiteReadOnly) Close() error {
	if db == nil || db.closed {
		return nil
	}
	db.closed = true
	err := db.db.Close()
	if db.cleanup != nil {
		db.cleanup()
	}
	return err
}

// readStable 在读取前后各校验一次文件指纹。
//
// 与上游同样的思路：读失败时先看文件是不是变了——是的话报「快照不稳定」而不是
// 「读失败」，因为这两种情况的处置完全不同。
func (db *SQLiteReadOnly) readStable(read func() error) error {
	if db == nil || db.closed {
		return newSQLiteParse("SQLite reader is closed")
	}
	readErr := read()

	after, ok := statSQLiteStamp(db.dbPath)
	if !ok || !db.stamp.sameAs(after) {
		return newSQLiteUnstable(db.dbPath)
	}
	if readErr == nil {
		return nil
	}
	if AsSQLiteUnstable(readErr) || AsSQLiteSchema(readErr) {
		return readErr
	}
	return newSQLiteParseCause("failed reading SQLite snapshot: "+db.dbPath, readErr)
}

// ListTables 从 sqlite_master 列出所有用户表。
func (db *SQLiteReadOnly) ListTables() ([]SQLiteTableInfo, error) {
	var out []SQLiteTableInfo
	err := db.readStable(func() error {
		rows, err := db.db.Query("SELECT name, rootpage, sql FROM sqlite_master WHERE type = 'table'")
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		var collected []SQLiteTableInfo
		for rows.Next() {
			var name string
			var rootpage sql.NullInt64
			var createSQL sql.NullString
			if err := rows.Scan(&name, &rootpage, &createSQL); err != nil {
				return err
			}
			collected = append(collected, SQLiteTableInfo{
				Name:     name,
				RootPgno: int(rootpage.Int64),
				SQL:      createSQL.String,
			})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		out = collected
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// FindTable 找一张表，找不到就是结构不匹配。
func (db *SQLiteReadOnly) FindTable(name string) (SQLiteTableInfo, error) {
	tables, err := db.ListTables()
	if err != nil {
		return SQLiteTableInfo{}, err
	}
	for _, t := range tables {
		if t.Name == name {
			return t, nil
		}
	}
	return SQLiteTableInfo{}, newSQLiteSchema("missing table: " + name)
}

// ScanTable 全表扫描并按列名组装行。表不存在时返回空切片（不报错），
// 结构性损坏才报错。
//
// 列名取自驱动的 `Columns()`，而不是像上游那样回头解析 `CREATE TABLE`——
// 真库的声明名与解析结果一致，而驱动的结果天然包含引号 / 关键字等各种写法。
// 上游在解析失败时会退回 `col0`、`col1` 这类占位键，这里不存在该分支。
//
// 只读且逐行解码后就地释放，不保留原始行。
func (db *SQLiteReadOnly) ScanTable(tableName string) ([]SQLiteRow, error) {
	return db.ScanTableWhere(tableName, nil)
}

// ScanTableWhere 与 ScanTable 相同，但只保留 pred 为真的行。
func (db *SQLiteReadOnly) ScanTableWhere(tableName string, pred func(SQLiteRow) bool) ([]SQLiteRow, error) {
	var out []SQLiteRow
	err := db.readStable(func() error {
		tables, err := db.ListTables()
		if err != nil {
			return err
		}
		found := false
		for _, t := range tables {
			if t.Name == tableName {
				found = true
				if t.RootPgno <= 0 {
					// 虚拟表等没有根页，扫不了。
					out = nil
					return nil
				}
				break
			}
		}
		if !found {
			out = nil
			return nil
		}

		rows, err := db.db.Query("SELECT * FROM " + quoteSQLiteIdent(tableName))
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()

		cols, err := rows.Columns()
		if err != nil {
			return err
		}
		var collected []SQLiteRow
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				return err
			}
			row := make(SQLiteRow, len(cols))
			for i, name := range cols {
				row[name] = normalizeSQLiteValue(values[i])
			}
			if pred == nil || pred(row) {
				collected = append(collected, row)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		out = collected
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ScanAndDiscard 逐行访问但一行都不保留。搜索路径上只关心否命中时用它，
// 免得把整张大表留在堆上。
func (db *SQLiteReadOnly) ScanAndDiscard(tableName string, visit func(SQLiteRow)) error {
	_, err := db.ScanTableWhere(tableName, func(row SQLiteRow) bool {
		visit(row)
		return false
	})
	return err
}

// normalizeSQLiteValue 把驱动的值收敛到与上游一致的 JS 语义。
//
// INTEGER 在 JS 里没有独立类型，上游解出的就是 `number`，所以 int64 要转
// float64——否则 `typeof row.time_created === "number"` 这类判断会全部落空。
// 超过 2^53 的整数转 float64 会丢精度，但上游同样丢，行为一致。
func normalizeSQLiteValue(v any) any {
	switch t := v.(type) {
	case int64:
		return float64(t)
	case int:
		return float64(t)
	default:
		return v
	}
}

// quoteSQLiteIdent 给标识符加双引号，内部的 `"` 用重复一次来转义。
func quoteSQLiteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
