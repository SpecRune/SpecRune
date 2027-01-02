package cli

// `specrune workflow sync` 与 update 自动迁移的接线守护。

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/specrune"
	"specrune/internal/workflow"
)

func writeLegacyWorkflow(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, ".specrune", "workflow.md")
	content := "# Old Workflow\n\n[workflow-state:no_task]\nNo active task.\n[/workflow-state:no_task]\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写旧 workflow.md: %v", err)
	}
	return path
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s: %v", path, err)
	}
	return string(raw)
}

func TestWorkflowSyncHelpShortCircuits(t *testing.T) {
	_, app := initProject(t)
	var out strings.Builder
	app.Stdout = &out

	err := app.cmdWorkflow([]string{"sync", "--help"})
	se, ok := errors.AsType[*silentExit](err)
	if !ok || se.code != 0 {
		t.Fatalf("workflow sync --help 应打印用法并退出码 0，实际 %v", err)
	}
	if !strings.Contains(out.String(), "workflow sync") || !strings.Contains(out.String(), "-check") {
		t.Errorf("帮助文本缺用法片段：\n%s", out.String())
	}
}

func TestWorkflowSyncCheckReportsWithoutWriting(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)
	before := readFileString(t, path)

	var out strings.Builder
	app.Stdout = &out
	err := app.cmdWorkflow([]string{"sync", "--check"})
	se, ok := errors.AsType[*silentExit](err)
	if !ok || se.code != 1 {
		t.Fatalf("workflow sync --check 缺块时应退出码 1，实际 %v", err)
	}
	if !strings.Contains(out.String(), "in_progress-implement-inline") ||
		!strings.Contains(out.String(), "in_progress-check-inline") {
		t.Errorf("--check 应列出缺失块：\n%s", out.String())
	}
	if got := readFileString(t, path); got != before {
		t.Error("--check 不得写文件")
	}
}

func TestWorkflowSyncDryRunPrintsWithoutWriting(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)
	before := readFileString(t, path)

	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdWorkflow([]string{"sync", "--dry-run"}); err != nil {
		t.Fatalf("workflow sync --dry-run: %v", err)
	}
	if !strings.Contains(out.String(), "[workflow-state:in_progress-implement-inline]") ||
		!strings.Contains(out.String(), "Added by specrune workflow sync") {
		t.Errorf("--dry-run 应打印将追加的内容：\n%s", out.String())
	}
	if got := readFileString(t, path); got != before {
		t.Error("--dry-run 不得写文件")
	}
}

func TestWorkflowSyncAppendsAndIsIdempotent(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)

	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdWorkflow([]string{"sync"}); err != nil {
		t.Fatalf("workflow sync: %v", err)
	}
	if !strings.Contains(out.String(), "已向 workflow.md 追加") {
		t.Errorf("sync 应报告追加结果：\n%s", out.String())
	}
	afterFirst := readFileString(t, path)
	for _, name := range []string{
		"planning-inline", "in_progress", "in_progress-inline",
		"in_progress-implement-inline", "in_progress-check-inline",
	} {
		if !strings.Contains(afterFirst, "[workflow-state:"+name+"]") {
			t.Errorf("sync 后缺 %s 块", name)
		}
	}
	if strings.Count(afterFirst, "[workflow-state:no_task]") != 1 {
		t.Error("sync 改动了已有的 no_task 块")
	}

	var second strings.Builder
	app.Stdout = &second
	if err := app.cmdWorkflow([]string{"sync"}); err != nil {
		t.Fatalf("第二次 workflow sync: %v", err)
	}
	if !strings.Contains(second.String(), "已包含全部内置状态块") {
		t.Errorf("第二次 sync 应无事可做：\n%s", second.String())
	}
	if got := readFileString(t, path); got != afterFirst {
		t.Error("第二次 sync 改动了文件")
	}
}

// TestWorkflowSyncRefreshesCleanHash 保证「工具自己补的块」不会在下一轮
// update 里被误判成用户改动。只有原本与哈希一致的文件才刷新。
func TestWorkflowSyncRefreshesCleanHash(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)
	legacy := readFileString(t, path)

	// 模拟「这份旧文件确实是工具装的」：登记它的哈希。
	if err := specrune.UpdateHashes(root, map[string]string{disk.DirWorkflow + "/" + disk.FileWorkflowMD: legacy}); err != nil {
		t.Fatalf("登记旧哈希: %v", err)
	}
	if err := app.cmdWorkflow([]string{"sync"}); err != nil {
		t.Fatalf("workflow sync: %v", err)
	}

	current := readFileString(t, path)
	stored := specrune.LoadHashes(root)[disk.DirWorkflow+"/"+disk.FileWorkflowMD]
	if stored != specrune.ComputeHash(current) {
		t.Error("未改动过的 workflow.md 在 sync 后未刷新哈希，下一轮 update 会误报用户改动")
	}
}

// TestUpdateRunsWorkflowSync 钉 update 的自动迁移接线：模板冲突被跳过时，
// 缺失块仍应被追加。
func TestUpdateRunsWorkflowSync(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)

	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("update --yes: %v", err)
	}
	got := readFileString(t, path)
	for _, name := range []string{"in_progress-implement-inline", "in_progress-check-inline"} {
		if !strings.Contains(got, "[workflow-state:"+name+"]") {
			t.Errorf("update 未补齐 %s 块：\n%s", name, out.String())
		}
	}
}

// TestUpdateDryRunDoesNotSyncWorkflow 保证 dry-run 仍然零写盘。
func TestUpdateDryRunDoesNotSyncWorkflow(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)
	before := readFileString(t, path)

	if err := app.cmdUpdate([]string{"--dry-run"}); err != nil {
		t.Fatalf("update --dry-run: %v", err)
	}
	if got := readFileString(t, path); got != before {
		t.Error("update --dry-run 不得追加 workflow 状态块")
	}
}

// TestUpdateSkipAllDoesNotSyncWorkflow：--skip-all 的文案是「全部跳过」，
// 不能一边跳过冲突文件一边往同一个文件里追加块。
func TestUpdateSkipAllDoesNotSyncWorkflow(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)
	before := readFileString(t, path)

	if err := app.cmdUpdate([]string{"--skip-all"}); err != nil {
		t.Fatalf("update --skip-all: %v", err)
	}
	if got := readFileString(t, path); got != before {
		t.Error("update --skip-all 不得追加 workflow 状态块")
	}
}

// TestUpdateCreateNewDoesNotSyncWorkflow：--create-new 的语义是「全部另存为
// .new」，原文件必须保持不动。
func TestUpdateCreateNewDoesNotSyncWorkflow(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)
	before := readFileString(t, path)

	if err := app.cmdUpdate([]string{"--create-new"}); err != nil {
		t.Fatalf("update --create-new: %v", err)
	}
	if got := readFileString(t, path); got != before {
		t.Error("update --create-new 不得追加 workflow 状态块")
	}
	if _, err := os.Stat(path + ".new"); err != nil {
		t.Errorf("--create-new 应生成 workflow.md.new: %v", err)
	}
}

// TestUpdateRespectsUpdateSkipForWorkflowSync：update.skip 声明「这条路径不归
// update 管」，自动迁移不能绕过它。
func TestUpdateRespectsUpdateSkipForWorkflowSync(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)
	before := readFileString(t, path)

	cfgPath := filepath.Join(root, ".specrune", "config.yaml")
	cfg := readFileString(t, cfgPath)
	cfg += "\nupdate:\n  skip:\n    - .specrune/workflow.md\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("update --yes: %v", err)
	}
	if got := readFileString(t, path); got != before {
		t.Error("update.skip 覆盖的 workflow.md 不得被自动追加状态块")
	}
}

// 不能用 strings.Count：native 正文
// 里也有一句以行内代码提到 `[workflow-state:in_progress]`，按子串数会多数一次。
func countStateBlockOpenings(content, name string) int {
	n := 0
	for line := range strings.SplitSeq(content, "\n") {
		if strings.TrimSpace(line) == "[workflow-state:"+name+"]" {
			n++
		}
	}
	return n
}

// TestUpdateForceOverwritesWithoutDuplicateBlocks：--force 用完整模板覆盖
// workflow.md 后，自动迁移不应再把同样的块追加一遍。
func TestUpdateForceOverwritesWithoutDuplicateBlocks(t *testing.T) {
	root, app := initProject(t)
	path := writeLegacyWorkflow(t, root)

	if err := app.cmdUpdate([]string{"--force"}); err != nil {
		t.Fatalf("update --force: %v", err)
	}
	got := readFileString(t, path)
	for _, name := range []string{
		"planning-inline", "in_progress", "in_progress-inline",
		"in_progress-implement-inline", "in_progress-check-inline",
	} {
		if n := countStateBlockOpenings(got, name); n != 1 {
			t.Errorf("%s 开块 %d 处，want 1：\n%s", name, n, got)
		}
	}
	if strings.Contains(got, workflow.WorkflowSyncComment) {
		t.Error("--force 覆盖完整模板后不应再触发 sync 追加")
	}
}

// TestUpdateDoesNotInjectNativeBlocksIntoTDDWorkflow：tdd 模板有自己的块集合与
// Phase 2 编号；update 的自动迁移不能把 native 的 inline 块追进去。
func TestUpdateDoesNotInjectNativeBlocksIntoTDDWorkflow(t *testing.T) {
	root, app := initProject(t)
	if err := app.cmdWorkflow([]string{"--template", "tdd"}); err != nil {
		t.Fatalf("切换到 tdd: %v", err)
	}
	path := filepath.Join(root, ".specrune", "workflow.md")
	before := readFileString(t, path)

	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("update --yes: %v", err)
	}
	got := readFileString(t, path)
	if got != before {
		t.Errorf("update 改动了 tdd workflow.md：\n%s", got)
	}
	for _, banned := range []string{
		"[workflow-state:planning-inline]",
		"[workflow-state:in_progress-implement-inline]",
	} {
		if strings.Contains(got, banned) {
			t.Errorf("tdd workflow.md 被追加了 native 块 %s", banned)
		}
	}
	// `in_progress-inline` / `in_progress-check-inline` 两块 tdd 自己也有；
	// 只按块名判断分不出「追了 native 块」，必须看正文是不是 TDD 版本。
	for _, want := range []string{
		"Phase 2 — Execute (TDD, inline mode)",
		"Phase 2 — Execute (TDD, check inline)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("tdd workflow.md 缺自己的 TDD inline 块正文 %q", want)
		}
	}
}
