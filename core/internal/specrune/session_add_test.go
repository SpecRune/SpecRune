package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// sessionAddFixture 建一个最小仓库：只有 `.specrune/`，没有 `.developer`、没有
// workspace。AddSession 不再要求身份（req:sessions-memory#record-identity-metadata），developer 只是记录内标签。
func sessionAddFixture(t *testing.T) string {
	t.Helper()
	t.Setenv(disk.EnvDeveloper, "")
	t.Setenv(disk.EnvContextID, "")
	t.Setenv("SPECRUNE_REPO", "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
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
	return parseRecordFile(t, files[0])
}

func parseRecordFile(t *testing.T, path string) SessionRecord {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := parseSessionRecord(string(raw))
	if !ok {
		t.Fatalf("记录 %s 应能解析:\n%s", filepath.Base(path), raw)
	}
	return rec
}

// writeRecord 直接落盘一条记录（不经 AddSession），用来摆出既有记录的 status / created。
func writeRecord(t *testing.T, path string, rec SessionRecord) {
	t.Helper()
	if err := os.WriteFile(path, []byte(renderSessionRecord(rec)), 0o644); err != nil {
		t.Fatal(err)
	}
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

// TestAddSessionCompletedRecordIsNotOverwritten 覆盖收敛边界：同 session 的 Completed
// 记录不动、另写一条（`--no-commit` 写出的就是 Completed），第一条逐字节不变；
// 不同 session 仍各写一条（同 worktree 交错收尾互不覆盖）。
//
// 回归形态是按 session 无条件覆盖：同一进程先后收尾两个任务，第二次把第一条
// 已完成的记录整篇盖掉。
func TestAddSessionCompletedRecordIsNotOverwritten(t *testing.T) {
	root := sessionAddFixture(t)

	res, err := AddSession(root, SessionRecordOptions{
		Title: "第一版", ContextKey: "sess-a", NoCommit: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	first := sessionRecordFiles(root)
	if len(first) != 1 {
		t.Fatalf("首次应写 1 条，实际 %d: %v", len(first), first)
	}
	if res.Resumed || strings.Contains(res.Log, "[RESUME]") {
		t.Errorf("首次写入不该标记覆盖: resumed=%v\n%s", res.Resumed, res.Log)
	}
	firstRaw, err := os.ReadFile(first[0])
	if err != nil {
		t.Fatal(err)
	}

	res, err = AddSession(root, SessionRecordOptions{
		Title: "第二版", ContextKey: "sess-a", NoCommit: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if files := sessionRecordFiles(root); len(files) != 2 {
		t.Fatalf("同 session 的 Completed 记录不该被覆盖，应有 2 条，实际 %d: %v", len(files), files)
	}
	if res.Resumed || strings.Contains(res.Log, "[RESUME]") {
		t.Errorf("新写一条时不该标记覆盖: resumed=%v\n%s", res.Resumed, res.Log)
	}
	if got, _ := os.ReadFile(first[0]); string(got) != string(firstRaw) {
		t.Errorf("第一条记录应逐字节不变:\n--- 原 ---\n%s\n--- 现 ---\n%s", firstRaw, got)
	}

	if _, err := AddSession(root, SessionRecordOptions{
		Title: "另一会话", ContextKey: "sess-b", NoCommit: true,
	}); err != nil {
		t.Fatal(err)
	}
	if files := sessionRecordFiles(root); len(files) != 3 {
		t.Fatalf("不同 session 应各写一条，实际 %d: %v", len(files), files)
	}
}

// TestAddSessionConvergesToPendingRecord 覆盖真正的重试：既有记录是 Pending（记录
// 已落盘但自动提交未完成）时，同 session 重跑覆盖同一条文件——沿用原 id 与 created，
// 标题 / 正文更新，并打出 [RESUME]。
func TestAddSessionConvergesToPendingRecord(t *testing.T) {
	root := sessionAddFixture(t)

	if _, err := AddSession(root, SessionRecordOptions{
		Title: "在途", ContextKey: "sess-a", NoCommit: true,
	}); err != nil {
		t.Fatal(err)
	}
	pendingPath := sessionRecordFiles(root)[0]
	before := readOnlyRecord(t, root)
	// `--no-commit` 写出的是 Completed；Pending 只在自动提交被挡住/失败时出现，
	// 所以直接改文件摆出这个状态。
	pending := before
	pending.Status = sessionRecordStatusPending
	writeRecord(t, pendingPath, pending)

	res, err := AddSession(root, SessionRecordOptions{
		Title: "重试完成", Summary: "这次提交进去了。", ContextKey: "sess-a", NoCommit: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	files := sessionRecordFiles(root)
	if len(files) != 1 || files[0] != pendingPath {
		t.Fatalf("应覆盖 Pending 那条文件，实际 %v", files)
	}
	if !res.Resumed || !strings.Contains(res.Log, "[RESUME]") {
		t.Errorf("覆盖 Pending 记录时应标记覆盖并打 [RESUME]: resumed=%v\n%s", res.Resumed, res.Log)
	}
	after := readOnlyRecord(t, root)
	if after.ID != before.ID || after.Created != before.Created {
		t.Errorf("应沿用原 id 与 created: before=%s/%s after=%s/%s",
			before.ID, before.Created, after.ID, after.Created)
	}
	if after.Title != "重试完成" || after.Status != sessionRecordStatusCompleted {
		t.Errorf("覆盖后标题应更新、状态回到 Completed，实际 %+v", after)
	}
	raw, err := os.ReadFile(pendingPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "这次提交进去了。") {
		t.Errorf("覆盖后正文应更新，实际:\n%s", raw)
	}
}

// TestAddSessionConvergesOnlyToPendingRecord 覆盖同 session 下 Pending 与 Completed
// 并存：只覆盖 Pending 那条，Completed 那条逐字节不变。与两条的先后无关——
// 「取最新」只在多条 Pending 之间比，Completed 不参与。
func TestAddSessionConvergesOnlyToPendingRecord(t *testing.T) {
	const (
		completedID = "20261123T100000-c0aa"
		pendingID   = "20261123T090000-p0aa"
		created     = "2026-11-23T10:00:00Z"
	)
	for _, tc := range []struct {
		name          string
		pendingCreate string
	}{
		{"Pending 比 Completed 旧", "2026-11-23T09:00:00Z"},
		{"Pending 比 Completed 新", "2026-11-23T11:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := sessionAddFixture(t)
			dir := SessionRecordsDir(root)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			completed := sampleRecord()
			completed.ID, completed.Session, completed.Status, completed.Created = completedID, "sess-a", sessionRecordStatusCompleted, created
			completedPath := filepath.Join(dir, completedID+".md")
			writeRecord(t, completedPath, completed)
			completedRaw, err := os.ReadFile(completedPath)
			if err != nil {
				t.Fatal(err)
			}
			pending := sampleRecord()
			pending.ID, pending.Session, pending.Status, pending.Created = pendingID, "sess-a", sessionRecordStatusPending, tc.pendingCreate
			writeRecord(t, filepath.Join(dir, pendingID+".md"), pending)

			res, err := AddSession(root, SessionRecordOptions{
				Title: "重试", ContextKey: "sess-a", NoCommit: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if files := sessionRecordFiles(root); len(files) != 2 {
				t.Fatalf("应仍是 2 条，实际 %d: %v", len(files), files)
			}
			if !res.Resumed || res.Record != pendingID+".md" {
				t.Errorf("应只覆盖 Pending 那条: %+v", res)
			}
			got := parseRecordFile(t, filepath.Join(dir, pendingID+".md"))
			if got.Title != "重试" || got.ID != pendingID || got.Created != tc.pendingCreate {
				t.Errorf("Pending 那条应被覆盖且沿用原 id/created，实际 %+v", got)
			}
			if raw, _ := os.ReadFile(completedPath); string(raw) != string(completedRaw) {
				t.Errorf("Completed 那条应逐字节不变:\n--- 原 ---\n%s\n--- 现 ---\n%s", completedRaw, raw)
			}
		})
	}
}

// TestAddSessionUsesResolvedPlatform 覆盖 platform 接线：调用方解析出的平台必须
// 原样落盘，AddSession 不得用 DetectPlatform() 覆盖它。
//
// 回归形态是 AddSession 无条件重算：OpenCode 的 bash 里既没有
// SPECRUNE_PLATFORM / *_PROJECT_DIR，可执行文件路径也认不出平台，于是刚解析出
// 的 `opencode_` 前缀被丢掉、落盘成空串（实测 66/66 条记录 platform 全空）。
func TestAddSessionUsesResolvedPlatform(t *testing.T) {
	// 先让 DetectPlatform() 必然返回空串——否则「兜底恰好命中」会把回归藏起来。
	t.Setenv(disk.EnvPlatform, "")
	for _, entry := range disk.PlatformProjectEnv {
		t.Setenv(entry.Env, "")
	}

	t.Run("解析不出时才回落 DetectPlatform", func(t *testing.T) {
		root := sessionAddFixture(t)
		if _, err := AddSession(root, SessionRecordOptions{
			Title: "独立调用", ContextKey: "opaque-key", Platform: "opencode", NoCommit: true,
		}); err != nil {
			t.Fatal(err)
		}
		// DetectPlatform() 在上面已必然返回空串：值只可能来自调用方。
		if got := readOnlyRecord(t, root).Platform; got != "opencode" {
			t.Errorf("platform=%q，调用方传入的值被覆盖或丢失", got)
		}
	})

	t.Run("未传平台时从 contextKey 前缀回落", func(t *testing.T) {
		root := sessionAddFixture(t)
		if _, err := AddSession(root, SessionRecordOptions{
			Title: "键前缀兜底", ContextKey: "opencode_ses_abc", NoCommit: true,
		}); err != nil {
			t.Fatal(err)
		}
		// AddSession 单独被调用（不经 CLI 边界）时仍要能独立工作。
		if got := readOnlyRecord(t, root).Platform; got != "opencode" {
			t.Errorf("platform=%q，未传平台时应从 contextKey 前缀回落", got)
		}
	})

	t.Run("身份来自环境变量时同样回落", func(t *testing.T) {
		root := sessionAddFixture(t)
		// Pi 扩展注入的是环境变量而不是 --context-key：opts.ContextKey 为空，
		// 身份由 sessionRecordIdentity 从环境取。只看 opts.ContextKey 的回落
		// 会让这条路仍然写空 platform。
		t.Setenv(disk.EnvContextID, "pi_ses_xyz")
		if _, err := AddSession(root, SessionRecordOptions{
			Title: "环境身份", NoCommit: true,
		}); err != nil {
			t.Fatal(err)
		}
		if got := readOnlyRecord(t, root).Platform; got != "pi" {
			t.Errorf("platform=%q，身份来自环境变量时不得落空", got)
		}
	})

	t.Run("两者都给不出就留空", func(t *testing.T) {
		root := sessionAddFixture(t)
		if _, err := AddSession(root, SessionRecordOptions{
			Title: "认不出", ContextKey: "opaque-key", NoCommit: true,
		}); err != nil {
			t.Fatal(err)
		}
		// 猜错平台比承认不知道更贵（DetectPlatform 的原注释），故此处是空串。
		if got := readOnlyRecord(t, root).Platform; got != "" {
			t.Errorf("platform=%q，认不出平台时不得猜测", got)
		}
	})
}

// TestAddSessionDoesNotTouchWorkspace 覆盖 R2：旧 journal/index 只读，不再被写。
func TestAddSessionDoesNotTouchWorkspace(t *testing.T) {
	root := sessionAddFixture(t)
	ws := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, "alice")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(ws, "journal-1.md")
	index := filepath.Join(ws, disk.FileRepoIndex)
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
	if files := journalFiles(ws); len(files) != 1 {
		t.Errorf("不该新增/轮转 journal，实际 %v", files)
	}
}

// TestAddSessionRecordAppearsInInjection 覆盖 step 6：记录经注入段可见（volatile）。
func TestAddSessionRecordAppearsInInjection(t *testing.T) {
	t.Setenv(disk.EnvDeveloper, "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	// 注入要求身份（DEVELOPER 段）——给一个最小 .developer。
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, disk.FileDeveloper),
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
	volatile := RenderSessionVolatile(ctx, &config.Config{})
	if !strings.Contains(volatile, "## RECENT SESSIONS") || !strings.Contains(volatile, "注入可见") {
		t.Errorf("volatile 段应含新记录:\n%s", volatile)
	}
	// 记录只进 volatile：stable 是 system prompt 的一部分，放进去会让前缀缓存随
	// 一次 record 全废（issue #199）。
	if stable := RenderSessionStable(ctx, &config.Config{}); strings.Contains(stable, "注入可见") {
		t.Errorf("stable 段不该含会话记录:\n%s", stable)
	}
}
