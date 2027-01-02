package session

// 每轮注入的体量预算（10-28 瘦身任务的验收线）。
//
// 逐轮注入 = volatile + 面包屑，每轮都付。此前只有 injection_invariants_test.go
// 的 15KB 静默截断闸门——那是「防事故」的上限，不是「该多小」的目标；实测 363 tok
// 的常态没有任何断言拦着它慢慢长回去。本文件把目标值钉成断言。
//
// 换算：3.6 字符/token（英文注入文本的经验比）。字节数用 len()——本段的
// no_task 内容全是 ASCII，字节即字符。

import (
	"testing"

	"specrune/internal/config"
	"specrune/internal/task"
	"specrune/internal/workflow"
)

const (
	// charsPerToken 是体量换算的固定比例。用常量而不是每次心算，改判据时只改一处。
	charsPerToken = 3.6
	// noTaskInjectionTokens 是无任务状态下 volatile + 面包屑的每轮预算。
	noTaskInjectionTokens = 200
	// activeTaskInjectionTokens 是有当前任务时的每轮预算。
	activeTaskInjectionTokens = 350
)

func budgetBytes(tokens int) int {
	return int(float64(tokens) * charsPerToken)
}

// renderedBreadcrumb 用内置 native 模板产出一条面包屑，避免依赖仓库里的
// .specrune/workflow.md（预算断言测的是模板产物，不是某个 checkout 的本地编辑）。
func renderedBreadcrumb(t *testing.T, status, taskID string) string {
	t.Helper()
	w := &workflow.Workflow{Text: workflow.DefaultWorkflowMD()}
	crumb, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{TaskID: taskID, Status: status}, &config.Config{})
	if !ok {
		t.Fatalf("BuildBreadcrumb(%s) 未产出", status)
	}
	return crumb
}

// TestNoTaskInjectionStaysUnderBudget 钉住 no_task 的每轮体量 ≤200 tok。
func TestNoTaskInjectionStaysUnderBudget(t *testing.T) {
	ctx := minimalSessionContext(t)
	ctx.Git = GitInfo{IsRepo: true, Branch: "master", IsClean: true}

	volatile := RenderSessionVolatile(ctx, &config.Config{})
	crumb := renderedBreadcrumb(t, workflow.StatusNoTask, "")
	total := len(volatile) + len(crumb)
	limit := budgetBytes(noTaskInjectionTokens)
	t.Logf("no_task 注入：volatile=%d + 面包屑=%d = %d 字节（上限 %d），约 %.0f tok",
		len(volatile), len(crumb), total, limit, float64(total)/charsPerToken)
	if total > limit {
		t.Errorf("no_task 每轮注入 %d 字节（volatile=%d + 面包屑=%d），超过 %d 字节（%d tok × %.1f）\n%s\n%s",
			total, len(volatile), len(crumb), limit, noTaskInjectionTokens, charsPerToken, volatile, crumb)
	}
}

// TestActiveTaskInjectionStaysUnderBudget 钉住有当前任务时的每轮体量 ≤350 tok。
//
// fixture 刻意带上真实的 CURRENT TASK 字段、一条本人任务与脏工作区的 3 条改动：
// 空 fixture 会让这条断言变成永远绿的摆设。
func TestActiveTaskInjectionStaysUnderBudget(t *testing.T) {
	ctx := minimalSessionContext(t)
	ctx.Git = GitInfo{
		IsRepo: true, Branch: "master", UncommittedChanges: 3,
		StatusShort: []string{" M a.go", " M b.go", "?? c.go"},
	}
	ctx.CurrentTask = &CurrentTask{
		Path: "10-28-per-turn-injection-slim", Name: "per-turn-injection-slim",
		Status: task.StatusInProgress, Source: "session:ck", CreatedAt: "2026-10-28",
		Description: "P0: 每轮注入瘦身（volatile + 面包屑 + stable）", HasPRD: true,
	}
	ctx.Tasks.Active = []TaskBrief{{
		Dir: "10-28-per-turn-injection-slim", Name: "per-turn-injection-slim",
		Status: task.StatusInProgress, Assignee: ctx.Developer,
	}}

	volatile := RenderSessionVolatile(ctx, &config.Config{})
	crumb := renderedBreadcrumb(t, task.StatusInProgress, "per-turn-injection-slim")
	total := len(volatile) + len(crumb)
	limit := budgetBytes(activeTaskInjectionTokens)
	t.Logf("有任务注入：volatile=%d + 面包屑=%d = %d 字节（上限 %d），约 %.0f tok",
		len(volatile), len(crumb), total, limit, float64(total)/charsPerToken)
	if total > limit {
		t.Errorf("有任务时每轮注入 %d 字节（volatile=%d + 面包屑=%d），超过 %d 字节（%d tok × %.1f）\n%s\n%s",
			total, len(volatile), len(crumb), limit, activeTaskInjectionTokens, charsPerToken, volatile, crumb)
	}
}
