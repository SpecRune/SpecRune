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

func TestWorkflowStepBoundaries(t *testing.T) {
	const first = "#### 9.2 原文\r\n正文\r\n\r\n"
	const tab = "####\t2.0 制表符\n后文\n"
	w := Workflow{Text: first + "   --- \r\n不属于步骤\n" +
		"#### 9.2 重复\n#### 1.0 A\n" + tab + "\n#### 无编号\n" +
		"#### 3.0 B\n### 子标题\n## 下一段\n#### 4.0 末尾"}
	for id, want := range map[string]string{
		"9.2": first,
		"1.0": "#### 1.0 A\n" + tab,
		"2.0": tab,
		"3.0": "#### 3.0 B\n### 子标题\n",
		"4.0": "#### 4.0 末尾\n",
		"5.0": "",
	} {
		if got := w.Step(id); got != want {
			t.Errorf("Step(%q) = %q, want %q", id, got, want)
		}
	}
}
