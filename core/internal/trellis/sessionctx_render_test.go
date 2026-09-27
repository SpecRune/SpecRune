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

## JOURNAL FILE
No journal file found

## PACKAGES
(single-repo mode)

## PATHS
Workspace: .trellis/workspace/tester/
Tasks: .trellis/tasks/
Spec: .trellis/spec/
Archive: .trellis/tasks/archive/<YYYY-MM>/

========================================`

func minimalSessionContext(t *testing.T) *SessionContext {
	t.Helper()
	return &SessionContext{Developer: "tester", RepoRoot: t.TempDir()}
}

// TestRenderSessionTextDefaultByteStable 钉住 default 模式逐字节不变（§4.3 前缀缓存
// 的前提是「注入内容稳定」；default 是 CLI/OpenCode 的既有输出，拆分重构不得改动它）。
func TestRenderSessionTextDefaultByteStable(t *testing.T) {
	got := RenderSessionText(minimalSessionContext(t), &Config{})
	if got != goldenDefaultSessionText {
		t.Errorf("default 输出发生字节偏移\n--- got ---\n%s\n--- want ---\n%s", got, goldenDefaultSessionText)
	}
}

// TestRenderSessionStableExcludesVolatile 钉住 stable/volatile 的边界：stable 只含
// 会话内不变的身份与路径，易变项（git / 任务 / journal）只属于 volatile。
func TestRenderSessionStableExcludesVolatile(t *testing.T) {
	stable := RenderSessionStable(minimalSessionContext(t), &Config{})
	for _, want := range []string{"## DEVELOPER", "Name: tester", "## PATHS", "Archive: "} {
		if !strings.Contains(stable, want) {
			t.Errorf("stable 缺稳定段 %q\n%s", want, stable)
		}
	}
	for _, forbidden := range []string{"GIT STATUS", "RECENT COMMITS", "CURRENT TASK", "ACTIVE TASKS", "MY TASKS", "JOURNAL FILE"} {
		if strings.Contains(stable, forbidden) {
			t.Errorf("stable 不应包含易变段 %q\n%s", forbidden, stable)
		}
	}
}

func TestRenderSessionVolatileExcludesStable(t *testing.T) {
	volatile := RenderSessionVolatile(minimalSessionContext(t), &Config{})
	for _, want := range []string{"GIT STATUS", "CURRENT TASK", "ACTIVE TASKS", "MY TASKS", "JOURNAL FILE"} {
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
