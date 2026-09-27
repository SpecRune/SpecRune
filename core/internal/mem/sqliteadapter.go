package mem

// =============================================================================
// SQLite 适配器公共件
// =============================================================================
//
// OpenCode / ZCode / Devin CLI 三个适配器共用这套东西：schema 契约校验、
// 结构化告警、单槽位缓存、以及「降级为空结果」的统一包装。
//
// 分工：平台文件只负责路径、表映射、对话清洗；这些公共件不再各写一份。

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// SQLiteWarningCopy 是一个平台的全部告警文案。
//
// 文案由各平台自带，因为「谁在写库」这种事只有平台自己说得清。
type SQLiteWarningCopy struct {
	UnreadableCode       string
	SnapshotUnstableCode string
	// SchemaUnsupportedCode 为空表示该平台没有「schema 不支持」这一档，
	// 结构不匹配会退化成 UnreadableCode（ZCode 就是这么处理的）。
	SchemaUnsupportedCode string

	WritingMessage     func(dbPath string) string
	UnreadableMessage  func(dbPath string, err error) string
	UnsupportedMessage func(dbPath string, err error) string
}

// PushSQLiteWarning 记录一次降级。同一种情况每次命令只记一条。
func PushSQLiteWarning(w *Warnings, dbPath string, err error, copy SQLiteWarningCopy) {
	code := copy.UnreadableCode
	switch {
	case AsSQLiteUnstable(err):
		code = copy.SnapshotUnstableCode
	case AsSQLiteSchema(err) && copy.SchemaUnsupportedCode != "":
		code = copy.SchemaUnsupportedCode
	}
	if w.Has(code) {
		return
	}

	var message string
	switch {
	case copy.SnapshotUnstableCode != "" && code == copy.SnapshotUnstableCode:
		message = copy.WritingMessage(dbPath)
	case copy.SchemaUnsupportedCode != "" && code == copy.SchemaUnsupportedCode:
		if copy.UnsupportedMessage != nil {
			message = copy.UnsupportedMessage(dbPath, err)
		} else {
			message = copy.UnreadableMessage(dbPath, err)
		}
	default:
		message = copy.UnreadableMessage(dbPath, err)
	}
	w.Add(code, message)
}

// -----------------------------------------------------------------------------
// Schema 契约
// -----------------------------------------------------------------------------

var sqliteLineCommentRe = regexp.MustCompile(`--[^\n]*`)

// StripSQLLineComments 去掉 `-- 行注释`。
//
// 不这么做的话，「逗号在上一行末尾」那种列定义排版（Devin CLI 的真实 schema
// 就是那样写的）会让下一列的名字被注释吞掉，从而误判成缺列。
func StripSQLLineComments(sql string) string {
	return sqliteLineCommentRe.ReplaceAllString(sql, " ")
}

var declaresColumnReCache sync.Map // string -> *regexp.Regexp

func declaresColumnRe(name string) *regexp.Regexp {
	if cached, ok := declaresColumnReCache.Load(name); ok {
		return cached.(*regexp.Regexp)
	}
	// 反引号没法放进 Go 的原始字符串字面量，所以这里用双引号串。
	pattern := "(?i)(?:\\(|,)\\s*[\"`\\[]?" + name + "(?:[\"`\\]]|\\b)"
	re := regexp.MustCompile(pattern)
	declaresColumnReCache.Store(name, re)
	return re
}

// DeclaresColumn 报告 `CREATE TABLE` 语句里是否声明了这个名字的列。
func DeclaresColumn(table SQLiteTableInfo, name string) bool {
	return declaresColumnRe(name).MatchString(StripSQLLineComments(table.SQL))
}

// RequireColumns 校验若干列都存在，缺任何一个都算结构不匹配。
func RequireColumns(table SQLiteTableInfo, names []string) error {
	var missing []string
	for _, name := range names {
		if !DeclaresColumn(table, name) {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return newSQLiteSchema(fmt.Sprintf(
			"table %s is missing column(s): %s", table.Name, strings.Join(missing, ", ")))
	}
	return nil
}

// RequireOneOfColumns 在若干候选列名里挑第一个存在的并返回；都不存在即报错。
//
// 用途是同一语义在不同版本里改过名（OpenCode 的 `directory` 曾叫 `cwd`）：
// 只要有一个能对上就照样能列，而不是整个平台读不出来。
func RequireOneOfColumns(table SQLiteTableInfo, candidates []string) (string, error) {
	for _, name := range candidates {
		if DeclaresColumn(table, name) {
			return name, nil
		}
	}
	return "", newSQLiteSchema(fmt.Sprintf(
		"table %s has none of the expected column(s): %s",
		table.Name, strings.Join(candidates, " / ")))
}

// RequireRowColumns 用**解出来的第一行**再确认一次列名。
//
// `CREATE TABLE` 的解析结果和实际行可能不一致（比如视图、改名过的旧库），
// 所以拿到行之后再核一遍。空结果集跳过——没有行就没有可核的东西。
func RequireRowColumns(rows []SQLiteRow, tableName string, names []string) error {
	if len(rows) == 0 {
		return nil
	}
	first := rows[0]
	var missing []string
	for _, name := range names {
		if _, ok := first[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return newSQLiteSchema(fmt.Sprintf(
			"table %s is missing column(s): %s", tableName, strings.Join(missing, ", ")))
	}
	return nil
}

// -----------------------------------------------------------------------------
// 统一包装
// -----------------------------------------------------------------------------

// WithSQLiteDB 打开 → 执行 → 关闭，任何 mem SQLite 失败都降级成 fallback 并
// 记一条告警。
//
// 库不存在时直接返回 fallback 且**不报警**：机器上没装这个平台是常态，不是问题。
func WithSQLiteDB[T any](
	dbPath string,
	warnings *Warnings,
	copy SQLiteWarningCopy,
	fallback T,
	run func(db *SQLiteReadOnly) (T, error),
) T {
	if !fileExists(dbPath) {
		return fallback
	}

	db, err := OpenSQLiteReadOnly(dbPath)
	if err != nil {
		// 未知错误也按「读不了」处理而不是往上冒：这是只读检索路径，一个平台
		// 读不出来不该让整条命令失败。错误原文会进 message，不会消失。
		PushSQLiteWarning(warnings, dbPath, err, copy)
		return fallback
	}
	defer func() { _ = db.Close() }()

	value, err := run(db)
	if err != nil {
		PushSQLiteWarning(warnings, dbPath, err, copy)
		return fallback
	}
	return value
}

// sqlitePreparedStore 是单槽位缓存：搜索一条命令里整库只加载一次，随后的
// extract / context 只要路径相同就直接复用。
type sqlitePreparedStore[T any] struct {
	dbPath string
	store  T
	has    bool
}

func (s *sqlitePreparedStore[T]) prepare(dbPath string, load func() T) {
	s.dbPath = dbPath
	s.store = load()
	s.has = true
}

func (s *sqlitePreparedStore[T]) release() {
	var zero T
	s.dbPath = ""
	s.store = zero
	s.has = false
}

func (s *sqlitePreparedStore[T]) get(dbPath string) (T, bool) {
	if s.has && s.dbPath == dbPath {
		return s.store, true
	}
	var zero T
	return zero, false
}
