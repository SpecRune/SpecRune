package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeProjectWorkflow(t *testing.T, text string) string {
	t.Helper()
	root := t.TempDir()
	workflowDir := filepath.Join(root, DirWorkflow)
	if err := os.MkdirAll(workflowDir, 0o700); err != nil {
		t.Fatalf("创建 workflow 目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workflowDir, FileWorkflowMD), []byte(text), 0o600); err != nil {
		t.Fatalf("写入 workflow.md 失败: %v", err)
	}
	return root
}

func TestProjectWorkflowIsRuntimeSource(t *testing.T) {
	const projectWorkflow = `# Project Workflow

## Phase Index

Project phase index.

## Phase 1: Plan

#### 1.0 Create task [required · once]

  specrune task create "<title>"

#### 1.1 Project step [required]

Project step body.

[workflow-state:no_task]
Use the project planning path.
[/workflow-state:no_task]

[workflow-state:planning]
Step 1.1 uses the project route.
[/workflow-state:planning]
`
	root := writeProjectWorkflow(t, projectWorkflow)

	w, err := LoadWorkflow(root)
	if err != nil {
		t.Fatalf("LoadWorkflow: %v", err)
	}

	phaseIndex := w.PhaseIndex()
	if !strings.Contains(phaseIndex, "Project phase index.") {
		t.Fatalf("PhaseIndex 未读取项目 workflow 内容: %q", phaseIndex)
	}
	if strings.Contains(phaseIndex, "Phase 1 — Plan") {
		t.Fatalf("PhaseIndex 不应回退到内置模板: %q", phaseIndex)
	}

	if got := w.Step("1.1"); !strings.Contains(got, "Project step body.") {
		t.Fatalf("Step 未读取项目 workflow 内容: %q", got)
	}

	crumb, ok := BuildBreadcrumb(w, BreadcrumbInput{Status: StatusPlanning}, nil)
	if !ok {
		t.Fatal("BuildBreadcrumb 未读取项目 workflow 块")
	}
	if !strings.Contains(crumb, "Step 1.1 uses the project route.") {
		t.Fatalf("breadcrumb 未使用项目 workflow 块: %q", crumb)
	}
	if strings.Contains(crumb, "specrune-brainstorm") {
		t.Fatalf("breadcrumb 不应回退到内置模板正文: %q", crumb)
	}
}
