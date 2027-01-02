package session

// req:injection-runtime#workflow-state-consistency 的 Go 侧语义回归：delegated 状态的推导、缺块内建兜底、以及
// 「role 缺省 = 逐字节现行为」的兼容锁定。
//
// 为什么钉在纯函数与 BuildBreadcrumb 两层：四象限语义（design D2）全部落在
// DeriveWorkflowStatusForRole，磁盘无关；兜底分支落在 BuildBreadcrumb，需要
// 一份 workflow.md 夹具。cli 层（localWorkflowState 的 role 接线与 workflow.md
// 整缺退化档）另有同主题测试。

import (
	"os"
	"path/filepath"
	"specrune/internal/workflow"
	"strings"
	"testing"
)

// TestDeriveWorkflowStatusForRole 钉 role × 指针的语义表（req:injection-runtime#workflow-state-decision / design D2）。
//
// 失效模式：subagent × 无指针若落回 no_task，建任务引导就重新到达在岗子代理
// （req:injection-runtime#workflow-state-consistency 病灶原样复发）；subagent × 有指针若被折成 delegated，则「子代理自己
// start 了任务」这个事实被谎报。stale / task_error 两档特意保留：它们各自的
// 动作指引（修指针 / 修 task.json）对子代理同样成立，role 不许吞掉它们。
func TestDeriveWorkflowStatusForRole(t *testing.T) {
	cases := []struct {
		name   string
		active ActiveTask
		role   string
		want   string
	}{
		{"subagent×无指针→delegated", ActiveTask{}, workflow.RoleSubagent, workflow.StatusDelegated},
		{"subagent×有指针→现行为", ActiveTask{TaskRef: "10-02-x", StatusHint: "in_progress"}, workflow.RoleSubagent, "in_progress"},
		{"缺省×无指针→no_task", ActiveTask{}, "", workflow.StatusNoTask},
		{"缺省×有指针→现行为", ActiveTask{TaskRef: "10-02-x", StatusHint: "planning"}, "", "planning"},
		{"subagent×stale→现行为", ActiveTask{TaskRef: "10-02-x", Stale: true, Source: SourceSession}, workflow.RoleSubagent, workflow.StaleStatusPrefix + SourceSession},
		{"subagent×task_error→现行为", ActiveTask{TaskRef: "10-02-x"}, workflow.RoleSubagent, workflow.StatusTaskError},
		{"别的role不产生delegated", ActiveTask{}, "main", workflow.StatusNoTask},
	}
	for _, c := range cases {
		if got := DeriveWorkflowStatusForRole(c.active, c.role); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func writeBreadcrumbWorkflowMD(t *testing.T, blocks string) *workflow.Workflow {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	md := "# Workflow\n\n" + blocks + "\n"
	path := filepath.Join(root, ".specrune", "workflow.md")
	if err := os.WriteFile(path, []byte(md), 0o600); err != nil {
		t.Fatalf("写 workflow.md 失败: %v", err)
	}
	w, err := workflow.LoadWorkflow(root)
	if err != nil {
		t.Fatalf("LoadWorkflow 失败: %v", err)
	}
	return w
}

// TestBuildBreadcrumbDelegatedMissingBlock 钉兜底分支：用户 workflow.md 缺
// delegated 块时（改过文件的存量用户永远没有它，research/04 §4 第三条命运），
// 正文必须落 delegated 专用兜底，而不是 genericBreadcrumbBody——「Refer to
// workflow.md」对被禁止建任务的子代理零信息（req:injection-runtime#workflow-state-decision 硬约束）。
func TestBuildBreadcrumbDelegatedMissingBlock(t *testing.T) {
	w := writeBreadcrumbWorkflowMD(t, `[workflow-state:no_task]
No active task. If this request is task-shaped, start Phase 1 by creating one:
  specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"
Otherwise just answer it. Do not invent a task to look busy.
[/workflow-state:no_task]`)

	block, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{Status: workflow.StatusDelegated}, nil)
	if !ok {
		t.Fatal("delegated 面包屑构造失败，缺块应走内建兜底而不是失败")
	}
	if !strings.Contains(block, "Status: "+workflow.StatusDelegated) {
		t.Errorf("头部应是 Status: delegated（无 TaskID，走 Status 分支）:\n%s", block)
	}
	if !strings.Contains(block, workflow.DelegatedBreadcrumbBody) {
		t.Errorf("缺块正文应落 delegated 内建兜底:\n%s", block)
	}
	if strings.Contains(block, workflow.GenericBreadcrumbBody) {
		t.Errorf("delegated 缺块不得落 generic 兜底（对子代理零信息）:\n%s", block)
	}
	if strings.Contains(block, "task create") {
		t.Errorf("delegated 面包屑不得带建任务引导（R2）:\n%s", block)
	}
}

// TestBuildBreadcrumbDelegatedBlockFromTemplate 钉「模板块优先」：workflow.md
// 里有 delegated 块时用块正文，内建兜底只在缺块时补位。
func TestBuildBreadcrumbDelegatedBlockFromTemplate(t *testing.T) {
	w := writeBreadcrumbWorkflowMD(t, `[workflow-state:delegated]
TEMPLATE-BODY-MARKER subagent rules from workflow.md
[/workflow-state:delegated]`)

	block, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{Status: workflow.StatusDelegated}, nil)
	if !ok {
		t.Fatal("delegated 面包屑构造失败")
	}
	if !strings.Contains(block, "TEMPLATE-BODY-MARKER") {
		t.Errorf("有块时应使用模板正文:\n%s", block)
	}
	if strings.Contains(block, workflow.DelegatedBreadcrumbBody) {
		t.Errorf("有块时不应混入内建兜底:\n%s", block)
	}
}

// TestBreadcrumbDefaultRoleByteCompatible 钉 R5 的「缺省 = 逐字节现行为」：
// 不传 role 时 no_task 面包屑与 req:injection-runtime#opencode-rpc-injection/req:task-lifecycle#task-create-slug-required 语义完全一致——模板 no_task 块原文
// （含 --slug 示例）原样到达，generic 兜底只在连 no_task 块都缺时出现。
func TestBreadcrumbDefaultRoleByteCompatible(t *testing.T) {
	noTaskBlock := `[workflow-state:no_task]
No active task. If this request is task-shaped, start Phase 1 by creating one:
  specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"
Otherwise just answer it. Do not invent a task to look busy.
[/workflow-state:no_task]`
	w := writeBreadcrumbWorkflowMD(t, noTaskBlock)

	block, ok := workflow.BuildBreadcrumb(w, workflow.BreadcrumbInput{Status: workflow.StatusNoTask}, nil)
	if !ok {
		t.Fatal("no_task 面包屑构造失败")
	}
	body := w.StateBlockText(workflow.StatusNoTask)
	want := "<workflow-state>\nStatus: " + workflow.StatusNoTask + "\n" + strings.TrimRight(body, "\n") + "\n</workflow-state>"
	if block != want {
		t.Errorf("缺省 no_task 面包屑必须与既有产出逐字节一致:\n got: %q\nwant: %q", block, want)
	}
	if !strings.Contains(block, "--slug") {
		t.Errorf("no_task 引导必须带 --slug 示例（req:task-lifecycle#task-create-slug-required）:\n%s", block)
	}

	w2 := writeBreadcrumbWorkflowMD(t, "# no blocks here\n")
	block2, ok := workflow.BuildBreadcrumb(w2, workflow.BreadcrumbInput{Status: workflow.StatusNoTask}, nil)
	if !ok {
		t.Fatal("no_task 面包屑构造失败")
	}
	if !strings.Contains(block2, workflow.GenericBreadcrumbBody) {
		t.Errorf("无块 no_task 应落 generic 兜底（现行为）:\n%s", block2)
	}
}

// TestDelegatedFallbackBreadcrumbFormat 钉整块兜底的形状：与 BuildBreadcrumb
// 的输出格式逐字对齐（delegated 无 TaskID，头部走 Status 分支），且不含任何
// 建任务引导。localWorkflowState 的 workflow.md 整缺档直接使用它。
func TestDelegatedFallbackBreadcrumbFormat(t *testing.T) {
	got := workflow.DelegatedFallbackBreadcrumb()
	want := "<workflow-state>\nStatus: " + workflow.StatusDelegated + "\n" + workflow.DelegatedBreadcrumbBody + "\n</workflow-state>"
	if got != want {
		t.Errorf("整块兜底格式漂了:\n got: %q\nwant: %q", got, want)
	}
	if strings.Contains(got, "task create") {
		t.Errorf("兜底不得带建任务引导（R2）:\n%s", got)
	}
}
