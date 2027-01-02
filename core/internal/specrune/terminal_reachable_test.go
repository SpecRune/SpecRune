package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/session"
	"specrune/internal/task"
	"specrune/internal/workflow"
)

// req:task-lifecycle#terminal-state-done-merge 的端到端守护：终态语义改动必须让
// `[workflow-state:completed]` 面包屑**真的渲染出来**。
//
// 为什么单独一个文件、且强调「真的」：本次要修的缺陷本身就是一层函数都正确、
// 注入却始终是 no_task 的错配——status 变 completed 的每条写路径都在同一次调用内
// 清掉了会话指针，而面包屑的 status 只从指针得出。只测 FinishTask 的返回值等于
// 原样重犯这个错误，所以下面每条用例都断言到 BuildBreadcrumb 的输出为止。

// breadcrumbWorkflowMD 是一份最小 workflow.md。completed 块里放一句
// 特征文本，断言靠它确认「注入的确实是 Phase 3 指引」。
const breadcrumbWorkflowMD = `# Workflow

## Phase Index

占位。

<!-- Per-turn breadcrumb: Phase 3 (status='completed') -->
` + "```" + `
[workflow-state:completed]
Phase 3 — Finish. Update any spec this change made stale, then commit.
  specrune task archive <task>
[/workflow-state:completed]
` + "```" + `
`

func newReachRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	path := filepath.Join(root, ".specrune", "workflow.md")
	if err := os.WriteFile(path, []byte(breadcrumbWorkflowMD), 0o600); err != nil {
		t.Fatalf("写 workflow.md 失败: %v", err)
	}
	return root
}

func createBoundTask(t *testing.T, root, slug, contextKey string) string {
	t.Helper()
	res, err := CreateTask(root, task.CreateParams{
		Title:       "收尾可达性",
		Description: "d",
		Slug:        slug,
		Assignee:    "Tester",
		NoStart:     true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := session.SetActiveTask(root, res.TaskRef, session.ResolveOptions{ContextKeyOverride: contextKey}); err != nil {
		t.Fatalf("SetActiveTask: %v", err)
	}
	if _, err := SetTaskStatus(root, filepath.Join(root, filepath.FromSlash(res.TaskRef)), task.StatusInProgress, ""); err != nil {
		t.Fatalf("置 in_progress: %v", err)
	}
	return res.TaskRef
}

// TestFinishMakesCompletedBreadcrumbReachable 是本次修复的核心断言。
func TestFinishMakesCompletedBreadcrumbReachable(t *testing.T) {
	root := newReachRepo(t)
	const key = "ws-reach"
	createBoundTask(t, root, "reach", key)

	active := session.ResolveActiveTaskFull(root, session.ResolveOptions{ContextKeyOverride: key})
	if got := session.DeriveWorkflowStatus(active); got != task.StatusInProgress {
		t.Fatalf("前置状态 = %q, want in_progress", got)
	}

	if _, err := FinishTask(root, key, false); err != nil {
		t.Fatalf("FinishTask: %v", err)
	}

	// ① 指针必须存活 —— 解绑是本次要拆掉的耦合。
	active = session.ResolveActiveTaskFull(root, session.ResolveOptions{ContextKeyOverride: key})
	if active.TaskRef == "" {
		t.Fatal("finish 后指针被清掉了：completed 面包屑将永远渲染不出来")
	}

	// ② 状态必须真的变成 completed。
	if got := session.DeriveWorkflowStatus(active); got != task.StatusCompleted {
		t.Fatalf("finish 后 workflow status = %q, want completed", got)
	}

	// ③ 断言到**注入产物**为止：BuildBreadcrumb 必须带出 Phase 3 指引正文。
	w, err := workflow.LoadWorkflow(root)
	if err != nil {
		t.Fatalf("LoadWorkflow: %v", err)
	}
	crumb, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{
		TaskID: active.TaskRef,
		Status: session.DeriveWorkflowStatus(active),
	}, nil)
	if !ok {
		t.Fatal("BuildBreadcrumb 未能产出")
	}
	if !strings.Contains(crumb, "Update any spec this change made stale") {
		t.Errorf("面包屑未带出 Phase 3 的 spec 更新指引:\n%s", crumb)
	}
	// 头部也要如实显示状态，模型据此知道自己在 Phase 3。
	if !strings.Contains(crumb, "("+task.StatusCompleted+")") {
		t.Errorf("面包屑头部未标出 completed 状态:\n%s", crumb)
	}
	// 不该退回 no_task —— 那正是缺陷本身。
	if strings.Contains(crumb, "No active task") {
		t.Errorf("面包屑退成了 no_task:\n%s", crumb)
	}
}

// TestArchiveIsWhatClearsThePointer 钉住两段式的第二段：finish 留指针，
// archive 清指针。二者合成「完成后仍拿得到收尾指引，归档后彻底不再注入」。
func TestArchiveIsWhatClearsThePointer(t *testing.T) {
	root := newReachRepo(t)
	const key = "ws-two"
	taskRef := createBoundTask(t, root, "twostep", key)

	if _, err := FinishTask(root, key, false); err != nil {
		t.Fatalf("FinishTask: %v", err)
	}
	if active := session.ResolveActiveTaskFull(root, session.ResolveOptions{ContextKeyOverride: key}); active.TaskRef == "" {
		t.Fatal("finish 后指针应仍在")
	}

	if _, err := ArchiveTask(root, task.ArchiveParams{
		Ref:                  taskRef,
		SkipBranchValidation: true,
		NoCommit:             true,
	}); err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}

	active := session.ResolveActiveTaskFull(root, session.ResolveOptions{ContextKeyOverride: key})
	if active.TaskRef != "" {
		t.Errorf("归档后指针应被清掉，实际仍指向 %q", active.TaskRef)
	}
	if got := session.DeriveWorkflowStatus(active); got != workflow.StatusNoTask {
		t.Errorf("归档后 workflow status = %q, want no_task", got)
	}
}

// TestCompletionDateIsNotRefreshed 钉「首次完成日期不可变」（req:task-lifecycle#terminal-state-done-merge）。
// 三条写入路径分别验证：finish 重跑、archive 事后、set-status 重写。
func TestCompletionDateIsNotRefreshed(t *testing.T) {
	root := newReachRepo(t)
	const key = "ws-date"
	taskRef := createBoundTask(t, root, "date", key)
	taskDir := filepath.Join(root, filepath.FromSlash(taskRef))

	read := func() string { return str(readTaskJSONOrFail(t, taskDir)["completedAt"]) }

	if _, err := FinishTask(root, key, false); err != nil {
		t.Fatalf("FinishTask: %v", err)
	}
	first := read()
	if first == "" {
		t.Fatal("finish 未写 completedAt")
	}

	// ① 重跑 finish。
	if _, err := FinishTask(root, key, false); err != nil {
		t.Fatalf("重复 FinishTask: %v", err)
	}
	if got := read(); got != first {
		t.Errorf("重复 finish 把 completedAt 从 %q 改成 %q", first, got)
	}

	// ② set-status 重写同一终态。
	if _, err := SetTaskStatus(root, taskDir, task.StatusCompleted, ""); err != nil {
		t.Fatalf("SetTaskStatus: %v", err)
	}
	if got := read(); got != first {
		t.Errorf("set-status completed 把 completedAt 从 %q 改成 %q", first, got)
	}

	// ③ 归档（req:task-lifecycle#cancel-decision-record 判据 2 曾用 !IsUnboundStatus，收窄后会覆盖日期——
	// 这条断言就是那道回归的护栏）。
	if _, err := ArchiveTask(root, task.ArchiveParams{
		Ref:                  taskRef,
		SkipBranchValidation: true,
		NoCommit:             true,
	}); err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}
	archived := readTaskJSONOrFail(t, task.ArchiveDestinationFor(taskDir))
	if got := str(archived["completedAt"]); got != first {
		t.Errorf("归档把 completedAt 从 %q 覆盖成 %q（首次日期不可变）", first, got)
	}
	if got := str(archived["status"]); got != task.StatusCompleted {
		t.Errorf("归档后 status = %q, want completed", got)
	}
}

// TestArchivePreservesCanceledAndDate 顺带钉 req:task-lifecycle#task-cancel-and-setmeta 的既有裁决在 req:task-lifecycle#terminal-state-done-merge 之后仍成立：
// canceled 归档不覆盖、且 completedAt 保持空。
func TestArchivePreservesCanceledAndDate(t *testing.T) {
	root := newReachRepo(t)
	taskRef := createBoundTask(t, root, "keepcancel", "ws-cancel")
	taskDir := filepath.Join(root, filepath.FromSlash(taskRef))

	if _, err := SetTaskStatus(root, taskDir, task.StatusCanceled, "改方案了"); err != nil {
		t.Fatalf("SetTaskStatus canceled: %v", err)
	}
	if _, err := ArchiveTask(root, task.ArchiveParams{
		Ref:                  taskRef,
		SkipBranchValidation: true,
		NoCommit:             true,
	}); err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}
	got := readTaskJSONOrFail(t, task.ArchiveDestinationFor(taskDir))
	if s := str(got["status"]); s != task.StatusCanceled {
		t.Errorf("归档覆盖了 canceled：status = %q", s)
	}
	if v := got["completedAt"]; v != nil {
		t.Errorf("canceled 的 completedAt 应保持空，实际 %v", v)
	}
}

// TestLegacyDoneStatusStillReadable 钉 req:task-lifecycle#terminal-state-done-merge 的读侧兼容：老仓库里
// `status: "done"` 的任务必须照常被认——进度计数不能倒退、MY TASKS 不能
// 把它当在手工作。只做兼容，不是把 done 留在写路径上。
func TestLegacyDoneStatusStillReadable(t *testing.T) {
	root := newReachRepo(t)
	taskRef := createBoundTask(t, root, "legacy", "ws-legacy")
	taskDir := filepath.Join(root, filepath.FromSlash(taskRef))

	data := readTaskJSONOrFail(t, taskDir)
	data["status"] = task.StatusDone
	if err := disk.WriteTaskJSON(filepath.Join(taskDir, disk.FileTaskJSON), data); err != nil {
		t.Fatalf("写 legacy done: %v", err)
	}

	// 算完成 —— [n/m done] 靠它，退化会让父任务进度倒退。
	if !task.IsTerminalStatus(task.StatusDone) {
		t.Error("done 必须继续算完成（读侧兼容）")
	}
	if task.IsActiveTask(task.StatusDone) {
		t.Error("done 不应算在手工作")
	}
	if got, want := task.ChildrenProgress([]string{"legacy"}, map[string]string{"legacy": task.StatusDone}), " [1/1 done]"; got != want {
		t.Errorf("含 legacy done 子任务时进度 = %q, want %q", got, want)
	}

	// 写侧已拒：done 不在白名单。
	if task.ValidTaskStatus(task.StatusDone) {
		t.Error("done 不应再出现在写入口白名单")
	}
}

func readTaskJSONOrFail(t *testing.T, taskDir string) map[string]any {
	t.Helper()
	data, err := disk.ReadJSONMap(filepath.Join(taskDir, disk.FileTaskJSON))
	if err != nil {
		t.Fatalf("读 task.json 失败: %v", err)
	}
	return data
}
