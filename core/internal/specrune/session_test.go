package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// 本文件锁定会话写侧的既有契约：行切分语义、提交 OID 解析、自动提交的
// stage 范围。逐会话记录本身的解析/渲染契约在 sessionrecord_test.go。
//
// 指纹/标记（旧 journal 追加方案）与 index 重写随 req:sessions-memory#session-record-authoritative 退役，对应的字节级
// 上游比对用例一并删除——新写侧不再产出那些字节，留着只会锁住死代码。

// TestPyReadLines 钉住 `read_text().splitlines()` 的两条语义。
func TestPyReadLines(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a", []string{"a"}},
		{"a\n", []string{"a"}},         // 结尾换行不产生空行
		{"a\n\n", []string{"a", ""}},   // 但中间的空行要保留
		{"a\r\nb", []string{"a", "b"}}, // 通用换行：CRLF 折成 LF
		{"a\rb", []string{"a", "b"}},   // 孤立 CR 也算换行
		{"\n", []string{""}},
		{"a\r\nb\r\n", []string{"a", "b"}},
	}
	for _, c := range cases {
		got := PyReadLines(c.in)
		if len(got) != len(c.want) {
			t.Errorf("PyReadLines(%q) = %q, want %q", c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("PyReadLines(%q)[%d] = %q, want %q", c.in, i, got[i], c.want[i])
			}
		}
	}
}

// TestParseCommitTokens 覆盖 OID 的边界与去重。
func TestParseCommitTokens(t *testing.T) {
	if toks, err := parseCommitTokens("-"); err != nil || len(toks) != 0 {
		t.Errorf("`-` 应当表示无提交，得到 %v / %v", toks, err)
	}
	if toks, err := parseCommitTokens(""); err != nil || len(toks) != 0 {
		t.Errorf("空值应当表示无提交，得到 %v / %v", toks, err)
	}
	toks, err := parseCommitTokens("ABCDEF1, abcdef1 ,deadbeefdeadbeefdeadbeefdeadbeefdeadbeef")
	if err != nil {
		t.Fatalf("不该失败: %v", err)
	}
	// 大小写归一后的重复项要被去掉。
	if len(toks) != 2 || toks[0] != "abcdef1" {
		t.Errorf("去重/小写化失败: %v", toks)
	}
	// 6 位太短、41 位太长、含非法字符都要拒绝。
	for _, bad := range []string{"abcde", strings.Repeat("a", 41), "0xZZZZZZ", "abcdefg"} {
		if _, err := parseCommitTokens(bad); err == nil {
			t.Errorf("%q 应当被拒绝", bad)
		}
	}
}

// TestSafePathsScope 确认自动提交不会越界 stage。
//
// 这是上游 #303 的核心约束：并行窗口里别的任务目录的脏改动不该被卷进
// 当前会话的 commit。传了 taskName 时只能出现那一个任务目录。req:sessions-memory#session-record-authoritative 之后
// stage 范围换成「本次记录文件 + 当前任务目录」，workspace 不再出现。
func TestSafePathsScope(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{
		disk.DirWorkflow + "/workspace/alice",
		disk.DirWorkflow + "/sessions",
		disk.DirWorkflow + "/tasks/01-01-mine",
		disk.DirWorkflow + "/tasks/02-02-other",
		disk.DirWorkflow + "/tasks/archive/2026-09/shipped",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{
		disk.DirWorkflow + "/.developer",
		disk.DirWorkflow + "/workspace/alice/index.md",
		disk.DirWorkflow + "/workspace/alice/journal-1.md",
		disk.DirWorkflow + "/sessions/20261008T073045-a1b2.md",
	} {
		full := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		body := "x"
		if strings.HasSuffix(f, disk.FileDeveloper) {
			body = "name=alice\ninitialized_at=2026-09-24T00:00:00\n"
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	record := disk.DirWorkflow + "/sessions/20261008T073045-a1b2.md"
	narrow := SafePathsToAdd(root, "01-01-mine", record)
	joined := strings.Join(narrow, " ")
	if !strings.Contains(joined, record) {
		t.Errorf("应当 stage 本次记录文件: %v", narrow)
	}
	if !strings.Contains(joined, ".specrune/tasks/01-01-mine") {
		t.Errorf("应当 stage 当前任务目录: %v", narrow)
	}
	if strings.Contains(joined, "02-02-other") {
		t.Errorf("绝不能 stage 别的任务目录（上游 #303）: %v", narrow)
	}
	if strings.Contains(joined, ".specrune/workspace") {
		t.Errorf("workspace 已退役，不该再被 stage: %v", narrow)
	}
}
