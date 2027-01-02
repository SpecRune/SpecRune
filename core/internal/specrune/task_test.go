package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// task_test.go 守 ReadContextFile 的「坏行不消失」契约（req:core/disk-format#artifacts-and-manifest）。
//
// 手改清单写错一行，跳过它是对的——不该让整份清单失效；但跳过的事实必须带出来，
// 否则 validate / list-context / doctor 都只会数合法条目，没人说得清少了什么。

// badRowManifestFixture 把五类行各放一条，行号刻意错开：坏行在第 2、5 行，中间夹着
// 空行（第 3 行）与 _example 种子行（第 4 行），验证行号数的是文件里的物理行。
const badRowManifestFixture = `{"file": ".specrune/spec/a.md", "reason": "合法条目"}
{"file": ".specrune/spec/b.md" ,,}

{"_example": "手改清单时照这一行写"}
{"reason": "有 reason 却没有 file/path"}
`

func writeBadRowManifest(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), disk.FileImplementJL)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadContextFileKeepsSkippedRows(t *testing.T) {
	rows, err := ReadContextFile(writeBadRowManifest(t, badRowManifestFixture))
	if err != nil {
		t.Fatal(err)
	}
	// 物理行 5 行，空行不占位：1 合法 + 2 坏行 + 1 种子行。
	if len(rows) != 4 {
		t.Fatalf("行数 = %d, want 4（1 合法、2 Skipped、1 Example；空行不带出）\n%+v", len(rows), rows)
	}
	if r := rows[0]; r.File != ".specrune/spec/a.md" || r.Reason != "合法条目" || r.Skipped != "" {
		t.Errorf("第 1 行应是合法条目，实际 %+v", r)
	}
	if r := rows[1]; r.Line != 2 || r.Skipped == "" || !strings.Contains(r.Skipped, `{"file": ".specrune/spec/b.md" ,,}`) {
		t.Errorf("第 2 行（坏 JSON）应带行号与原文开头，实际 %+v", r)
	}
	if r := rows[2]; !r.Example || r.Skipped != "" || r.Line != 4 {
		t.Errorf("第 4 行（_example）照旧是种子行、不算坏行，实际 %+v", r)
	}
	if r := rows[3]; r.Line != 5 || r.Skipped == "" || !strings.Contains(r.Skipped, `{"reason":`) {
		t.Errorf("第 5 行（无 file/path）应带行号与原文开头，实际 %+v", r)
	}
	if real := RealEntries(rows); len(real) != 1 || real[0].File != ".specrune/spec/a.md" {
		t.Errorf("RealEntries 应恰留 1 条合法条目，实际 %+v", real)
	}
	if got := SkippedEntries(rows); len(got) != 2 || got[0].Line != 2 || got[1].Line != 5 {
		t.Errorf("SkippedEntries 应按行序给出第 2、5 行，实际 %+v", got)
	}
}

// TestReadContextFileTruncatesSkippedRawLine：原因里只保留原文前 40 字——它要能一眼
// 看完，不能把一整行长行搬进 validate / doctor 的输出。
func TestReadContextFileTruncatesSkippedRawLine(t *testing.T) {
	raw := `{"reason": "` + strings.Repeat("长", 60) + `"}`
	rows, err := ReadContextFile(writeBadRowManifest(t, raw+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Skipped == "" {
		t.Fatalf("无 file/path 的长行应成为 1 条 Skipped 行，实际 %+v", rows)
	}
	// 原文前 40 字 = 12 字前缀 `{"reason": "` + 28 个「长」；第 29 个「长」起属于被截掉的部分。
	// 前缀长度让代码自己数：手数错一位，这个断言就会静默地测不到截断。
	prefix := len([]rune(`{"reason": "`))
	got := rows[0].Skipped
	if !strings.Contains(got, strings.Repeat("长", 40-prefix)) || strings.Contains(got, strings.Repeat("长", 41-prefix)) {
		t.Errorf("原因应只含原文前 40 字，实际 %q", got)
	}
}

// TestRealEntriesExcludesSkippedRows：排除条件是「Skipped 非空」本身，不是碰巧 File 为空。
// 今天解析器给不出坏行的 file，但筛选契约不能依赖这个巧合。
func TestRealEntriesExcludesSkippedRows(t *testing.T) {
	rows := []ContextEntryRow{
		{File: ".specrune/spec/a.md", Reason: "合法"},
		{File: ".specrune/spec/b.md", Reason: "坏行即使带着 file 也不是条目", Skipped: "不是合法 JSON"},
		{Example: true},
	}
	got := RealEntries(rows)
	if len(got) != 1 || got[0].File != ".specrune/spec/a.md" {
		t.Errorf("RealEntries 应只留合法条目，实际 %+v", got)
	}
	if skipped := SkippedEntries(rows); len(skipped) != 1 || skipped[0].Skipped != "不是合法 JSON" {
		t.Errorf("SkippedEntries 应只留 Skipped 非空的行，实际 %+v", skipped)
	}
}

// TestReadContextFileCRLF：CRLF 清单——\r 不能粘在文件名上，也不能让坏行
// 的行号错位。
func TestReadContextFileCRLF(t *testing.T) {
	rows, err := ReadContextFile(writeBadRowManifest(t, "{\"file\":\"a.md\",\"reason\":\"r\"}\r\n{bad\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].File != "a.md" || rows[1].Line != 2 || rows[1].Skipped == "" {
		t.Errorf("CRLF 清单应出 1 条目 + 第 2 行坏行，实际 %+v", rows)
	}
}

// TestReadContextFileBOM：PowerShell 5.1 的 `>` / `Out-File -Encoding UTF8` 会写
// BOM，第 1 行不能因此被报成坏行。
func TestReadContextFileBOM(t *testing.T) {
	rows, err := ReadContextFile(writeBadRowManifest(t, "\ufeff{\"file\":\"a.md\",\"reason\":\"r\"}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].File != "a.md" || rows[0].Skipped != "" {
		t.Errorf("BOM 开头应剥掉 BOM 后照常解析，实际 %+v", rows)
	}
}
