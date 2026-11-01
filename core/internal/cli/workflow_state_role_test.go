package cli

// localWorkflowState 的 role 接线回归（req:injection-runtime#workflow-state-decision）。
//
// 为什么 cli 层还要测（specrune 层已钉四象限纯函数）：role 参数从 hook-serve
// 的 RPC params 流到 localWorkflowState 再进 DeriveWorkflowStatusForRole，中间
// 任何一处漏接，语义表就是纸面正确的——插件传了 role、Go 静默丢弃、子代理
// 照旧收到建任务引导。这里从进程内实现的真实入口驱动，磁盘夹具只有 .specrune
// 与 workflow.md，不牵扯任务 fixture（有指针象限由 specrune 层纯函数覆盖）。
//
// 夹具里 session 指针文件写在 .specrune/.runtime/sessions/<key>.json，
// 与 specrune.SessionPath 同位；current_task 指向不存在的目录 → stale
// （不需要真实任务目录就能钉「有指针形态不被 role 吞掉」）。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
)

func newWorkflowStateProject(t *testing.T, withWorkflowMD bool) string {
	t.Helper()
	root := t.TempDir()
	workflowDir := filepath.Join(root, ".specrune")
	if err := os.MkdirAll(workflowDir, 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	if withWorkflowMD {
		md := "# Workflow\n\n[workflow-state:no_task]\nNo active task. If this request is task-shaped, start Phase 1 by creating one:\n  specrune task create \"<title>\" --slug <ascii-slug> --description \"<what it delivers>\"\nOtherwise just answer it. Do not invent a task to look busy.\n[/workflow-state:no_task]\n"
		if err := os.WriteFile(filepath.Join(workflowDir, "workflow.md"), []byte(md), 0o600); err != nil {
			t.Fatalf("写 workflow.md 失败: %v", err)
		}
	}
	return root
}

func runLocalWorkflowState(t *testing.T, root, contextKey, role string) ipc.WorkflowStateResult {
	t.Helper()
	var res ipc.WorkflowStateResult
	if err := localWorkflowState(root, contextKey, "", "", role, &res); err != nil {
		t.Fatalf("localWorkflowState 失败: %v", err)
	}
	return res
}

// TestLocalWorkflowStateSubagentRole 钉在岗子代理路径：无指针 + role=subagent
// ⇒ delegated（替代 no_task，建任务引导到不了子代理）。
func TestLocalWorkflowStateSubagentRole(t *testing.T) {
	root := newWorkflowStateProject(t, true)

	// 缺省（role 空）：主会话语义逐字节不变——no_task + 模板正文（R5）。
	res := runLocalWorkflowState(t, root, "opencode_ses_main", "")
	if res.Status != specrune.StatusNoTask {
		t.Errorf("缺省 status = %q, want no_task", res.Status)
	}
	if !strings.Contains(res.Block, "--slug") || !strings.Contains(res.Block, "task create") {
		t.Errorf("缺省 no_task 引导必须原样保留（含 --slug 示例）:\n%s", res.Block)
	}

	// subagent：delegated 替代 no_task。
	res = runLocalWorkflowState(t, root, "opencode_ses_child", specrune.RoleSubagent)
	if res.Status != specrune.StatusDelegated {
		t.Errorf("subagent status = %q, want delegated", res.Status)
	}
	if !strings.Contains(res.Block, delegatedBreadcrumbBody(t)) {
		t.Errorf("delegated 缺块正文应落内建兜底:\n%s", res.Block)
	}
	if strings.Contains(res.Block, "task create") {
		t.Errorf("delegated 面包屑不得带建任务引导（R2）:\n%s", res.Block)
	}
}

// delegatedBreadcrumbBody(t) 从 specrune 包拿兜底正文常量：包外不可见，用整块
// 兜底构造器的正文段反取，避免在测试里抄一份会漂的文案。
func delegatedBreadcrumbBody(t *testing.T) string {
	t.Helper()
	block := specrune.DelegatedFallbackBreadcrumb()
	// 形状：<workflow-state>\nStatus: delegated\n<body>\n</workflow-state>
	lines := strings.Split(block, "\n")
	if len(lines) < 4 {
		t.Fatalf("DelegatedFallbackBreadcrumb 形状意外: %q", block)
	}
	return lines[2]
}

// TestLocalWorkflowStateSubagentWithStalePointer 钉「有指针形态不被 role 吞掉」：
// 指针存在但目录已不在 → stale_session（现行为），不得折成 delegated——
// 「去修指针」的动作指引对子代理同样成立。
func TestLocalWorkflowStateSubagentWithStalePointer(t *testing.T) {
	root := newWorkflowStateProject(t, true)
	sessDir := filepath.Join(root, ".specrune", ".runtime", "sessions")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatalf("建 sessions 失败: %v", err)
	}
	// current_task 指向不存在的任务目录 → stale。
	if err := os.WriteFile(filepath.Join(sessDir, "opencode_ses_stale.json"),
		[]byte(`{"current_task":"10-02-gone"}`), 0o600); err != nil {
		t.Fatalf("写会话指针失败: %v", err)
	}

	res := runLocalWorkflowState(t, root, "opencode_ses_stale", specrune.RoleSubagent)
	if res.Status != specrune.StaleStatusPrefix+"session" {
		t.Errorf("stale 指针 + subagent status = %q, want stale_session（现行为）", res.Status)
	}
}

// TestLocalWorkflowStateDelegatedMissingWorkflowMD 钉整缺退化档（research/04 §1
// 的第二档）：workflow.md 文件整体缺失时，delegated 落整块内建兜底而不是纯状态
// 标记——`[workflow-state:delegated]` 对子代理零信息；缺省路径的纯状态标记
// 退化保持原样（现行为）。
func TestLocalWorkflowStateDelegatedMissingWorkflowMD(t *testing.T) {
	root := newWorkflowStateProject(t, false)

	res := runLocalWorkflowState(t, root, "opencode_ses_child", specrune.RoleSubagent)
	if res.Status != specrune.StatusDelegated {
		t.Errorf("subagent status = %q, want delegated", res.Status)
	}
	if res.Block != specrune.DelegatedFallbackBreadcrumb() {
		t.Errorf("workflow.md 整缺时 delegated 应落整块内建兜底:\n got: %q\nwant: %q",
			res.Block, specrune.DelegatedFallbackBreadcrumb())
	}

	// 缺省路径：纯状态标记退化原样（逐字节现行为）。
	res = runLocalWorkflowState(t, root, "opencode_ses_main", "")
	if res.Status != specrune.StatusNoTask {
		t.Errorf("缺省 status = %q, want no_task", res.Status)
	}
	if res.Block != "[workflow-state:no_task]" {
		t.Errorf("缺省整缺退化必须保持纯状态标记（现行为）:\n%s", res.Block)
	}
}
