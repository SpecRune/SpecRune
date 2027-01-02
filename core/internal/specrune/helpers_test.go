package specrune

// 本文件是 specrune 侧跨切面测试自备的小夹具（不建 testutil 包，各包按需自持）。
//
// 上下文编译的纯逻辑已迁到 internal/session，本包只保留需要 specrune 编排
// 包装（CreateTask/InitProject 等）或跨包集成的用例，它们仍需要最小的编译
// 夹具与清单写入助手。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/session"
)

func writeManifest(t *testing.T, root, taskDir, agent string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(disk.TasksDir(root), taskDir, agent+".jsonl"),
		[]byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSpecFile(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func compileFor(t *testing.T, root, taskDir, agent string) *session.CompileResult {
	t.Helper()
	res, err := session.CompileContext(session.CompileParams{RepoRoot: root, TaskRef: taskDir, Agent: agent})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	return res
}

// writeProjectWorkflow 把一份项目 workflow.md 写进最小仓库并返回仓库根。
func writeProjectWorkflow(t *testing.T, text string) string {
	t.Helper()
	root := t.TempDir()
	workflowDir := filepath.Join(root, disk.DirWorkflow)
	if err := os.MkdirAll(workflowDir, 0o700); err != nil {
		t.Fatalf("创建 workflow 目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workflowDir, disk.FileWorkflowMD), []byte(text), 0o600); err != nil {
		t.Fatalf("写入 workflow.md 失败: %v", err)
	}
	return root
}

// str 取 JSON 值里的字符串（测试侧小助手；非字符串返回空串）。
func str(v any) string {
	s, _ := v.(string)
	return s
}
