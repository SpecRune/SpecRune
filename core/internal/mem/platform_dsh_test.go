package mem

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// mustJSONString 把字符串编码成 JSON 字面量（含引号）。
//
// Windows 路径带反斜杠，直接拼进 `"cwd":"..."` 会让整行 json.Unmarshal 失败、
// 被当坏行丢掉；头部一丢，文件就被判成「非 v4」而整份跳过。
func mustJSONString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("json.Marshal(%q): %v", s, err)
	}
	return string(b)
}

// writeDshSession 在临时 HOME 下按真实布局落一个 v4 会话日志（zstd JSONL）。
func writeDshSession(t *testing.T, home, projectDir, sessionID string, lines []string) string {
	t.Helper()
	dir := filepath.Join(home, ".dsh", "sessions", "--"+dshEscapeCwd(projectDir)+"--", sessionID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, dshSessionFileName)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := zstd.NewWriter(file)
	if err != nil {
		t.Fatal(err)
	}
	w := bufio.NewWriter(enc)
	for _, line := range lines {
		_, _ = w.WriteString(line + "\n")
	}
	_ = w.Flush()
	_ = enc.Close()
	_ = file.Close()
	return path
}

// dshEscapeCwd 与生产侧 dshProjectDirFromCwd 同规则：absClean 后先去掉前导 `/`
// 与 `\`（Windows 盘符路径没有前导斜杠，但 `\Users\...` 形态有），再把 `/ \ :`
// 换成 `-`。少一步 TrimPrefix 就会造出代码不会去读的目录，测试表现为「会话 0 条」。
func dshEscapeCwd(cwd string) string {
	safe := strings.TrimPrefix(absClean(cwd), "/")
	safe = strings.TrimPrefix(safe, `\`)
	return dshCwdEscapeRe.ReplaceAllString(safe, "-")
}

// dshSampleLines 是一个最小但形态真实的会话：头部 + 各类注入 user 消息 +
// 真用户消息 + assistant 消息（reasoning/text/tool-call 混排）+ bash tool/call
// （task.py 边界）+ 标题。
//
// cwd 必须走 JSON 编码：Windows 路径带反斜杠，直接拼进字面量会让整行
// json.Unmarshal 失败被当坏行丢掉，头部随之消失、文件被判成「非 v4」。
func dshSampleLines(cwd string) []string {
	cwdJSON, _ := json.Marshal(cwd)
	return []string{
		`{"type":"session","version":4,"id":"session-abc","createdAt":1792000000000,"cwd":` + string(cwdJSON) + `,"delegationDepth":0}`,
		`{"type":"user/message","seq":0,"time":1792000000100,"data":{"id":"x1","role":"user","content":[{"type":"text","text":"runtime-context noise"}],"source":{"kind":"runtime-context"}}}`,
		`{"type":"user/message","seq":2,"time":1792000000200,"data":{"id":"x2","role":"user","content":[{"type":"text","text":"帮我把 zstd 日志读出来"}],"source":{"kind":"user"}}}`,
		`{"type":"session/title","seq":3,"time":1792000000210,"data":{"title":"zstd 读取任务"}}`,
		`{"type":"tool/call","seq":5,"time":1792000000300,"data":{"turn":1,"callId":"c1","name":"bash","arguments":"{\"command\":\"python task.py create '读日志' --slug dsh-reader\",\"description\":\"d\"}"}}`,
		`{"type":"assistant/message","seq":6,"time":1792000000400,"data":{"turn":1,"message":{"role":"assistant","content":[{"type":"reasoning","text":"内部思考不该进池子"},{"type":"text","text":"我先看一下日志布局。"}]}}}`,
		`{"type":"user/message","seq":7,"time":1792000000500,"data":{"id":"x3","role":"user","content":[{"type":"text","text":"注意跳过注入消息"}],"source":{"kind":"user"}}}`,
		`{"type":"assistant/message","seq":8,"time":1792000000600,"data":{"turn":2,"message":{"role":"assistant","content":[{"type":"text","text":"已经按 source.kind 过滤了。"}]}}}`,
	}
}

func TestDshListAndFilter(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源
	cwd := t.TempDir()
	writeDshSession(t, home, cwd, "session-abc", dshSampleLines(cwd))

	sessions := DshListSessions(Filter{})
	if len(sessions) != 1 {
		t.Fatalf("会话数 = %d, want 1", len(sessions))
	}
	s := sessions[0]
	if s.Platform != SourceDsh || s.ID != "session-abc" {
		t.Fatalf("元数据错误: %+v", s)
	}
	if s.Title != "zstd 读取任务" {
		t.Fatalf("Title = %q, want session/title 的值", s.Title)
	}
	if s.Cwd != cwd {
		t.Fatalf("Cwd = %q, want %q", s.Cwd, cwd)
	}
	if s.Created != "2026-10-14T22:13:20.000Z" && s.Created == "" {
		t.Fatal("Created 为空")
	}
	if s.Updated == "" {
		t.Fatal("Updated 为空（应取消息 time 最大值）")
	}

	// --platform dsh 过滤：走 ListAll 扇出。
	f := Filter{Platform: "dsh"}.Resolve()
	got := ListAll(f, &Warnings{})
	if len(got) != 1 || got[0].Platform != SourceDsh {
		t.Fatalf("--platform dsh 扇出 = %+v", got)
	}
	// --cwd：只扫该项目目录。
	got = ListAll(Filter{Cwd: cwd}.Resolve(), &Warnings{})
	if len(got) != 1 {
		t.Fatalf("--cwd 扇出 = %d 条, want 1", len(got))
	}
}

func TestDshExtractDialogue(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源
	cwd := t.TempDir()
	path := writeDshSession(t, home, cwd, "session-abc", dshSampleLines(cwd))
	s := Session{Platform: SourceDsh, ID: "session-abc", FilePath: path}

	turns := DshExtractDialogue(s)
	if len(turns) != 4 {
		t.Fatalf("轮数 = %d, want 4（2 user + 2 assistant）：%+v", len(turns), turns)
	}
	if turns[0].Role != RoleUser || !strings.Contains(turns[0].Text, "zstd 日志") {
		t.Fatalf("首轮错误: %+v", turns[0])
	}
	// 注入消息（runtime-context）不进池。
	for _, turn := range turns {
		if strings.Contains(turn.Text, "runtime-context noise") {
			t.Fatal("注入消息泄漏进对话池")
		}
	}
	// assistant 只取 text 分片，reasoning 不进池。
	for _, turn := range turns {
		if turn.Role == RoleAssistant && strings.Contains(turn.Text, "内部思考") {
			t.Fatal("reasoning 分片泄漏进对话池")
		}
	}

	// 检索。
	hit := DshSearch(s, "注入消息")
	if hit.Count == 0 {
		t.Fatal("关键词未命中")
	}
}

func TestDshTaskEvents(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源
	cwd := t.TempDir()
	path := writeDshSession(t, home, cwd, "session-abc", dshSampleLines(cwd))
	s := Session{Platform: SourceDsh, ID: "session-abc", FilePath: path}

	turns, events := CollectDshTurnsAndEvents(s)
	if len(turns) != 4 {
		t.Fatalf("轮数 = %d, want 4", len(turns))
	}
	if len(events) != 1 || events[0].Action != "create" || events[0].Slug != "dsh-reader" {
		t.Fatalf("task 事件 = %+v, want 一条 create dsh-reader", events)
	}
	// 事件挂在它之前的轮数上（tool/call 发生在首轮之后）。
	if events[0].TurnIndex != 1 {
		t.Fatalf("TurnIndex = %d, want 1", events[0].TurnIndex)
	}
}

// TestDshSkipsNonV4AndBadFiles：旧版本文件与坏头部不认。
func TestDshSkipsNonV4AndBadFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源
	cwd := t.TempDir()
	// 首事件不是 session 头部。
	writeDshSession(t, home, cwd, "session-bad", []string{
		`{"type":"permission/preset","seq":0,"time":1,"data":{}}`,
	})
	if got := DshListSessions(Filter{}); len(got) != 0 {
		t.Fatalf("坏头部文件被收录: %+v", got)
	}
}

// TestDshMissingCreatedAt：头部缺 createdAt 不 panic，会话仍被收录
// （Created 折叠为空串，由 Updated/mtime 兜底）。
func TestDshMissingCreatedAt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源
	cwd := t.TempDir()
	lines := []string{
		`{"type":"session","version":4,"id":"session-no-ts","cwd":` + mustJSONString(t, cwd) + `,"delegationDepth":0}`,
		`{"type":"user/message","seq":1,"time":1792000000100,"data":{"id":"x","role":"user","content":[{"type":"text","text":"没有时间戳的头部"}],"source":{"kind":"user"}}}`,
	}
	writeDshSession(t, home, cwd, "session-no-ts", lines)
	sessions := DshListSessions(Filter{})
	if len(sessions) != 1 {
		t.Fatalf("缺 createdAt 的会话应仍被收录，得到 %d 条", len(sessions))
	}
	if sessions[0].Updated == "" {
		t.Fatal("Updated 应有 mtime 兜底")
	}
}
