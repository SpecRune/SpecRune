package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dispatch_priority_test.go 锁住 req:injection-chain#research-package-priority 在派发底单上的落账：
// slug 分隔段恰为包名时自动提升、显式声明与提升合并去重、拼错剔除
// 并随 Warnings 返回，有效集落盘成 priorityPkgs 供两本账对账。

func readDispatchRecord(t *testing.T, path string) DispatchRecord {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec DispatchRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("底单不是合法 JSON: %v\n%s", err, raw)
	}
	return rec
}

// TestDispatchSlugAutoPriority：slug 的分隔段恰为规范包名时自动提升——
// 主题命名（desktop-remote-terminal）本身就是最强的主题信号。
func TestDispatchSlugAutoPriority(t *testing.T) {
	root, taskDir := compileFixture(t, "dispatch-priority")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# backend\n")
	writeSpecFile(t, root, ".specrune/spec/desktop/index.md", "# desktop\n")

	rec, err := Dispatch(root, taskDir, "desktop-remote-terminal", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.PriorityPkgs) != 1 || rec.PriorityPkgs[0] != "desktop" {
		t.Fatalf("slug 提升应得到 [desktop]，实际 %v", rec.PriorityPkgs)
	}
	if len(rec.Path) == 0 {
		t.Fatal("返回记录应带底单路径 Path")
	}
	onDisk := readDispatchRecord(t, filepath.Join(TasksDir(realRootOf(t, root)), taskDir, DirDispatch, "desktop-remote-terminal.json"))
	if len(onDisk.PriorityPkgs) != 1 || onDisk.PriorityPkgs[0] != "desktop" {
		t.Fatalf("底单应落盘 priorityPkgs=[desktop]，实际 %v", onDisk.PriorityPkgs)
	}
}

// TestDispatchPriorityMergesAndPrunes：显式声明与 slug 提升合并去重；
// 拼错的从有效集剔除并告警（返回给 CLI 打 stderr），底单只记有效集。
func TestDispatchPriorityMergesAndPrunes(t *testing.T) {
	root, taskDir := compileFixture(t, "dispatch-priority2")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# backend\n")
	writeSpecFile(t, root, ".specrune/spec/desktop/index.md", "# desktop\n")

	// slug 提升命中 backend，显式声明 desktop + 拼错的 nope：合并后有效集
	// 恰为两个真包，拼错的告警。
	rec, err := Dispatch(root, taskDir, "backend-flow", []string{"desktop", "nope", "backend"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.PriorityPkgs) != 2 || rec.PriorityPkgs[0] != "backend" || rec.PriorityPkgs[1] != "desktop" {
		t.Fatalf("有效集应为去重排序后的 [backend desktop]，实际 %v", rec.PriorityPkgs)
	}
	warned := false
	for _, w := range rec.Warnings {
		if strings.Contains(w, "nope") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("拼错的包应随 Warnings 返回，实际 %v", rec.Warnings)
	}
}

// TestDispatchNoPriorityOmitsField：无任何主题信号时 priorityPkgs 不落盘
// （omitempty）——老底单的 schema 不因新特性漂移。
func TestDispatchNoPriorityOmitsField(t *testing.T) {
	root, taskDir := compileFixture(t, "dispatch-priority3")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# backend\n")

	rec, err := Dispatch(root, taskDir, "auth-flow", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(rec.Path)
	if strings.Contains(string(raw), "priorityPkgs") {
		t.Fatalf("无主题信号时底单不应含 priorityPkgs 字段:\n%s", raw)
	}
}

// realRootOf 对齐 EvalSymlinks 后的真实根（TempDir 在 mac 上位于 /var →
// /private/var，与 ResolveTaskRef 的解析基准一致）。
func realRootOf(t *testing.T, root string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	return real
}
