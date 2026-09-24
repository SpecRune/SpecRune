package mem

// =============================================================================
// OpenCode v2 适配器（2.0+）
// =============================================================================
//
// v2 把 v1 的 session / message / part 三张表迁移成两张（迁移在 OpenCode 自己
// 的升级路径里就地完成，旧表被删，所以本适配器只认 v2）：
//
//	session_v2      —— id / parent_id（子智能体链）/ directory（工作目录）/
//	                   title / time_created / time_updated（毫秒整数）
//	session_message —— id / session_id / type / seq / time_created /
//	                   data（JSON，形状随 type 变化）
//
// 分片不再有独立的 part 表：user 消息的文本在 data.text；assistant 的分片
// 内联在 data.content（{type:"text"|"reasoning"|"tool"|...}）。
// 压缩摘要从 v1 的「分片标记」变成独立消息类型 type='compaction'
// （data.summary 是摘要全文）。
//
// 全程只读：只做快照与解析，不打开写、不加锁、不做 checkpoint、不覆盖源库。

import (
	"sort"
)

const (
	opencodeSessionTable = "session_v2"
	opencodeMessageTable = "session_message"
)

// opencodeMessageTable 的列契约：id 定位、session_id 归组、type 分派形状、
// seq 排序、time_created 兜底排序、data 承载内容。
var opencodeMessageColumns = []string{"id", "session_id", "type", "seq", "time_created", "data"}

// opencodeSessionTable 的列契约：title / parent_id 可空，宽松读取，不进契约。
var opencodeSessionColumns = []string{"id", "directory", "time_created", "time_updated"}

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

// sortableRow 是「时间优先、seq 打破平局」的排序键。
//
// v2 的 seq 在会话内唯一且单调，本身就够排序；带上时间是为了让消息与压缩
// 标记两个序列能用同一个比较器归并，时间相同的行最终仍落在 seq 决定的
// 确定顺序上。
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
	// Seq 是 v2 的显式排序列（会话内单调递增）。
	Seq  int
	Role Role
}

// opencodePartRow 是从消息 data 里挑出的一个对话分片。
//
// v2 的分片随消息内联（user 的 data.text、assistant 的 data.content），
// 分片之间不需要独立排序，拼装顺序就是它们在 data 里出现的顺序。
type opencodePartRow struct {
	Data map[string]any
}

// opencodeCompactionRow 是一条 type='compaction' 的消息。它不是对话轮次，
// 只在原位渲染成压缩边界标记。
type opencodeCompactionRow struct {
	TimeCreated float64
	Seq         int
	Summary     string
}

type opencodeSessionStore struct {
	MessagesBySession map[string][]opencodeMessageRow
	PartsByMsg        map[string][]opencodePartRow
	Compactions       map[string][]opencodeCompactionRow
}

func newOpencodeSessionStore() *opencodeSessionStore {
	return &opencodeSessionStore{
		MessagesBySession: map[string][]opencodeMessageRow{},
		PartsByMsg:        map[string][]opencodePartRow{},
		Compactions:       map[string][]opencodeCompactionRow{},
	}
}

// opencodeDialogueParts 把一条 user / assistant 消息的 data 拆成分片序列。
//
// user：文本就是 data.text 一个整体。assistant：data.content 数组里的每个
// 元素都是一个分片——只挑出对话用得到的 text 分片，reasoning / tool 的体积
// 可能很大，留在堆里只为被 opencodeBuildTextTurn 跳过不值得。
func opencodeDialogueParts(msgType string, data map[string]any) []opencodePartRow {
	var parts []opencodePartRow
	switch msgType {
	case "user":
		if txt, ok := data["text"].(string); ok {
			parts = append(parts, opencodePartRow{Data: map[string]any{"type": "text", "text": txt}})
		}
	case "assistant":
		for _, item := range arr(data["content"]) {
			part := obj(item)
			if part == nil || str(part["type"]) != "text" {
				continue
			}
			parts = append(parts, opencodePartRow{Data: part})
		}
	}
	return parts
}

func opencodeBuildSessionStore(rows []SQLiteRow) *opencodeSessionStore {
	store := newOpencodeSessionStore()

	for _, row := range rows {
		sessionID, _ := row["session_id"].(string)
		id, _ := row["id"].(string)
		if sessionID == "" || id == "" {
			continue
		}
		data := parseChatMessage(row["data"])
		if data == nil {
			continue
		}
		tc, _ := asFiniteNumber(row["time_created"])
		seq, _ := asFiniteNumber(row["seq"])
		switch msgType := str(row["type"]); msgType {
		case "user", "assistant":
			role, ok := parseDialogueRole(msgType)
			if !ok {
				continue
			}
			store.MessagesBySession[sessionID] = append(store.MessagesBySession[sessionID],
				opencodeMessageRow{ID: id, TimeCreated: tc, Seq: int(seq), Role: role})
			store.PartsByMsg[id] = opencodeDialogueParts(msgType, data)
		case "compaction":
			summary, _ := data["summary"].(string)
			if summary == "" {
				continue
			}
			store.Compactions[sessionID] = append(store.Compactions[sessionID],
				opencodeCompactionRow{TimeCreated: tc, Seq: int(seq), Summary: summary})
		}
		// system / synthetic / idle / model-switched 等其余类型不是对话，
		// 与 v1 只认 user/assistant 角色的行为一致，直接丢弃。
	}

	for id, msgs := range store.MessagesBySession {
		sort.Slice(msgs, func(a, b int) bool {
			return byTimeThenScan(
				sortableRow{msgs[a].TimeCreated, msgs[a].Seq},
				sortableRow{msgs[b].TimeCreated, msgs[b].Seq})
		})
		store.MessagesBySession[id] = msgs
	}
	for id, rows := range store.Compactions {
		sort.Slice(rows, func(a, b int) bool {
			return byTimeThenScan(
				sortableRow{rows[a].TimeCreated, rows[a].Seq},
				sortableRow{rows[b].TimeCreated, rows[b].Seq})
		})
		store.Compactions[id] = rows
	}

	return store
}

// opencodeScanMessages 校验 session_message 表，返回所选行组装成的存储。
// filterBySession 为假时是全库（检索路径用）。
func opencodeScanMessages(db *SQLiteReadOnly, sessionID string, filterBySession bool) (*opencodeSessionStore, error) {
	table, err := db.FindTable(opencodeMessageTable)
	if err != nil {
		return nil, err
	}
	if err := RequireColumns(table, opencodeMessageColumns); err != nil {
		return nil, err
	}

	var rows []SQLiteRow
	if filterBySession {
		rows, err = db.ScanTableWhere(opencodeMessageTable, func(row SQLiteRow) bool {
			return row["session_id"] == sessionID
		})
	} else {
		rows, err = db.ScanTable(opencodeMessageTable)
	}
	if err != nil {
		return nil, err
	}
	if err := RequireRowColumns(rows, opencodeMessageTable, opencodeMessageColumns); err != nil {
		return nil, err
	}

	return opencodeBuildSessionStore(rows), nil
}

func opencodeLoadSessionStore(dbPath string, w *Warnings, sessionID string, filterBySession bool) *opencodeSessionStore {
	return WithSQLiteDB(dbPath, w, opencodeWarnings(), newOpencodeSessionStore(),
		func(db *SQLiteReadOnly) (*opencodeSessionStore, error) {
			return opencodeScanMessages(db, sessionID, filterBySession)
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

func opencodeReadSessionStore(dbPath, sessionID string, w *Warnings) *opencodeSessionStore {
	if prepared, ok := opencodePreparedStore.get(dbPath); ok {
		return prepared
	}
	return opencodeLoadSessionStore(dbPath, w, sessionID, true)
}

const opencodeCompactionDetail = "context compacted here; the turns above are still in the OpenCode database"

// opencodeBuildTextTurn 一条消息 = 一轮：把它的 `text` 分片拼起来再清洗。
// `reasoning` / `tool` 不是对话，扫描阶段已过滤。清洗后没有文本存活的消息
// 被丢掉（含只调了工具没说话的 assistant 轮）。
func opencodeBuildTextTurn(msg opencodeMessageRow, parts []opencodePartRow) (Turn, bool) {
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
	if isBootstrapTurn(merged, totalRaw) {
		return Turn{}, false
	}
	if jsTrim(merged) == "" {
		return Turn{}, false
	}
	return Turn{Role: msg.Role, Text: merged}, true
}

// opencodeBuildTurns 把消息与压缩标记按（时间， seq）归并成对话轮次。
//
// 被压缩的那些轮次仍然作为行留在同一个库里，所以它们继续留在对话中，摘要
// 在自己的消息位置上渲染成边界标记。
func opencodeBuildTurns(messages []opencodeMessageRow, partsByMsg map[string][]opencodePartRow, compactions []opencodeCompactionRow) []Turn {
	var turns []Turn
	mi, ci := 0, 0
	for mi < len(messages) || ci < len(compactions) {
		takeCompaction := false
		if mi < len(messages) && ci < len(compactions) {
			takeCompaction = byTimeThenScan(
				sortableRow{compactions[ci].TimeCreated, compactions[ci].Seq},
				sortableRow{messages[mi].TimeCreated, messages[mi].Seq})
		} else {
			takeCompaction = ci < len(compactions)
		}
		if takeCompaction {
			c := compactions[ci]
			ci++
			turns = append(turns, compactionBoundaryTurn(opencodeCompactionDetail, c.Summary))
			continue
		}
		msg := messages[mi]
		mi++
		if turn, ok := opencodeBuildTextTurn(msg, partsByMsg[msg.ID]); ok {
			turns = append(turns, turn)
		}
	}
	return turns
}

// -----------------------------------------------------------------------------
// 列表
// -----------------------------------------------------------------------------

// OpencodeListSessions 列出 OpenCode 会话。
//
// 只从 `session_v2` 表读——列表从不碰 `session_message`。没装 OpenCode 的
// 机器上列出空列表，也不报任何告警。
func OpencodeListSessions(f Filter, w *Warnings) []Session {
	dbPath := opencodeDBPath()
	if dbPath == "" || !fileExists(dbPath) {
		return nil
	}

	result := WithSQLiteDB(dbPath, w, opencodeWarnings(), ([]SQLiteRow)(nil),
		func(db *SQLiteReadOnly) ([]SQLiteRow, error) {
			table, err := db.FindTable(opencodeSessionTable)
			if err != nil {
				return nil, err
			}
			if err := RequireColumns(table, opencodeSessionColumns); err != nil {
				return nil, err
			}
			rows, err := db.ScanTable(opencodeSessionTable)
			if err != nil {
				return nil, err
			}
			if err := RequireRowColumns(rows, opencodeSessionTable, opencodeSessionColumns); err != nil {
				return nil, err
			}
			return rows, nil
		})

	var out []Session
	for _, row := range result {
		id, _ := row["id"].(string)
		if id == "" {
			continue
		}

		directory, _ := row["directory"].(string)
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
	store := opencodeReadSessionStore(s.FilePath, s.ID, w)
	return opencodeBuildTurns(store.MessagesBySession[s.ID], store.PartsByMsg, store.Compactions[s.ID])
}

// OpencodeSearch 在单个会话上检索。
func OpencodeSearch(s Session, kw string, w *Warnings) Hit {
	return SearchInDialogue(OpencodeExtractDialogue(s, w), kw)
}
