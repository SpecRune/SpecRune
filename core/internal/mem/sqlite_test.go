package mem

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newTestDB 建一个 SQLite 库并执行给定的语句。
func newTestDB(t *testing.T, name string, statements ...string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	createSQLiteDB(t, path, statements...)
	return path
}

// 三个 SQLite 宿主的读取契约（req:core/memory-hosts-sqlite#sqlite-hosts）：表/列/页校验、
// WAL 可见性与降级都在这里锁死。
func TestSQLiteScanTableValueTypes(t *testing.T) {
	path := newTestDB(t, "vals.db",
		`CREATE TABLE t(
			id TEXT, n INTEGER, r REAL, s TEXT, b BLOB, z TEXT, big INTEGER
		)`,
		`INSERT INTO t VALUES('a', 42, 1.5, 'text', x'0102', NULL, 9007199254740993)`,
	)

	db, err := OpenSQLiteReadOnly(path)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly: %v", err)
	}
	defer func() { _ = db.Close() }()

	rows, err := db.ScanTable("t")
	if err != nil {
		t.Fatalf("ScanTable: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	row := rows[0]

	// INTEGER 必须变成 float64：上游解出的是 JS 的 number，
	// 而 `typeof row.time_created === "number"` 这类判断全靠它。
	if v, ok := row["n"].(float64); !ok || v != 42 {
		t.Errorf(`row["n"] = %#v, want float64(42)`, row["n"])
	}
	if v, ok := row["r"].(float64); !ok || v != 1.5 {
		t.Errorf(`row["r"] = %#v, want float64(1.5)`, row["r"])
	}
	if v, ok := row["id"].(string); !ok || v != "a" {
		t.Errorf(`row["id"] = %#v, want "a"`, row["id"])
	}
	if v, ok := row["s"].(string); !ok || v != "text" {
		t.Errorf(`row["s"] = %#v, want "text"`, row["s"])
	}
	if _, ok := row["z"]; !ok {
		t.Error(`row["z"] missing`)
	} else if row["z"] != nil {
		t.Errorf(`row["z"] = %#v, want nil`, row["z"])
	}
	if v, ok := row["b"].([]byte); !ok || len(v) != 2 || v[0] != 1 || v[1] != 2 {
		t.Errorf(`row["b"] = %#v, want []byte{1,2}`, row["b"])
	}
	// 2^53+1 无法精确表示，上游（JS number）同样会取到 2^53。行为一致即可。
	if v, ok := row["big"].(float64); !ok || v != 9007199254740992 {
		t.Errorf(`row["big"] = %#v, want float64(9007199254740992)`, row["big"])
	}
}

// TestSQLiteSeesUncheckpointedWAL 是本层最要紧的一条：库还在 WAL 模式下运行、
// 写入尚未 checkpoint 时，只读读取必须能看到最新提交的数据。
//
// 曾经的候选方案 `immutable=1` 在这一条上会静默失败（返回陈旧快照甚至报
// 「表不存在」），所以专门锁住。
func TestSQLiteSeesUncheckpointedWAL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wal.db")

	// 写连接保持打开状态下断言，能保证 WAL 没有被 checkpoint 掉。
	startSQLiteWriter(t, path,
		"PRAGMA journal_mode=WAL",
		"CREATE TABLE t(id TEXT)",
		"INSERT INTO t VALUES('uncommitted-to-main')",
	)
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Skipf("no -wal file present, nothing to assert: %v", err)
	}

	db, err := OpenSQLiteReadOnly(path)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly: %v", err)
	}
	defer func() { _ = db.Close() }()

	rows, err := db.ScanTable("t")
	if err != nil {
		t.Fatalf("ScanTable: %v", err)
	}
	if len(rows) != 1 || rows[0]["id"] != "uncommitted-to-main" {
		t.Fatalf("WAL data not visible: %#v", rows)
	}
}

func TestSQLiteMissingTableAndRootPage(t *testing.T) {
	path := newTestDB(t, "tables.db",
		`CREATE TABLE present(id TEXT)`,
		`INSERT INTO present VALUES('x')`,
	)
	db, err := OpenSQLiteReadOnly(path)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly: %v", err)
	}
	defer func() { _ = db.Close() }()

	tables, err := db.ListTables()
	if err != nil {
		t.Fatalf("ListTables: %v", err)
	}
	if len(tables) != 1 || tables[0].Name != "present" {
		t.Fatalf("ListTables = %#v, want just %q", tables, "present")
	}
	if tables[0].RootPgno <= 0 {
		t.Errorf("RootPgno = %d, want > 0", tables[0].RootPgno)
	}
	if tables[0].SQL == "" {
		t.Error("SQL is empty; declaresColumn depends on it")
	}

	// FindTable 找不到就是结构不匹配（适配器据此报「schema 不支持」）。
	if _, err := db.FindTable("absent"); !AsSQLiteSchema(err) {
		t.Errorf("FindTable(absent) err = %v, want SQLiteSchemaError", err)
	}
	// ScanTable 找不到则安静返回空——「这个平台还没建这张表」不是故障。
	rows, err := db.ScanTable("absent")
	if err != nil {
		t.Errorf("ScanTable(absent) err = %v, want nil", err)
	}
	if len(rows) != 0 {
		t.Errorf("ScanTable(absent) = %#v, want empty", rows)
	}
}

func TestSQLiteScanTableWhereAndDiscard(t *testing.T) {
	path := newTestDB(t, "filter.db",
		`CREATE TABLE t(id TEXT, session_id TEXT)`,
		`INSERT INTO t VALUES('m1','s1')`,
		`INSERT INTO t VALUES('m2','s1')`,
		`INSERT INTO t VALUES('m3','s2')`,
	)
	db, err := OpenSQLiteReadOnly(path)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly: %v", err)
	}
	defer func() { _ = db.Close() }()

	rows, err := db.ScanTableWhere("t", func(row SQLiteRow) bool {
		return row["session_id"] == "s1"
	})
	if err != nil {
		t.Fatalf("ScanTableWhere: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}

	seen := 0
	if err := db.ScanAndDiscard("t", func(SQLiteRow) { seen++ }); err != nil {
		t.Fatalf("ScanAndDiscard: %v", err)
	}
	if seen != 3 {
		t.Errorf("visited %d rows, want 3", seen)
	}
	if _, err := db.FindTable("t"); err != nil {
		t.Fatalf("FindTable after scans: %v", err)
	}
}

// TestSQLiteSnapshotDriftDetected 验证「读到一半文件被改」能被抓住。
//
// 这条必须报「快照不稳定」而不是「读不了」——前者让用户等一会儿重试，
// 后者会让用户以为库坏了。
func TestSQLiteSnapshotDriftDetected(t *testing.T) {
	path := newTestDB(t, "drift.db",
		`CREATE TABLE t(id TEXT)`,
		`INSERT INTO t VALUES('a')`,
	)
	db, err := OpenSQLiteReadOnly(path)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly: %v", err)
	}
	defer func() { _ = db.Close() }()

	// 打开之后再动源文件，指纹就与打开时不一致了。
	execSQLite(t, path, "INSERT INTO t VALUES('b')")
	// 确保 size/mtime 确实变了（文件系统 mtime 粒度可能较粗）。
	if fi, err := os.Stat(path); err == nil {
		if db.stamp.sameAs(sqliteStamp{size: fi.Size(), modTime: fi.ModTime(), info: fi}) {
			t.Skip("file stamp did not change; mtime granularity too coarse on this FS")
		}
	}

	_, err = db.ListTables()
	if !AsSQLiteUnstable(err) {
		t.Fatalf("ListTables after external write = %v, want SQLiteSnapshotUnstableError", err)
	}
	if !AsSQLiteParse(err) {
		t.Error("SQLiteSnapshotUnstableError must also satisfy AsSQLiteParse (it is a parse failure subclass)")
	}
}

func TestSQLiteRejectsNonDatabaseFiles(t *testing.T) {
	dir := t.TempDir()

	t.Run("zero bytes", func(t *testing.T) {
		p := filepath.Join(dir, "empty.db")
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := OpenSQLiteReadOnly(p)
		if !AsSQLiteParse(err) {
			t.Fatalf("err = %v, want SQLiteParseError", err)
		}
		if AsSQLiteUnstable(err) {
			t.Error("a too-small file is not a snapshot-stability problem")
		}
	})

	t.Run("plain text", func(t *testing.T) {
		p := filepath.Join(dir, "text.db")
		if err := os.WriteFile(p, []byte(make([]byte, 200)), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := OpenSQLiteReadOnly(p)
		if !AsSQLiteParse(err) {
			t.Fatalf("err = %v, want SQLiteParseError", err)
		}
	})

	t.Run("missing", func(t *testing.T) {
		_, err := OpenSQLiteReadOnly(filepath.Join(dir, "nope.db"))
		if !AsSQLiteParse(err) {
			t.Fatalf("err = %v, want SQLiteParseError", err)
		}
	})
}

func TestSQLiteRejectsBadMagicAndPageSize(t *testing.T) {
	dir := t.TempDir()

	// 正确的魔数 + 非法页大小（不是 2 的幂）。
	bad := make([]byte, sqliteDBHeaderSize+8)
	copy(bad, "SQLite format 3\x00")
	bad[16], bad[17] = 0x00, 0x03 // page size 3
	p := filepath.Join(dir, "pagesize.db")
	if err := os.WriteFile(p, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := OpenSQLiteReadOnly(p)
	if !AsSQLiteParse(err) {
		t.Fatalf("err = %v, want SQLiteParseError", err)
	}
	if !strings.Contains(err.Error(), "invalid page size") {
		t.Errorf("err = %q, want it to mention the page size", err.Error())
	}
}

func TestSQLiteDeclaresColumn(t *testing.T) {
	cases := []struct {
		name  string
		sql   string
		col   string
		want  bool
		notes string
	}{
		{"simple", `CREATE TABLE t(id TEXT, session_id TEXT)`, "session_id", true, ""},
		{"first", `CREATE TABLE t(id TEXT)`, "id", true, ""},
		{"absent", `CREATE TABLE t(id TEXT)`, "title", false, ""},
		{"quoted", `CREATE TABLE t("session_id" TEXT)`, "session_id", true, ""},
		{"backtick", "CREATE TABLE t(`session_id` TEXT)", "session_id", true, ""},
		{"bracket", `CREATE TABLE t([session_id] TEXT)`, "session_id", true, ""},
		{"type-only-no-match", `CREATE TABLE t(session_id_counter INTEGER)`, "session_id", false,
			"名字前缀相同但不是一个词，\\b 要挡住"},
		{
			"devin-style-line-comment",
			"CREATE TABLE t(\n  id TEXT,\n  -- session_id TEXT,\n  data TEXT\n)",
			"session_id", false,
			"注释掉的列不算声明",
		},
		{
			"comment-hiding-next-column",
			"CREATE TABLE t(\n  id TEXT -- the id\n  ,session_id TEXT\n)",
			"session_id", true,
			"注释把逗号挤到行首时仍要认出下一列",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DeclaresColumn(SQLiteTableInfo{Name: "t", SQL: tc.sql}, tc.col)
			if got != tc.want {
				t.Fatalf("DeclaresColumn(%q) = %v, want %v (%s)", tc.col, got, tc.want, tc.notes)
			}
		})
	}
}

func TestSQLiteRequireColumns(t *testing.T) {
	table := SQLiteTableInfo{Name: "message", SQL: `CREATE TABLE message(id TEXT, session_id TEXT, data TEXT)`}

	if err := RequireColumns(table, []string{"id", "data"}); err != nil {
		t.Fatalf("RequireColumns: %v", err)
	}
	err := RequireColumns(table, []string{"id", "role"})
	if !AsSQLiteSchema(err) {
		t.Fatalf("err = %v, want SQLiteSchemaError", err)
	}
	if !strings.Contains(err.Error(), "missing column(s): role") {
		t.Errorf("err = %q, want it to name the missing column", err.Error())
	}

	// 候选列名按优先级取第一个存在的。
	got, err := RequireOneOfColumns(table, []string{"cwd", "session_id", "id"})
	if err != nil {
		t.Fatalf("RequireOneOfColumns: %v", err)
	}
	if got != "session_id" {
		t.Errorf("RequireOneOfColumns = %q, want %q", got, "session_id")
	}
	if _, err := RequireOneOfColumns(table, []string{"cwd", "directory"}); !AsSQLiteSchema(err) {
		t.Fatalf("err = %v, want SQLiteSchemaError", err)
	}
}

func TestSQLiteRequireRowColumns(t *testing.T) {
	rows := []SQLiteRow{{"id": "a", "session_id": "s"}}
	if err := RequireRowColumns(rows, "message", []string{"id", "session_id"}); err != nil {
		t.Fatalf("RequireRowColumns: %v", err)
	}
	if err := RequireRowColumns(rows, "message", []string{"data"}); !AsSQLiteSchema(err) {
		t.Fatalf("err = %v, want SQLiteSchemaError", err)
	}
	// 空结果集没有可核的东西。
	if err := RequireRowColumns(nil, "message", []string{"data"}); err != nil {
		t.Fatalf("empty rows should pass, got %v", err)
	}
}

// TestSQLiteBridgeQuotesIdentifiers 验证表名的双引号转义藏在桥接层：带引号或
// 空格的表名必须能按原名扫描出来。
func TestSQLiteBridgeQuotesIdentifiers(t *testing.T) {
	path := newTestDB(t, "idents.db",
		`CREATE TABLE "we""ird"(id TEXT)`,
		`INSERT INTO "we""ird" VALUES('q')`,
		`CREATE TABLE "with space"(id TEXT)`,
		`INSERT INTO "with space" VALUES('s')`,
	)
	db, err := OpenSQLiteReadOnly(path)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly: %v", err)
	}
	defer func() { _ = db.Close() }()
	for table, want := range map[string]string{`we"ird`: "q", "with space": "s"} {
		rows, err := db.ScanTable(table)
		if err != nil {
			t.Fatalf("ScanTable(%q): %v", table, err)
		}
		if len(rows) != 1 || rows[0]["id"] != want {
			t.Errorf("ScanTable(%q) = %#v, want id=%q", table, rows, want)
		}
	}
}

// TestSQLiteBridgePathSpecialCharacters 验证路径按原样交给 Node，不再经过 DSN
// 的 URI 解析：路径里带 `#` `%` `?`（平台允许时）的库必须读到正确文件。
func TestSQLiteBridgePathSpecialCharacters(t *testing.T) {
	for _, name := range []string{"hash#tag.db", "pct%20x.db", "query?x.db"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			plain := filepath.Join(dir, "plain.db")
			createSQLiteDB(t, plain, `CREATE TABLE t(id TEXT)`, `INSERT INTO t VALUES('found')`)

			path := filepath.Join(dir, name)
			if err := os.Rename(plain, path); err != nil {
				t.Skipf("filesystem rejects %q in filenames: %v", name, err)
			}
			reader, err := OpenSQLiteReadOnly(path)
			if err != nil {
				t.Fatalf("OpenSQLiteReadOnly: %v", err)
			}
			defer func() { _ = reader.Close() }()
			rows, err := reader.ScanTable("t")
			if err != nil {
				t.Fatalf("ScanTable: %v", err)
			}
			if len(rows) != 1 || rows[0]["id"] != "found" {
				t.Fatalf("read the wrong file: %#v", rows)
			}
		})
	}
}

func TestWithSQLiteDBMissingFileIsSilent(t *testing.T) {
	var warnings Warnings
	copy := SQLiteWarningCopy{
		UnreadableCode:       "x-unreadable",
		SnapshotUnstableCode: "x-unstable",
		WritingMessage:       func(string) string { return "writing" },
		UnreadableMessage:    func(p string, err error) string { return "unreadable: " + err.Error() },
	}
	got := WithSQLiteDB(filepath.Join(t.TempDir(), "nope.db"), &warnings, copy, "fallback",
		func(*SQLiteReadOnly) (string, error) { return "ran", nil })
	if got != "fallback" {
		t.Errorf("got %q, want fallback", got)
	}
	if len(warnings.List()) != 0 {
		t.Errorf("missing file must not warn, got %#v", warnings.List())
	}
}

func TestWithSQLiteDBDegradesAndWarnsOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.db")
	// 够长但魔数不对 → 读不了。
	if err := os.WriteFile(path, make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}

	var warnings Warnings
	copy := SQLiteWarningCopy{
		UnreadableCode:       "x-unreadable",
		SnapshotUnstableCode: "x-unstable",
		WritingMessage:       func(string) string { return "writing" },
		UnreadableMessage:    func(p string, err error) string { return "unreadable: " + err.Error() },
	}
	run := func(*SQLiteReadOnly) (string, error) { return "ran", nil }
	for range 3 {
		if got := WithSQLiteDB(path, &warnings, copy, "fallback", run); got != "fallback" {
			t.Fatalf("got %q, want fallback", got)
		}
	}
	if n := len(warnings.List()); n != 1 {
		t.Fatalf("got %d warnings, want 1 (deduped by code): %#v", n, warnings.List())
	}
	if warnings.List()[0].Code != "x-unreadable" {
		t.Errorf("code = %q, want x-unreadable", warnings.List()[0].Code)
	}
	if !strings.Contains(warnings.List()[0].Message, "unreadable: ") {
		t.Errorf("message = %q, want the unreadable copy", warnings.List()[0].Message)
	}
}

func TestDetectSQLiteNodeMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	status := detectSQLiteNode()
	if status.err == nil {
		t.Fatalf("detectSQLiteNode with empty PATH = %q, want error", status.path)
	}
	if !AsSQLiteNodeUnavailable(status.err) {
		t.Errorf("err = %v, want sqliteNodeUnavailableError", status.err)
	}
}

func TestWithSQLiteDBNodeUnavailableDegradesAndWarnsOnce(t *testing.T) {
	path := newTestDB(t, "valid.db",
		`CREATE TABLE t(id TEXT)`,
		`INSERT INTO t VALUES('x')`,
	)

	old := sqliteNodeProbe
	t.Cleanup(func() { sqliteNodeProbe = old })
	sqliteNodeProbe = func() sqliteNodeStatus {
		return sqliteNodeStatus{err: &sqliteNodeUnavailableError{reason: "test node missing"}}
	}

	var warnings Warnings
	copy := SQLiteWarningCopy{
		UnreadableCode:       "x-unreadable",
		SnapshotUnstableCode: "x-unstable",
		WritingMessage:       func(string) string { return "writing" },
		UnreadableMessage:    func(p string, err error) string { return "unreadable: " + err.Error() },
	}
	run := func(*SQLiteReadOnly) (string, error) { return "ran", nil }
	for range 3 {
		if got := WithSQLiteDB(path, &warnings, copy, "fallback", run); got != "fallback" {
			t.Fatalf("got %q, want fallback", got)
		}
	}
	list := warnings.List()
	if len(list) != 1 {
		t.Fatalf("got %d warnings, want 1: %#v", len(list), list)
	}
	if list[0].Code != sqliteNodeUnavailableWarningCode {
		t.Errorf("code = %q, want %q", list[0].Code, sqliteNodeUnavailableWarningCode)
	}
	if !strings.Contains(list[0].Message, "Node.js 22.13+") {
		t.Errorf("message = %q, want Node.js 22.13+ hint", list[0].Message)
	}
}

func TestSQLiteOpenViaTempCopyReadsWAL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wal.db")
	startSQLiteWriter(t, path,
		"PRAGMA journal_mode=WAL",
		"CREATE TABLE t(id TEXT)",
		"INSERT INTO t VALUES('from-wal')",
	)
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Skipf("no -wal file present, nothing to assert: %v", err)
	}

	bridge, cleanup, err := openViaTempCopy(path)
	if err != nil {
		t.Fatalf("openViaTempCopy: %v", err)
	}
	defer cleanup()
	if err := bridge.probe(); err != nil {
		t.Fatalf("probe on temp copy: %v", err)
	}
	var rows []SQLiteRow
	if err := bridge.scanTable("t", func(row SQLiteRow) { rows = append(rows, row) }); err != nil {
		t.Fatalf("scan temp copy: %v", err)
	}
	if len(rows) != 1 || rows[0]["id"] != "from-wal" {
		t.Fatalf("temp copy rows = %#v, want one 'from-wal'", rows)
	}
}

func TestSQLiteBridgeErrorClassification(t *testing.T) {
	cases := []struct {
		name     string
		code     int
		unstable bool
	}{
		{"busy", sqlitePrimaryBusy, true},
		{"locked", sqlitePrimaryLocked, true},
		{"corrupt", sqlitePrimaryCorrupt, false},
		{"notadb", sqlitePrimaryNotADB, false},
		{"cantopen", sqlitePrimaryCantOpen, false},
		{"readonly", sqlitePrimaryReadonly, false},
		{"ioerr", sqlitePrimaryIOErr, false},
		{"error", sqlitePrimaryError, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := classifySQLiteOpenError("x.db", &sqliteBridgeError{
				code: tc.code, errstr: "errstr", message: "message",
			})
			if !AsSQLiteParse(err) {
				t.Fatalf("classify(%d) = %v, want SQLiteParseError", tc.code, err)
			}
			if got := AsSQLiteUnstable(err); got != tc.unstable {
				t.Fatalf("classify(%d) unstable = %v, want %v", tc.code, got, tc.unstable)
			}
		})
	}
}

func TestSQLiteBridgeScanErrorCarriesCode(t *testing.T) {
	path := newTestDB(t, "scan-err.db", `CREATE TABLE present(id TEXT)`)
	db, err := OpenSQLiteReadOnly(path)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly: %v", err)
	}
	defer func() { _ = db.Close() }()
	if err := db.db.scanTable("absent", nil); err == nil {
		t.Fatal("scanTable(absent) = nil, want SQLite error")
	} else if primaryCodeOf(err) != sqlitePrimaryError {
		t.Fatalf("scanTable(absent) err = %v (code %d), want SQLITE_ERROR (%d)", err, primaryCodeOf(err), sqlitePrimaryError)
	}
}

func TestDecodeBridgeRowValues(t *testing.T) {
	row, err := decodeBridgeRow(map[string]any{
		"plain": "text",
		"n":     float64(42),
		"z":     nil,
		"b":     map[string]any{"$blob": "AQI="},
		"inf":   map[string]any{"$float": "Infinity"},
		"nan":   map[string]any{"$float": "NaN"},
	})
	if err != nil {
		t.Fatalf("decodeBridgeRow: %v", err)
	}
	if row["plain"] != "text" || row["n"] != float64(42) || row["z"] != nil {
		t.Fatalf("unexpected scalar decode: %#v", row)
	}
	if got, ok := row["b"].([]byte); !ok || len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("blob = %#v, want []byte{1,2}", row["b"])
	}
	if got, ok := row["inf"].(float64); !ok || !math.IsInf(got, 1) {
		t.Fatalf("inf = %#v", row["inf"])
	}
	if got, ok := row["nan"].(float64); !ok || !math.IsNaN(got) {
		t.Fatalf("nan = %#v", row["nan"])
	}
	if _, err := decodeBridgeRow(map[string]any{"b": map[string]any{"$blob": "***"}}); err == nil {
		t.Fatal("invalid base64 blob should error")
	}
}

func TestSQLitePreparedStore(t *testing.T) {
	var store sqlitePreparedStore[string]
	if _, ok := store.get("/a"); ok {
		t.Error("empty store should miss")
	}
	store.prepare("/a", func() string { return "stored" })
	if v, ok := store.get("/a"); !ok || v != "stored" {
		t.Errorf("get(/a) = %q,%v want stored,true", v, ok)
	}
	// 不同路径必须落空，否则会拿另一个平台的库去回答。
	if _, ok := store.get("/b"); ok {
		t.Error("get(/b) must miss")
	}
	store.release()
	if _, ok := store.get("/a"); ok {
		t.Error("released store must miss")
	}
}
