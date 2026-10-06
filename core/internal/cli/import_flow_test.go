package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// import 命令的行为面：拒绝非 Trellis 目录、全量备份含用户领地、幂等
// 补缺、非受管平台目录零触碰、--restore 回滚（含 --dry-run）。
// 备份/恢复的底层语义在 trellis 包 importbackup_test.go 已覆盖，这里
// 只测 CLI 编排与输出。

func newImportTestApp(t *testing.T) *App {
	t.Helper()
	return &App{
		Version: "0.1.0-test",
		Stdout:  &strings.Builder{},
		Stderr:  &strings.Builder{},
		Stdin:   strings.NewReader(""),
		Cwd:     t.TempDir(),
	}
}

// makeUpstreamProject 造一个上游 Trellis 形态的项目（0.7 线最小集）：
// workflow.md + .version + config.yaml + 任务 + 条目不全的 .gitignore
// + 一个非受管平台目录。
func makeUpstreamProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".trellis/workflow.md", "# Workflow\n")
	write(".trellis/.version", "0.7.0-beta.3")
	write(".trellis/config.yaml", "session_commit_message: \"x\"\n")
	write(".trellis/tasks/01-01-demo/task.json", `{"id":"01-01-demo","name":"01-01-demo","status":"planning"}`)
	write(".trellis/.gitignore", ".developer\n.runtime/\n")
	write(".cursor/rules/x.mdc", "上游装配的内容")
	return root
}

func importOut(t *testing.T, a *App) string {
	t.Helper()
	return a.Stdout.(*strings.Builder).String()
}

func runImport(t *testing.T, a *App, args ...string) error {
	t.Helper()
	return a.cmdImport(args)
}

func TestImportRejectsNonTrellisDir(t *testing.T) {
	a := newImportTestApp(t)
	err := runImport(t, a, "--yes", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "不是 Trellis 项目") {
		t.Fatalf("应拒绝非 Trellis 目录，得到: %v", err)
	}
}

func TestImportFullFlow(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)

	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	for _, want := range []string{"0.7.0-beta.3", "活跃 1", "备份", "操作日志"} {
		if !strings.Contains(out, want) {
			t.Fatalf("输出应含 %q:\n%s", want, out)
		}
	}

	// 备份含用户领地（tasks）——import 全量语义。
	entries, _ := os.ReadDir(filepath.Join(root, ".trellis"))
	var backupName string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") {
			backupName = e.Name()
		}
	}
	if backupName == "" {
		t.Fatal("应建立 .backup-* 目录")
	}
	if _, err := os.Stat(filepath.Join(root, ".trellis", backupName, ".trellis/tasks/01-01-demo/task.json")); err != nil {
		t.Fatal("备份应包含用户任务数据")
	}

	// 补缺四件。
	if _, err := os.Stat(filepath.Join(root, ".trellis/.specrune/snapshots")); err != nil {
		t.Fatal("应补建 .specrune/snapshots/")
	}
	gi, _ := os.ReadFile(filepath.Join(root, ".trellis/.gitignore"))
	if !strings.Contains(string(gi), ".ralph-state.json") {
		t.Fatalf(".gitignore 应合并入缺失条目:\n%s", gi)
	}
	if _, err := os.Stat(filepath.Join(root, ".gitattributes")); err != nil {
		t.Fatal("应建立 .gitattributes")
	}
	dev, _ := os.ReadFile(filepath.Join(root, ".trellis/.developer"))
	if !strings.Contains(string(dev), "name=alice") {
		t.Fatalf(".developer 应写入 alice:\n%s", dev)
	}

	// 非受管平台目录零触碰。
	cursor, _ := os.ReadFile(filepath.Join(root, ".cursor/rules/x.mdc"))
	if string(cursor) != "上游装配的内容" {
		t.Fatal(".cursor 内容不应被改动")
	}

	// 操作日志落盘且与 stdout 同源（抽查关键行）。
	logs, _ := filepath.Glob(filepath.Join(root, ".trellis/.specrune/import-*.log"))
	if len(logs) != 1 {
		t.Fatalf("应有一个 import 日志文件，得到 %d", len(logs))
	}
	logRaw, _ := os.ReadFile(logs[0])
	if !strings.Contains(string(logRaw), "备份 → ") {
		t.Fatalf("日志应含备份流水:\n%s", logRaw)
	}
}

func TestImportDeveloperOverride(t *testing.T) {
	// 10-03 用户裁决 A：导入模式向导预填既有开发者名，改了才覆盖。
	// 同名单传 = 沿用不重写；改名 = 覆盖。
	root := makeUpstreamProject(t)
	write := func(rel, content string) {
		t.Helper()
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".trellis/.developer", "name=insider\ninitialized_at=2026-08-03T10:00:38.675873\n")

	// 同名 → 跳过（幂等沿用）。
	a := newImportTestApp(t)
	if err := runImport(t, a, "--yes", "--developer", "insider", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "跳过（已有）→ .developer（insider）") {
		t.Fatalf("同名单传应沿用，输出:\n%s", out)
	}

	// 改名 → 覆盖。
	a2 := newImportTestApp(t)
	if err := runImport(t, a2, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	if out := importOut(t, a2); !strings.Contains(out, "覆盖 → .developer（insider → alice）") {
		t.Fatalf("改名应报覆盖，输出:\n%s", out)
	}
	dev, _ := os.ReadFile(filepath.Join(root, ".trellis/.developer"))
	if !strings.Contains(string(dev), "name=alice") {
		t.Fatalf(".developer 应为 alice:\n%s", dev)
	}
}

func TestImportIdempotent(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	gi1, _ := os.ReadFile(filepath.Join(root, ".trellis/.gitignore"))

	a2 := newImportTestApp(t)
	if err := runImport(t, a2, "--yes", root); err != nil {
		t.Fatal(err)
	}
	gi2, _ := os.ReadFile(filepath.Join(root, ".trellis/.gitignore"))
	if string(gi1) != string(gi2) {
		t.Fatalf("第二次导入不应再动 .gitignore:\n--- 第一次 ---\n%s\n--- 第二次 ---\n%s", gi1, gi2)
	}
	// 幂等的直接证据：补缺项全部走「跳过（已有）」分支。备份目录名是
	// 秒级时间戳（与 update 的 CreateBackup 同格式），同一秒内的两次
	// import 会合并进同一备份目录——与 update 生态一致的既有行为，
	// 不在此断言备份数量。
	if out := importOut(t, a2); !strings.Contains(out, "跳过（已有）") && !strings.Contains(out, "跳过") {
		t.Fatalf("第二次导入应报告跳过:\n%s", out)
	}
}

func TestImportRestore(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(root, ".trellis"))
	var backupName string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") {
			backupName = e.Name()
		}
	}

	// 改坏 + 删掉用户数据。
	taskPath := filepath.Join(root, ".trellis/tasks/01-01-demo/task.json")
	if err := os.WriteFile(taskPath, []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, ".trellis/workflow.md")); err != nil {
		t.Fatal(err)
	}

	// dry-run 零写入。
	dry := newImportTestApp(t)
	if err := runImport(t, dry, "--restore", "--dry-run", root); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(taskPath); string(got) != "broken" {
		t.Fatal("dry-run 不得写入")
	}

	// 正式恢复（--backup 直选绕开交互）。
	fix := newImportTestApp(t)
	if err := runImport(t, fix, "--restore", "--yes", "--backup", backupName, root); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(taskPath); !strings.Contains(string(got), `"id":"01-01-demo"`) {
		t.Fatalf("task.json 应恢复，得到 %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".trellis/workflow.md")); err != nil {
		t.Fatal("workflow.md 应恢复")
	}
	out := importOut(t, fix)
	if !strings.Contains(out, "恢复完成") {
		t.Fatalf("输出应含恢复完成:\n%s", out)
	}
	// 恢复 = 回到导入前：补缺产物（.specrune/ 连同全部操作日志、
	// .gitattributes、.developer）随恢复移除——restore 日志文件也一并
	// 消失（fd 写孤儿 inode 无害），尾报告须如实说明。
	if _, err := os.Stat(filepath.Join(root, ".trellis/.specrune")); !os.IsNotExist(err) {
		t.Fatal("恢复应移除 .specrune/（detect 判据归零，项目回到可导入）")
	}
	if _, err := os.Stat(filepath.Join(root, ".gitattributes")); !os.IsNotExist(err) {
		t.Fatal("恢复应移除 import 补建的 .gitattributes")
	}
	if !strings.Contains(out, "已随恢复移除") {
		t.Fatalf("输出应说明日志已随恢复移除:\n%s", out)
	}
}

func TestImportRestoreNoBackups(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)
	err := runImport(t, a, "--restore", root)
	if err == nil || !strings.Contains(err.Error(), "没有 .backup-*") {
		t.Fatalf("无备份应报错，得到: %v", err)
	}
}

func TestImportRestoreNonInteractiveNeedsBackup(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)
	// 手工造两个备份目录，非交互环境必须 --backup。
	for _, name := range []string{".backup-2026-10-01T00-00-00", ".backup-2026-10-02T00-00-00"} {
		if err := os.MkdirAll(filepath.Join(root, ".trellis", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	err := runImport(t, a, "--restore", root)
	if err == nil || !strings.Contains(err.Error(), "--backup") {
		t.Fatalf("非交互多备份应要求 --backup，得到: %v", err)
	}
}

// TestImportDryRunStopsBeforeAnyWrite 钉 --dry-run 的边界：计划打印后停住，
// 不建备份、不补缺（操作日志除外——闸门前已落地，属声明过的写面）。
func TestImportDryRunStopsBeforeAnyWrite(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)

	if err := runImport(t, a, "--dry-run", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "已按 --dry-run 停止") {
		t.Fatalf("输出应声明 --dry-run 停止:\n%s", out)
	}
	entries, _ := os.ReadDir(filepath.Join(root, ".trellis"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") {
			t.Fatal("--dry-run 不得建立备份目录")
		}
	}
	// 补缺面不落：.specrune 下只允许操作日志。
	specEntries, _ := os.ReadDir(filepath.Join(root, ".trellis", ".specrune"))
	for _, e := range specEntries {
		if !strings.HasPrefix(e.Name(), "import-") {
			t.Fatalf("--dry-run 不得补缺，.specrune/ 里应只有操作日志，发现: %s", e.Name())
		}
	}
}

// TestImportNonInteractiveGivesGuidance 锚非交互行为：无 --yes/--dry-run
// 时拒绝执行并给统一指引（--dry-run 现已真实生效，指引不再死循环）。
func TestImportNonInteractiveGivesGuidance(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)

	err := runImport(t, a, root)
	if err == nil || !strings.Contains(err.Error(), "拒绝在非交互 shell") {
		t.Fatalf("非交互且未给 --yes 应拒绝并给指引，得到: %v", err)
	}
}

// TestImportHelpShortCircuits 校验 §14 帮助路径：--help 不得触发执行
// （不能落到确认闸门/项目校验），help 位置形态不得被当成目标路径。
func TestImportHelpShortCircuits(t *testing.T) {
	a := newImportTestApp(t)
	if err := runImport(t, a, "--help"); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "specrune import") || !strings.Contains(out, "--restore") {
		t.Fatalf("import --help 应打印用法与选项:\n%s", out)
	}
	if strings.Contains(out, "不是 Trellis 项目") {
		t.Fatalf("--help 不得走执行路径:\n%s", out)
	}
	// help 位置形态同样短路，不得把 help 当目标路径。
	a2 := newImportTestApp(t)
	if err := runImport(t, a2, "help"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(importOut(t, a2), "specrune import") {
		t.Fatal("import help 应打印帮助而非当成路径")
	}
}
