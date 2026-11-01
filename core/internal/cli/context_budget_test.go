package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// 本文件锁住 req:injection-chain#injection-snapshot 的预算记账契约：没进正文的候选必须出现在 Dropped 里并带上
// 正确原因，进了正文的出现在 Entries 里。
//
// 回归背景：CompileContext 曾用 `strings.HasPrefix(m.Block, "[SpecRune: not inlined")`
// 判定，而 materializeFile 产出的 Block 以 `=== <标题> ===` 开头，前缀永不命中，
// 于是二进制文件与「总预算耗尽只留索引行」两类都被错记成 Entries——快照对外声称
// 「这些规范已注入」，而子代理实际只看到一行索引。

func compileForBudgetTest(t *testing.T, budget int) *specrune.CompileResult {
	t.Helper()
	root, app := initProject(t)
	seedSpec(t, root)

	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdTask([]string{"create", "预算记账", "--slug", "budgetacct", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(root, ".specrune", "tasks", "*-budgetacct"))
	if len(matches) != 1 {
		t.Fatalf("应恰好找到一个任务目录，实际 %v", matches)
	}
	taskDir := matches[0]
	dirName := filepath.Base(taskDir)

	// 一个大文本文件（会因总预算耗尽被降级为索引行）与一个二进制文件（永不含正文）。
	specDir := filepath.Join(root, ".specrune", "spec", "backend")
	hugePath := filepath.Join(specDir, "huge.md")
	if err := os.WriteFile(hugePath, []byte(strings.Repeat("x", 6000)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(specDir, "blob.bin")
	if err := os.WriteFile(binPath, []byte{0x00, 0x01, 0x02, 0x00}, 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := "{\"file\": \".specrune/spec/backend/huge.md\", \"reason\": \"大文本\"}\n" +
		"{\"file\": \".specrune/spec/backend/blob.bin\", \"reason\": \"二进制\"}\n"
	if err := os.WriteFile(filepath.Join(taskDir, "implement.jsonl"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := specrune.CompileContext(specrune.CompileParams{
		RepoRoot: root, TaskRef: dirName, Agent: "implement", Budget: budget,
	})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	return res
}

func findDropped(res *specrune.CompileResult, file string) *specrune.DroppedEntry {
	for i := range res.Dropped {
		if res.Dropped[i].File == file {
			return &res.Dropped[i]
		}
	}
	return nil
}

func inEntries(res *specrune.CompileResult, file string) bool {
	for i := range res.Entries {
		if res.Entries[i].File == file {
			return true
		}
	}
	return false
}

// TestCompileBudgetExhaustedIsDropped 覆盖「预算耗尽、仅保留索引行」分支：
// 候选必须记为 Dropped 且原因点明预算耗尽，绝不能出现在 Entries 里。
func TestCompileBudgetExhaustedIsDropped(t *testing.T) {
	res := compileForBudgetTest(t, 1500)

	const huge = ".specrune/spec/backend/huge.md"
	d := findDropped(res, huge)
	if d == nil {
		t.Fatalf("预算耗尽的大文件必须出现在 Dropped；当前 Dropped=%+v Entries=%+v", res.Dropped, res.Entries)
	}
	if !strings.Contains(d.Reason, "总预算已耗尽") {
		t.Errorf("Dropped 原因应点明预算耗尽，实际 %q", d.Reason)
	}
	if inEntries(res, huge) {
		t.Errorf("预算耗尽条目不得同时出现在 Entries：%+v", res.Entries)
	}
}

// TestCompileBinaryIsDropped 覆盖二进制分支：内容从不进正文，必须记为 Dropped。
func TestCompileBinaryIsDropped(t *testing.T) {
	res := compileForBudgetTest(t, 200000)

	const blob = ".specrune/spec/backend/blob.bin"
	d := findDropped(res, blob)
	if d == nil {
		t.Fatalf("二进制候选必须出现在 Dropped；当前 Dropped=%+v Entries=%+v", res.Dropped, res.Entries)
	}
	if !strings.Contains(d.Reason, "二进制") {
		t.Errorf("Dropped 原因应点明二进制，实际 %q", d.Reason)
	}
	if inEntries(res, blob) {
		t.Errorf("二进制条目不得出现在 Entries：%+v", res.Entries)
	}
}
