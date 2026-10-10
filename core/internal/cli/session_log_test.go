package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// -----------------------------------------------------------------------------
// `specrune session log` —— journal 读侧
// -----------------------------------------------------------------------------

// sessionLogFixture 建一个带开发者身份与若干逐会话记录的临时仓库。
//
// 读侧已收敛为单代（req:sessions-memory#read-side-single-generation）：只读 `.specrune/sessions/<id>.md`，不再读旧 journal，
// 所以 fixture 直接造记录——测试表达的就是「读侧只读记录」这件事。
//
// TRELLIS_DEVELOPER 必须清空：Developer() 的第一顺位是环境变量，开发机上恰好设了
// 它就会让用例读到别人的身份。
func sessionLogFixture(t *testing.T, dev string, recordCount int) string {
	t.Helper()
	t.Setenv("TRELLIS_DEVELOPER", "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".specrune", "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".specrune", ".developer"),
		[]byte("name="+dev+"\ninitialized_at=2026-09-24T00:00:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 每个文件一条记录，created 随序递增 —— 投影序与文件序一致。
	for n := 1; n <= recordCount; n++ {
		id := strconv.Itoa(n)
		body := "---\n" +
			"schema: 1\n" +
			"id: 20261001T00" + id + "00-aaaa\n" +
			"session: \n" +
			"created: 2026-10-01T00:" + id + ":00+08:00\n" +
			"developer: " + dev + "\n" +
			"platform: \n" +
			"branch: master\n" +
			"task: 任务" + id + "\n" +
			"status: Completed\n" +
			"title: 会话" + id + "\n" +
			"---\n\n" +
			"### Git Commits\n\n| Commit | Message |\n|--------|---------|\n" +
			"| `" + id + "abc1234` | 提交 |\n\n" +
			"### Summary\n\n摘要正文。\n\n" +
			"### Status\n\n[OK] **Completed**\n"
		if err := os.WriteFile(filepath.Join(root, ".specrune", "sessions",
			"20261001T00"+id+"00-aaaa.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func runSessionCLI(t *testing.T, cwd string, args ...string) cliResult {
	t.Helper()
	var out, errBuf strings.Builder
	app := &App{Version: "test", Stdout: &out, Stderr: &errBuf, Stdin: strings.NewReader(""), Cwd: cwd}
	code := app.Run(append([]string{"session"}, args...))
	return cliResult{Stdout: out.String(), Stderr: errBuf.String(), Code: code}
}

// TestSessionLogListsRecentSessions 默认列最近 3 条、按编号倒序。
func TestSessionLogListsRecentSessions(t *testing.T) {
	root := sessionLogFixture(t, "alice", 5)
	got := runSessionCLI(t, root, "log")
	if got.Code != 0 {
		t.Fatalf("退出码应为 0，实际 %d（stderr: %s）", got.Code, got.Stderr)
	}
	lines := strings.Split(strings.TrimSpace(got.Stdout), "\n")
	if len(lines) != 3 {
		t.Fatalf("默认应列 3 条，实际 %d 条:\n%s", len(lines), got.Stdout)
	}
	if !strings.HasPrefix(lines[0], "#5 ") || !strings.HasPrefix(lines[1], "#4 ") || !strings.HasPrefix(lines[2], "#3 ") {
		t.Errorf("应为最新 3 条且倒序:\n%s", got.Stdout)
	}
	for _, want := range []string{"task=任务5", "Completed"} {
		if !strings.Contains(got.Stdout, want) {
			t.Errorf("输出缺 %q:\n%s", want, got.Stdout)
		}
	}
	if strings.Contains(got.Stdout, "摘要正文") {
		t.Errorf("摘要正文不该出现在摘要行里:\n%s", got.Stdout)
	}
}

// TestSessionLogNumericOrderAcrossRotation 是轮转排序的 CLI 面回归。
//
// 12 个 journal 文件时，字典序会把 journal-10 排到 journal-2 前面，
// 输出看起来「有 12 条」，但顺序是错的。
func TestSessionLogNumericOrderAcrossRotation(t *testing.T) {
	root := sessionLogFixture(t, "alice", 12)
	got := runSessionCLI(t, root, "log", "-n", "12")
	if got.Code != 0 {
		t.Fatalf("退出码应为 0，实际 %d", got.Code)
	}
	lines := strings.Split(strings.TrimSpace(got.Stdout), "\n")
	if len(lines) != 12 {
		t.Fatalf("应列 12 条，实际 %d:\n%s", len(lines), got.Stdout)
	}
	for i, line := range lines {
		want := "#" + strconv.Itoa(12-i)
		if !strings.HasPrefix(line, want+" ") {
			t.Fatalf("第 %d 行应为 %s 开头:\n%s", i+1, want, got.Stdout)
		}
	}
}

// TestSessionLogLimitFlag 覆盖 -n 的取值与非法值。
func TestSessionLogLimitFlag(t *testing.T) {
	root := sessionLogFixture(t, "alice", 5)

	if got := runSessionCLI(t, root, "log", "-n", "1"); strings.Count(strings.TrimSpace(got.Stdout), "\n") != 0 {
		t.Errorf("-n 1 应只列 1 条:\n%s", got.Stdout)
	}
	if got := runSessionCLI(t, root, "log", "-n", "5"); len(strings.Split(strings.TrimSpace(got.Stdout), "\n")) != 5 {
		t.Errorf("-n 5 应列 5 条:\n%s", got.Stdout)
	}
	// 用法错误 → 退出码 2
	for _, bad := range [][]string{{"log", "-n", "0"}, {"log", "-n", "abc"}, {"log", "-n", "-1"}} {
		if got := runSessionCLI(t, root, bad...); got.Code != 2 {
			t.Errorf("%v 应是用法错误（退出码 2），实际 %d", bad, got.Code)
		}
	}
}

// TestSessionLogGrep 覆盖关键词检索与零命中。
func TestSessionLogGrep(t *testing.T) {
	root := sessionLogFixture(t, "alice", 5)

	got := runSessionCLI(t, root, "log", "--grep", "任务3")
	if got.Code != 0 {
		t.Fatalf("退出码应为 0，实际 %d", got.Code)
	}
	if !strings.Contains(got.Stdout, "#3 ") {
		t.Errorf("应命中 Session 3:\n%s", got.Stdout)
	}
	if strings.Contains(got.Stdout, "#4 ") {
		t.Errorf("不该命中无关条目:\n%s", got.Stdout)
	}

	// 零命中是查询结果，不是失败 → 退出码 0
	miss := runSessionCLI(t, root, "log", "--grep", "不存在的关键词")
	if miss.Code != 0 {
		t.Errorf("零命中应是退出码 0，实际 %d", miss.Code)
	}
	if !strings.Contains(miss.Stdout, "没有会话命中") {
		t.Errorf("零命中应有明确提示:\n%s", miss.Stdout)
	}

	// 与 --session 互斥
	if got := runSessionCLI(t, root, "log", "--grep", "x", "--session", "3"); got.Code != 2 {
		t.Errorf("--grep 与 --session 同用应是用法错误（退出码 2），实际 %d", got.Code)
	}
}

// TestSessionLogSessionBody 覆盖 --session 的命中、未命中与用法错误。
func TestSessionLogSessionBody(t *testing.T) {
	root := sessionLogFixture(t, "alice", 5)

	got := runSessionCLI(t, root, "log", "--session", "2")
	if got.Code != 0 {
		t.Fatalf("退出码应为 0，实际 %d（stderr: %s）", got.Code, got.Stderr)
	}
	if !strings.Contains(got.Stdout, "title: 会话2") {
		t.Errorf("应输出该条记录完整正文（含 frontmatter）:\n%s", got.Stdout)
	}
	if !strings.Contains(got.Stdout, "摘要正文") {
		t.Errorf("完整正文应含 Summary:\n%s", got.Stdout)
	}

	// 查无此条 = 执行失败（1），不是用法错误（2）：调用方式没错。
	miss := runSessionCLI(t, root, "log", "--session", "99")
	if miss.Code != 1 {
		t.Errorf("未命中应是退出码 1，实际 %d", miss.Code)
	}
	if !strings.Contains(miss.Stderr, "没有编号为 99") {
		t.Errorf("未命中应给出可操作提示:\n%s", miss.Stderr)
	}

	for _, bad := range [][]string{{"log", "--session", "0"}, {"log", "--session", "x"}} {
		if got := runSessionCLI(t, root, bad...); got.Code != 2 {
			t.Errorf("%v 应是用法错误（退出码 2），实际 %d", bad, got.Code)
		}
	}
}

// TestSessionLogJSON 覆盖结构化输出。
func TestSessionLogJSON(t *testing.T) {
	root := sessionLogFixture(t, "alice", 4)

	var entries []map[string]any
	got := runSessionCLI(t, root, "log", "-n", "2", "--json")
	if got.Code != 0 {
		t.Fatalf("退出码应为 0，实际 %d", got.Code)
	}
	if err := json.Unmarshal([]byte(got.Stdout), &entries); err != nil {
		t.Fatalf("--json 输出不是合法 JSON: %v\n%s", err, got.Stdout)
	}
	if len(entries) != 2 {
		t.Fatalf("应有 2 条，实际 %d: %s", len(entries), got.Stdout)
	}
	if entries[0]["num"] != float64(4) {
		t.Errorf("第一条应是 Session 4（最新），实际 %v", entries[0]["num"])
	}
	if _, ok := entries[0]["task"]; !ok {
		t.Errorf("JSON 应含 task 字段: %s", got.Stdout)
	}

	// 检索的 JSON 形态
	var search map[string]any
	g := runSessionCLI(t, root, "log", "--grep", "任务1", "--json")
	if g.Code != 0 {
		t.Fatalf("退出码应为 0，实际 %d", g.Code)
	}
	if err := json.Unmarshal([]byte(g.Stdout), &search); err != nil {
		t.Fatalf("--grep --json 不是合法 JSON: %v\n%s", err, g.Stdout)
	}
	if _, ok := search["matches"]; !ok {
		t.Errorf("--grep --json 应含 matches 字段: %s", g.Stdout)
	}

	// 零命中时 matches 必须是 [] 而不是 null：列表分支已经为「脚本少一个分支」
	// 做过归一，检索分支若吐 null，同一个 --json 契约就有了两种空值形状。
	empty := runSessionCLI(t, root, "log", "--grep", "不存在的关键词", "--json")
	if empty.Code != 0 {
		t.Fatalf("零命中应是退出码 0，实际 %d", empty.Code)
	}
	if !strings.Contains(empty.Stdout, `"matches": []`) {
		t.Errorf("零命中时 matches 应为空数组而非 null: %s", empty.Stdout)
	}
}

// TestSessionLogWithoutRecords 无记录时给提示且退出码为 0。
func TestSessionLogWithoutRecords(t *testing.T) {
	t.Setenv("TRELLIS_DEVELOPER", "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".specrune", "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := runSessionCLI(t, root, "log")
	if got.Code != 0 {
		t.Errorf("无记录应是退出码 0（查询无结果），实际 %d", got.Code)
	}
	if !strings.Contains(got.Stdout, "还没有会话记录") {
		t.Errorf("无记录应有明确提示:\n%s", got.Stdout)
	}

	// --json 在无数据时给空数组而非 null，脚本少一个分支
	var entries []map[string]any
	if j := runSessionCLI(t, root, "log", "--json"); j.Code != 0 {
		t.Fatalf("退出码应为 0，实际 %d", j.Code)
	} else if err := json.Unmarshal([]byte(j.Stdout), &entries); err != nil {
		t.Fatalf("无数据时 --json 应输出 []: %v\n%s", err, j.Stdout)
	} else if len(entries) != 0 {
		t.Errorf("无数据时应为空数组: %s", j.Stdout)
	}
}

// TestSessionHelpListsBothSubcommands 钉住 help 同时列出读与写。
//
// 加了 log 子命令却只在 help 里留 record，等于把读侧藏起来——而「藏起来」正是
// journal 至今没人读的原因之一。
func TestSessionHelpListsBothSubcommands(t *testing.T) {
	root := sessionLogFixture(t, "alice", 1)
	// runSessionCLI 自己补上组名 "session"，这里只传子命令位。
	for _, args := range [][]string{{}, {"help"}, {"-h"}, {"--help"}} {
		got := runSessionCLI(t, root, args...)
		if got.Code != 0 {
			t.Fatalf("%v 退出码应为 0，实际 %d", args, got.Code)
		}
		for _, want := range []string{"record", "log", "--next-step", "--grep", "--session"} {
			if !strings.Contains(got.Stdout, want) {
				t.Errorf("%v 的 help 缺 %q:\n%s", args, want, got.Stdout)
			}
		}
	}
}
