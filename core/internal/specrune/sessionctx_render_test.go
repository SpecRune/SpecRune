package specrune

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/task"
)

// goldenDefaultSessionText 是重构前 RenderSessionText 在最小 fixture 下的逐字节输出。
//
// default 模式与上游 get_context.py 对齐，任何顺序/空白变化都会改变模型对项目的
// 理解。此锚串在「stable/volatile 拆分」重构中被用作回归闸门：重构把渲染拆成
// 可复用的段函数，但 default 输出必须一字不差。
const goldenDefaultSessionText = `========================================
SESSION CONTEXT
========================================

## DEVELOPER
Name: tester

## GIT STATUS
Root is not a Git repository.
Run Git commands from the package repository paths listed below.

## RECENT COMMITS
Root has no Git commit history because it is not a Git repository.

## CURRENT TASK
(none)

## ACTIVE TASKS
(no active tasks)
Total: 0 active task(s)

## MY TASKS (Assigned to me)
(no tasks assigned to you)

## PACKAGES
(single-repo mode)

## PATHS
Workspace: .specrune/workspace/tester/
Tasks: .specrune/tasks/
Spec: .specrune/spec/
Archive: .specrune/tasks/archive/<YYYY-MM>/

========================================`

func minimalSessionContext(t *testing.T) *SessionContext {
	t.Helper()
	return &SessionContext{Developer: "tester", RepoRoot: t.TempDir()}
}

// TestRenderSessionTextDefaultByteStable 钉住 default 模式逐字节不变（req:injection-chain#injection-pipeline-hard-constraints 前缀缓存
// 的前提是「注入内容稳定」；default 是 CLI/OpenCode 的既有输出，拆分重构不得改动它）。
func TestRenderSessionTextDefaultByteStable(t *testing.T) {
	got := RenderSessionText(minimalSessionContext(t), &config.Config{})
	if got != goldenDefaultSessionText {
		t.Errorf("default 输出发生字节偏移\n--- got ---\n%s\n--- want ---\n%s", got, goldenDefaultSessionText)
	}
}

// TestRenderSessionStableExcludesVolatile 钉住 stable/volatile 的边界：stable 只含
// 会话内不变的身份与路径，易变项（git / 任务 / 最近会话）只属于 volatile。
func TestRenderSessionStableExcludesVolatile(t *testing.T) {
	ctx := minimalSessionContext(t)
	ctx.Timeline = []TimelineEntry{{Num: 12, Title: "上一次", Status: "Completed"}}
	stable := RenderSessionStable(ctx, &config.Config{})
	for _, want := range []string{"## DEVELOPER", "Name: tester", "## PATHS", "Archive: "} {
		if !strings.Contains(stable, want) {
			t.Errorf("stable 缺稳定段 %q\n%s", want, stable)
		}
	}
	for _, forbidden := range []string{"GIT STATUS", "RECENT COMMITS", "CURRENT TASK", "## TASKS", "MY TASKS", "RECENT SESSIONS"} {
		if strings.Contains(stable, forbidden) {
			t.Errorf("stable 不应包含易变段 %q\n%s", forbidden, stable)
		}
	}
}

func TestRenderSessionVolatileExcludesStable(t *testing.T) {
	ctx := minimalSessionContext(t)
	ctx.Timeline = []TimelineEntry{{Num: 12, Title: "上一次", Status: "Completed"}}
	volatile := RenderSessionVolatile(ctx, &config.Config{})
	for _, want := range []string{"GIT STATUS", "CURRENT TASK", "## TASKS", "## RECENT SESSIONS"} {
		if !strings.Contains(volatile, want) {
			t.Errorf("volatile 缺易变段 %q\n%s", want, volatile)
		}
	}
	for _, forbidden := range []string{"## DEVELOPER", "## PATHS", "## PACKAGES"} {
		if strings.Contains(volatile, forbidden) {
			t.Errorf("volatile 不应包含稳定段 %q\n%s", forbidden, volatile)
		}
	}
}

// TestRenderSessionHasNoJournalFileSection 钉住 R1：JOURNAL FILE 注入段已随
// journal 轮转机制一并删除，三个 mode 都不该再出现该段。轮转预算（`/ 2000`）
// 在逐会话记录下已无意义——记录不再追加、不再轮转。
func TestRenderSessionHasNoJournalFileSection(t *testing.T) {
	ctx := minimalSessionContext(t)
	for _, tc := range []struct {
		mode string
		text string
	}{
		{"default", RenderSessionText(ctx, &config.Config{})},
		{"stable", RenderSessionStable(ctx, &config.Config{})},
		{"volatile", RenderSessionVolatile(ctx, &config.Config{})},
	} {
		if strings.Contains(tc.text, "JOURNAL FILE") {
			t.Errorf("%s 模式不应再含 JOURNAL FILE 段\n%s", tc.mode, tc.text)
		}
	}
}

// TestRenderSessionVolatileIncludesRecentSessions 锁住时间线摘要进 volatile 段。
//
// 这里要说的是「已发生过什么」，数据源是逐会话记录（req:sessions-memory#read-side-single-generation 读侧单代）。
// 它不能进 stable：记录会被并行会话或收尾写入，stable 一变就让整段前缀缓存失效（issue #199）。
func TestRenderSessionVolatileIncludesRecentSessions(t *testing.T) {
	ctx := &SessionContext{
		Developer: "tester",
		RepoRoot:  t.TempDir(),
		Timeline: []TimelineEntry{
			{
				Num: 12, Title: "补齐写侧", Date: "2026-10-02",
				Task: "写侧补 next-step", Status: "Completed",
				Commits: []string{"9f376cd1bb"}, NextStep: "跑真实 record",
			},
		},
	}
	volatile := RenderSessionVolatile(ctx, &config.Config{})

	for _, want := range []string{
		"## RECENT SESSIONS",
		"#12 2026-10-02 · 补齐写侧",
		"task=写侧补 next-step",
		"Completed",
		"9f376cd",
		"next: 跑真实 record",
		"specrune session log",
	} {
		if !strings.Contains(volatile, want) {
			t.Errorf("volatile 缺 %q\n%s", want, volatile)
		}
	}
	if strings.Contains(volatile, "摘要正文") {
		t.Errorf("### Summary 正文不该进注入（实测最长的能占一整屏）\n%s", volatile)
	}
	if strings.Contains(RenderSessionStable(ctx, &config.Config{}), "RECENT SESSIONS") {
		t.Error("时间线不该同时出现在 stable 段")
	}
}

// TestRenderSessionVolatileOmitsEmptyTimeline 无条目时整段省略，不输出空标题。
func TestRenderSessionVolatileOmitsEmptyTimeline(t *testing.T) {
	if volatile := RenderSessionVolatile(minimalSessionContext(t), &config.Config{}); strings.Contains(volatile, "RECENT SESSIONS") {
		t.Errorf("无条目时不该输出空标题\n%s", volatile)
	}
}

// TestRenderSessionTextDefaultExcludesTimeline 钉住摘要不进 default 模式。
//
// default 逐字节对齐上游 get_context.py（goldenDefaultSessionText 是它的回归闸门）。
// 时间线是本仓自有的增强，只能走 volatile——把它塞进 default 会让「与上游对齐」这句
// 悄悄失效，而这种失效没有任何报错。
func TestRenderSessionTextDefaultExcludesTimeline(t *testing.T) {
	ctx := &SessionContext{
		Developer: "tester",
		RepoRoot:  t.TempDir(),
		Timeline:  []TimelineEntry{{Num: 12, Title: "补齐写侧", Task: "t", Status: "Completed"}},
	}
	if got := RenderSessionText(ctx, &config.Config{}); strings.Contains(got, "RECENT SESSIONS") {
		t.Errorf("default 模式不该出现时间线段\n%s", got)
	}
}

// TestRenderCurrentTaskWorktreeOnlyWhenSet 钉住 req:sessions-memory#task-worktree-path-record 的展示纪律：CURRENT TASK 段
// 只在 worktree_path 有值时增行；无值时输出不得出现该行（未用 worktree 的任务
// 输出逐字不变）。
//
// 覆盖 volatile 渲染（default 与 split 复用同一个 appendCurrentTaskSection）。
func TestRenderCurrentTaskWorktreeOnlyWhenSet(t *testing.T) {
	newCtx := func() *SessionContext {
		return &SessionContext{
			Developer: "tester",
			RepoRoot:  t.TempDir(),
			CurrentTask: &CurrentTask{
				Path: "10-09-wt", Name: "wt", Status: task.StatusInProgress,
				Source: "session:ck",
			},
		}
	}

	if got := RenderSessionVolatile(newCtx(), &config.Config{}); strings.Contains(got, "Worktree:") {
		t.Errorf("无值时不出现 Worktree 行\n%s", got)
	}

	ctx := newCtx()
	ctx.CurrentTask.WorktreePath = "/tmp/wt-root"
	got := RenderSessionVolatile(ctx, &config.Config{})
	if !strings.Contains(got, "Worktree: /tmp/wt-root") {
		t.Errorf("有值时应出现 Worktree 行\n%s", got)
	}
}

// TestRenderSessionVolatileOmitsRecentCommits 钉住逐轮瘦身的 R1：最近提交在会话内
// 基本不变，逐轮重发纯浪费；default 仍保留（与上游对齐），只有 volatile 不列。
func TestRenderSessionVolatileOmitsRecentCommits(t *testing.T) {
	ctx := minimalSessionContext(t)
	ctx.Git = GitInfo{
		IsRepo: true, Branch: "master", IsClean: true,
		RecentCommits: []disk.Commit{{Hash: "abc1234", Message: "不该进逐轮注入"}},
	}
	volatile := RenderSessionVolatile(ctx, &config.Config{})
	for _, forbidden := range []string{"RECENT COMMITS", "abc1234", "不该进逐轮注入"} {
		if strings.Contains(volatile, forbidden) {
			t.Errorf("volatile 不该含 %q：\n%s", forbidden, volatile)
		}
	}
	if !strings.Contains(volatile, "Branch: master") {
		t.Errorf("volatile 丢了分支信息：\n%s", volatile)
	}
}

// TestRenderSessionVolatileGitStatusCapsChanges 钉住 R1 的另一半：脏工作区最多列
// volatileStatusLimit 条改动，条数由变更计数概括；不能因为改动多就把注入撑大。
func TestRenderSessionVolatileGitStatusCapsChanges(t *testing.T) {
	const total = 12
	status := make([]string, total)
	for i := range status {
		status[i] = fmt.Sprintf(" M file-%02d.go", i)
	}
	ctx := minimalSessionContext(t)
	ctx.Git = GitInfo{
		IsRepo: true, Branch: "master", UncommittedChanges: total, StatusShort: status,
	}
	volatile := RenderSessionVolatile(ctx, &config.Config{})

	if !strings.Contains(volatile, "12 change(s)") {
		t.Errorf("volatile 缺变更计数：\n%s", volatile)
	}
	printed := 0
	for line := range strings.SplitSeq(volatile, "\n") {
		if strings.HasPrefix(line, " M file-") {
			printed++
		}
	}
	if printed != volatileStatusLimit {
		t.Errorf("改动行 %d 条，want %d（超出部分由计数概括）：\n%s", printed, volatileStatusLimit, volatile)
	}
	if strings.Contains(volatile, "file-05.go") {
		t.Errorf("第 6 条改动不该出现：\n%s", volatile)
	}
}

// TestRenderSessionVolatileCleanStatusIsOneLine 钉住 R1 的干净态：branch 与 `clean`
// 同一行。旧输出是 `Branch:` + `Working directory: Clean` 两行，回归后体量测试也不会红
// （那两行只差十几个字节），故必须单独钉形状。
func TestRenderSessionVolatileCleanStatusIsOneLine(t *testing.T) {
	ctx := minimalSessionContext(t)
	ctx.Git = GitInfo{IsRepo: true, Branch: "master", IsClean: true}
	volatile := RenderSessionVolatile(ctx, &config.Config{})

	if !strings.Contains(volatile, "## GIT STATUS\nBranch: master · clean\n") {
		t.Errorf("干净工作区应压成一行 `Branch: <b> · clean`：\n%s", volatile)
	}
}

// TestRenderSessionVolatileMergesTaskSections 钉住 R2：ACTIVE TASKS 与 MY TASKS
// 合成一段，本人任务用 @me 标记，不再整份重复列出。
func TestRenderSessionVolatileMergesTaskSections(t *testing.T) {
	ctx := &SessionContext{
		Developer: "tester",
		RepoRoot:  t.TempDir(),
		Tasks: ContextTasks{Active: []TaskBrief{
			{Dir: "10-01-parent", Name: "parent", Status: task.StatusPlanning, Assignee: "tester", Children: []string{"10-01-child"}},
			{Dir: "10-01-child", Name: "child", Status: task.StatusInProgress, Assignee: "other", Parent: "10-01-parent"},
			{Dir: "10-02-mine", Name: "mine", Status: task.StatusInProgress, Assignee: "tester"},
		}},
	}
	volatile := RenderSessionVolatile(ctx, &config.Config{})

	if n := strings.Count(volatile, "## TASKS"); n != 1 {
		t.Errorf("合并后应恰好一段 `## TASKS`，实际 %d 段：\n%s", n, volatile)
	}
	for _, gone := range []string{"## ACTIVE TASKS", "## MY TASKS"} {
		if strings.Contains(volatile, gone) {
			t.Errorf("合并后不该再有 %q：\n%s", gone, volatile)
		}
	}
	for _, want := range []string{
		"- 10-01-parent/ (planning) [0/1 done] @me",
		"  - 10-01-child/ (in_progress) @other",
		"- 10-02-mine/ (in_progress) @me",
	} {
		if !strings.Contains(volatile, want) {
			t.Errorf("TASKS 段缺 %q：\n%s", want, volatile)
		}
	}
}

// TestRenderSessionVolatileEmptyTasksIsOneLine 钉住 R2 的空状态：一行说完，
// 不再输出两段标题 + Total 行。
func TestRenderSessionVolatileEmptyTasksIsOneLine(t *testing.T) {
	volatile := RenderSessionVolatile(minimalSessionContext(t), &config.Config{})
	if !strings.Contains(volatile, "## TASKS\n(no active tasks)\n") {
		t.Errorf("空任务段应是一行 `(no active tasks)`：\n%s", volatile)
	}
	for _, gone := range []string{"MY TASKS", "Total:"} {
		if strings.Contains(volatile, gone) {
			t.Errorf("空状态不该再有 %q：\n%s", gone, volatile)
		}
	}
}

// TestRenderSessionVolatileCapsTaskList 钉住 R3 的任务条数上限与 `...N more`。
func TestRenderSessionVolatileCapsTaskList(t *testing.T) {
	var tasks []TaskBrief
	for i := range volatileTaskLimit + 3 {
		tasks = append(tasks, TaskBrief{
			Dir: fmt.Sprintf("10-01-task-%02d", i), Name: "t", Status: task.StatusInProgress, Assignee: "tester",
		})
	}
	ctx := minimalSessionContext(t)
	ctx.Tasks.Active = tasks
	volatile := RenderSessionVolatile(ctx, &config.Config{})

	printed := 0
	for line := range strings.SplitSeq(volatile, "\n") {
		if strings.HasPrefix(line, "- 10-01-task-") {
			printed++
		}
	}
	if printed != volatileTaskLimit {
		t.Errorf("任务行 %d 条，want %d：\n%s", printed, volatileTaskLimit, volatile)
	}
	if !strings.Contains(volatile, "...3 more") {
		t.Errorf("超出上限应概括成 `...3 more`：\n%s", volatile)
	}
}

// TestRenderSessionVolatileTruncatesDescription 钉住 R3 的描述截断：至多 200 个
// 字符（rune），UTF-8 合法，且不丢 prd.md 提示。
func TestRenderSessionVolatileTruncatesDescription(t *testing.T) {
	desc := strings.Repeat("瘦", 260)
	ctx := minimalSessionContext(t)
	ctx.CurrentTask = &CurrentTask{
		Path: "10-28-slim", Name: "slim", Status: task.StatusInProgress,
		Source: "session:ck", Description: desc, HasPRD: true,
	}
	volatile := RenderSessionVolatile(ctx, &config.Config{})

	line := ""
	for l := range strings.SplitSeq(volatile, "\n") {
		if after, ok := strings.CutPrefix(l, "Description: "); ok {
			line = after
		}
	}
	if line == "" {
		t.Fatalf("缺 Description 行：\n%s", volatile)
	}
	if !utf8.ValidString(line) {
		t.Errorf("截断产生了非法 UTF-8：%q", line)
	}
	if n := utf8.RuneCountInString(line); n > currentTaskDescriptionRunes {
		t.Errorf("Description %d 字符，超过上限 %d：%q", n, currentTaskDescriptionRunes, line)
	}
	if !strings.HasSuffix(line, "…") {
		t.Errorf("超长描述应以省略号收尾：%q", line)
	}
	if !strings.Contains(volatile, "[!] This task has prd.md") {
		t.Errorf("截断不该丢掉 prd.md 提示：\n%s", volatile)
	}
}

// TestRenderSessionTextKeepsFullDescription 钉住截断的作用域：只对 volatile 生效。
// default 是与上游逐字对齐的会话启动快照（req:injection-chain#injection-pipeline-hard-constraints），
// 在共享的 appendCurrentTaskSection 里无条件截断会把它一起改掉——而 golden 夹具里没有
// 当前任务，这条泄漏不会被 TestRenderSessionTextDefaultByteStable 抓到。
func TestRenderSessionTextKeepsFullDescription(t *testing.T) {
	desc := strings.Repeat("瘦", 260)
	ctx := minimalSessionContext(t)
	ctx.CurrentTask = &CurrentTask{
		Path: "10-28-slim", Name: "slim", Status: task.StatusInProgress,
		Source: "session:ck", Description: desc, HasPRD: true,
	}

	if got := RenderSessionText(ctx, &config.Config{}); !strings.Contains(got, desc) {
		t.Errorf("default 模式不该截断 Description（截断只属于 volatile）：\n%s", got)
	}
	if got := RenderSessionVolatile(ctx, &config.Config{}); strings.Contains(got, desc) {
		t.Errorf("volatile 未截断 Description：\n%s", got)
	}
}

// TestRenderSessionVolatileKeepsOneRecentSession 钉住 R5：volatile 段只留最近 1 条
// 会话摘要（更早的是历史，不是待办）。
func TestRenderSessionVolatileKeepsOneRecentSession(t *testing.T) {
	ctx := &SessionContext{
		Developer: "tester",
		RepoRoot:  t.TempDir(),
		Timeline: []TimelineEntry{
			{Num: 12, Title: "最新一条", Status: "Completed"},
			{Num: 11, Title: "更早一条", Status: "Completed"},
		},
	}
	volatile := RenderSessionVolatile(ctx, &config.Config{})
	if !strings.Contains(volatile, "最新一条") {
		t.Errorf("volatile 缺最近一条会话：\n%s", volatile)
	}
	if strings.Contains(volatile, "更早一条") {
		t.Errorf("volatile 只该留 1 条，实际列出了更早的条目：\n%s", volatile)
	}
}
