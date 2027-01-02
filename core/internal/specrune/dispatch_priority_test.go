package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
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
	onDisk := readDispatchRecord(t, filepath.Join(disk.TasksDir(realRootOf(t, root)), taskDir, disk.DirDispatch, "desktop-remote-terminal.json"))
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

// TestDispatchSlugAutoPriorityAllSeparators：段分隔符 -、_、. 等价——主题命名的三种习惯
// 都要能提升，且包名段在任意位置都算。
func TestDispatchSlugAutoPriorityAllSeparators(t *testing.T) {
	root, taskDir := compileFixture(t, "dispatch-priority-sep")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# backend\n")
	for _, slug := range []string{"backend_remote-terminal", "remote.backend", "remote_backend"} {
		rec, err := Dispatch(root, taskDir, slug, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(rec.PriorityPkgs) != 1 || rec.PriorityPkgs[0] != "backend" {
			t.Fatalf("slug %q 的 backend 段应提升为优先包，实际 %v", slug, rec.PriorityPkgs)
		}
	}
}

// TestDispatchBlankCompileDoesNotAdoptStalePriority：无信号派发的内部编译传空切片而非 nil——
// 底单清单与 Warnings 都不继承上一张底单的主题（nil 只属于没有派发语境的裸 compile）。
func TestDispatchBlankCompileDoesNotAdoptStalePriority(t *testing.T) {
	root, taskDir := compileFixture(t, "dispatch-blank-compile")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# backend\n")
	writeSpecFile(t, root, ".specrune/spec/desktop/index.md", "# desktop\n")
	if _, err := Dispatch(root, taskDir, "desktop-remote-terminal", nil); err != nil {
		t.Fatal(err)
	}
	rec, err := Dispatch(root, taskDir, "plain-topic", nil)
	if err != nil {
		t.Fatal(err)
	}
	if hasPrefixIn(rec.Warnings, "已采用派发底单") {
		t.Fatalf("无信号派发的内部编译不应继承上一张底单的主题: %v", rec.Warnings)
	}
	want := compileForWithPriority(t, root, taskDir, []string{}).Entries
	if len(rec.Context.Entries) != len(want) {
		t.Fatalf("无信号派发的清单应等于纯轮转形态（%d 条），实际 %d 条", len(want), len(rec.Context.Entries))
	}
	for i := range want {
		if rec.Context.Entries[i].File != want[i].File {
			t.Fatalf("清单第 %d 位应为 %q，实际 %q", i, want[i].File, rec.Context.Entries[i].File)
		}
	}
}

// TestCompileSkipsCorruptLatestDispatchRecord：最新一张底单 JSON 损坏时跳过它、回退到更早的
// 合法底单，不报错——旧底单 schema 漂移不是消费侧的错。
func TestCompileSkipsCorruptLatestDispatchRecord(t *testing.T) {
	root, taskDir := compileFixture(t, "adopt-corrupt")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# backend\n")
	writeSpecFile(t, root, ".specrune/spec/desktop/index.md", "# desktop\n")
	if _, err := Dispatch(root, taskDir, "desktop-remote-terminal", nil); err != nil {
		t.Fatal(err)
	}
	corrupt := filepath.Join(disk.TasksDir(realRootOf(t, root)), taskDir, disk.DirDispatch, "zz-corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := CompileContext(CompileParams{RepoRoot: root, TaskRef: taskDir, Agent: "research"})
	if err != nil {
		t.Fatalf("坏底单不是消费侧的错，不应报错: %v", err)
	}
	if !strings.Contains(strings.Join(res.Warnings, " "), "desktop-remote-terminal") {
		t.Fatalf("应跳过坏底单、采用更早的合法底单，实际 Warnings: %v", res.Warnings)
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
