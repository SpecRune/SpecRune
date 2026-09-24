package mem

// =============================================================================
// OpenCode 1.2+ 适配器
// =============================================================================
//
// OpenCode 把会话存在 XDG 数据目录下的 WAL 模式 SQLite 里
// （见 mem.go 的 opencodeDataDir / opencodeDBPath）。读三张表：
//
//	session  —— id / parent_id（子智能体链）/ title / directory（工作目录）/
//	            time_created / time_updated
//	message  —— id / session_id / time_created / data（JSON：{role, ...}）
//	part     —— message_id / session_id / time_created /
//	            data（JSON：{type: "text"|"tool"|"reasoning"|..., ...}）
//
// 全程只读：只做快照与解析，不打开写、不加锁、不做 checkpoint、不覆盖源库。

import (
	"sort"
)

const (
	opencodeSessionTable = "session"
	opencodeMessageTable = "message"
	opencodePartTable    = "part"
)

// opencodeParentIDKey 是会话表里指向父会话（派发它的那个会话）的列。
//
// 只有 OpenCode 有这一列——它是唯一带子智能体链的平台。`parent_id` 是
// session 表的列名，而不是 message/part 的。名字里的 ID 是为了和
// `part.parent_id`（工具调用链）区分开。
const opencodeParentIDKey = "parent_id"

// opencodeCwdColumns 是「工作目录」这一列被接受过的写法，按优先级排列。
//
// 现行 OpenCode 叫 `directory`；接受 `cwd` 是为了在改过名或更旧的库上仍然能
// 列出来，而不是直接读不出。
var opencodeCwdColumns = []string{"directory", "cwd"}

func opencodeWarnings() SQLiteWarningCopy {
	return SQLiteWarningCopy{
		UnreadableCode:        "opencode-db-unreadable",
		SnapshotUnstableCode:  "opencode-db-snapshot-unstable",
		SchemaUnsupportedCode: "opencode-db-schema-unsupported",
		WritingMessage: func(dbPath string) string {
			return "OpenCode is writing to its session database; retry in a moment (" + dbPath + ")"
		},
		UnreadableMessage: func(dbPath string, err error) string {
			return "cannot read OpenCode session database (" + dbPath + "): " + err.Error()
		},
		UnsupportedMessage: func(dbPath string, err error) string {
			return "unsupported OpenCode session schema (" + dbPath + "): " + err.Error()
		},
	}
}

// sortByTimeThenScan 先按时间，再按扫描位置。
//
// 扫描位置用来打破平局：同一毫秒写入的多行如果只按时间比，顺序会依赖排序是否
// 稳定，两次运行就可能给出不同的对话。
type sortableRow struct {
	timeCreated float64
	seq         int
}

func byTimeThenScan(a, b sortableRow) bool {
	if a.timeCreated != b.timeCreated {
		return a.timeCreated < b.timeCreated
	}
	return a.seq < b.seq
}

type opencodeMessageRow struct {
	ID          string
	TimeCreated float64
	// Seq 是扫描位置，只用于打破时间平局。
	Seq  int
	Role Role
}

type opencodePartRow struct {
	TimeCreated float64
	Seq         int
	Data        map[string]any
}

type opencodeSessionStore struct {
	MessagesBySession map[string][]opencodeMessageRow
	PartsByMsg        map[string][]opencodePartRow
}

func newOpencodeSessionStore() *opencodeSessionStore {
	return &opencodeSessionStore{
		MessagesBySession: map[string][]opencodeMessageRow{},
		PartsByMsg:        map[string][]opencodePartRow{},
	}
}

func opencodeBuildSessionStore(allMessages, allParts []SQLiteRow) *opencodeSessionStore {
	store := newOpencodeSessionStore()

	for i, row := range allMessages {
		sessionID, _ := row["session_id"].(string)
		id, _ := row["id"].(string)
		if sessionID == "" || id == "" {
			continue
		}
		data := parseChatMessage(row["data"])
		if data == nil {
			continue
		}
		role, ok := parseDialogueRole(data["role"])
		if !ok {
			continue
		}
		tc, _ := asFiniteNumber(row["time_created"])
		store.MessagesBySession[sessionID] = append(store.MessagesBySession[sessionID],
			opencodeMessageRow{ID: id, TimeCreated: tc, Seq: i, Role: role})
	}
	for id, list := range store.MessagesBySession {
		sort.Slice(list, func(a, b int) bool {
			return byTimeThenScan(
				sortableRow{list[a].TimeCreated, list[a].Seq},
				sortableRow{list[b].TimeCreated, list[b].Seq})
		})
		store.MessagesBySession[id] = list
	}

	for i, row := range allParts {
		msgID, _ := row["message_id"].(string)
		if msgID == "" {
			continue
		}
		data := parseChatMessage(row["data"])
		if data == nil {
			continue
		}
		tc, _ := asFiniteNumber(row["time_created"])
		store.PartsByMsg[msgID] = append(store.PartsByMsg[msgID],
			opencodePartRow{TimeCreated: tc, Seq: i, Data: data})
	}
	for id, list := range store.PartsByMsg {
		sort.Slice(list, func(a, b int) bool {
			return byTimeThenScan(
				sortableRow{list[a].TimeCreated, list[a].Seq},
				sortableRow{list[b].TimeCreated, list[b].Seq})
		})
		store.PartsByMsg[id] = list
	}

	return store
}

// opencodeScanMessagesAndParts 校验 message / part 两张表，返回所选行组装成的
// 存储。filterBySession 为假时是全库（检索路径用）。
func opencodeScanMessagesAndParts(db *SQLiteReadOnly, sessionID string, filterBySession bool) (*opencodeSessionStore, error) {
	messageTable, err := db.FindTable(opencodeMessageTable)
	if err != nil {
		return nil, err
	}
	if err := RequireColumns(messageTable, []string{"id", "session_id", "data"}); err != nil {
		return nil, err
	}
	partTable, err := db.FindTable(opencodePartTable)
	if err != nil {
		return nil, err
	}
	if err := RequireColumns(partTable, []string{"message_id", "data"}); err != nil {
		return nil, err
	}

	var messages []SQLiteRow
	if filterBySession {
		messages, err = db.ScanTableWhere(opencodeMessageTable, func(row SQLiteRow) bool {
			return row["session_id"] == sessionID
		})
	} else {
		messages, err = db.ScanTable(opencodeMessageTable)
	}
	if err != nil {
		return nil, err
	}
	if err := RequireRowColumns(messages, opencodeMessageTable, []string{"id", "session_id", "data"}); err != nil {
		return nil, err
	}

	var parts []SQLiteRow
	switch {
	case !filterBySession:
		parts, err = db.ScanTable(opencodePartTable)
	case DeclaresColumn(partTable, "session_id"):
		// 现行 OpenCode 把 `session_id` 冗余到 part 上，于是不必先把本会话的
		// 消息 id 全取出来就能筛出它的分片。
		parts, err = db.ScanTableWhere(opencodePartTable, func(row SQLiteRow) bool {
			return row["session_id"] == sessionID
		})
	default:
		messageIDs := map[string]bool{}
		for _, row := range messages {
			if id, ok := row["id"].(string); ok {
				messageIDs[id] = true
			}
		}
		parts, err = db.ScanTableWhere(opencodePartTable, func(row SQLiteRow) bool {
			id, ok := row["message_id"].(string)
			return ok && messageIDs[id]
		})
	}
	if err != nil {
		return nil, err
	}
	if err := RequireRowColumns(parts, opencodePartTable, []string{"message_id", "data"}); err != nil {
		return nil, err
	}

	return opencodeBuildSessionStore(messages, parts), nil
}

func opencodeLoadSessionStore(dbPath string, w *Warnings, sessionID string, filterBySession bool) *opencodeSessionStore {
	return WithSQLiteDB(dbPath, w, opencodeWarnings(), newOpencodeSessionStore(),
		func(db *SQLiteReadOnly) (*opencodeSessionStore, error) {
			return opencodeScanMessagesAndParts(db, sessionID, filterBySession)
		})
}

var opencodePreparedStore sqlitePreparedStore[*opencodeSessionStore]

// PrepareOpencodeSessionStore 预热整库缓存（检索路径用）。
func PrepareOpencodeSessionStore(dbPath string, w *Warnings) {
	opencodePreparedStore.prepare(dbPath, func() *opencodeSessionStore {
		return opencodeLoadSessionStore(dbPath, w, "", false)
	})
}

// ReleaseOpencodeSessionStore 释放预热缓存。
func ReleaseOpencodeSessionStore() { opencodePreparedStore.release() }

func opencodeReadSessionMessages(dbPath, sessionID string, w *Warnings) ([]opencodeMessageRow, map[string][]opencodePartRow) {
	if prepared, ok := opencodePreparedStore.get(dbPath); ok {
		return prepared.MessagesBySession[sessionID], prepared.PartsByMsg
	}
	store := opencodeLoadSessionStore(dbPath, w, sessionID, true)
	return store.MessagesBySession[sessionID], store.PartsByMsg
}

// -----------------------------------------------------------------------------
// 压缩标记
// -----------------------------------------------------------------------------

func opencodeIsCompactionSummaryPart(data map[string]any) bool {
	if str(data["type"]) != "compaction" {
		return false
	}
	if _, ok := data["tail_start_id"].(string); ok {
		return true
	}
	_, ok := data["compactBoundary"].(map[string]any)
	return ok
}

func opencodeCompactionMarkerSummaryID(data map[string]any) (string, bool) {
	if str(data["type"]) != "compaction" || !isTrue(data["replace"]) {
		return "", false
	}
	s, ok := data["summaryMessageId"].(string)
	return s, ok
}

// opencodeCompactSummaryMessageIDs 认出承载压缩摘要的消息。
//
// 被压缩的那些轮次仍然作为行留在同一个库里，所以它们继续留在对话中，摘要消息
// 就地渲染成边界标记。
//
// 标记形状（`{type:"compaction", replace, summaryMessageId}` 加一个带
// `tail_start_id` / `compactBoundary` 的摘要分片）是 ZCode 从 OpenCode 分叉时
// 继承过去的那一套。如果 OpenCode 从不写它，就没有消息会被认成摘要，每一轮都
// 按普通对话读——这是可接受的降级方向。
func opencodeCompactSummaryMessageIDs(messages []opencodeMessageRow, partsByMsg map[string][]opencodePartRow) map[string]bool {
	summaryIDs := map[string]bool{}
	markerSummaryIDs := map[string]bool{}

	for _, msg := range messages {
		if markerSummaryIDs[msg.ID] {
			summaryIDs[msg.ID] = true
		}
		for _, part := range partsByMsg[msg.ID] {
			if id, ok := opencodeCompactionMarkerSummaryID(part.Data); ok {
				markerSummaryIDs[id] = true
			}
			if opencodeIsCompactionSummaryPart(part.Data) {
				summaryIDs[msg.ID] = true
				break
			}
		}
	}
	return summaryIDs
}

const opencodeCompactionDetail = "context compacted here; the turns above are still in the OpenCode database"

// opencodeBuildTextTurn 一条消息 = 一轮：把它的 `text` 分片拼起来再清洗。
// `reasoning` / `tool` / `step-start` / `step-finish` 不是对话，跳过。清洗后没
// 有文本存活的消息被丢掉。
func opencodeBuildTextTurn(msg opencodeMessageRow, parts []opencodePartRow, summaryIDs map[string]bool) (Turn, bool) {
	var collected []string
	totalRaw := 0
	for _, part := range parts {
		if str(part.Data["type"]) != "text" {
			continue
		}
		txt, ok := part.Data["text"].(string)
		if !ok || txt == "" {
			continue
		}
		totalRaw += utf16Length(txt)
		// 与 ZCode 不同：这里只收录清洗后非空的分片。
		if cleaned := stripInjectionTags(txt); cleaned != "" {
			collected = append(collected, cleaned)
		}
	}
	if len(collected) == 0 {
		return Turn{}, false
	}

	merged := joinWithBlankLine(collected)
	if summaryIDs[msg.ID] {
		return compactionBoundaryTurn(opencodeCompactionDetail, merged), true
	}
	if isBootstrapTurn(merged, totalRaw) {
		return Turn{}, false
	}
	if jsTrim(merged) == "" {
		return Turn{}, false
	}
	return Turn{Role: msg.Role, Text: merged}, true
}

// -----------------------------------------------------------------------------
// 列表
// -----------------------------------------------------------------------------

// OpencodeListSessions 列出 OpenCode 会话。
//
// 只从 `session` 表读——列表从不碰 `message` / `part`。没装 OpenCode 的机器上
// 列出空列表，也不报任何告警。
func OpencodeListSessions(f Filter, w *Warnings) []Session {
	dbPath := opencodeDBPath()
	if dbPath == "" || !fileExists(dbPath) {
		return nil
	}

	type listed struct {
		rows      []SQLiteRow
		cwdColumn string
	}
	result := WithSQLiteDB(dbPath, w, opencodeWarnings(), (*listed)(nil),
		func(db *SQLiteReadOnly) (*listed, error) {
			table, err := db.FindTable(opencodeSessionTable)
			if err != nil {
				return nil, err
			}
			if err := RequireColumns(table, []string{"id", "time_created", "time_updated"}); err != nil {
				return nil, err
			}
			cwdColumn, err := RequireOneOfColumns(table, opencodeCwdColumns)
			if err != nil {
				return nil, err
			}
			rows, err := db.ScanTable(opencodeSessionTable)
			if err != nil {
				return nil, err
			}
			if err := RequireRowColumns(rows, opencodeSessionTable,
				[]string{"id", cwdColumn, "time_created", "time_updated"}); err != nil {
				return nil, err
			}
			return &listed{rows: rows, cwdColumn: cwdColumn}, nil
		})
	if result == nil {
		return nil
	}

	var out []Session
	for _, row := range result.rows {
		id, _ := row["id"].(string)
		if id == "" {
			continue
		}

		directory, _ := row[result.cwdColumn].(string)
		if f.Cwd != "" && !sameProject(directory, f.Cwd) {
			continue
		}

		created := toISOFromEpoch(row["time_created"])
		updated := toISOFromEpoch(row["time_updated"])
		if updated == "" {
			updated = created
		}
		if !inRangeOverlap(created, updated, f) {
			continue
		}

		title, _ := row["title"].(string)
		parentID, _ := row["parent_id"].(string)
		out = append(out, Session{
			Platform: SourceOpencode,
			ID:       id,
			Title:    title,
			Cwd:      directory,
			Created:  created,
			Updated:  updated,
			FilePath: dbPath,
			ParentID: parentID,
		})
	}
	return out
}

// -----------------------------------------------------------------------------
// 提取 / 检索
// -----------------------------------------------------------------------------

// OpencodeExtractDialogue 导出会话对话。
func OpencodeExtractDialogue(s Session, w *Warnings) []Turn {
	messages, partsByMsg := opencodeReadSessionMessages(s.FilePath, s.ID, w)
	summaryIDs := opencodeCompactSummaryMessageIDs(messages, partsByMsg)

	var turns []Turn
	for _, msg := range messages {
		if turn, ok := opencodeBuildTextTurn(msg, partsByMsg[msg.ID], summaryIDs); ok {
			turns = append(turns, turn)
		}
	}
	return turns
}

// OpencodeSearch 在单个会话上检索。
func OpencodeSearch(s Session, kw string, w *Warnings) Hit {
	return SearchInDialogue(OpencodeExtractDialogue(s, w), kw)
}
