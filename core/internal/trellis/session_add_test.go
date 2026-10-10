package trellis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sessionAddFixture 建一个最小仓库：只有 `.specrune/`，没有 `.developer`、没有
// workspace。AddSession 不再要求身份（req:sessions-memory#record-identity-metadata），developer 只是记录内标签。
func sessionAddFixture(t *testing.T) string {
	t.Helper()
	t.Setenv(EnvDeveloper, "")
	t.Setenv(EnvContextID, "")
	t.Setenv("SPECRUNE_REPO", "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func readOnlyRecord(t *testing.T, root string) SessionRecord {
	t.Helper()
	files := sessionRecordFiles(root)
	if len(files) != 1 {
		t.Fatalf("应恰好有 1 条记录，实际 %d: %v", len(files), files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := parseSessionRecord(string(raw))
	if !ok {
		t.Fatalf("记录应能解析:\n%s", raw)
	}
	return rec
}

// TestAddSessionWritesRecordNoIdentity 覆盖 R8：无身份也能写记录，developer 为空。
func TestAddSessionWritesRecordNoIdentity(t *testing.T) {
	root := sessionAddFixture(t)

	res, err := AddSession(root, SessionRecordOptions{
		Title:      "无身份会话",
		Summary:    "照样写。",
		ContextKey: "sess-1",
		NoCommit:   true,
	})
	if err != nil {
		t.Fatalf("无身份时记录不该失败: %v", err)
	}
	if res.Record == "" || res.Session != 1 {
		t.Errorf("结果不对: %+v", res)
	}

	rec := readOnlyRecord(t, root)
	if rec.Developer != "" {
		t.Errorf("无身份时 developer 应为空，实际 %q", rec.Developer)
	}
	if rec.Title != "无身份会话" || rec.Status != sessionRecordStatusCompleted {
		t.Errorf("记录字段不对: %+v", rec)
	}
	if rec.Session != "sess-1" {
		t.Errorf("session 标识应持久化: %q", rec.Session)
	}
}

// TestAddSessionConvergesBySession 覆盖重试收敛：同 session 覆盖同一条，不同
// session 各写一条（同 worktree 交错收尾互不覆盖）。
func TestAddSessionConvergesBySession(t *testing.T) {
	root := sessionAddFixture(t)

	if _, err := AddSession(root, SessionRecordOptions{
		Title: "第一版", ContextKey: "sess-a", NoCommit: true,
	}); err != nil {
		t.Fatal(err)
	}
	first := sessionRecordFiles(root)
	if len(first) != 1 {
		t.Fatalf("首次应写 1 条，实际 %d", len(first))
	}

	// 同 session 重跑：覆盖同一条文件，不新增。
	if _, err := AddSession(root, SessionRecordOptions{
		Title: "第二版", ContextKey: "sess-a", NoCommit: true,
	}); err != nil {
		t.Fatal(err)
	}
	if files := sessionRecordFiles(root); len(files) != 1 || files[0] != first[0] {
		t.Fatalf("同 session 应覆盖同一条文件，实际 %v", files)
	}
	if rec := readOnlyRecord(t, root); rec.Title != "第二版" {
		t.Errorf("覆盖后标题应更新，实际 %q", rec.Title)
	}

	// 不同 session：各写各的文件。
	if _, err := AddSession(root, SessionRecordOptions{
		Title: "另一会话", ContextKey: "sess-b", NoCommit: true,
	}); err != nil {
		t.Fatal(err)
	}
	if files := sessionRecordFiles(root); len(files) != 2 {
		t.Fatalf("不同 session 应各写一条，实际 %d: %v", len(files), files)
	}
}

// TestAddSessionDoesNotTouchWorkspace 覆盖 R2：旧 journal/index 只读，不再被写。
func TestAddSessionDoesNotTouchWorkspace(t *testing.T) {
	root := sessionAddFixture(t)
	ws := filepath.Join(root, DirWorkflow, DirWorkspace, "alice")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(ws, "journal-1.md")
	index := filepath.Join(ws, FileRepoIndex)
	if err := os.WriteFile(journal, []byte("# Journal - alice (Part 1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(index, []byte("# Workspace Index - alice\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	journalBefore, _ := os.ReadFile(journal)
	indexBefore, _ := os.ReadFile(index)

	if _, err := AddSession(root, SessionRecordOptions{
		Title: "冻结旧文件", ContextKey: "sess-x", NoCommit: true,
	}); err != nil {
		t.Fatal(err)
	}

	journalAfter, _ := os.ReadFile(journal)
	indexAfter, _ := os.ReadFile(index)
	if string(journalBefore) != string(journalAfter) {
		t.Errorf("旧 journal 内容不该变:\n%q\n%q", journalBefore, journalAfter)
	}
	if string(indexBefore) != string(indexAfter) {
		t.Errorf("旧 index 内容不该变:\n%q\n%q", indexBefore, indexAfter)
	}
	// 没有新 journal 文件。
	if files := journalFiles(ws); len(files) != 1 {
		t.Errorf("不该新增/轮转 journal，实际 %v", files)
	}
}

// TestAddSessionRecordAppearsInInjection 覆盖 step 6：记录经注入段可见（stable）。
func TestAddSessionRecordAppearsInInjection(t *testing.T) {
	t.Setenv(EnvDeveloper, "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	// 注入要求身份（DEVELOPER 段）——给一个最小 .developer。
	if err := os.WriteFile(filepath.Join(root, DirWorkflow, FileDeveloper),
		[]byte("name=alice\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := AddSession(root, SessionRecordOptions{
		Title: "注入可见", ContextKey: "sess-inj", NoCommit: true,
	}); err != nil {
		t.Fatal(err)
	}

	ctx, err := BuildSessionContext(root, "", SessionBuildOptions{SkipGit: true})
	if err != nil {
		t.Fatal(err)
	}
	stable := RenderSessionStable(ctx, &Config{})
	if !strings.Contains(stable, "## RECENT SESSIONS") || !strings.Contains(stable, "注入可见") {
		t.Errorf("stable 段应含新记录:\n%s", stable)
	}
	// 记录只进 stable：volatile 段不该复述会话标题（那是每轮白付字节）。
	vol := RenderSessionVolatile(ctx, &Config{})
	if strings.Contains(vol, "注入可见") {
		t.Errorf("volatile 段不该含会话记录:\n%s", vol)
	}
}
