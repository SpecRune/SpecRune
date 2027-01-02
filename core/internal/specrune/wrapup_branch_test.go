package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/session"
	"specrune/internal/task"
)

// 收尾提交（会话记录 / 归档）属于任务那条 PR：在合并后的 base 分支上补写等于
// 绕过 review（req:task-lifecycle#wrapup-rides-the-pr）。这里的夹具体现真实施工顺序：
// 在 base 上建任务 → 切工作分支 → start 记下 branch → 切回 base（模拟「已合并」）。

// wrapupRepo 造一个带初始提交的仓库，返回 (root, base 分支名)。
func wrapupRepo(t *testing.T) (string, string) {
	t.Helper()
	root := wordingRepo(t)
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("init\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "init"}} {
		if code, out, err := disk.RunGit(args, root); err != nil || code != 0 {
			t.Fatalf("git %v 失败: code=%d err=%v out=%s", args, code, err, out)
		}
	}
	base := disk.CurrentBranchName(root)
	if base == "" {
		t.Fatal("git init 后应有检出的分支")
	}
	return root, base
}

// wrapupTaskOnFeature 按真实顺序造一个「工作分支是 feature、base 是 base」的任务，
// 并把 HEAD 切回 base。返回任务引用、目录与会话键。
func wrapupTaskOnFeature(t *testing.T, root, base, slug string) (ref, dir, contextKey string) {
	t.Helper()
	res, err := CreateTask(root, task.CreateParams{
		Title:       "收尾提交",
		Description: "d",
		Slug:        slug,
		Assignee:    "Tester",
		NoStart:     true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	work := "feature/" + slug
	if code, out, err := disk.RunGit([]string{"switch", "-c", work}, root); err != nil || code != 0 {
		t.Fatalf("建工作分支失败: code=%d err=%v out=%s", code, err, out)
	}
	contextKey = "ws-wrapup-" + slug
	if _, err := StartTask(root, res.TaskRef, contextKey, "", false); err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	dir = filepath.Join(root, filepath.FromSlash(res.TaskRef))
	data := readTaskJSONOrFail(t, dir)
	if got := str(data["branch"]); got != work {
		t.Fatalf("前置：branch = %q，想要 %q", got, work)
	}
	if got := str(data["base_branch"]); got != base {
		t.Fatalf("前置：base_branch = %q，想要 %q", got, base)
	}
	if code, out, err := disk.RunGit([]string{"switch", base}, root); err != nil || code != 0 {
		t.Fatalf("切回 base 失败: code=%d err=%v out=%s", code, err, out)
	}
	return res.TaskRef, dir, contextKey
}

// TestArchiveRefusesWrapupOnBaseBranch：在 base 上归档必须被拒，且报错说清「收尾提交
// 属于那条 PR」并给两条出路。
func TestArchiveRefusesWrapupOnBaseBranch(t *testing.T) {
	root, base := wrapupRepo(t)
	ref, dir, _ := wrapupTaskOnFeature(t, root, base, "wrapup-archive")

	_, err := ArchiveTask(root, task.ArchiveParams{Ref: ref, NoCommit: true})
	if err == nil {
		t.Fatal("在 base 分支上归档必须被拒绝")
	}
	msg := err.Error()
	for _, want := range []string{"base_branch", "工作分支", "git switch", "--skip-branch-validation", "收尾提交"} {
		if !strings.Contains(msg, want) {
			t.Errorf("报错缺少片段 %q:\n%s", want, msg)
		}
	}
	if _, statErr := os.Stat(dir); statErr != nil {
		t.Errorf("被拒绝的归档移动了任务目录: %v", statErr)
	}

	// 豁免仍然放行同一个形状：没有 PR 纪律的仓库靠它归档。
	if _, err := ArchiveTask(root, task.ArchiveParams{Ref: ref, SkipBranchValidation: true, NoCommit: true}); err != nil {
		t.Fatalf("SkipBranchValidation 必须放行: %v", err)
	}
}

// TestWrapupBranchConflict：判据要窄——只有「记着别的工作分支 + 当前就在 base」才算冲突。
func TestWrapupBranchConflict(t *testing.T) {
	root, base := wrapupRepo(t)
	ref, _, _ := wrapupTaskOnFeature(t, root, base, "wrapup-conflict")
	name := filepath.Base(filepath.FromSlash(ref))

	if gotBase, gotWork := task.WrapupBranchConflict(root, name); gotBase != base || gotWork != "feature/wrapup-conflict" {
		t.Fatalf("在 base 上应报冲突，得到 (%q, %q)", gotBase, gotWork)
	}

	if code, out, err := disk.RunGit([]string{"switch", "feature/wrapup-conflict"}, root); err != nil || code != 0 {
		t.Fatalf("切到工作分支失败: code=%d err=%v out=%s", code, err, out)
	}
	if gotBase, gotWork := task.WrapupBranchConflict(root, name); gotBase != "" || gotWork != "" {
		t.Fatalf("在任务分支上不该报冲突，得到 (%q, %q)", gotBase, gotWork)
	}

	// 纯本地/直提仓库：branch == base_branch，不是「收尾跑错地方」。
	dir := filepath.Join(root, filepath.FromSlash(ref))
	data := readTaskJSONOrFail(t, dir)
	data["branch"] = base
	if err := disk.WriteTaskJSON(filepath.Join(dir, disk.FileTaskJSON), data); err != nil {
		t.Fatal(err)
	}
	if code, out, err := disk.RunGit([]string{"switch", base}, root); err != nil || code != 0 {
		t.Fatalf("切回 base 失败: code=%d err=%v out=%s", code, err, out)
	}
	if gotBase, _ := task.WrapupBranchConflict(root, name); gotBase != "" {
		t.Fatalf("branch == base_branch 时不该报冲突，得到 %q", gotBase)
	}
}

// TestSessionRecordSkipsAutoCommitOnBaseBranch：记录落盘、不提交、状态 Pending，
// 命令以非零退出——与「被 gitignore 拦住」同一处置，调用方不会误以为已提交。
func TestSessionRecordSkipsAutoCommitOnBaseBranch(t *testing.T) {
	root, base := wrapupRepo(t)
	_, _, contextKey := wrapupTaskOnFeature(t, root, base, "wrapup-record")

	before := commitCount(t, root)
	res, err := session.AddSession(root, session.SessionRecordOptions{Title: "收尾跳过", ContextKey: contextKey})
	if err == nil || !strings.Contains(err.Error(), "自动提交未完成") {
		t.Fatalf("在 base 上应报「已写入但未提交」，实际: %v", err)
	}
	if !strings.Contains(res.Log, "跳过自动提交") || !strings.Contains(res.Log, "feature/wrapup-record") {
		t.Errorf("日志应说明跳过与去处，实际: %s", res.Log)
	}
	if res.Commit != session.CommitOutcomeBlocked {
		t.Errorf("outcome = %q，想要 %q", res.Commit, session.CommitOutcomeBlocked)
	}
	if after := commitCount(t, root); after != before {
		t.Errorf("base 分支上不该产生提交：%d → %d", before, after)
	}
	entries, err := os.ReadDir(filepath.Join(root, disk.DirWorkflow, disk.DirSessions))
	if err != nil || len(entries) == 0 {
		t.Fatalf("记录文件应已落盘: err=%v entries=%d", err, len(entries))
	}
	body, rerr := os.ReadFile(filepath.Join(root, disk.DirWorkflow, disk.DirSessions, entries[0].Name()))
	if rerr != nil {
		t.Fatal(rerr)
	}
	if !strings.Contains(string(body), session.SessionRecordStatusPending) {
		t.Errorf("未提交的记录应改为 Pending，实际:\n%s", body)
	}
}

// commitCount 数 HEAD 上的提交数。
func commitCount(t *testing.T, root string) int {
	t.Helper()
	code, out, err := disk.RunGit([]string{"rev-list", "--count", "HEAD"}, root)
	if err != nil || code != 0 {
		t.Fatalf("rev-list 失败: code=%d err=%v", code, err)
	}
	n := 0
	for _, r := range strings.TrimSpace(out) {
		if r < '0' || r > '9' {
			t.Fatalf("rev-list 输出不是数字: %q", out)
		}
		n = n*10 + int(r-'0')
	}
	return n
}
