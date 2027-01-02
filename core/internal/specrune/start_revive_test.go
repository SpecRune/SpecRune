package specrune

// `task start` 捡回 canceled 的**接线**守护（req:task-workflow#task-start-revives-canceled）。
//
// 为什么单独一个文件、且强调「接线」：本仓已经吃过一次亏——每条写路径各自都
// 绿，注入却始终是 no_task（req:task-lifecycle#terminal-state-done-merge）。测中间状态（status 字段、指针文件）不等于
// 测注入面：中间状态对了而接线断了，全套测试照样绿。
//
// 所以这里从磁盘出发、走 BuildSessionContext，断言到 MY TASKS 清单为止。

import (
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/session"
	"specrune/internal/task"
)

func myTasksDirs(t *testing.T, root, contextKey string) []string {
	t.Helper()
	// SPECRUNE_REPO 会盖过 repoRoot（定位顺序：--repo → 环境变量 → CWD 向上找），
	// 开发机上恰好设了它就会让用例读到真实仓库。
	t.Setenv("SPECRUNE_REPO", "")
	ctx, err := session.BuildSessionContext(root, contextKey, session.SessionBuildOptions{SkipGit: true})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	var out []string
	for _, m := range ctx.MyTasks {
		out = append(out, m.Dir)
	}
	return out
}

// TestStartReviveBringsTaskBackIntoMyTasks：AC1 的第三个子句。
//
// 捡回不只是 status 变了——逐轮注入的 MY TASKS 清单必须真的重新列出它。
// 该清单按 IsActiveTask 过滤，canceled 不在其中（req:task-lifecycle#task-cancel-and-setmeta），所以这条断言守的是
// 「翻回之后 agent 又看得见自己手头的工作」，而不是某个中间字段。
func TestStartReviveBringsTaskBackIntoMyTasks(t *testing.T) {
	const dev = "alice"
	const key = "ws-revive"
	root := timelineFixture(t, dev)

	res, err := CreateTask(root, task.CreateParams{
		Title:       "捡回可达性",
		Description: "d",
		Slug:        "revive",
		Assignee:    dev,
		NoStart:     true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	taskDir := filepath.Join(root, filepath.FromSlash(res.TaskRef))

	// 先绑后取消：canceled 会清指针，所以取消后要靠 start 重新绑——这正是
	// 本任务要成立的那条路径。
	if err := session.SetActiveTask(root, res.TaskRef, session.ResolveOptions{ContextKeyOverride: key}); err != nil {
		t.Fatalf("SetActiveTask: %v", err)
	}
	if _, err := SetTaskStatus(root, taskDir, task.StatusCanceled, "方案作废"); err != nil {
		t.Fatalf("置 canceled: %v", err)
	}

	// 前提：canceled 不在清单里。这条断言让下面的「重新出现」有意义。
	if got := myTasksDirs(t, root, key); len(got) != 0 {
		t.Fatalf("前提不成立：canceled 后 MY TASKS 仍有 %v", got)
	}

	startRes, err := StartTask(root, res.TaskRef, key, "", true)
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	if !startRes.Revived {
		t.Error("StartTask 未报告这是捡回（Revived = false）")
	}

	got := myTasksDirs(t, root, key)
	if len(got) != 1 || got[0] != res.DirName {
		t.Errorf("捡回后 MY TASKS = %v, want [%s]", got, res.DirName)
	}

	// 再走一步渲染：注入面确实能看到它，而不只是结构体里有。req:task-lifecycle#terminal-state-done-merge 的教训就是
	// 「每层都绿、注入面空着」，所以断言必须落到渲染文本为止。
	//
	// 10-28 起 volatile 的 ACTIVE / MY TASKS 合并成一段 `## TASKS`，本人任务以
	// `@me` 标记——断言跟着落到合并后的清单上。
	ctx, err := session.BuildSessionContext(root, key, session.SessionBuildOptions{SkipGit: true})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	body := session.RenderSessionVolatile(ctx, &config.Config{})
	if !strings.Contains(body, "## TASKS") {
		t.Fatalf("渲染面缺 TASKS 段:\n%s", body)
	}
	if !strings.Contains(body, res.DirName) || !strings.Contains(body, "("+task.StatusInProgress+")") {
		t.Errorf("TASKS 段未列出捡回后的任务与状态:\n%s", body)
	}
}
