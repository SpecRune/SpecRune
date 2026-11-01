package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
)

func TestRuntimeQueriesUseProjectWorkflow(t *testing.T) {
	root, _ := initProject(t)
	workflow := `# Custom workflow

## Phase Index

CUSTOM_PHASE_INDEX

## Phase 1: Plan

#### 1.1 Custom step [required]

CUSTOM_STEP_BODY

[workflow-state:no_task]
CUSTOM_BREADCRUMB
[/workflow-state:no_task]
`
	path := filepath.Join(root, specrune.DirWorkflow, specrune.FileWorkflowMD)
	if err := os.WriteFile(path, []byte(workflow), 0o600); err != nil {
		t.Fatalf("写入项目 workflow.md 失败: %v", err)
	}

	var phase ipc.SessionContextResult
	if err := localSessionContext(root, "phase", "", "", false, &phase); err != nil {
		t.Fatalf("phase 查询失败: %v", err)
	}
	if !strings.Contains(phase.Text, "CUSTOM_PHASE_INDEX") {
		t.Fatalf("phase 查询未读取项目 workflow.md: %q", phase.Text)
	}
	if strings.Contains(phase.Text, "Phase 1 — Plan") {
		t.Fatalf("phase 查询回退到了内置模板: %q", phase.Text)
	}

	var step ipc.SessionContextResult
	if err := localSessionContext(root, "phase", "1.1", "", false, &step); err != nil {
		t.Fatalf("step 查询失败: %v", err)
	}
	if !strings.Contains(step.Text, "CUSTOM_STEP_BODY") {
		t.Fatalf("step 查询未读取项目 workflow.md: %q", step.Text)
	}

	var state ipc.WorkflowStateResult
	if err := localWorkflowState(root, "", "", "", "", &state); err != nil {
		t.Fatalf("workflow state 查询失败: %v", err)
	}
	if !strings.Contains(state.Block, "CUSTOM_BREADCRUMB") {
		t.Fatalf("breadcrumb 未读取项目 workflow.md: %q", state.Block)
	}
	if strings.Contains(state.Block, "specrune-brainstorm") {
		t.Fatalf("breadcrumb 回退到了内置模板: %q", state.Block)
	}
}
