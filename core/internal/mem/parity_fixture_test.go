package mem

// 抽取前后的逐字节对照夹具（R4）
//
// 本文件只提供**输入**与一份规范化渲染，供 parity_dump_test.go 在抽取前后
// 各跑一次并逐字节比对。
//
// 为什么要有它：`go test` 全绿**证明不了输出没变**。本仓的平台适配器里
// 绝大多数分支没有断言（例如「清洗后为空的分片收不收」这一条
// 在抽取前没有任何用例覆盖——漏掉它，重构照样全绿，而输出已经变了）。
//
// 夹具刻意包含这些**能区分实现的形态**，而不是随手编的正常样本：
//
//  1. 一条消息里多个 text 分片，且中间夹一个**清洗后为空**的分片
//     （<system-reminder>…</system-reminder>）——OpenCode 条件收录，
//     空行数由此决定。这是 keepEmpty 唯一的可观测后果。
//  2. 清洗后为空但**原始长度很大**的分片：它能区分「按清洗后文本判引导轮次」
//     与「按原始长度判」两种写法。
//  3. 非 text 类型的分片（reasoning / tool / tool_use）与 text 混排。
//  4. `text` 键存在但不是字符串、`text` 键缺失、以及根本不是对象的分片。
//  5. 一条命令里同时含 task.py create 与 task.py start：R2 的 if/else 两支
//     都要被走到，且要验证事件顺序与 turnIndex。
//  6. 压缩边界（compaction）标记。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// parityDropAfterClean 是「清洗后为空」的分片文本：它整体就是一个注入标签块。
const parityDropAfterClean = "<system-reminder>parity injected noise</system-reminder>"

// parityNoiseLong 是「原始长度远超 4000、清洗后却很短」的引导注入。
//
// 它是 extractTextParts 里 totalRaw 的判别器：清洗掉 system-reminder 块之后
// cleaned 只剩 "<INSTRUCTIONS>tail"（17 字符），而原始长度是 4156。
//   - 按**原始**长度判：4156 > 4000 且 cleaned 以 <INSTRUCTIONS> 开头 → 引导轮次 → 整轮丢弃
//   - 按**清洗后**长度判：17 → 不是引导轮次 → 这一轮会被留下
//
// 注意 <INSTRUCTIONS> 必须**没有配对的闭合标签**：stripInjectionTags 删的是
// 完整的 `<instructions …>…</instructions>` 块，落单的起始标签会留在 cleaned 里，
// 正好喂给 isBootstrapTurn 的第二条判定。
var parityNoiseLong = "<INSTRUCTIONS>" +
	"<system-reminder>" + strings.Repeat("A", 4100) + "</system-reminder>tail"

// parityUserText / parityAssistantText 是普通分片，用来验证 join 与顺序。
const (
	parityUserText      = "parity user asks about anchors"
	parityAssistantA    = "parity assistant first block"
	parityAssistantB    = "parity assistant second block"
	parityTaskCreate    = "task.py create --slug parity-slug"
	parityTaskStart     = "task.py start .specrune/tasks/10-05-parity-slug"
	parityAssistantText = "parity assistant wraps the shell calls"
)

// parityBootstrapBlocks 返回一条只含引导注入分片的 assistant 内容。
//
// 期望结果是**这一轮不出现**：判定走原始长度。
func parityBootstrapBlocks(kind string) []any {
	return []any{map[string]any{"type": kind, "text": parityNoiseLong}}
}

// parityShellCommand 把 create 与 start 串在**同一条命令**里。
//
// 这样一次调用就同时走到 R2 的两个分支（create → Slug、else → TaskDir），
// 并且能验证事件在列表里的先后顺序。
func parityShellCommand() string {
	return parityTaskCreate + "\n" + parityTaskStart
}

// seedParityPi 铺一份 Pi 会话：user / assistant（含 bashExecution）/ toolCall。
func seedParityPi(t *testing.T, id string) string {
	t.Helper()
	file := filepath.Join(piProjectDirFromCwd(parityCwd), "2026-06-18_"+id+".jsonl")
	writeJSONL(t, file, []any{
		map[string]any{
			"type": "session", "version": 3, "id": id,
			"timestamp": "2026-06-18T10:00:00.000Z", "cwd": parityCwd,
		},
		map[string]any{
			"type": "message", "id": "u1", "parentId": nil,
			"timestamp": "2026-06-18T10:00:01.000Z",
			"message":   map[string]any{"role": "user", "content": parityUserText},
		},
		map[string]any{
			"type": "message", "id": "a1", "parentId": "u1",
			"timestamp": "2026-06-18T10:00:02.000Z",
			"message": map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "text", "text": parityAssistantA},
				map[string]any{"type": "text", "text": parityDropAfterClean},
				map[string]any{"type": "text", "text": parityAssistantB},
				map[string]any{"type": "toolCall", "name": "bash",
					"arguments": map[string]any{"command": parityShellCommand()}},
			}},
		},
		map[string]any{
			"type": "message", "id": "b1", "parentId": "a1",
			"timestamp": "2026-06-18T10:00:03.000Z",
			"message":   map[string]any{"role": "bashExecution", "command": parityShellCommand()},
		},
		// 引导注入：原始长度超阈值 → 整轮不出现。
		map[string]any{
			"type": "message", "id": "u2", "parentId": "b1",
			"timestamp": "2026-06-18T10:00:04.000Z",
			"message":   map[string]any{"role": "user", "content": parityNoiseLong},
		},
	})
	return file
}

// seedParityCodex 铺一份 Codex rollout：meta 首事件 + message + function_call。
//
// 分片类型是 input_text / output_text（不是 "text"），且两个 create + start
// 出现在**同一条** function_call 里。
func seedParityCodex(t *testing.T, id string) string {
	t.Helper()
	dir := filepath.Join(codexSessionsDir(), "2026", "06", "18")
	file := filepath.Join(dir, "rollout-2026-06-18T10-00-00-"+id+".jsonl")
	writeJSONL(t, file, []any{
		map[string]any{
			"type": "session_meta", "timestamp": "2026-06-18T10:00:00.000Z",
			"payload": map[string]any{"id": id, "cwd": parityCwd},
		},
		map[string]any{
			"type": "response_item", "timestamp": "2026-06-18T10:00:01.000Z",
			"payload": map[string]any{
				"type": "message", "role": "user",
				"content": []any{map[string]any{"type": "input_text", "text": parityUserText}},
			},
		},
		map[string]any{
			"type": "response_item", "timestamp": "2026-06-18T10:00:02.000Z",
			"payload": map[string]any{
				"type": "message", "role": "assistant",
				"content": []any{
					map[string]any{"type": "output_text", "text": parityAssistantA},
					map[string]any{"type": "reasoning", "text": "internal scratch"},
					map[string]any{"type": "output_text", "text": parityDropAfterClean},
					map[string]any{"type": "output_text", "text": parityAssistantB},
					map[string]any{"type": "output_text", "text": 42},
				},
			},
		},
		map[string]any{
			"type": "response_item", "timestamp": "2026-06-18T10:00:03.000Z",
			"payload": map[string]any{
				"type": "function_call", "name": "exec_command",
				"arguments": map[string]any{"cmd": parityShellCommand()},
			},
		},
		map[string]any{
			"type": "response_item", "timestamp": "2026-06-18T10:00:04.000Z",
			"payload": map[string]any{"type": "compacted", "replacement_history": []any{}},
		},
		// 引导注入：原始长度超阈值 → 整轮不出现。
		map[string]any{
			"type": "response_item", "timestamp": "2026-06-18T10:00:05.000Z",
			"payload": map[string]any{
				"type": "message", "role": "assistant",
				"content": parityBootstrapBlocks("output_text"),
			},
		},
	})
	return file
}

// seedParityGrok 铺一份 Grok 会话：summary.json + chat_history.jsonl。
func seedParityGrok(t *testing.T, id string) string {
	t.Helper()
	dir := filepath.Join(grokProjectDirFromCwd(parityCwd), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	summary := map[string]any{
		"info":            map[string]any{"id": id, "cwd": parityCwd},
		"created_at":      "2026-07-01T10:00:00.000Z",
		"updated_at":      "2026-07-01T10:00:05.000Z",
		"session_summary": "parity grok session",
	}
	raw, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "summary.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(dir, "chat_history.jsonl")
	writeJSONL(t, file, []any{
		map[string]any{
			"type": "user", "timestamp": "2026-07-01T10:00:01.000Z",
			"content": []any{
				map[string]any{"type": "text", "text": parityUserText},
			},
		},
		map[string]any{
			"type": "assistant", "timestamp": "2026-07-01T10:00:02.000Z",
			"content": []any{
				map[string]any{"type": "text", "text": parityAssistantA},
				map[string]any{"type": "reasoning", "text": "internal"},
				map[string]any{"type": "text", "text": parityDropAfterClean},
				map[string]any{"type": "text", "text": parityAssistantB},
			},
			"tool_calls": []any{
				map[string]any{"name": "run_terminal_command",
					"arguments": map[string]any{"cmd": parityShellCommand()}},
			},
		},
		// 引导注入：原始长度超阈值 → 整轮不出现。
		map[string]any{
			"type": "user", "timestamp": "2026-07-01T10:00:03.000Z",
			"content": parityBootstrapBlocks("text"),
		},
	})
	return file
}

// seedParityOpencode 铺一个 OpenCode v2 库。
//
// text 分片里夹一个清洗后为空的 —— OpenCode **条件**收录，所以它不产生空行；
// 这与 OpenCode 的条件收录正好相反，是 keepEmpty 参数必须表达的另一半。
func seedParityOpencode(t *testing.T, id string) {
	t.Helper()
	path := filepath.Join(opencodeDataDir(), "opencode.db")

	stmts := []string{
		`CREATE TABLE session_v2 (id TEXT PRIMARY KEY, project_id TEXT, parent_id TEXT, slug TEXT, directory TEXT, title TEXT, version TEXT, time_created INTEGER, time_updated INTEGER)`,
		`CREATE TABLE session_message (id TEXT PRIMARY KEY, session_id TEXT, type TEXT, seq INTEGER, time_created INTEGER, time_updated INTEGER, data TEXT)`,
		`INSERT INTO session_v2 (id, title, directory, time_created, time_updated) VALUES ('` + id + `', 'parity opencode', '` + parityCwd + `', 1000, 9000)`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('m1', '` + id + `', 'user', 1, 1000, 1000, '{"time":{"created":1000},"text":"` + parityUserText + `"}')`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('m2', '` + id + `', 'assistant', 2, 2000, 2000, '{"time":{"created":2000},"content":[` +
			`{"type":"text","text":"` + parityAssistantA + `"},` +
			`{"type":"reasoning","text":"internal"},` +
			`{"type":"text","text":"` + parityDropAfterClean + `"},` +
			`{"type":"text","text":"` + parityAssistantB + `"}]}' )`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('m3', '` + id + `', 'compaction', 3, 3000, 3000, '{"time":{"created":3000},"status":"completed","summary":"parity compacted"}')`,
		// 引导注入：原始长度超阈值 → 这一轮不出现。
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('m4', '` + id + `', 'assistant', 4, 4000, 4000, '{"time":{"created":4000},"content":[{"type":"text","text":"` +
			escapeSQLString(parityNoiseLong) + `"}]}' )`,
	}
	createSQLiteDB(t, path, stmts...)
}

// seedParityDevin 铺一个 Devin CLI 库：主链 user / assistant（含 exec）。
//
// 注意 Devin **没有**分片循环——message_nodes 的 chat_message 已经是扁平文本，
// devinBuildTurn 直接处理 node.Text。R1 不动它，这里只保证输出参与对照。
func seedParityDevin(t *testing.T, id string) {
	t.Helper()
	path := devinDBPath()

	assistantMsg, err := json.Marshal(map[string]any{
		"role":    "assistant",
		"content": parityAssistantA + "\n\n" + parityAssistantB,
		"tool_calls": []any{map[string]any{
			"name":      "exec",
			"arguments": map[string]any{"command": parityShellCommand()},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	userMsg, err := json.Marshal(map[string]any{
		"role":     "user",
		"content":  parityUserText,
		"metadata": map[string]any{"is_user_input": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	// 引导注入：原始长度超阈值 → 这一轮不出现（Devin 只对 user 轮判）。
	noiseMsg, err := json.Marshal(map[string]any{
		"role":     "user",
		"content":  parityNoiseLong,
		"metadata": map[string]any{"is_user_input": true},
	})
	if err != nil {
		t.Fatal(err)
	}

	stmts := []string{
		`CREATE TABLE sessions (id TEXT PRIMARY KEY, working_directory TEXT, created_at INTEGER, last_activity_at INTEGER, title TEXT, main_chain_id INTEGER, hidden INTEGER)`,
		`CREATE TABLE message_nodes (session_id TEXT, node_id INTEGER, parent_node_id INTEGER, chat_message TEXT, created_at INTEGER)`,
		`INSERT INTO sessions (id, working_directory, created_at, last_activity_at, title, main_chain_id, hidden) VALUES ('` + id + `', '` + parityCwd + `', 1000, 9000, 'parity devin', 3, 0)`,
		`INSERT INTO message_nodes (session_id, node_id, parent_node_id, chat_message, created_at) VALUES` +
			` ('` + id + `', 1, NULL, '` + escapeSQLString(string(userMsg)) + `', 1000)`,
		`INSERT INTO message_nodes (session_id, node_id, parent_node_id, chat_message, created_at) VALUES` +
			` ('` + id + `', 2, 1, '` + escapeSQLString(string(assistantMsg)) + `', 2000)`,
		`INSERT INTO message_nodes (session_id, node_id, parent_node_id, chat_message, created_at) VALUES` +
			` ('` + id + `', 3, 2, '` + escapeSQLString(string(noiseMsg)) + `', 3000)`,
	}
	createSQLiteDB(t, path, stmts...)
}

func escapeSQLString(s string) string { return strings.ReplaceAll(s, "'", "''") }
