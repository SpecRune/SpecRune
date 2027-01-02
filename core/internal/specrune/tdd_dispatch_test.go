package specrune

// tdd 模板的派发路由矩阵（req:consistency#breadcrumb-routing R1b）。
//
// tdd 只补 check 侧的变体：2.1-2.3 本来就由主会话执行，没有
// in_progress-implement-inline 可改变的行为；Phase 1 没有 research 派发，
// 也就没有 planning-inline。矩阵逐格列举，缺块时的回退也在格内。

import (
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/task"
	"specrune/internal/workflow"
)

func TestTDDDispatchRoutingMatrix(t *testing.T) {
	_, w := writeSlotWorkflowMD(t, workflow.TDDWorkflowMD())
	const taskID = "11-08-tdd-dispatch-demo"

	cases := []struct {
		name    string
		status  string
		cfg     *config.Config
		wantKey string
		want    string
		absent  string
	}{
		{
			name:    "default dispatches specrune-check",
			status:  task.StatusInProgress,
			wantKey: task.StatusInProgress,
			want:    "Step 2.4 dispatch specrune-check",
			absent:  "no specrune-check sub-agent",
		},
		{
			name:    "check inline with implement subagent",
			status:  task.StatusInProgress,
			cfg:     dispatchConfig(map[string]any{"check": "inline", "implement": "subagent"}),
			wantKey: workflow.StatusInProgressCheckInline,
			want:    "no specrune-check sub-agent",
			absent:  "Step 2.4 dispatch specrune-check",
		},
		{
			name:    "all inline",
			status:  task.StatusInProgress,
			cfg:     dispatchConfig(map[string]any{"mode": "inline"}),
			wantKey: workflow.StatusInProgressInline,
			want:    "TDD, inline mode",
			absent:  "Step 2.4 dispatch specrune-check",
		},
		{
			name:    "implement inline with check subagent falls back",
			status:  task.StatusInProgress,
			cfg:     dispatchConfig(map[string]any{"implement": "inline", "check": "subagent"}),
			wantKey: workflow.StatusInProgressImplementInline,
			want:    "Step 2.4 dispatch specrune-check",
			absent:  "no specrune-check sub-agent",
		},
		{
			name:    "research inline falls back to planning",
			status:  task.StatusPlanning,
			cfg:     dispatchConfig(map[string]any{"research": "inline"}),
			wantKey: workflow.StatusPlanningInline,
			want:    "Phase 1 — Plan. Active task:",
			absent:  "(inline mode)",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := workflow.ResolveBreadcrumbKey(c.status, c.cfg); got != c.wantKey {
				t.Errorf("ResolveBreadcrumbKey(%q) = %q, want %q", c.status, got, c.wantKey)
			}
			crumb, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{TaskID: taskID, Status: c.status}, c.cfg)
			if !ok {
				t.Fatal("BuildBreadcrumb 未产出")
			}
			if !hasNorm(crumb, c.want) {
				t.Errorf("面包屑缺少预期块特征 %q：\n%s", c.want, crumb)
			}
			if hasNorm(crumb, c.absent) {
				t.Errorf("面包屑命中了错误块（不应含 %q）：\n%s", c.absent, crumb)
			}
			if !strings.Contains(crumb, taskID) {
				t.Errorf("面包屑未填任务槽位：\n%s", crumb)
			}
		})
	}
}

func TestTDDTemplateHasOnlyCheckSideInlineBlocks(t *testing.T) {
	blocks := blocksFrom(t, workflow.TDDWorkflowMD())

	for _, want := range []string{workflow.StatusInProgressInline, workflow.StatusInProgressCheckInline} {
		if _, ok := blocks[want]; !ok {
			t.Errorf("tdd 模板缺 %s 块", want)
		}
	}
	for _, banned := range []string{workflow.StatusPlanningInline, workflow.StatusInProgressImplementInline} {
		if _, ok := blocks[banned]; ok {
			t.Errorf("tdd 模板不应含 %s 块：tdd 的 implement 与 Phase 1 都没有可切换的派发行为", banned)
		}
	}
}

// TestTDDInlineBlocksKeepCheckInTheMainSession 钉住两个新块的正文契约：
// 2.1-2.3 由本会话执行，2.4 由本会话跑完整 check，不派 specrune-check 子代理；
// 全 inline 时 2.5 的 fix 也由本会话执行。
func TestTDDInlineBlocksKeepCheckInTheMainSession(t *testing.T) {
	blocks := blocksFrom(t, workflow.TDDWorkflowMD())
	for _, name := range []string{workflow.StatusInProgressInline, workflow.StatusInProgressCheckInline} {
		body, ok := blocks[name]
		if !ok {
			t.Errorf("缺 %s 块", name)
			continue
		}
		if n := len(strings.Split(body, "\n")); n > 6 {
			t.Errorf("%s 块 %d 行，超过 6 行上限（逐轮注入，每轮都付成本）：\n%s", name, n, body)
		}
		for _, must := range []string{
			"specrune-before-dev", "2.1-2.3", "2.4", "no specrune-check sub-agent",
			"review.md", "fresh", "green", "no new blocker/major", "closed",
			"specrune task finish", "specrune context --mode phase --step N.N",
		} {
			if !containsFold(body, must) {
				t.Errorf("%s 块缺 %q：\n%s", name, must, body)
			}
		}
	}
}

// TestTDDPhase2BreadcrumbsCarryReviewLoop 把 native 的 review 闭环断言施加到 tdd：
// 只测一份正是 D1 漏掉的成因（req:workflow-surface-consistency#guard）。
func TestTDDPhase2BreadcrumbsCarryReviewLoop(t *testing.T) {
	blocks := blocksFrom(t, workflow.TDDWorkflowMD())
	for _, name := range []string{task.StatusInProgress, workflow.StatusInProgressInline, workflow.StatusInProgressCheckInline} {
		body, ok := blocks[name]
		if !ok {
			t.Errorf("缺 %s 块", name)
			continue
		}
		for _, must := range []string{
			"review.md", "fresh", "green", "no new blocker/major",
			"closed", "specrune task finish",
		} {
			if !containsFold(body, must) {
				t.Errorf("%s 块缺 %q（review 闭环在逐轮通道里丢了）：\n%s", name, must, body)
			}
		}
	}
}
