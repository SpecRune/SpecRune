package mem

// =============================================================================
// ZCode（智谱）适配器
// =============================================================================
//
// ZCode 把会话存在 `~/.zcode/cli/db/db.sqlite`（WAL 模式）。读三张表：
//
//	session  —— id / title / directory（工作目录）/ time_created /
//	            time_updated / task_type
//	message  —— id / session_id / time_created / data（JSON：{role, ...}）
//	part     —— message_id / time_created / data（JSON：{type, text|tool, ...}），
//	            外加把先前对话替换成摘要消息的压缩标记
//
// 旧的 `~/.zcode/v2/sessions/*.json` 布局已被现行 ZCode 弃用，
// `~/.zcode/cli/rollout/*.jsonl` 是会被定期清理的非持久化模型 IO 流——两者都
// 不读。SQLite 是唯一完整的真相来源。
//
// 与 OpenCode 同源（ZCode 从它分叉而来），但有若干**必须照抄**的差异，错一处
// 就会让两边的输出对不上：
//   - 没有 `cwd`/`directory` 的候选列名机制，只认 `directory`
//   - `task_type === "subagent_child"` 的子智能体会话一律排除
//   - 没有「schema 不支持」这一档告警，结构不匹配退化成「读不了」
//   - 文本拼接时**无条件**收录每个 text 分片（哪怕是清洗后为空串），
//     于是分段之间会多出空行——OpenCode 那边是只收录非空的
//   - 工具的 turnIndex 是在**推入本消息的文本轮之后**记录的（见下）

import (
	"sort"
)

const (
	zcodeSessionTable = "session"
	zcodeMessageTable = "message"
	zcodePartTable    = "part"
	zcodeSubagentType = "subagent_child"
)

func zcodeWarnings() SQLiteWarningCopy {
	// 没有 SchemaUnsupportedCode：ZCode 这一档不存在，结构不匹配会归到
	// 「读不了」。别顺手补上——那会让告警的 code 与上游不一致。
	return SQLiteWarningCopy{
		UnreadableCode:       "zcode-db-unreadable",
		SnapshotUnstableCode: "zcode-db-snapshot-unstable",
		WritingMessage: func(dbPath string) string {
			return "ZCode 正在写入，请重试。 (" + dbPath + ")"
		},
		UnreadableMessage: func(dbPath string, err error) string {
			return "cannot read ZCode session database (" + dbPath + "): " + err.Error()
		},
	}
}

// zcodeToISO 把 epoch 毫秒转成 ISO 字符串。
//
// 上游这里只判 `typeof number && > 0`，没有上界。于是 Infinity 会让
// `toISOString()` 抛 RangeError 把命令带崩——本实现选择退化成「没有时间戳」，
// 理由是「一条荒谬的时间戳」不该有中止整条命令的权力。
func zcodeToISO(epochMs any) string {
	v, ok := asFiniteNumber(epochMs)
	if !ok || v <= 0 || v > maxTimeMillis {
		return ""
	}
	s, _ := jsToISOString(v)
	return s
}

// -----------------------------------------------------------------------------
// 会话内数据
// -----------------------------------------------------------------------------

type zcodeMessageRow struct {
	ID          string
	TimeCreated float64
	Role        Role
}

type zcodePartRow struct {
	MessageID   string
	TimeCreated float64
	Data        map[string]any
}

type zcodeSessionStore struct {
	MessagesBySession map[string][]zcodeMessageRow
	PartsByMsg        map[string][]zcodePartRow
}

func newZcodeSessionStore() *zcodeSessionStore {
	return &zcodeSessionStore{
		MessagesBySession: map[string][]zcodeMessageRow{},
		PartsByMsg:        map[string][]zcodePartRow{},
	}
}

// zcodeScanMessagesAndParts 扫描并组装。sessionID 为空串表示「整库」。
func zcodeScanMessagesAndParts(db *SQLiteReadOnly, sessionID string, filterBySession bool) (*zcodeSessionStore, error) {
	messageTable, err := db.FindTable(zcodeMessageTable)
	if err != nil {
		return nil, err
	}
	if err := RequireColumns(messageTable, []string{"id", "session_id", "data"}); err != nil {
		return nil, err
	}
	partTable, err := db.FindTable(zcodePartTable)
	if err != nil {
		return nil, err
	}
	if err := RequireColumns(partTable, []string{"message_id", "data"}); err != nil {
		return nil, err
	}

	var messages []SQLiteRow
	if filterBySession {
		messages, err = db.ScanTableWhere(zcodeMessageTable, func(row SQLiteRow) bool {
			return row["session_id"] == sessionID
		})
	} else {
		messages, err = db.ScanTable(zcodeMessageTable)
	}
	if err != nil {
		return nil, err
	}
	if err := RequireRowColumns(messages, zcodeMessageTable, []string{"id", "session_id", "data"}); err != nil {
		return nil, err
	}

	var parts []SQLiteRow
	if !filterBySession {
		parts, err = db.ScanTable(zcodePartTable)
	} else {
		// 先收出本会话的消息 id，再据此过滤 part。ZCode 的 part 表没有
		// session_id 可用来直接筛。
		messageIDs := map[string]bool{}
		for _, row := range messages {
			if id, ok := row["id"].(string); ok {
				messageIDs[id] = true
			}
		}
		parts, err = db.ScanTableWhere(zcodePartTable, func(row SQLiteRow) bool {
			id, ok := row["message_id"].(string)
			return ok && messageIDs[id]
		})
	}
	if err != nil {
		return nil, err
	}
	if err := RequireRowColumns(parts, zcodePartTable, []string{"message_id", "data"}); err != nil {
		return nil, err
	}

	return zcodeBuildSessionStore(messages, parts), nil
}

func zcodeBuildSessionStore(allMessages, allParts []SQLiteRow) *zcodeSessionStore {
	store := newZcodeSessionStore()

	for _, row := range allMessages {
		sessionID, _ := row["session_id"].(string)
		if sessionID == "" {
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
		id, _ := row["id"].(string)
		if id == "" {
			continue
		}
		store.MessagesBySession[sessionID] = append(
			store.MessagesBySession[sessionID],
			zcodeMessageRow{ID: id, TimeCreated: tc, Role: role},
		)
	}
	for id, list := range store.MessagesBySession {
		// 时间相同的行保持扫描顺序：JS 的 sort 是稳定的，若用不稳定排序，
		// 同一毫秒内写入的消息顺序会在两次运行间抖动。
		sort.SliceStable(list, func(i, j int) bool { return list[i].TimeCreated < list[j].TimeCreated })
		store.MessagesBySession[id] = list
	}

	for _, row := range allParts {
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
			zcodePartRow{MessageID: msgID, TimeCreated: tc, Data: data})
	}
	for id, list := range store.PartsByMsg {
		sort.SliceStable(list, func(i, j int) bool { return list[i].TimeCreated < list[j].TimeCreated })
		store.PartsByMsg[id] = list
	}

	return store
}

func zcodeLoadSessionStore(dbPath string, w *Warnings, sessionID string, filterBySession bool) *zcodeSessionStore {
	return WithSQLiteDB(dbPath, w, zcodeWarnings(), newZcodeSessionStore(),
		func(db *SQLiteReadOnly) (*zcodeSessionStore, error) {
			return zcodeScanMessagesAndParts(db, sessionID, filterBySession)
		})
}

var zcodePreparedStore sqlitePreparedStore[*zcodeSessionStore]

// PrepareZcodeSessionStore 预热整库缓存（检索路径用）。
func PrepareZcodeSessionStore(dbPath string, w *Warnings) {
	zcodePreparedStore.prepare(dbPath, func() *zcodeSessionStore {
		return zcodeLoadSessionStore(dbPath, w, "", false)
	})
}

// ReleaseZcodeSessionStore 释放预热缓存。
func ReleaseZcodeSessionStore() { zcodePreparedStore.release() }

// zcodeReadSessionMessages 读单个会话；若编排层已经预热了同路径的整库缓存
// 就直接复用，否则按会话过滤地扫一遍（只保留这一个会话的行）。
func zcodeReadSessionMessages(dbPath, sessionID string, w *Warnings) ([]zcodeMessageRow, map[string][]zcodePartRow) {
	if prepared, ok := zcodePreparedStore.get(dbPath); ok {
		return prepared.MessagesBySession[sessionID], prepared.PartsByMsg
	}
	store := zcodeLoadSessionStore(dbPath, w, sessionID, true)
	return store.MessagesBySession[sessionID], store.PartsByMsg
}

// -----------------------------------------------------------------------------
// 压缩标记
// -----------------------------------------------------------------------------

func zcodeIsCompactionSummaryPart(data map[string]any) bool {
	if str(data["type"]) != "compaction" {
		return false
	}
	if _, ok := data["tail_start_id"].(string); ok {
		return true
	}
	_, ok := data["compactBoundary"].(map[string]any)
	return ok
}

func zcodeCompactionMarkerSummaryID(data map[string]any) (string, bool) {
	if str(data["type"]) != "compaction" || !isTrue(data["replace"]) {
		return "", false
	}
	s, ok := data["summaryMessageId"].(string)
	return s, ok
}

// zcodeCompactSummaryMessageIDs 找出哪些消息承载了压缩摘要。
//
// ZCode 的压缩会写两个标记：
//   - 一条 assistant 标记，带 `replace: true` 与 `summaryMessageId`
//   - 一条摘要消息，带正文，外加一个含 `tail_start_id` / `compactBoundary`
//     的 `compaction` 分片
//
// 它们说明 ZCode 在哪里切了自己的上下文。被摘要的那些消息**仍然是同一个库里
// 的行**，所以提取时保留它们，并把摘要消息就地渲染成边界标记。
func zcodeCompactSummaryMessageIDs(messages []zcodeMessageRow, partsByMsg map[string][]zcodePartRow) map[string]bool {
	summaryIDs := map[string]bool{}
	markerSummaryIDs := map[string]bool{}

	for _, msg := range messages {
		if markerSummaryIDs[msg.ID] {
			summaryIDs[msg.ID] = true
		}
		for _, part := range partsByMsg[msg.ID] {
			if id, ok := zcodeCompactionMarkerSummaryID(part.Data); ok {
				markerSummaryIDs[id] = true
			}
			if zcodeIsCompactionSummaryPart(part.Data) {
				summaryIDs[msg.ID] = true
				break
			}
		}
	}
	return summaryIDs
}

const zcodeCompactionDetail = "context compacted here; the turns above are still in the ZCode database"

// zcodeBuildTextTurn 一条消息 = 一轮：把它的 text 分片拼起来再清洗。没有文本
// 存活的消息被丢弃。
func zcodeBuildTextTurn(msg zcodeMessageRow, parts []zcodePartRow, summaryIDs map[string]bool) (Turn, bool) {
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
		// 注意这里是**无条件**收录：清洗后为空串也照样入列。于是分段之间会
		// 多出空行（`a\n\n\n\nb` 而不是 `a\n\nb`）。OpenCode 那边只收录非空的。
		// 看着像笔误，但两边输出要逐字节一致就得照抄。
		collected = append(collected, stripInjectionTags(txt))
	}
	if len(collected) == 0 {
		return Turn{}, false
	}

	merged := joinWithBlankLine(collected)
	if summaryIDs[msg.ID] {
		return compactionBoundaryTurn(zcodeCompactionDetail, merged), true
	}
	if isBootstrapTurn(merged, totalRaw) {
		return Turn{}, false
	}
	if jsTrim(merged) == "" {
		return Turn{}, false
	}
	return Turn{Role: msg.Role, Text: merged}, true
}

// joinWithBlankLine 用空行连接分段（等价于 `arr.join("\n\n")`）。
func joinWithBlankLine(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	n += 2 * (len(parts) - 1)
	buf := make([]byte, 0, n)
	for i, p := range parts {
		if i > 0 {
			buf = append(buf, '\n', '\n')
		}
		buf = append(buf, p...)
	}
	return string(buf)
}

// -----------------------------------------------------------------------------
// 列表
// -----------------------------------------------------------------------------

// ZcodeListSessions 列出 ZCode 会话。
func ZcodeListSessions(f Filter, w *Warnings) []Session {
	dbPath := zcodeDBPath()

	rows := WithSQLiteDB(dbPath, w, zcodeWarnings(), []SQLiteRow(nil),
		func(db *SQLiteReadOnly) ([]SQLiteRow, error) {
			table, err := db.FindTable(zcodeSessionTable)
			if err != nil {
				return nil, err
			}
			required := []string{"id", "directory", "time_created", "time_updated"}
			if err := RequireColumns(table, required); err != nil {
				return nil, err
			}
			scanned, err := db.ScanTable(zcodeSessionTable)
			if err != nil {
				return nil, err
			}
			if err := RequireRowColumns(scanned, zcodeSessionTable, required); err != nil {
				return nil, err
			}
			return scanned, nil
		})
	if rows == nil {
		return nil
	}

	var out []Session
	for _, row := range rows {
		// `subagent_child` 是子智能体会话（Explore / research 派发）。默认列表
		// 里排除：对日常复盘这类工作流它们是噪音。排除范围覆盖 list/search/
		// extract 三处；将来若有工作流需要查看子智能体运行，再放宽。
		if str(row["task_type"]) == zcodeSubagentType {
			continue
		}

		directory, _ := row["directory"].(string)
		if f.Cwd != "" && !sameProject(directory, f.Cwd) {
			continue
		}

		created := zcodeToISO(row["time_created"])
		updated := zcodeToISO(row["time_updated"])
		if updated == "" {
			updated = created
		}
		if !inRangeOverlap(created, updated, f) {
			continue
		}

		// 与 OpenCode 不同：这里**不**跳过空 id，空 id 的会话照样进列表。
		id, _ := row["id"].(string)
		title, _ := row["title"].(string)
		out = append(out, Session{
			Platform: SourceZcode,
			ID:       id,
			Title:    title,
			Cwd:      directory,
			Created:  created,
			Updated:  updated,
			FilePath: dbPath,
		})
	}
	return out
}

// -----------------------------------------------------------------------------
// 提取 / 检索 / phase
// -----------------------------------------------------------------------------

// ZcodeExtractDialogue 导出会话对话。
func ZcodeExtractDialogue(s Session, w *Warnings) []Turn {
	messages, partsByMsg := zcodeReadSessionMessages(s.FilePath, s.ID, w)
	summaryIDs := zcodeCompactSummaryMessageIDs(messages, partsByMsg)

	var turns []Turn
	for _, msg := range messages {
		if turn, ok := zcodeBuildTextTurn(msg, partsByMsg[msg.ID], summaryIDs); ok {
			turns = append(turns, turn)
		}
	}
	return turns
}

// ZcodeSearch 在单个会话上检索。
func ZcodeSearch(s Session, kw string, w *Warnings) Hit {
	return SearchInDialogue(ZcodeExtractDialogue(s, w), kw)
}

// CollectZcodeTurnsAndEvents 单趟扫过 messages + parts。
//
// 同时产出清洗后的对话轮次，以及 `Bash` 工具分片里的 `task.py create|start`
// 调用（形状是 `{type:"tool", tool:"Bash", state:{input:{command:"..."}}}`）。
//
// 压缩：ZCode 写一条带 `compaction` 分片（含 `tail_start_id` /
// `compactBoundary`）的摘要消息。被摘要的消息仍在库里，因此留在轮次池中，摘要
// 消息变成边界标记——压缩之前记下的 task.py 边界仍然指向真实存在的那些轮次。
//
// turnIndex 与 claude/codex **不同**：ZCode 里一条消息的 text 分片与 tool 分片
// 是兄弟关系，这个循环先推入本消息的文本轮、再记录它的工具事件，所以消息 M 上
// 的工具事件 turnIndex = 含 M 文本的轮数。claude/codex 是反过来的，比它少 1。
// 两者在各自平台内部都自洽（create 与 start 用同一约定），phase 边界因此都算得
// 对；ZCode 的顺序也更贴近真实时间（助手先写，工具后跑）。**不要**为了「统一」
// 而改这里，除非同时改掉测试期望。
func CollectZcodeTurnsAndEvents(s Session, w *Warnings) ([]Turn, []TaskEvent) {
	messages, partsByMsg := zcodeReadSessionMessages(s.FilePath, s.ID, w)
	summaryIDs := zcodeCompactSummaryMessageIDs(messages, partsByMsg)

	var turns []Turn
	var events []TaskEvent

	for _, msg := range messages {
		parts := partsByMsg[msg.ID]

		// 先推出本消息产生的文本。
		if turn, ok := zcodeBuildTextTurn(msg, parts, summaryIDs); ok {
			turns = append(turns, turn)
		}

		// 再找带 task.py 命令的 Bash 工具分片。
		for _, part := range parts {
			if str(part.Data["type"]) != "tool" {
				continue
			}
			tool := str(part.Data["tool"])
			if tool != "Bash" && tool != "bash" {
				continue
			}
			state := obj(part.Data["state"])
			if state == nil {
				continue
			}
			input := obj(state["input"])
			if input == nil {
				continue
			}
			cmd, ok := input["command"].(string)
			if !ok || cmd == "" {
				continue
			}
			ts := zcodeToISO(part.TimeCreated)
			for _, parsed := range ParseTaskPyCommands(cmd) {
				ev := TaskEvent{Action: parsed.Action, Timestamp: ts, TurnIndex: len(turns)}
				if parsed.Action == "create" {
					ev.Slug = parsed.Slug
				} else {
					ev.TaskDir = parsed.TaskDir
				}
				events = append(events, ev)
			}
		}
	}

	return turns, events
}
