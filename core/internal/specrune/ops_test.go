package specrune

import (
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// ops_test.go 守 ValidateProject 对清单的两条可见性（req:task-validate-contract#task-validate-contract）。
//
// 此前它们都被静默吞掉：1 条合法 + N 条坏行恒绿；合法条目指向不存在的文件也恒绿。
// 两种情形下子代理拿到的规范上下文都比清单薄，而 validate 一声不吭。

func TestValidateProjectReportsSkippedRows(t *testing.T) {
	root, taskDir := newAlternativesRepo(t, "11-24-badrows")
	writeFile(t, filepath.Join(root, ".specrune", "spec", "a.md"), "# a\n")
	writeFile(t, filepath.Join(taskDir, disk.FileImplementJL), strings.Join([]string{
		`{"file": ".specrune/spec/a.md", "reason": "存在"}`,
		`{"file": ".specrune/spec/b.md" ,,}`,
		``,
		`{"reason": "没有 file/path"}`,
	}, "\n")+"\n")

	problems := ValidateProject(root, "11-24-badrows", "")
	if len(problems) != 1 {
		t.Fatalf("应恰报 1 条问题，实际 %d 条:\n%s", len(problems), strings.Join(problems, "\n"))
	}
	got := problems[0]
	for _, want := range []string{"implement.jsonl 有 2 行被跳过", "第 2 行", "第 4 行"} {
		if !strings.Contains(got, want) {
			t.Errorf("问题应含 %q，实际 %q", want, got)
		}
	}
}

func TestValidateProjectReportsDanglingFileReference(t *testing.T) {
	root, taskDir := newAlternativesRepo(t, "11-24-dangling")
	writeFile(t, filepath.Join(taskDir, disk.FileCheckJL),
		`{"file": ".specrune/tasks/11-24-dangling/research/nowhere.md", "reason": "报告还没写"}`+"\n")

	problems := ValidateProject(root, "11-24-dangling", "")
	if len(problems) != 1 {
		t.Fatalf("应恰报 1 条问题，实际 %d 条:\n%s", len(problems), strings.Join(problems, "\n"))
	}
	got := problems[0]
	for _, want := range []string{"check.jsonl 引用了不存在的文件", "research/nowhere.md", "第 1 行"} {
		if !strings.Contains(got, want) {
			t.Errorf("问题应含 %q，实际 %q", want, got)
		}
	}
}

// TestValidateProjectCleanManifestStaysGreen：两条新检查只咬坏清单——全合法且文件都在时
// 不能多报一条，否则这道门会成了「一律判红」。
func TestValidateProjectCleanManifestStaysGreen(t *testing.T) {
	root, taskDir := newAlternativesRepo(t, "11-24-clean")
	writeFile(t, filepath.Join(root, ".specrune", "spec", "a.md"), "# a\n")
	writeFile(t, filepath.Join(taskDir, disk.FileImplementJL),
		`{"file": ".specrune/spec/a.md", "reason": "存在"}`+"\n")

	if problems := ValidateProject(root, "11-24-clean", ""); len(problems) != 0 {
		t.Fatalf("全合法且文件存在的清单不应新增问题，实际:\n%s", strings.Join(problems, "\n"))
	}
}
