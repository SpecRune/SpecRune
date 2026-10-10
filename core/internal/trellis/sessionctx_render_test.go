package trellis

import (
	"strings"
	"testing"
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
	got := RenderSessionText(minimalSessionContext(t), &Config{})
	if got != goldenDefaultSessionText {
		t.Errorf("default 输出发生字节偏移\n--- got ---\n%s\n--- want ---\n%s", got, goldenDefaultSessionText)
	}
}

// TestRenderSessionStableExcludesVolatile 钉住 stable/volatile 的边界：stable 只含
// 会话内不变的身份与路径，易变项（git / 任务）只属于 volatile。
func TestRenderSessionStableExcludesVolatile(t *testing.T) {
	stable := RenderSessionStable(minimalSessionContext(t), &Config{})
	for _, want := range []string{"## DEVELOPER", "Name: tester", "## PATHS", "Archive: "} {
		if !strings.Contains(stable, want) {
			t.Errorf("stable 缺稳定段 %q\n%s", want, stable)
		}
	}
	for _, forbidden := range []string{"GIT STATUS", "RECENT COMMITS", "CURRENT TASK", "ACTIVE TASKS", "MY TASKS"} {
		if strings.Contains(stable, forbidden) {
			t.Errorf("stable 不应包含易变段 %q\n%s", forbidden, stable)
		}
	}
}

func TestRenderSessionVolatileExcludesStable(t *testing.T) {
	volatile := RenderSessionVolatile(minimalSessionContext(t), &Config{})
	for _, want := range []string{"GIT STATUS", "CURRENT TASK", "ACTIVE TASKS", "MY TASKS"} {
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
		{"default", RenderSessionText(ctx, &Config{})},
		{"stable", RenderSessionStable(ctx, &Config{})},
		{"volatile", RenderSessionVolatile(ctx, &Config{})},
	} {
		if strings.Contains(tc.text, "JOURNAL FILE") {
			t.Errorf("%s 模式不应再含 JOURNAL FILE 段\n%s", tc.mode, tc.text)
		}
	}
}

// TestRenderSessionStableIncludesRecentSessions 锁住时间线摘要进 stable 段。
//
// 这里要说的是「已发生过什么」，数据源是逐会话记录（req:sessions-memory#read-side-single-generation 读侧单代）。
func TestRenderSessionStableIncludesRecentSessions(t *testing.T) {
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
	stable := RenderSessionStable(ctx, &Config{})

	for _, want := range []string{
		"## RECENT SESSIONS",
		"#12 2026-10-02 · 补齐写侧",
		"task=写侧补 next-step",
		"Completed",
		"9f376cd",
		"next: 跑真实 record",
		"specrune session log",
	} {
		if !strings.Contains(stable, want) {
			t.Errorf("stable 缺 %q\n%s", want, stable)
		}
	}
	if strings.Contains(stable, "摘要正文") {
		t.Errorf("### Summary 正文不该进注入（实测最长的能占一整屏）\n%s", stable)
	}
}

// TestRenderSessionStableOmitsEmptyTimeline 无条目时整段省略，不输出空标题。
func TestRenderSessionStableOmitsEmptyTimeline(t *testing.T) {
	if stable := RenderSessionStable(minimalSessionContext(t), &Config{}); strings.Contains(stable, "RECENT SESSIONS") {
		t.Errorf("无条目时不该输出空标题\n%s", stable)
	}
}

// TestRenderSessionTextDefaultExcludesTimeline 钉住摘要不进 default 模式。
//
// default 逐字节对齐上游 get_context.py（goldenDefaultSessionText 是它的回归闸门）。
// 时间线是本仓自有的增强，只能走 stable——把它塞进 default 会让「与上游对齐」这句
// 悄悄失效，而这种失效没有任何报错。
func TestRenderSessionTextDefaultExcludesTimeline(t *testing.T) {
	ctx := &SessionContext{
		Developer: "tester",
		RepoRoot:  t.TempDir(),
		Timeline:  []TimelineEntry{{Num: 12, Title: "补齐写侧", Task: "t", Status: "Completed"}},
	}
	if got := RenderSessionText(ctx, &Config{}); strings.Contains(got, "RECENT SESSIONS") {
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
				Path: "10-09-wt", Name: "wt", Status: StatusInProgress,
				Source: "session:ck",
			},
		}
	}

	if got := RenderSessionVolatile(newCtx(), &Config{}); strings.Contains(got, "Worktree:") {
		t.Errorf("无值时不出现 Worktree 行\n%s", got)
	}

	ctx := newCtx()
	ctx.CurrentTask.WorktreePath = "/tmp/wt-root"
	got := RenderSessionVolatile(ctx, &Config{})
	if !strings.Contains(got, "Worktree: /tmp/wt-root") {
		t.Errorf("有值时应出现 Worktree 行\n%s", got)
	}
}
