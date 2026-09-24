package mem

// =============================================================================
// Devin CLI 适配器
// =============================================================================
//
// Cognition 的 Devin CLI（终端里的那个 `devin`）把会话存在 WAL 模式的
// SQLite 里，位置是 `$XDG_DATA_HOME/devin/cli/sessions.db`。读两张表：
//
//	sessions       —— id / working_directory（cwd）/ created_at /
//	                  last_activity_at（Unix **秒**）/ title / main_chain_id /
//	                  hidden（`/rm-session` 的软删除标记）
//	message_nodes  —— session_id / node_id / parent_node_id / chat_message
//	                  (JSON) / created_at。这是一片**森林**而不是列表：
//	                  从 `main_chain_id` 沿父指针回溯，才能丢掉分叉/回退产生的
//	                  侧枝
//
// `chat_message` 的 JSON 形如 `{role, content, tool_calls?, thinking?, metadata}`。
// role 是 user / assistant / tool / system。真正的用户发言带
// `metadata.is_user_input === true`。压缩是一条 `system` 节点，其
// `metadata.extensions["devin-rs/summary"]` 有值。`exec` 工具调用用来切 phase。
//
// 一个**在跑**的库光 `chat_message` 这一列就有几百 MB TEXT，所以扫描时用「不
// 保留任何行」的访问方式：就地抽出精简记录，原始 JSON 从不留在堆上。这不是
// 优化洁癖——把原始行列和解析副本放在一起，正是把内存打爆的原因。

import (
	"encoding/json"
)

const (
	devinSessionTable = "sessions"
	devinNodeTable    = "message_nodes"

	warnDevinMainChainMissing = "devin-main-chain-missing"
)

// unixSecondsCutoff 是「秒 vs 毫秒」的分界：小于它按 Unix 秒解释（Devin 的
// 单位），大于等于它说明本来就是毫秒。
const unixSecondsCutoff = 1e12

func devinWarnings() SQLiteWarningCopy {
	return SQLiteWarningCopy{
		UnreadableCode:        "devin-db-unreadable",
		SnapshotUnstableCode:  "devin-db-snapshot-unstable",
		SchemaUnsupportedCode: "devin-db-schema-unsupported",
		WritingMessage: func(dbPath string) string {
			return "Devin CLI is writing to its session database; retry in a moment (" + dbPath + ")"
		},
		UnreadableMessage: func(dbPath string, err error) string {
			return "cannot read Devin CLI session database (" + dbPath + "): " + err.Error()
		},
		UnsupportedMessage: func(dbPath string, err error) string {
			return "unsupported Devin CLI session schema (" + dbPath + "): " + err.Error()
		},
	}
}

// -----------------------------------------------------------------------------
// 精简记录
// -----------------------------------------------------------------------------

// slimNode 是一条 message_nodes 记录，剔掉了原始 `chat_message` JSON
// （思维链、工具负载、遥测数据）。
//
// 链式回溯仍然需要每个 node_id / parent，这样才能丢掉分叉侧枝；对话字段只在
// user / assistant / summary 节点上填。
type slimNode struct {
	NodeID float64
	// ParentNodeID 为 nil 表示这是根节点。
	ParentNodeID *float64
	CreatedAt    float64
	IsSummary    bool
	Role         Role
	HasRole      bool
	Text         string
	ExecCommands []string
}

type sessionBundle struct {
	MainChainID *float64
	Nodes       []slimNode
}

type devinSessionStore struct {
	bundles map[string]*sessionBundle
}

func newDevinSessionStore() *devinSessionStore {
	return &devinSessionStore{bundles: map[string]*sessionBundle{}}
}

func (s *devinSessionStore) bundleOf(sessionID string) *sessionBundle {
	if b, ok := s.bundles[sessionID]; ok {
		return b
	}
	created := &sessionBundle{}
	s.bundles[sessionID] = created
	return created
}

// parseChatMessage 解析 `chat_message` 列里的 JSON；坏值返回 nil。
//
// 一条坏记录必须被丢掉而不是抛出去：这几百 MB 的列里出现一条截断的 JSON 是
// 常态（写入过程中被读到），让它带走整条命令是不划算的。
func parseChatMessage(raw any) map[string]any {
	s, ok := raw.(string)
	if !ok {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return nil
	}
	o, _ := v.(map[string]any)
	return o
}

func asFiniteNumber(v any) (float64, bool) {
	n, ok := v.(float64)
	if !ok || !isFiniteNumber(n) {
		return 0, false
	}
	return n, true
}

// isSummaryMessage 认出压缩摘要节点。
func isSummaryMessage(msg map[string]any) bool {
	md, ok := msg["metadata"].(map[string]any)
	if !ok {
		return false
	}
	ext, ok := md["extensions"].(map[string]any)
	if !ok {
		return false
	}
	_, present := ext["devin-rs/summary"]
	return present
}

// isUserInput 判断这是不是一条真实的用户发言。
//
// Devin 的 message_nodes 里 role=user 的节点不全是用户说的话——注入的上下文、
// 工具回执也会以 user 出现。只有 `metadata.is_user_input === true` 才是本人说的。
func isUserInput(msg map[string]any) bool {
	md, ok := msg["metadata"].(map[string]any)
	if !ok {
		return false
	}
	return isTrue(md["is_user_input"])
}

// execCommandsFrom 从 assistant 的 `tool_calls` 里取出 `exec` 的 shell 命令。
func execCommandsFrom(msg map[string]any) []string {
	calls, ok := msg["tool_calls"].([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, c := range calls {
		call, ok := c.(map[string]any)
		if !ok || str(call["name"]) != "exec" {
			continue
		}
		var args map[string]any
		switch a := call["arguments"].(type) {
		case string:
			args = parseChatMessage(a)
		case map[string]any:
			args = a
		}
		if args == nil {
			continue
		}
		if cmd, ok := args["command"].(string); ok && cmd != "" {
			out = append(out, cmd)
		}
	}
	return out
}

func slimFromChatMessage(nodeID float64, parentNodeID *float64, createdAt float64, raw any) slimNode {
	node := slimNode{NodeID: nodeID, ParentNodeID: parentNodeID, CreatedAt: createdAt}
	msg := parseChatMessage(raw)
	if msg == nil {
		return node
	}
	if isSummaryMessage(msg) {
		node.IsSummary = true
		node.Text, _ = msg["content"].(string)
		return node
	}
	role, ok := parseDialogueRole(msg["role"])
	if !ok {
		return node
	}
	switch role {
	case RoleUser:
		if !isUserInput(msg) {
			return node
		}
		node.Role = role
		node.HasRole = true
		node.Text, _ = msg["content"].(string)
	case RoleAssistant:
		node.Role = role
		node.HasRole = true
		node.Text, _ = msg["content"].(string)
		node.ExecCommands = execCommandsFrom(msg)
	}
	return node
}

// -----------------------------------------------------------------------------
// 扫描
// -----------------------------------------------------------------------------

// scanMessageNodes 在扫描访问器内部完成解析，一行原始记录都不留。
func scanMessageNodes(db *SQLiteReadOnly, sessionID string, filterBySession bool, store *devinSessionStore) error {
	table, err := db.FindTable(devinNodeTable)
	if err != nil {
		return err
	}
	required := []string{"session_id", "node_id", "parent_node_id", "chat_message"}
	if err := RequireColumns(table, required); err != nil {
		return err
	}

	checkedRowShape := false
	var shapeErr error
	_, err = db.ScanTableWhere(devinNodeTable, func(row SQLiteRow) bool {
		if !checkedRowShape {
			checkedRowShape = true
			if e := RequireRowColumns([]SQLiteRow{row}, devinNodeTable, required); e != nil {
				shapeErr = e
				return false
			}
		}
		sid, _ := row["session_id"].(string)
		if sid == "" {
			return false
		}
		if filterBySession && sid != sessionID {
			return false
		}

		nodeID, ok := asFiniteNumber(row["node_id"])
		if !ok {
			return false
		}
		// parent_node_id 是 NULL 表示根；是别的东西（比如非数字）也按「取不到」
		// 处理，即 null——否则一个坏值会变成 0 而指向一个不存在的节点。
		var parentNodeID *float64
		if raw, present := row["parent_node_id"]; present && raw != nil {
			if v, ok := asFiniteNumber(raw); ok {
				parentNodeID = &v
			}
		}
		// 注意 created_at 不在必需的列里：缺它时按 0 处理而不是报 schema 不匹配。
		createdAt, _ := asFiniteNumber(row["created_at"])

		bundle := store.bundleOf(sid)
		bundle.Nodes = append(bundle.Nodes, slimFromChatMessage(nodeID, parentNodeID, createdAt, row["chat_message"]))
		return false
	})
	if err != nil {
		return err
	}
	return shapeErr
}

// attachMainChainIDs 把 sessions 表的 `main_chain_id` 挂到已有节点的会话上。
func attachMainChainIDs(db *SQLiteReadOnly, store *devinSessionStore) error {
	table, err := db.FindTable(devinSessionTable)
	if err != nil {
		return err
	}
	if err := RequireColumns(table, []string{"id", "main_chain_id"}); err != nil {
		return err
	}
	_, err = db.ScanTableWhere(devinSessionTable, func(row SQLiteRow) bool {
		id, _ := row["id"].(string)
		if id == "" {
			return false
		}
		if bundle, ok := store.bundles[id]; ok {
			if v, ok := asFiniteNumber(row["main_chain_id"]); ok {
				bundle.MainChainID = &v
			} else {
				bundle.MainChainID = nil
			}
		}
		return false
	})
	return err
}

func loadDevinStore(dbPath string, w *Warnings, sessionID string, filterBySession bool) *devinSessionStore {
	return WithSQLiteDB(dbPath, w, devinWarnings(), newDevinSessionStore(),
		func(db *SQLiteReadOnly) (*devinSessionStore, error) {
			store := newDevinSessionStore()
			if err := scanMessageNodes(db, sessionID, filterBySession, store); err != nil {
				return nil, err
			}
			if err := attachMainChainIDs(db, store); err != nil {
				return nil, err
			}
			return store, nil
		})
}

var devinPreparedStore sqlitePreparedStore[*devinSessionStore]

// PrepareDevinSessionStore 预热整库缓存（检索路径用；单会话读取不复用时要整库
// 扫一遍会太慢）。
func PrepareDevinSessionStore(dbPath string, w *Warnings) {
	devinPreparedStore.prepare(dbPath, func() *devinSessionStore {
		return loadDevinStore(dbPath, w, "", false)
	})
}

// ReleaseDevinSessionStore 释放预热缓存。
func ReleaseDevinSessionStore() { devinPreparedStore.release() }

func readDevinSessionBundle(dbPath, sessionID string, w *Warnings) *sessionBundle {
	if prepared, ok := devinPreparedStore.get(dbPath); ok {
		if bundle, ok := prepared.bundles[sessionID]; ok {
			return bundle
		}
		return &sessionBundle{}
	}
	store := loadDevinStore(dbPath, w, sessionID, true)
	if bundle, ok := store.bundles[sessionID]; ok {
		return bundle
	}
	return &sessionBundle{}
}

// walkMainChain 从 `main_chain_id` 沿 `parent_node_id` 回溯到根，再反转成
// 时间顺序。
//
// 尖端缺失或指向未知节点时**不猜**（比如退而取 max(node_id)）——那通常是一条
// 被放弃的分叉。
func walkMainChain(bundle *sessionBundle) ([]slimNode, bool) {
	nodes := bundle.Nodes
	if len(nodes) == 0 {
		return nil, false
	}
	byID := make(map[float64]slimNode, len(nodes))
	for _, n := range nodes {
		byID[n.NodeID] = n
	}
	if bundle.MainChainID == nil {
		return nil, true
	}
	tip, ok := byID[*bundle.MainChainID]
	if !ok {
		return nil, true
	}

	var chain []slimNode
	seen := map[float64]bool{}
	cur := tip
	for {
		if seen[cur.NodeID] {
			break
		}
		seen[cur.NodeID] = true
		chain = append(chain, cur)
		if cur.ParentNodeID == nil {
			break
		}
		next, ok := byID[*cur.ParentNodeID]
		if !ok {
			break
		}
		cur = next
	}
	// 回溯得到的是倒序，翻回来才是时间顺序。
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain, false
}

// toISOUnix 把 Unix **秒或毫秒**换算成 ISO 字符串。
func toISOUnix(epoch any) string {
	v, ok := asFiniteNumber(epoch)
	if !ok || v <= 0 {
		return ""
	}
	ms := v
	if v < unixSecondsCutoff {
		ms = v * 1000
	}
	if ms > maxTimeMillis {
		return ""
	}
	s, _ := jsToISOString(ms)
	return s
}

// -----------------------------------------------------------------------------
// 列表
// -----------------------------------------------------------------------------

// DevinListSessions 列出 Devin CLI 会话。
func DevinListSessions(f Filter, w *Warnings) []Session {
	dbPath := devinDBPath()
	if dbPath == "" {
		return nil
	}

	rows := WithSQLiteDB(dbPath, w, devinWarnings(), []SQLiteRow(nil),
		func(db *SQLiteReadOnly) ([]SQLiteRow, error) {
			table, err := db.FindTable(devinSessionTable)
			if err != nil {
				return nil, err
			}
			required := []string{"id", "working_directory", "created_at"}
			if err := RequireColumns(table, required); err != nil {
				return nil, err
			}
			scanned, err := db.ScanTable(devinSessionTable)
			if err != nil {
				return nil, err
			}
			if err := RequireRowColumns(scanned, devinSessionTable, required); err != nil {
				return nil, err
			}
			return scanned, nil
		})
	if rows == nil {
		return nil
	}

	var out []Session
	for _, row := range rows {
		id, _ := row["id"].(string)
		if id == "" {
			continue
		}
		// `hidden != 0` 表示被 `/rm-session` 软删除过。
		if hidden, ok := asFiniteNumber(row["hidden"]); ok && hidden != 0 {
			continue
		}

		directory, _ := row["working_directory"].(string)
		if f.Cwd != "" && !sameProject(directory, f.Cwd) {
			continue
		}

		created := toISOUnix(row["created_at"])
		updated := toISOUnix(row["last_activity_at"])
		if updated == "" {
			updated = created
		}
		if !inRangeOverlap(created, updated, f) {
			continue
		}

		title, _ := row["title"].(string)
		out = append(out, Session{
			Platform: SourceDevin,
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

func devinBuildTurn(node slimNode) (Turn, bool) {
	if node.IsSummary {
		return compactionBoundaryTurn(
			"context compacted here; the turns above are still in the Devin CLI database",
			node.Text), true
	}
	if !node.HasRole {
		return Turn{}, false
	}
	raw := node.Text
	if raw == "" {
		return Turn{}, false
	}
	cleaned := stripInjectionTags(raw)
	if cleaned == "" {
		return Turn{}, false
	}
	if node.Role == RoleUser && isBootstrapTurn(cleaned, utf16Length(raw)) {
		return Turn{}, false
	}
	return Turn{Role: node.Role, Text: cleaned}, true
}

// CollectDevinTurnsAndEvents 单趟走过主链：清洗后的对话，外加 assistant `exec`
// 工具调用里的 task.py create/start 事件。
//
// `turnIndex` 取该节点自身文本入池**之前**的轮数（与 claude / codex 同一约定：
// 工具调用是产生下一轮助手输出过程的一部分）。
func CollectDevinTurnsAndEvents(s Session, w *Warnings) ([]Turn, []TaskEvent) {
	bundle := readDevinSessionBundle(s.FilePath, s.ID, w)
	chain, missingTip := walkMainChain(bundle)
	if missingTip {
		w.AddOnce(warnDevinMainChainMissing,
			"Devin CLI session "+s.ID+" has no usable main_chain_id; refusing to walk a fork ("+s.FilePath+")")
		return nil, nil
	}

	var turns []Turn
	var events []TaskEvent
	for _, node := range chain {
		if len(node.ExecCommands) > 0 {
			ts := toISOUnix(node.CreatedAt)
			for _, cmd := range node.ExecCommands {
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
		if turn, ok := devinBuildTurn(node); ok {
			turns = append(turns, turn)
		}
	}
	return turns, events
}

// DevinExtractDialogue 导出会话对话。
func DevinExtractDialogue(s Session, w *Warnings) []Turn {
	turns, _ := CollectDevinTurnsAndEvents(s, w)
	return turns
}

// DevinSearch 在单个会话上检索。
func DevinSearch(s Session, kw string, w *Warnings) Hit {
	return SearchInDialogue(DevinExtractDialogue(s, w), kw)
}
