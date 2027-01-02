package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// dispatch_test.go 锁住 req:injection-chain#research-package-priority：research 派发底单。清单来自一次真实
// research 编译（底单与快照同源同刻），同 slug 覆盖，slug 写穿防御。

func TestDispatchHappyPath(t *testing.T) {
	root, taskDir := compileFixture(t, "disp")
	writeSpecFile(t, root, ".specrune/spec/backend/g1.md", "# 规范一\n")
	writeSpecFile(t, root, ".specrune/spec/backend/g2.md", "# 规范二\n")

	got, err := Dispatch(root, taskDir, "auth-flow", nil)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	path := got.Path
	// root 经 EvalSymlinks 对齐：ResolveTaskRef 会把 /var 解析成 /private/var。
	realRoot, _ := filepath.EvalSymlinks(root)
	if want := filepath.Join(disk.TasksDir(realRoot), taskDir, disk.DirDispatch, "auth-flow.json"); path != want {
		t.Fatalf("底单路径 %q，want %q", path, want)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec DispatchRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("底单不是合法 JSON: %v\n%s", err, raw)
	}
	if rec.Slug != "auth-flow" || rec.Task != "disp" || rec.Agent != "research" {
		t.Fatalf("头部字段不对: %+v", rec)
	}
	// 非 git 夹具：revision 降级 RFC3339 时间戳（req:injection-chain#research-package-priority 同 req:codex-host#codex-input-execution-output）。
	if !strings.Contains(rec.Revision, "T") || len(rec.Revision) < 20 {
		t.Fatalf("非 git 下 revision 应为 RFC3339 时间戳，得到 %q", rec.Revision)
	}
	if rec.Context.Hash == "" || rec.Context.Bytes == 0 {
		t.Fatalf("context.hash/bytes 应来自真实编译: %+v", rec.Context)
	}
	// research 编译现状只收 spec 包（context.go 的 agent=="research" 分支
	// 不进 artifactCandidates）：账上应恰为两份规范 markdown（目录展开）。
	var hasSpec int
	for _, e := range rec.Context.Entries {
		if strings.Contains(e.File, "backend/") {
			hasSpec++
		}
	}
	if hasSpec != 2 || len(rec.Context.Entries) != 2 {
		t.Fatalf("spec 包两份 markdown 应入账（目录展开），实际 %d 条: %+v", hasSpec, rec.Context.Entries)
	}
}

func TestDispatchOverwriteSameSlug(t *testing.T) {
	root, taskDir := compileFixture(t, "disp2")
	writeSpecFile(t, root, ".specrune/spec/backend/g1.md", "# 规范一\n")

	if _, err := Dispatch(root, taskDir, "s", nil); err != nil {
		t.Fatal(err)
	}
	// 补发场景：第二轮派发前 spec 又多了一份——覆盖后底单必须是新一轮的账。
	writeSpecFile(t, root, ".specrune/spec/backend/g2.md", "# 规范二\n")
	over, err := Dispatch(root, taskDir, "s", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(over.Path)
	var rec DispatchRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	if got := len(rec.Context.Entries); got != 2 {
		t.Fatalf("覆盖单应是第二轮清单（两份 spec），实际 %d 条", got)
	}
	entries, _ := os.ReadDir(filepath.Join(disk.TasksDir(root), taskDir, disk.DirDispatch))
	if len(entries) != 1 {
		t.Fatalf("同 slug 应覆盖，.dispatch/ 下应恰一份，实际 %d 份", len(entries))
	}
}

func TestDispatchBadSlugAndTask(t *testing.T) {
	root, taskDir := compileFixture(t, "disp3")
	for _, slug := range []string{"a/b", "..", "x y", ""} {
		if _, err := Dispatch(root, taskDir, slug, nil); err == nil {
			t.Errorf("slug %q 应被拒绝（写穿防御）", slug)
		}
	}
	if _, err := Dispatch(root, "no-such-task", "ok", nil); err == nil {
		t.Fatal("不存在的任务应报错")
	}
}
