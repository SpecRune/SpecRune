package specrune

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/session"
	"specrune/internal/task"
)

// 2026-10-11 任务生命周期审计的回归。
//
// 四处缺陷形态相同：**调用会成功，磁盘已经错了**。所以每条用例都断言到
// 「磁盘上剩下什么」（task.json 的字段、任务目录、会话指针），而不是只看
// 函数返回值——只测返回值等于把审计当时的那个缝隙原样留给下一个人。
//
// 夹具刻意不复用 lifecycle_test.go / terminal_reachable_test.go 里的 helper：
// 这里只依赖仓库里稳定的导出 API 与
// breadcrumbWorkflowMD。

func auditRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, "workflow.md"),
		[]byte(breadcrumbWorkflowMD), 0o600); err != nil {
		t.Fatalf("写 workflow.md 失败: %v", err)
	}
	return root
}

func auditTask(t *testing.T, root, slug string) (ref, name, dir string) {
	t.Helper()
	res, err := CreateTask(root, task.CreateParams{
		Title:       "审计回归",
		Description: "d",
		Slug:        slug,
		Assignee:    "Tester",
		NoStart:     true,
	})
	if err != nil {
		t.Fatalf("CreateTask %s: %v", slug, err)
	}
	dir = filepath.Join(root, filepath.FromSlash(res.TaskRef))
	return res.TaskRef, filepath.Base(dir), dir
}

// TestFinishRejectsTaskRefOutsideTasksTree 守审计的第一处：finish 曾是唯一
// 不走 ResolveTaskDir 的写路径。会话指针里的 `..` 段能存活到 filepath.Join，
// 于是一次被篡改/陈旧的指针就能让它在 tasks 树之外（乃至仓库外）写 task.json。
func TestFinishRejectsTaskRefOutsideTasksTree(t *testing.T) {
	cases := []struct{ name, ref string }{
		{"逃出 tasks 树", disk.DirWorkflow + "/" + disk.DirTasks + "/../../outside"},
		{"逃出仓库", disk.DirWorkflow + "/" + disk.DirTasks + "/../../../outside-repo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := auditRepo(t)
			const key = "ws-escape"
			session.WriteSessionRaw(disk.SessionPath(root, key), map[string]any{disk.KeyCurrentTask: tc.ref})

			// 旧实现的落点：filepath.Join(repoRoot, ref) 词法展开后的目录。
			// 该处**必须预先放一个 task.json**：否则旧实现的 `fileExists` 为假，
			// 它会走自己的「指针陈旧」分支返回错误，这个用例在修复前也会通过
			// （假绿）。真正要复现的是「外面已有 task.json，finish 把它改写成
			// completed」这条写盘路径——审计复现的正是它。
			escapedDir := filepath.Join(root, filepath.FromSlash(tc.ref))
			if err := os.MkdirAll(escapedDir, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(escapedDir) })
			decoy := filepath.Join(escapedDir, disk.FileTaskJSON)
			original := []byte(`{"name":"victim","status":"planning"}`)
			if err := os.WriteFile(decoy, original, 0o600); err != nil {
				t.Fatal(err)
			}

			if _, err := FinishTask(root, key, false); err == nil {
				t.Fatal("越界引用必须被拒绝，而不是在 tasks 树之外写 task.json")
			}
			got, readErr := os.ReadFile(decoy)
			if readErr != nil {
				t.Fatalf("仓库外的 %s 被删除了: %v", decoy, readErr)
			}
			if !bytes.Equal(got, original) {
				t.Errorf("越界 finish 改写了仓库外的 %s: %s", decoy, got)
			}
			ctx := session.ReadSessionRaw(disk.SessionPath(root, key))
			if got := disk.StringValue(ctx[disk.KeyCurrentTask]); got != tc.ref {
				t.Errorf("失败的 finish 改动了会话指针: %q -> %q", tc.ref, got)
			}
		})
	}
}

// TestFinishStalePointerKeepsItsMessage 钉住「指针陈旧」错误文案没有被收敛逻辑
// 换掉：合法但在磁盘上已消失的引用仍要走那条分支，而不是变成「越界」。
func TestFinishStalePointerKeepsItsMessage(t *testing.T) {
	root := auditRepo(t)
	const key = "ws-stale"
	ref := disk.DirWorkflow + "/" + disk.DirTasks + "/10-01-gone"
	session.WriteSessionRaw(disk.SessionPath(root, key), map[string]any{disk.KeyCurrentTask: ref})

	_, err := FinishTask(root, key, false)
	if err == nil {
		t.Fatal("指针陈旧时必须报错（状态要显式暴露，不能顺手修好）")
	}
	if !strings.Contains(err.Error(), "task.json 不存在") {
		t.Errorf("「指针陈旧」语义必须保持，实际错误: %v", err)
	}
	if !strings.Contains(err.Error(), ref) {
		t.Errorf("错误里应带上那个陈旧引用 %q，实际: %v", ref, err)
	}
}

// TestLinkSubtaskRefusesReparenting 守第二处：已有不同父任务时拒绝改挂。
// 静默改挂要跨两个父任务写 children（清旧、加新），非原子，失败即产生
// 指向已归档父任务的悬空引用。
func TestLinkSubtaskRefusesReparenting(t *testing.T) {
	root := auditRepo(t)
	_, aName, aDir := auditTask(t, root, "pa")
	_, _, bDir := auditTask(t, root, "pb")
	_, cName, cDir := auditTask(t, root, "pc")

	if _, _, err := task.LinkSubtask(root, aDir, cDir, true); err != nil {
		t.Fatalf("首次挂载失败: %v", err)
	}
	if got := str(readTaskJSONOrFail(t, cDir)["parent"]); got != aName {
		t.Fatalf("前置：c.parent = %q, want %q", got, aName)
	}

	_, _, err := task.LinkSubtask(root, bDir, cDir, true)
	if err == nil {
		t.Fatal("把已有父任务的子任务改挂到第二个父必须被拒绝")
	}
	if !strings.Contains(err.Error(), "remove-subtask") {
		t.Errorf("拒绝信息必须给出可执行指引（remove-subtask），实际: %v", err)
	}
	if got := str(readTaskJSONOrFail(t, cDir)["parent"]); got != aName {
		t.Errorf("被拒绝的挂载改动了 c.parent: %q, want %q", got, aName)
	}
	if bChildren := task.ToStringSlice(readTaskJSONOrFail(t, bDir)["children"]); len(bChildren) != 0 {
		t.Errorf("被拒绝的挂载污染了 b.children: %v", bChildren)
	}

	if _, _, err := task.LinkSubtask(root, aDir, cDir, true); err != nil {
		t.Fatalf("同父重复挂载应当幂等成功: %v", err)
	}
	if got := str(readTaskJSONOrFail(t, cDir)["parent"]); got != aName {
		t.Errorf("重复挂载后 c.parent = %q, want %q", got, aName)
	}
	seen := 0
	for _, c := range task.ToStringSlice(readTaskJSONOrFail(t, aDir)["children"]) {
		if c == cName {
			seen++
		}
	}
	if seen != 1 {
		t.Errorf("a.children 应恰好含一个 %s，实际 %v", cName, readTaskJSONOrFail(t, aDir)["children"])
	}
}

// TestArchiveKeepsChildParentThatPointsElsewhere 守第三处 a：children 是一份
// 可能陈旧的缓存。子任务被改挂到新父后旧父的列表里仍留着它，归档旧父时
// 无条件清 parent 会把那条真实的指针一起抹掉。
func TestArchiveKeepsChildParentThatPointsElsewhere(t *testing.T) {
	root := auditRepo(t)
	aRef, _, aDir := auditTask(t, root, "ga")
	_, bName, bDir := auditTask(t, root, "gb")
	_, _, cDir := auditTask(t, root, "gc")

	// 存量形态：c 已挂到 b，而 a.children 里的陈旧条目还在（修复前
	// add-subtask 留下的状态）。
	child := readTaskJSONOrFail(t, cDir)
	child["parent"] = bName
	if err := disk.WriteTaskJSON(filepath.Join(cDir, disk.FileTaskJSON), child); err != nil {
		t.Fatal(err)
	}
	aData := readTaskJSONOrFail(t, aDir)
	aData["children"] = []any{filepath.Base(cDir)}
	if err := disk.WriteTaskJSON(filepath.Join(aDir, disk.FileTaskJSON), aData); err != nil {
		t.Fatal(err)
	}

	if _, err := ArchiveTask(root, task.ArchiveParams{
		Ref: aRef, SkipBranchValidation: true, NoCommit: true,
	}); err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}

	if got := str(readTaskJSONOrFail(t, cDir)["parent"]); got != bName {
		t.Errorf("归档旧父 a 抹掉了 c 指向新父 b 的指针: parent = %q, want %q", got, bName)
	}
	if bChildren := task.ToStringSlice(readTaskJSONOrFail(t, bDir)["children"]); len(bChildren) != 0 {
		t.Errorf("归档 a 不应改动 b.children: %v", bChildren)
	}
	if _, err := os.Stat(aDir); !os.IsNotExist(err) {
		t.Errorf("a 应已移出活跃树: %v", err)
	}
}

// TestArchiveUnlinksChildrenThatPointToIt 是上一条的正向对照：真正指向本任务的
// 子任务链接必须照常解除（不然「保留指针」会变成「谁都不解链接」）。
func TestArchiveUnlinksChildrenThatPointToIt(t *testing.T) {
	root := auditRepo(t)
	aRef, _, aDir := auditTask(t, root, "ua")
	_, _, cDir := auditTask(t, root, "uc")
	if _, _, err := task.LinkSubtask(root, aDir, cDir, true); err != nil {
		t.Fatal(err)
	}

	if _, err := ArchiveTask(root, task.ArchiveParams{
		Ref: aRef, SkipBranchValidation: true, NoCommit: true,
	}); err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}
	if got := readTaskJSONOrFail(t, cDir)["parent"]; got != nil {
		t.Errorf("正常归档应解除指向本任务的 c.parent，实际 %v", got)
	}
}

// TestArchiveFailureRollsBackChildLinksAndPointer 守第三处 b：MkdirAll 失败
// （移动阶段）必须把已解除的子任务链接放回去，且会话指针保持不动。
// 把归档月份目录占位成一个文件即可让 MkdirAll 确定性地失败。
func TestArchiveFailureRollsBackChildLinksAndPointer(t *testing.T) {
	root := auditRepo(t)
	aRef, aName, aDir := auditTask(t, root, "fa")
	_, _, cDir := auditTask(t, root, "fc")
	if _, _, err := task.LinkSubtask(root, aDir, cDir, true); err != nil {
		t.Fatal(err)
	}
	const key = "ws-archive-fail"
	if err := session.SetActiveTask(root, aRef, session.ResolveOptions{ContextKeyOverride: key}); err != nil {
		t.Fatalf("SetActiveTask: %v", err)
	}

	// 让 filepath.Dir(dest) 变成一个**文件**：os.MkdirAll 会返回 ENOTDIR。
	monthDir := filepath.Dir(task.ArchiveDestinationFor(aDir))
	if err := os.MkdirAll(filepath.Dir(monthDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(monthDir, []byte("占位"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ArchiveTask(root, task.ArchiveParams{
		Ref: aRef, SkipBranchValidation: true, NoCommit: true,
	}); err == nil {
		t.Fatal("移动阶段失败必须报错，否则会静默丢指针/链接")
	}

	if got := str(readTaskJSONOrFail(t, cDir)["parent"]); got != aName {
		t.Errorf("移动失败后 c.parent 未回滚: %q, want %q", got, aName)
	}
	if active := session.ResolveActiveTaskFull(root, session.ResolveOptions{ContextKeyOverride: key}); active.TaskRef == "" {
		t.Error("移动失败后会话指针被清掉了")
	}
	if _, err := os.Stat(aDir); err != nil {
		t.Errorf("移动失败后任务目录消失了: %v", err)
	}
}

// TestArchiveWarnsWhenRecordedBranchIsGone 守第三处的附带项：「branch 已记录但
// 本地不存在」的警告此前被丢弃，归档成功输出里读不到任何痕迹。
func TestArchiveWarnsWhenRecordedBranchIsGone(t *testing.T) {
	root := auditRepo(t)
	ref, _, dir := auditTask(t, root, "bw")
	data := readTaskJSONOrFail(t, dir)
	data["branch"] = "feature/already-deleted"
	if err := disk.WriteTaskJSON(filepath.Join(dir, disk.FileTaskJSON), data); err != nil {
		t.Fatal(err)
	}

	res, err := ArchiveTask(root, task.ArchiveParams{
		Ref: ref, SkipBranchValidation: true, NoCommit: true,
	})
	if err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "本地不存在") || !strings.Contains(joined, "feature/already-deleted") {
		t.Errorf("branch 已记录但本地不存在的警告必须进 ArchiveResult.Warnings，实际 %v", res.Warnings)
	}
}
