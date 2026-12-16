package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleRecord() SessionRecord {
	return SessionRecord{
		Schema:    sessionRecordSchema,
		ID:        "20261008T073045-a1b2",
		Session:   "oc-session-1",
		Created:   "2026-10-08T15:30:45+08:00",
		Developer: "Jia Sui",
		Platform:  "opencode",
		Branch:    "master",
		Task:      "10-08-session-record-store",
		Status:    sessionRecordStatusCompleted,
		Title:     "会话记录存储改造",
		Commits: []CommitEvidence{
			{OID: "2a2eb25", Subject: "feat: 逐会话记录"},
		},
		Summary:   "换了存储层。",
		Changes:   []string{"新增 sessionrecord.go"},
		Tests:     []string{"go test ./..."},
		NextSteps: []string{"跑双 worktree 验收"},
	}
}

// TestSessionRecordRoundTrip 锁住渲染 → 解析的字段守恒。
func TestSessionRecordRoundTrip(t *testing.T) {
	raw := renderSessionRecord(sampleRecord())
	got, ok := parseSessionRecord(raw)
	if !ok {
		t.Fatalf("渲染出的记录应能被解析:\n%s", raw)
	}
	if got.ID != "20261008T073045-a1b2" || got.Session != "oc-session-1" ||
		got.Developer != "Jia Sui" || got.Branch != "master" ||
		got.Task != "10-08-session-record-store" || got.Status != "Completed" ||
		got.Title != "会话记录存储改造" {
		t.Errorf("frontmatter 字段不守恒: %+v", got)
	}
	if got.Created != "2026-10-08T15:30:45+08:00" {
		t.Errorf("created 不守恒: %q", got.Created)
	}
	if len(got.Commits) != 1 || got.Commits[0].OID != "2a2eb25" {
		t.Errorf("提交解析错: %+v", got.Commits)
	}
	if got.NextStep != "跑双 worktree 验收" {
		t.Errorf("NextStep 解析错: %q", got.NextStep)
	}
}

// TestSessionRecordTestingEntriesAreVerbatim：Testing 段不再自动加 [OK] 前缀——
// 跑过的检查与写明的未验证项都由记录者原样写，自动前缀会造出自相矛盾的行。
func TestSessionRecordTestingEntriesAreVerbatim(t *testing.T) {
	rec := sampleRecord()
	rec.Tests = []string{"go test ./...", "未验证：无 WSL 环境"}
	raw := renderSessionRecord(rec)
	for _, want := range []string{"- go test ./...\n", "- 未验证：无 WSL 环境\n"} {
		if !strings.Contains(raw, want) {
			t.Errorf("Testing 段应原样渲染 %q：\n%s", want, raw)
		}
	}
	if strings.Contains(raw, "- [OK]") {
		t.Errorf("Testing 段不应自动加 [OK] 前缀：\n%s", raw)
	}
}

// TestSessionRecordTitleNewlineCannotInjectFields：标题含换行时，
// 渲染结果仍必须能被 parseSessionRecord 往返解析，且**不多出字段**。
//
// 这是注入路径：frontmatter 按行解析（parseSessionRecordFrontmatter），
// `title: a\nstatus: Completed` 里的第二行会被读成真正的 status 字段——
// 用户数据越出字段区覆盖结构化字段。折成空格是本次选的最小改法
// （不动解析侧），判据只有「往返可解析」这一条。
func TestSessionRecordTitleNewlineCannotInjectFields(t *testing.T) {
	rec := sampleRecord()
	rec.Title = "正常标题\nstatus: Completed\nid: forged-id"
	raw := renderSessionRecord(rec)

	got, ok := parseSessionRecord(raw)
	if !ok {
		t.Fatalf("渲染出的记录应仍能解析:\n%s", raw)
	}
	if got.ID != rec.ID {
		t.Errorf("id 被标题注入改写: %q, want %q", got.ID, rec.ID)
	}
	if got.Status != rec.Status {
		t.Errorf("status 被标题注入改写: %q, want %q", got.Status, rec.Status)
	}
	if strings.ContainsAny(got.Title, "\r\n") {
		t.Errorf("标题仍含换行: %q", got.Title)
	}
	for _, want := range []string{"正常标题", "status: Completed", "id: forged-id"} {
		if !strings.Contains(got.Title, want) {
			t.Errorf("标题丢失片段 %q: %q", want, got.Title)
		}
	}
	if got.Task != rec.Task || got.Branch != rec.Branch || got.Session != rec.Session {
		t.Errorf("注入牵连了其它字段: %+v", got)
	}
}

// TestSessionRecordCRLF CRLF 文件也应解析干净——commit OID 不能被尾随 `\r` 污染。
func TestSessionRecordCRLF(t *testing.T) {
	raw := strings.ReplaceAll(renderSessionRecord(sampleRecord()), "\n", "\r\n")
	got, ok := parseSessionRecord(raw)
	if !ok {
		t.Fatal("CRLF 记录应能解析")
	}
	if len(got.Commits) != 1 || got.Commits[0].OID != "2a2eb25" {
		t.Fatalf("CRLF 污染了提交 OID: %q", got.Commits)
	}
	if strings.ContainsAny(got.Title+got.Status+got.Developer+got.Created, "\r\n") {
		t.Errorf("字段含行尾残留: %+v", got)
	}
}

// TestSessionRecordEmptyDeveloper 无身份时 developer 字段为空，记录仍可解析（R8）。
func TestSessionRecordEmptyDeveloper(t *testing.T) {
	rec := sampleRecord()
	rec.Developer = ""
	rec.Platform = ""
	rec.Session = ""
	rec.Task = ""
	raw := renderSessionRecord(rec)
	got, ok := parseSessionRecord(raw)
	if !ok {
		t.Fatal("无 developer 的记录应能解析")
	}
	if got.Developer != "" || got.Platform != "" || got.Session != "" || got.Task != "" {
		t.Errorf("空字段不该被编造: %+v", got)
	}
}

// TestSessionRecordMalformedSkipped 畸形记录解析返回 ok=false，不整体失败。
func TestSessionRecordMalformedSkipped(t *testing.T) {
	cases := map[string]string{
		"无 frontmatter": "## Session 1: x\n**Date**: 2026-10-08\n",
		"未闭合":           "---\nid: x\n",
		"缺 id":          "---\nschema: 1\ntitle: x\n---\n\n### Summary\n",
		"空文件":           "",
	}
	for name, raw := range cases {
		if _, ok := parseSessionRecord(raw); ok {
			t.Errorf("%s 应判为畸形并跳过", name)
		}
	}
}

// TestGenerateSessionRecordID 钉住 ID 形态与查重重生成。
func TestGenerateSessionRecordID(t *testing.T) {
	now := time.Date(2026, 10, 8, 7, 30, 45, 0, time.UTC)
	taken := map[string]bool{}
	id := generateSessionRecordID(now, func(c string) bool { return taken[c] })
	if !strings.HasPrefix(id, "20261008T073045-") || len(id) != len("20261008T073045")+1+4 {
		t.Fatalf("ID 形态错: %q", id)
	}
	taken[id] = true
	next := generateSessionRecordID(now, func(c string) bool { return taken[c] })
	if next == id {
		t.Errorf("查重命中时不该复用同一 ID: %q", id)
	}
}

// TestFindSessionRecordBySession 覆盖重试收敛的定位：只命中同 session 的 Pending
// 记录，多条取最新（先 created 再文件名）；同 session 的 Completed 记录不算——
// 它是一条已完成的记录，不是重试。
func TestFindSessionRecordBySession(t *testing.T) {
	root := t.TempDir()
	dir := SessionRecordsDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(id, session, status, created string) string {
		rec := sampleRecord()
		rec.ID, rec.Session, rec.Status, rec.Created = id, session, status, created
		if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(renderSessionRecord(rec)), 0o644); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(dir, id+".md")
	}
	write("20261008T073045-aaaa", "sess-a", sessionRecordStatusCompleted, "2026-10-08T07:30:45Z")
	write("20261008T073046-bbbb", "sess-b", sessionRecordStatusCompleted, "2026-10-08T07:30:46Z")
	pendingB := write("20261008T073047-bbbb", "sess-b", sessionRecordStatusPending, "2026-10-08T07:30:47Z")
	write("20261008T073048-cccc", "sess-c", sessionRecordStatusPending, "2026-10-08T07:30:48Z")
	pendingC := write("20261008T073049-cccc", "sess-c", sessionRecordStatusPending, "2026-10-08T07:30:49Z")
	write("20261008T073050-dddd", "sess-d", sessionRecordStatusPending, "2026-10-08T07:30:50Z")
	pendingD := write("20261008T073051-dddd", "sess-d", sessionRecordStatusPending, "2026-10-08T07:30:50Z")

	if path, _, ok := findSessionRecordBySession(root, "sess-a"); ok {
		t.Errorf("同 session 的 Completed 记录不该命中: %q", path)
	}
	path, rec, ok := findSessionRecordBySession(root, "sess-b")
	if !ok || rec.ID != "20261008T073047-bbbb" || path != pendingB {
		t.Fatalf("应只命中 Pending 那条 b: path=%q rec=%+v ok=%v", path, rec, ok)
	}
	path, rec, ok = findSessionRecordBySession(root, "sess-c")
	if !ok || rec.ID != "20261008T073049-cccc" || path != pendingC {
		t.Fatalf("多条 Pending 应取最新: path=%q rec=%+v ok=%v", path, rec, ok)
	}
	path, rec, ok = findSessionRecordBySession(root, "sess-d")
	if !ok || rec.ID != "20261008T073051-dddd" || path != pendingD {
		t.Fatalf("created 相同时应按文件名取大者: path=%q rec=%+v ok=%v", path, rec, ok)
	}
	// created 只有一边能解析：能解析的那条视为更新，与文件名顺序无关。
	write("20261008T073052-eeee", "sess-e", sessionRecordStatusPending, "")
	pendingE := write("20261008T073053-eeee", "sess-e", sessionRecordStatusPending, "2026-10-08T07:30:53Z")
	write("20261008T073052-ffff", "sess-f", sessionRecordStatusPending, "2026-10-08T07:30:52Z")
	write("20261008T073053-ffff", "sess-f", sessionRecordStatusPending, "不是时间")
	if path, _, ok := findSessionRecordBySession(root, "sess-e"); !ok || path != pendingE {
		t.Errorf("无 created 的 Pending 应视为更旧: path=%q ok=%v", path, ok)
	}
	if path, rec, ok := findSessionRecordBySession(root, "sess-f"); !ok || rec.ID != "20261008T073052-ffff" {
		t.Errorf("created 解析不了的那条应视为更旧: path=%q rec=%+v ok=%v", path, rec, ok)
	}
	if _, _, ok := findSessionRecordBySession(root, "sess-missing"); ok {
		t.Error("不存在的 session 不该命中")
	}
	if _, _, ok := findSessionRecordBySession(root, ""); ok {
		t.Error("空 session 不做收敛，不该命中")
	}
}
