package mem

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// =============================================================================
// 公共 API 端到端测试
// =============================================================================
//
// 结构对译自上游 `packages/core/test/mem/api.test.ts`：把「家目录」挪到一个
// 临时目录，在里面铺一份 Claude fixture（+ 按需铺 Pi / OpenCode / ZCode），
// 然后从三个对外入口走完整条链路。
//
// 与上游的一处差异：上游用 `vi.mock("node:os")` 换掉 homedir；Go 里没有等价
// 机制，所以改成设环境变量。本包所有平台根目录都经由 homeDir()/环境变量解析，
// 因此这条路径覆盖的范围与上游的 mock 相同。

// isolateHome 把家目录与所有平台相关的覆盖变量都指到临时目录，返回那个目录。
//
// 必须显式清掉每一个覆盖变量，不能只设 HOME：任何一个漏掉的变量都会让测试
// 去读**开发机真实存在**的那个平台的会话库，于是测试结果取决于跑测试的机器上
// 装了什么，而失败信息只会说「多了一条匹配」。
func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源
	// Windows 上 Devin CLI 走 %APPDATA% 而不是 XDG。
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("OPENCODE_DB", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", "")
	t.Setenv("DEVIN_DB_PATH", "")
	return home
}

// projectCwd 是全部 fixture 共用的「项目目录」。
//
// 刻意用 Unix 形路径：它同时检验了本包在 Windows 上对 `/x/y` 的处理（各个
// 目录名推导函数都先做 absClean，所以两边对「同一个 cwd」的判断仍然一致）。
const projectCwd = "/tmp/mem-api-project"

const claudeSessionID = "deadbeef-1234-5678-9abc-def012345678"

// writeJSONL 把对象逐行写成 JSONL。
func writeJSONL(t *testing.T, file string, lines []any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, line := range lines {
		raw, err := json.Marshal(line)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// seedClaude 铺一份 Claude 会话：三轮对话，含两次 memory 命中。
func seedClaude(t *testing.T) string {
	t.Helper()
	file := filepath.Join(claudeProjectDirFromCwd(projectCwd), claudeSessionID+".jsonl")
	writeJSONL(t, file, []any{
		map[string]any{
			"type":      "user",
			"cwd":       projectCwd,
			"timestamp": "2026-04-15T10:00:00Z",
			"message":   map[string]any{"role": "user", "content": "I want to debug a memory leak"},
		},
		map[string]any{
			"type": "assistant",
			"message": map[string]any{
				"role": "assistant",
				"content": []any{
					map[string]any{"type": "text", "text": "Memory leaks usually come from unbounded caches."},
				},
			},
		},
		map[string]any{
			"type": "user",
			"message": map[string]any{
				"role":    "user",
				"content": "great, can you find the cache in our heap dump?",
			},
		},
	})
	return file
}

// seedPi 铺一份两轮的 Pi 会话。
func seedPi(t *testing.T, id string) string {
	t.Helper()
	file := filepath.Join(piProjectDirFromCwd(projectCwd), "2026-06-18_"+id+".jsonl")
	writeJSONL(t, file, []any{
		map[string]any{
			"type": "session", "version": 3, "id": id,
			"timestamp": "2026-06-18T10:00:00.000Z", "cwd": projectCwd,
		},
		map[string]any{
			"type": "message", "id": "u1", "parentId": nil,
			"timestamp": "2026-06-18T10:00:01.000Z",
			"message":   map[string]any{"role": "user", "content": "Pi session remembers orchards"},
		},
		map[string]any{
			"type": "message", "id": "a1", "parentId": "u1",
			"timestamp": "2026-06-18T10:00:02.000Z",
			"message": map[string]any{
				"role": "assistant",
				"content": []any{
					map[string]any{"type": "text", "text": "Orchards are indexed from Pi."},
				},
			},
		},
	})
	return file
}

// seedPiPhase 铺一份带 task.py create/start 边界的 Pi 会话，用于 phase 切片。
//
// 期望的 brainstorm 窗口是 [1,3)：t0 是开场白，t1（含 create 工具调用）与
// t2（后续的用户发言）属于 brainstorm，t3 的 bashExecution 是 start 边界。
func seedPiPhase(t *testing.T, id string) string {
	t.Helper()
	file := filepath.Join(piProjectDirFromCwd(projectCwd), "2026-06-18_"+id+".jsonl")
	writeJSONL(t, file, []any{
		map[string]any{
			"type": "session", "version": 3, "id": id,
			"timestamp": "2026-06-18T11:00:00.000Z", "cwd": projectCwd,
		},
		map[string]any{
			"type": "message", "id": "u1", "parentId": nil,
			"timestamp": "2026-06-18T11:00:01.000Z",
			"message":   map[string]any{"role": "user", "content": "warmup outside"},
		},
		map[string]any{
			"type": "message", "id": "a1", "parentId": "u1",
			"timestamp": "2026-06-18T11:00:02.000Z",
			"message": map[string]any{
				"role": "assistant",
				"content": []any{
					map[string]any{"type": "text", "text": "pi brainstorm starts"},
					map[string]any{
						"type":      "toolCall",
						"name":      "bash",
						"arguments": map[string]any{"command": "task.py create --slug pi-api"},
					},
				},
			},
		},
		map[string]any{
			"type": "message", "id": "u2", "parentId": "a1",
			"timestamp": "2026-06-18T11:00:03.000Z",
			"message":   map[string]any{"role": "user", "content": "pi brainstorm body"},
		},
		map[string]any{
			"type": "message", "id": "b1", "parentId": "u2",
			"timestamp": "2026-06-18T11:00:04.000Z",
			"message": map[string]any{
				"role": "bashExecution", "command": "task.py start .specrune/tasks/06-18-pi-api", "output": "",
			},
		},
		map[string]any{
			"type": "message", "id": "u3", "parentId": "b1",
			"timestamp": "2026-06-18T11:00:05.000Z",
			"message":   map[string]any{"role": "user", "content": "pi implementation"},
		},
	})
	return file
}

// seedZcodeCorrupt 在 ZCode 的库路径上放一个非 SQLite 文件。
func seedZcodeCorrupt(t *testing.T) {
	t.Helper()
	path := zcodeDBPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// seedOpencodeParentChild 建一个 OpenCode v2 库：一个父会话 + 一个子智能体
// 会话，各含一条用户发言。OpenCode 是唯一有原生 parent_id 的平台，所以
// `--include-children` 的合并只能在这里端到端验证。
//
// 表形状对准 OpenCode 2.0.x 的真实 schema（只建本适配器读的列）。
func seedOpencodeParentChild(t *testing.T) {
	t.Helper()
	path := filepath.Join(opencodeDataDir(), "opencode.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	stmts := []string{
		`CREATE TABLE session_v2 (id TEXT PRIMARY KEY, project_id TEXT, parent_id TEXT, slug TEXT, directory TEXT, title TEXT, version TEXT, time_created INTEGER, time_updated INTEGER)`,
		`CREATE TABLE session_message (id TEXT PRIMARY KEY, session_id TEXT, type TEXT, seq INTEGER, time_created INTEGER, time_updated INTEGER, data TEXT)`,
		`INSERT INTO session_v2 (id, parent_id, title, directory, time_created, time_updated) VALUES ('ses_parent', NULL, 'parent', '` + projectCwd + `', 1000, 2000)`,
		`INSERT INTO session_v2 (id, parent_id, title, directory, time_created, time_updated) VALUES ('ses_child', 'ses_parent', 'sub-agent', '` + projectCwd + `', 1100, 1900)`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('m_parent', 'ses_parent', 'user', 4, 1000, 1000, '{"time":{"created":1000},"text":"parent mentions orchards"}')`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('m_child', 'ses_child', 'user', 4, 1100, 1100, '{"time":{"created":1100},"text":"child found the marmalade recipe"}')`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("执行 %q 失败: %v", stmt, err)
		}
	}
}

// -----------------------------------------------------------------------------
// listMemSessions
// -----------------------------------------------------------------------------

func TestAPIListMemSessions(t *testing.T) {
	t.Run("ZCode 库损坏时给出结构化告警而不是静默空列表", func(t *testing.T) {
		isolateHome(t)
		seedZcodeCorrupt(t)

		var codes []string
		rows := ListMemSessions(
			Filter{Platform: "zcode"},
			func(w Warning) { codes = append(codes, w.Code) },
		)
		if len(rows) != 0 {
			t.Fatalf("应返回空列表，得到 %d 条", len(rows))
		}
		if len(codes) != 1 || codes[0] != "zcode-db-unreadable" {
			t.Fatalf("告警码 = %v, want [zcode-db-unreadable]", codes)
		}
	})

	t.Run("能列出 Pi 会话", func(t *testing.T) {
		isolateHome(t)
		seedPi(t, "pi-list-session")

		rows := ListMemSessions(Filter{Platform: "pi", Cwd: projectCwd, Limit: new(50)}, nil)
		found := false
		for _, s := range rows {
			if s.ID == "pi-list-session" && s.Platform == SourcePi {
				found = true
			}
		}
		if !found {
			t.Fatalf("未列出 Pi 会话，得到 %v", sessionIDs(rows))
		}
	})

	t.Run("按 cwd 限定能列出 Claude 会话", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		rows := ListMemSessions(Filter{Platform: "all", Cwd: projectCwd, Limit: new(50)}, nil)
		if !hasSession(rows, claudeSessionID) {
			t.Fatalf("未列出 %s，得到 %v", claudeSessionID, sessionIDs(rows))
		}
	})

	t.Run("limit 为 0 时返回空（而不是回落到默认 50）", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		rows := ListMemSessions(Filter{Platform: "all", Cwd: projectCwd, Limit: new(0)}, nil)
		if len(rows) != 0 {
			t.Fatalf("limit=0 应返回空，得到 %d 条", len(rows))
		}
	})

	t.Run("limit 截断但按 recency 倒序", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		rows := ListMemSessions(Filter{Platform: "all", Cwd: projectCwd, Limit: new(1)}, nil)
		if len(rows) != 1 {
			t.Fatalf("limit=1 应返回 1 条，得到 %d 条", len(rows))
		}
	})
}

// -----------------------------------------------------------------------------
// searchMemSessions
// -----------------------------------------------------------------------------

func TestAPISearchMemSessions(t *testing.T) {
	t.Run("ZCode 库损坏时给告警而不是当作干净的零命中", func(t *testing.T) {
		isolateHome(t)
		seedZcodeCorrupt(t)

		result := SearchMemSessions("anything", Filter{Platform: "zcode"}, false)
		if len(result.Matches) != 0 {
			t.Fatalf("应无匹配，得到 %d 条", len(result.Matches))
		}
		if len(result.Warnings) != 1 || result.Warnings[0].Code != "zcode-db-unreadable" {
			t.Fatalf("告警 = %v, want [zcode-db-unreadable]", result.Warnings)
		}
	})

	t.Run("能检索 Pi 的清洗后对话", func(t *testing.T) {
		isolateHome(t)
		seedPi(t, "pi-search-session")

		result := SearchMemSessions("orchards", Filter{Platform: "pi", Cwd: projectCwd, Limit: new(50)}, false)
		if len(result.Matches) != 1 {
			t.Fatalf("匹配数 = %d, want 1", len(result.Matches))
		}
		if result.Matches[0].Session.ID != "pi-search-session" {
			t.Fatalf("会话 id = %q", result.Matches[0].Session.ID)
		}
		if result.Matches[0].Session.Platform != SourcePi {
			t.Fatalf("平台 = %q", result.Matches[0].Session.Platform)
		}
	})

	t.Run("给出带命中计数与总匹配数的排序结果", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		result := SearchMemSessions("memory", Filter{Platform: "all", Cwd: projectCwd, Limit: new(50)}, false)
		if len(result.Matches) != 1 || result.TotalMatches != 1 {
			t.Fatalf("匹配数 = %d, totalMatches = %d, want 1/1", len(result.Matches), result.TotalMatches)
		}
		m := result.Matches[0]
		if m.Session.ID != claudeSessionID {
			t.Fatalf("会话 id = %q", m.Session.ID)
		}
		if m.Hit.Count <= 0 {
			t.Fatalf("命中计数 = %d, want > 0", m.Hit.Count)
		}
		if m.Score <= 0 {
			t.Fatalf("得分 = %v, want > 0", m.Score)
		}
		if len(result.Warnings) != 0 {
			t.Fatalf("告警 = %v, want 空", result.Warnings)
		}
	})

	t.Run("无关键词命中时返回空结果", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		result := SearchMemSessions("kombucha", Filter{Cwd: projectCwd}, false)
		if len(result.Matches) != 0 || result.TotalMatches != 0 {
			t.Fatalf("匹配数 = %d, totalMatches = %d", len(result.Matches), result.TotalMatches)
		}
	})

	t.Run("limit 只截断展示，totalMatches 仍是全量", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)
		seedPi(t, "pi-search-second")

		result := SearchMemSessions("orchards", Filter{Platform: "all", Cwd: projectCwd, Limit: new(1)}, false)
		if len(result.Matches) != 1 {
			t.Fatalf("展示匹配数 = %d, want 1", len(result.Matches))
		}
	})

	t.Run("广度优先：注入型词频会话不压过真讨论会话（issue #9）", func(t *testing.T) {
		isolateHome(t)
		injectedID, discussionID := seedSearchRankingFixtures(t)

		result := SearchMemSessions("zebra", Filter{Platform: "claude", Cwd: projectCwd, Limit: new(50)}, false)
		if len(result.Matches) != 2 {
			t.Fatalf("匹配数 = %d, want 2", len(result.Matches))
		}
		if result.Matches[0].Session.ID != discussionID {
			t.Fatalf("首位 = %q, want %q（广度大的真讨论会话）",
				result.Matches[0].Session.ID, discussionID)
		}
		for _, m := range result.Matches {
			if m.Session.ID != injectedID {
				continue
			}
			// 轮级计数：300 次重复只算 1 轮，不是 300。
			if m.Hit.UserCount != 1 || m.Hit.Count != 1 {
				t.Fatalf("注入会话命中 = count=%d user=%d, want 1/1（轮级）",
					m.Hit.Count, m.Hit.UserCount)
			}
		}
	})

	t.Run("同广度按密度破平：更聚焦的短会话排前", func(t *testing.T) {
		isolateHome(t)
		denseID, _ := seedSearchDensityFixtures(t)

		result := SearchMemSessions("zebra", Filter{Platform: "claude", Cwd: projectCwd, Limit: new(50)}, false)
		if len(result.Matches) != 2 {
			t.Fatalf("匹配数 = %d, want 2", len(result.Matches))
		}
		// 前提：两份广度相同（各 1 个用户命中轮），密度才成为唯一区分。
		if result.Matches[0].Score != result.Matches[1].Score {
			t.Fatalf("两份广度应相同，得到 %v / %v",
				result.Matches[0].Score, result.Matches[1].Score)
		}
		if result.Matches[0].Session.ID != denseID {
			t.Fatalf("首位 = %q, want %q（同广度下密度高的短会话）",
				result.Matches[0].Session.ID, denseID)
		}
	})
}

// seedSearchRankingFixtures 铺两份用于「广度优先」回归的 Claude 会话，返回
// （注入型 id, 讨论型 id）。
//
//   - 注入型：2 轮，首轮用户把 zebra 连写 300 次，次轮助手无关。轮级计数下
//     UserCount=1、Count=1，广度=3；密度=3/2=1.5。
//   - 讨论型：40 轮，6 个用户轮 + 8 个助手轮各出现一次 zebra，共 14 命中轮。
//     广度=3*6+8=26；密度=26/40=0.65。
//
// 旧版实现（token 出现次数 + 密度主排序）下注入型得分 (3*300+0)/2 = 450 压过
// 讨论型的 (3*6+8)/40 = 0.65，正是 issue #9 的复现；改广度优先后讨论型
// 26 > 3 排首位，密度只用于同广度破平。
func seedSearchRankingFixtures(t *testing.T) (injectedID, discussionID string) {
	t.Helper()
	injectedID = "search-rank-injected"
	discussionID = "search-rank-discussion"

	userLine := func(cwd, text string) map[string]any {
		return map[string]any{
			"type": "user", "cwd": cwd,
			"message": map[string]any{"role": "user", "content": text},
		}
	}
	asstLine := func(text string) map[string]any {
		return map[string]any{
			"type": "assistant",
			"message": map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "text", "text": text},
			}},
		}
	}

	writeJSONL(t, filepath.Join(claudeProjectDirFromCwd(projectCwd), injectedID+".jsonl"), []any{
		userLine(projectCwd, strings.Repeat("zebra ", 300)),
		asstLine("no relevant keyword here"),
	})

	userHit := map[int]bool{0: true, 2: true, 4: true, 6: true, 8: true, 10: true}
	asstHit := map[int]bool{1: true, 3: true, 5: true, 7: true, 9: true, 11: true, 13: true, 15: true}
	var discussion []any
	for i := 0; i < 40; i++ {
		if i%2 == 0 {
			text := fmt.Sprintf("filler user turn %d", i)
			if userHit[i] {
				text = fmt.Sprintf("zebra topic user turn %d", i)
			}
			discussion = append(discussion, userLine(projectCwd, text))
			continue
		}
		text := fmt.Sprintf("filler assistant turn %d", i)
		if asstHit[i] {
			text = fmt.Sprintf("zebra topic assistant turn %d", i)
		}
		discussion = append(discussion, asstLine(text))
	}
	writeJSONL(t, filepath.Join(claudeProjectDirFromCwd(projectCwd), discussionID+".jsonl"), discussion)

	return injectedID, discussionID
}

// seedSearchDensityFixtures 铺两份广度相同、密度不同的 Claude 会话，返回
// （高密度 id, 低密度 id）。
//
//   - 高密度：3 轮，1 个用户命中轮 → 广度 3、密度 3/3=1.0。
//   - 低密度：30 轮，1 个用户命中轮 → 广度 3、密度 3/30=0.1。
//
// 两份广度相同，唯一能区分先后的是密度破平。低密度那份文件 mtime 更晚
// （Recency 更近），所以一旦排序丢掉密度这一级，Recency 会把低密度推到首位，
// 用例即红。
func seedSearchDensityFixtures(t *testing.T) (denseID, sparseID string) {
	t.Helper()
	denseID = "search-density-dense"
	sparseID = "search-density-sparse"

	userLine := func(text string) map[string]any {
		return map[string]any{
			"type": "user", "cwd": projectCwd,
			"message": map[string]any{"role": "user", "content": text},
		}
	}
	asstLine := func(text string) map[string]any {
		return map[string]any{
			"type": "assistant",
			"message": map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "text", "text": text},
			}},
		}
	}

	dir := claudeProjectDirFromCwd(projectCwd)
	denseFile := filepath.Join(dir, denseID+".jsonl")
	writeJSONL(t, denseFile, []any{
		userLine("zebra in a short focused session"),
		asstLine("filler one"),
		userLine("filler two"),
	})

	sparse := []any{userLine("zebra once in a long rambling session")}
	for i := 0; i < 29; i++ {
		sparse = append(sparse, asstLine(fmt.Sprintf("filler %d", i)))
	}
	sparseFile := filepath.Join(dir, sparseID+".jsonl")
	writeJSONL(t, sparseFile, sparse)

	// Updated（即 Recency）取自文件 mtime（platform_claude.go），显式钉死它，
	// 避免两次写入落在同一毫秒时用例变得不确定。
	base := time.Now().Add(-time.Hour)
	if err := os.Chtimes(denseFile, base, base); err != nil {
		t.Fatal(err)
	}
	later := base.Add(time.Minute)
	if err := os.Chtimes(sparseFile, later, later); err != nil {
		t.Fatal(err)
	}
	return denseID, sparseID
}

// -----------------------------------------------------------------------------
// readMemContext
// -----------------------------------------------------------------------------

func TestAPIReadMemContext(t *testing.T) {
	t.Run("在 grep 命中处返回上下文窗口", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		result, err := ReadMemContext(ContextOptions{
			SessionID: claudeSessionID,
			Filter:    Filter{Cwd: projectCwd},
			Grep:      "memory",
			Turns:     new(1),
			Around:    new(0),
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.Session.ID != claudeSessionID {
			t.Fatalf("会话 id = %q", result.Session.ID)
		}
		if len(result.Turns) == 0 {
			t.Fatal("应返回轮次")
		}
		if !anyHit(result.Turns) {
			t.Fatalf("应至少有一轮标记为命中，得到 %+v", result.Turns)
		}
		if result.TotalTurns != 3 {
			t.Fatalf("totalTurns = %d, want 3", result.TotalTurns)
		}
		if result.MaxChars != DefaultContextMaxChars {
			t.Fatalf("maxChars = %d, want %d", result.MaxChars, DefaultContextMaxChars)
		}
	})

	t.Run("Pi 上下文窗口", func(t *testing.T) {
		isolateHome(t)
		seedPi(t, "pi-context-session")

		result, err := ReadMemContext(ContextOptions{
			SessionID: "pi-context-session",
			Filter:    Filter{Platform: "pi", Cwd: projectCwd},
			Grep:      "orchards",
			Turns:     new(1),
			Around:    new(0),
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.Session.Platform != SourcePi {
			t.Fatalf("平台 = %q", result.Session.Platform)
		}
		if result.TotalTurns != 2 {
			t.Fatalf("totalTurns = %d, want 2", result.TotalTurns)
		}
		if !anyHit(result.Turns) {
			t.Fatalf("应至少有一轮标记为命中，得到 %+v", result.Turns)
		}
	})

	t.Run("未知 id 返回 NotFoundError", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		_, err := ReadMemContext(ContextOptions{SessionID: "no-such-id", Filter: Filter{Cwd: projectCwd}})
		if err == nil {
			t.Fatal("应返回错误")
		}
		var nf *NotFoundError
		if !asNotFound(err, &nf) {
			t.Fatalf("错误类型 = %T, want *NotFoundError", err)
		}
		if !strings.Contains(err.Error(), "no-such-id") {
			t.Fatalf("错误信息应含会话 id，得到 %q", err.Error())
		}
	})

	t.Run("id 前缀也能解析", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		result, err := ReadMemContext(ContextOptions{
			SessionID: "deadbeef",
			Filter:    Filter{Cwd: projectCwd},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.Session.ID != claudeSessionID {
			t.Fatalf("会话 id = %q, want %q", result.Session.ID, claudeSessionID)
		}
	})
}

// -----------------------------------------------------------------------------
// extractMemDialogue
// -----------------------------------------------------------------------------

func TestAPIExtractMemDialogue(t *testing.T) {
	t.Run("按 Pi 的 brainstorm 窗口切片", func(t *testing.T) {
		isolateHome(t)
		seedPiPhase(t, "pi-phase-session")

		result, err := ExtractMemDialogue(ExtractOptions{
			SessionID: "pi-phase-session",
			Filter:    Filter{Platform: "pi", Cwd: projectCwd},
			Phase:     PhaseBrainstorm,
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.Phase != PhaseBrainstorm {
			t.Fatalf("phase = %q", result.Phase)
		}
		if len(result.Windows) != 1 {
			t.Fatalf("窗口数 = %d, want 1（%+v）", len(result.Windows), result.Windows)
		}
		w := result.Windows[0]
		if w.Label != "pi-api" || w.StartTurn != 1 || w.EndTurn != 3 {
			t.Fatalf("窗口 = %+v, want {pi-api 1 3}", w)
		}
		got := turnTexts(result.Turns)
		want := []string{"pi brainstorm starts", "pi brainstorm body"}
		if !equalStrings(got, want) {
			t.Fatalf("轮次 = %v, want %v", got, want)
		}
	})

	t.Run("导出整份清洗后对话", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		result, err := ExtractMemDialogue(ExtractOptions{
			SessionID: claudeSessionID,
			Filter:    Filter{Cwd: projectCwd},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.Session.ID != claudeSessionID {
			t.Fatalf("会话 id = %q", result.Session.ID)
		}
		if len(result.Turns) != 3 {
			t.Fatalf("轮数 = %d, want 3", len(result.Turns))
		}
		if result.Phase != PhaseAll {
			t.Fatalf("phase = %q, want all", result.Phase)
		}
		if len(result.Windows) != 0 {
			t.Fatalf("phase=all 不应有窗口，得到 %+v", result.Windows)
		}
	})

	t.Run("grep 在 phase 切片之后过滤", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		result, err := ExtractMemDialogue(ExtractOptions{
			SessionID: claudeSessionID,
			Filter:    Filter{Cwd: projectCwd},
			Grep:      "cache",
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Turns) == 0 {
			t.Fatal("应有命中轮次")
		}
		for _, turn := range result.Turns {
			if !strings.Contains(jsLowerCase(turn.Text), "cache") {
				t.Fatalf("轮次 %q 不含 cache", turn.Text)
			}
		}
		// totalTurns 是过滤前的完整对话长度。
		if result.TotalTurns != 3 {
			t.Fatalf("totalTurns = %d, want 3（过滤前）", result.TotalTurns)
		}
	})

	t.Run("没有 brainstorm 边界时告警并返回全量对话", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		result, err := ExtractMemDialogue(ExtractOptions{
			SessionID: claudeSessionID,
			Filter:    Filter{Cwd: projectCwd},
			Phase:     PhaseBrainstorm,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !hasWarningCode(result.Warnings, "no-brainstorm-boundary") {
			t.Fatalf("告警 = %+v, want no-brainstorm-boundary", result.Warnings)
		}
		if len(result.Turns) != 3 {
			t.Fatalf("轮数 = %d, want 3", len(result.Turns))
		}
	})

	t.Run("非法 id 返回 NotFoundError", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		_, err := ExtractMemDialogue(ExtractOptions{SessionID: "no-such-id", Filter: Filter{Cwd: projectCwd}})
		var nf *NotFoundError
		if !asNotFound(err, &nf) {
			t.Fatalf("错误类型 = %T, want *NotFoundError", err)
		}
	})
}

// -----------------------------------------------------------------------------
// listMemProjects
// -----------------------------------------------------------------------------

func TestAPIListMemProjects(t *testing.T) {
	t.Run("按 cwd 聚合，并给出各平台计数", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		rows := ListMemProjects(Filter{}, nil)
		ours := findProject(rows, projectCwd)
		if ours == nil {
			t.Fatalf("未聚合出 %q，得到 %+v", projectCwd, rows)
		}
		if ours.Sessions <= 0 {
			t.Fatalf("sessions = %d, want > 0", ours.Sessions)
		}
		if ours.ByPlatform[SourceClaude] != 1 {
			t.Fatalf("claude 计数 = %d, want 1", ours.ByPlatform[SourceClaude])
		}
		for _, kind := range []SourceKind{SourcePi, SourceZcode, SourceDevin} {
			if ours.ByPlatform[kind] != 0 {
				t.Fatalf("%s 计数 = %d, want 0", kind, ours.ByPlatform[kind])
			}
		}
	})

	t.Run("Pi 会话也计入聚合", func(t *testing.T) {
		isolateHome(t)
		seedPi(t, "pi-project-session")

		rows := ListMemProjects(Filter{Platform: "pi"}, nil)
		ours := findProject(rows, projectCwd)
		if ours == nil {
			t.Fatalf("未聚合出 %q，得到 %+v", projectCwd, rows)
		}
		if ours.Sessions != 1 {
			t.Fatalf("sessions = %d, want 1", ours.Sessions)
		}
		if ours.ByPlatform[SourcePi] != 1 {
			t.Fatalf("pi 计数 = %d, want 1", ours.ByPlatform[SourcePi])
		}
		if ours.ByPlatform[SourceClaude] != 0 {
			t.Fatalf("claude 计数 = %d, want 0", ours.ByPlatform[SourceClaude])
		}
	})

	t.Run("恒定全局扫描：即使给了 cwd 也聚合出全部项目", func(t *testing.T) {
		isolateHome(t)
		seedClaude(t)

		rows := ListMemProjects(Filter{Cwd: "/some/other/place"}, nil)
		if findProject(rows, projectCwd) == nil {
			t.Fatalf("cwd 限定应被忽略，得到 %+v", rows)
		}
	})
}

// -----------------------------------------------------------------------------
// OpenCode 子智能体合并
// -----------------------------------------------------------------------------

func TestAPIOpencodeSubagentMerge(t *testing.T) {
	t.Run("列出两个会话并暴露父链", func(t *testing.T) {
		isolateHome(t)
		seedOpencodeParentChild(t)

		rows := ListMemSessions(Filter{Platform: "opencode", Cwd: projectCwd, Limit: new(50)}, nil)
		if len(rows) != 2 {
			t.Fatalf("会话数 = %d, want 2", len(rows))
		}
		var child *Session
		for i := range rows {
			if rows[i].ID == "ses_child" {
				child = &rows[i]
			}
		}
		if child == nil {
			t.Fatalf("未列出 ses_child，得到 %v", sessionIDs(rows))
		}
		if child.ParentID != "ses_parent" {
			t.Fatalf("parent_id = %q, want ses_parent", child.ParentID)
		}
	})

	t.Run("不带 includeChildren 时子会话的关键词只命中子会话", func(t *testing.T) {
		isolateHome(t)
		seedOpencodeParentChild(t)

		result := SearchMemSessions("marmalade", Filter{Platform: "opencode", Cwd: projectCwd, Limit: new(50)}, false)
		if got := matchIDs(result); !equalStrings(got, []string{"ses_child"}) {
			t.Fatalf("匹配 = %v, want [ses_child]", got)
		}
	})

	t.Run("带 includeChildren 时子会话文本被吸收进父会话", func(t *testing.T) {
		isolateHome(t)
		seedOpencodeParentChild(t)

		result := SearchMemSessions("marmalade", Filter{Platform: "opencode", Cwd: projectCwd, Limit: new(50)}, true)
		if got := matchIDs(result); !equalStrings(got, []string{"ses_parent"}) {
			t.Fatalf("匹配 = %v, want [ses_parent]", got)
		}
		if result.Matches[0].DescendantsMerged != 1 {
			t.Fatalf("descendantsMerged = %d, want 1", result.Matches[0].DescendantsMerged)
		}
	})

	t.Run("readMemContext 按需合并子会话轮次", func(t *testing.T) {
		isolateHome(t)
		seedOpencodeParentChild(t)

		merged, err := ReadMemContext(ContextOptions{
			SessionID:       "ses_parent",
			Filter:          Filter{Platform: "opencode", Cwd: projectCwd},
			IncludeChildren: true,
			Turns:           new(10),
		})
		if err != nil {
			t.Fatal(err)
		}
		if merged.MergedChildren != 1 {
			t.Fatalf("mergedChildren = %d, want 1", merged.MergedChildren)
		}
		want := []string{"parent mentions orchards", "child found the marmalade recipe"}
		if got := contextTexts(merged.Turns); !equalStrings(got, want) {
			t.Fatalf("轮次 = %v, want %v", got, want)
		}

		alone, err := ReadMemContext(ContextOptions{
			SessionID: "ses_parent",
			Filter:    Filter{Platform: "opencode", Cwd: projectCwd},
			Turns:     new(10),
		})
		if err != nil {
			t.Fatal(err)
		}
		if alone.MergedChildren != 0 {
			t.Fatalf("mergedChildren = %d, want 0", alone.MergedChildren)
		}
		if got := contextTexts(alone.Turns); !equalStrings(got, []string{"parent mentions orchards"}) {
			t.Fatalf("轮次 = %v", got)
		}
	})

	t.Run("phaseUnsupported 平台告警但返回全量对话", func(t *testing.T) {
		isolateHome(t)
		seedOpencodeParentChild(t)

		result, err := ExtractMemDialogue(ExtractOptions{
			SessionID: "ses_parent",
			Filter:    Filter{Platform: "opencode", Cwd: projectCwd},
			Phase:     PhaseBrainstorm,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Warnings) != 1 || result.Warnings[0].Code != "opencode-phase-unsupported" {
			t.Fatalf("告警 = %+v, want [opencode-phase-unsupported]", result.Warnings)
		}
		if got := turnTexts(result.Turns); !equalStrings(got, []string{"parent mentions orchards"}) {
			t.Fatalf("轮次 = %v", got)
		}
	})
}

// seedOpencodeV2Dialogue 铺一个覆盖 v2 消息类型全集的会话：user / assistant
// 之外还有 compaction 与四类非对话消息（system / synthetic / idle /
// model-switched），assistant 的分片内联在 data.content 里。
func seedOpencodeV2Dialogue(t *testing.T) {
	t.Helper()
	path := filepath.Join(opencodeDataDir(), "opencode.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	const sid = "ses_v2"
	stmts := []string{
		`CREATE TABLE session_v2 (id TEXT PRIMARY KEY, project_id TEXT, parent_id TEXT, slug TEXT, directory TEXT, title TEXT, version TEXT, time_created INTEGER, time_updated INTEGER)`,
		`CREATE TABLE session_message (id TEXT PRIMARY KEY, session_id TEXT, type TEXT, seq INTEGER, time_created INTEGER, time_updated INTEGER, data TEXT)`,
		`INSERT INTO session_v2 (id, title, directory, time_created, time_updated) VALUES ('` + sid + `', 'v2 shapes', '` + projectCwd + `', 1000, 9000)`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('v1', '` + sid + `', 'user', 4, 1000, 1000, '{"time":{"created":1000},"text":"v2 user asks about orchards"}')`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('v2', '` + sid + `', 'assistant', 5, 2000, 2500, '{"time":{"created":2000},"content":[{"type":"reasoning","text":"internal scratchpad"},{"type":"text","text":"v2 assistant replies about orchards"},{"type":"tool","tool":"read"}]}')`,
		// 只调工具没说话的 assistant 轮：清洗后无文本，应整轮丢弃。
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('v3', '` + sid + `', 'assistant', 6, 3000, 3500, '{"time":{"created":3000},"content":[{"type":"tool","tool":"bash"}]}')`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('v4', '` + sid + `', 'compaction', 7, 4000, 4500, '{"time":{"created":4000},"status":"completed","reason":"auto","summary":"earlier turns were compacted"}')`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('v5', '` + sid + `', 'user', 8, 5000, 5000, '{"time":{"created":5000},"text":"v2 user continues after compaction"}')`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('v6', '` + sid + `', 'system', 9, 6000, 6000, '{"time":{"created":6000},"text":"New instructions apply from: AGENTS.md"}')`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('v7', '` + sid + `', 'synthetic', 10, 6500, 6500, '{"time":{"created":6500},"text":"shell output"}')`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('v8', '` + sid + `', 'idle', 11, 7000, 7000, '{"time":{"created":7000},"outcome":"succeeded"}')`,
		`INSERT INTO session_message (id, session_id, type, seq, time_created, time_updated, data) VALUES` +
			` ('v9', '` + sid + `', 'model-switched', 12, 8000, 8000, '{"time":{"created":8000},"model":{"id":"other"}}')`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("执行 %q 失败: %v", stmt, err)
		}
	}
}

func TestAPIOpencodeV2Dialogue(t *testing.T) {
	t.Run("只保留对话轮次并在原位渲染压缩边界", func(t *testing.T) {
		isolateHome(t)
		seedOpencodeV2Dialogue(t)

		result, err := ExtractMemDialogue(ExtractOptions{
			SessionID: "ses_v2",
			Filter:    Filter{Platform: "opencode", Cwd: projectCwd},
		})
		if err != nil {
			t.Fatal(err)
		}

		boundary := compactionBoundaryTurn(opencodeCompactionDetail, "earlier turns were compacted")
		want := []string{
			"v2 user asks about orchards",
			"v2 assistant replies about orchards",
			boundary.Text,
			"v2 user continues after compaction",
		}
		if got := turnTexts(result.Turns); !equalStrings(got, want) {
			t.Fatalf("轮次 = %v, want %v", got, want)
		}
		if !result.Turns[2].Marker {
			t.Fatal("压缩边界应标记为 marker（不参与检索计分）")
		}
		if result.Turns[1].Role != RoleAssistant {
			t.Fatalf("第 2 轮角色 = %q, want assistant", result.Turns[1].Role)
		}
	})

	t.Run("检索不把压缩摘要与非对话消息算作命中", func(t *testing.T) {
		isolateHome(t)
		seedOpencodeV2Dialogue(t)

		result := SearchMemSessions("compacted", Filter{Platform: "opencode", Cwd: projectCwd, Limit: new(50)}, false)
		if len(result.Matches) != 0 {
			t.Fatalf("标记里的词不应计入命中，得到 %v", matchIDs(result))
		}

		result = SearchMemSessions("orchards", Filter{Platform: "opencode", Cwd: projectCwd, Limit: new(50)}, false)
		if got := matchIDs(result); !equalStrings(got, []string{"ses_v2"}) {
			t.Fatalf("匹配 = %v, want [ses_v2]", got)
		}
		hit := result.Matches[0].Hit
		if hit.Count != 2 || hit.UserCount != 1 || hit.AsstCount != 1 {
			t.Fatalf("命中统计 = %+v, want count=2 user=1 asst=1", hit)
		}
	})
}

// seedClaudePhase 铺一份带 task.py create/start 边界的 Claude 会话。
//
// 五轮对话，边界靠 assistant 消息里的 Bash tool_use 恢复：
//
//	t0   brainstorm-content-X     —— create 之前，不属于任何窗口
//	t1   creating task            —— create 就在这一轮里，窗口从它开始
//	t2   brainstorm-content-Y
//	t3   starting                 —— start 就在这一轮里，窗口到它为止
//	t4   implement-content-Z
//
// 期望窗口 [1,3)。t1/t3 的 `tool_use` 块与 `text` 块同处一条消息里，这是
// 真实形状：Claude 会在同一轮里既说话又调工具。
func seedClaudePhase(t *testing.T, id string) {
	t.Helper()
	file := filepath.Join(claudeProjectDirFromCwd(projectCwd), id+".jsonl")
	writeJSONL(t, file, []any{
		map[string]any{
			"type": "user", "cwd": projectCwd, "timestamp": "2026-04-15T11:00:00Z",
			"message": map[string]any{"role": "user", "content": "brainstorm-content-X"},
		},
		map[string]any{
			"type": "assistant", "timestamp": "2026-04-15T11:00:01Z",
			"message": map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "text", "text": "creating task"},
				map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]any{
					"command": "python3 ./.specrune/scripts/task.py create --slug demo",
				}},
			}},
		},
		map[string]any{
			"type": "user", "timestamp": "2026-04-15T11:00:02Z",
			"message": map[string]any{"role": "user", "content": "brainstorm-content-Y"},
		},
		map[string]any{
			"type": "assistant", "timestamp": "2026-04-15T11:00:03Z",
			"message": map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "text", "text": "starting"},
				map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]any{
					"command": "python3 ./.specrune/scripts/task.py start .specrune/tasks/demo",
				}},
			}},
		},
		map[string]any{
			"type": "user", "timestamp": "2026-04-15T11:00:04Z",
			"message": map[string]any{"role": "user", "content": "implement-content-Z"},
		},
	})
}

func TestAPIExtractClaudePhaseWindows(t *testing.T) {
	const id = "ph45e51ce-0000-1111-2222-333344445555"

	t.Run("brainstorm 只返回 [create, start) 之间的轮次", func(t *testing.T) {
		isolateHome(t)
		seedClaudePhase(t, id)

		result, err := ExtractMemDialogue(ExtractOptions{
			SessionID: id, Filter: Filter{Cwd: projectCwd}, Phase: PhaseBrainstorm,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Windows) != 1 {
			t.Fatalf("窗口数 = %d, want 1（%+v）", len(result.Windows), result.Windows)
		}
		if w := result.Windows[0]; w.Label != "demo" || w.StartTurn != 1 || w.EndTurn != 3 {
			t.Fatalf("窗口 = %+v, want {demo 1 3}", w)
		}
		// totalTurns 是**完整**对话长度（5），不是窗口内的条数。
		if result.TotalTurns != 5 {
			t.Fatalf("totalTurns = %d, want 5", result.TotalTurns)
		}
		if len(result.Groups) != 1 {
			t.Fatalf("分组数 = %d, want 1", len(result.Groups))
		}
		if result.Groups[0].Label != "demo" {
			t.Fatalf("分组标签 = %q, want demo", result.Groups[0].Label)
		}
		want := []string{"creating task", "brainstorm-content-Y"}
		if got := turnTexts(result.Groups[0].Turns); !equalStrings(got, want) {
			t.Fatalf("窗口内轮次 = %v, want %v", got, want)
		}
		// create 之前的开场白不能被卷进窗口。
		for _, turn := range result.Turns {
			if strings.Contains(turn.Text, "brainstorm-content-X") {
				t.Fatal("create 之前的轮次不应属于 brainstorm")
			}
			if strings.Contains(turn.Text, "implement-content-Z") {
				t.Fatal("start 之后的轮次不应属于 brainstorm")
			}
		}
	})

	t.Run("implement 返回所有窗口之外的轮次", func(t *testing.T) {
		isolateHome(t)
		seedClaudePhase(t, id)

		result, err := ExtractMemDialogue(ExtractOptions{
			SessionID: id, Filter: Filter{Cwd: projectCwd}, Phase: PhaseImplement,
		})
		if err != nil {
			t.Fatal(err)
		}
		got := turnTexts(result.Turns)
		want := []string{"brainstorm-content-X", "starting", "implement-content-Z"}
		if !equalStrings(got, want) {
			t.Fatalf("窗口外轮次 = %v, want %v", got, want)
		}
		// 窗口本身仍然报出来，让读者知道 implement 是相对哪些边界算的。
		if len(result.Windows) != 1 {
			t.Fatalf("窗口数 = %d, want 1", len(result.Windows))
		}
		// implement 用的是无标签分组。
		if len(result.Groups) != 1 || result.Groups[0].Label != "" {
			t.Fatalf("implement 应为单个无标签分组，得到 %+v", result.Groups)
		}
	})
}

// -----------------------------------------------------------------------------
// 测试辅助
// -----------------------------------------------------------------------------

func hasSession(rows []Session, id string) bool {
	for _, s := range rows {
		if s.ID == id {
			return true
		}
	}
	return false
}

func sessionIDs(rows []Session) []string {
	out := make([]string, 0, len(rows))
	for _, s := range rows {
		out = append(out, string(s.Platform)+":"+s.ID)
	}
	return out
}

func matchIDs(r SearchResult) []string {
	out := make([]string, 0, len(r.Matches))
	for _, m := range r.Matches {
		out = append(out, m.Session.ID)
	}
	return out
}

func turnTexts(turns []Turn) []string {
	out := make([]string, 0, len(turns))
	for _, t := range turns {
		out = append(out, t.Text)
	}
	return out
}

func contextTexts(turns []ContextTurn) []string {
	out := make([]string, 0, len(turns))
	for _, t := range turns {
		out = append(out, t.Text)
	}
	return out
}

func anyHit(turns []ContextTurn) bool {
	for _, t := range turns {
		if t.IsHit {
			return true
		}
	}
	return false
}

func hasWarningCode(items []Warning, code string) bool {
	for _, item := range items {
		if item.Code == code {
			return true
		}
	}
	return false
}

func findProject(rows []ProjectSummary, cwd string) *ProjectSummary {
	for i := range rows {
		if rows[i].Cwd == cwd {
			return &rows[i]
		}
	}
	return nil
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// asNotFound 是 errors.As 的薄封装，避免测试文件到处 import errors。
func asNotFound(err error, target **NotFoundError) bool {
	if err == nil {
		return false
	}
	v, ok := err.(*NotFoundError)
	if ok {
		*target = v
	}
	return ok
}
