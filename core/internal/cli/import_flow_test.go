package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// import 命令的行为面：拒绝非上游目录、全量备份含用户领地、幂等
// 补缺、非受管平台目录零触碰、--restore 回滚（含 --dry-run）。
// 备份/恢复的底层语义在 specrune 包 importbackup_test.go 已覆盖，这里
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

// makeUpstreamProject 造一个上游形态的项目（0.7 线最小集）：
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
	write(".specrune/workflow.md", "# Workflow\n")
	write(".specrune/.version", "0.7.0-beta.3")
	write(".specrune/config.yaml", "session_commit_message: \"x\"\n")
	write(".specrune/tasks/01-01-demo/task.json", `{"id":"01-01-demo","name":"01-01-demo","status":"planning"}`)
	write(".specrune/.gitignore", ".developer\n.runtime/\n")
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

func TestImportRejectsNonUpstreamDir(t *testing.T) {
	a := newImportTestApp(t)
	err := runImport(t, a, "--yes", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "不是上游项目") {
		t.Fatalf("应拒绝非上游目录，得到: %v", err)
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
	entries, _ := os.ReadDir(filepath.Join(root, ".specrune"))
	var backupName string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") {
			backupName = e.Name()
		}
	}
	if backupName == "" {
		t.Fatal("应建立 .backup-* 目录")
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune", backupName, ".specrune/tasks/01-01-demo/task.json")); err != nil {
		t.Fatal("备份应包含用户任务数据")
	}

	// 补缺四件。
	if _, err := os.Stat(filepath.Join(root, ".specrune/.state/snapshots")); err != nil {
		t.Fatal("应补建 .state/snapshots/")
	}
	gi, _ := os.ReadFile(filepath.Join(root, ".specrune/.gitignore"))
	if !strings.Contains(string(gi), ".ralph-state.json") {
		t.Fatalf(".gitignore 应合并入缺失条目:\n%s", gi)
	}
	if _, err := os.Stat(filepath.Join(root, ".gitattributes")); !os.IsNotExist(err) {
		t.Fatal("import 不应再建 .gitattributes（工具不再分发任何规则，req:engineering#legacy-merge-union-removed）")
	}
	dev, _ := os.ReadFile(filepath.Join(root, ".specrune/.developer"))
	if !strings.Contains(string(dev), "name=alice") {
		t.Fatalf(".developer 应写入 alice:\n%s", dev)
	}

	// 非受管平台目录零触碰。
	cursor, _ := os.ReadFile(filepath.Join(root, ".cursor/rules/x.mdc"))
	if string(cursor) != "上游装配的内容" {
		t.Fatal(".cursor 内容不应被改动")
	}

	// 操作日志落盘且与 stdout 同源（抽查关键行）。
	logs, _ := filepath.Glob(filepath.Join(root, ".specrune/.state/import-*.log"))
	if len(logs) != 1 {
		t.Fatalf("应有一个 import 日志文件，得到 %d", len(logs))
	}
	logRaw, _ := os.ReadFile(logs[0])
	if !strings.Contains(string(logRaw), "备份 → ") {
		t.Fatalf("日志应含备份流水:\n%s", logRaw)
	}
}

// TestImportAssemblePresenceGated 钉装配面「存在才装」契约
// （req:engineering#import-assemble-presence-gated）：没用过的平台目录不被
// import 凭空造出；有 .claude 的项目照常装配并键级合并 settings。
func TestImportAssemblePresenceGated(t *testing.T) {
	// a) current 项目无 .claude：不造 .claude/ 与 .agents/。
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)
	if err := runImport(t, a, "--yes", root); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{".claude", ".agents"} {
		if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
			t.Fatalf("无 .claude 的项目 import 后不应产生 %s/", dir)
		}
	}

	// b) 有 .claude 的 current 项目：照常装配，settings 键级合并。
	a2 := newImportTestApp(t)
	root2 := makeUpstreamProject(t)
	if err := os.MkdirAll(filepath.Join(root2, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root2, ".claude/settings.json"),
		[]byte(`{"env":{"MY_KEY":"x"},"model":"opus"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runImport(t, a2, "--yes", root2); err != nil {
		t.Fatal(err)
	}
	cmds, _ := filepath.Glob(filepath.Join(root2, ".claude/commands/specrune-*.md"))
	if len(cmds) == 0 {
		t.Fatal("有 .claude 的项目 import 后应装配 .claude/commands")
	}
	// claude 不消费共享根：只有 .claude 时不得造 .agents/。
	if _, err := os.Stat(filepath.Join(root2, ".agents")); !os.IsNotExist(err) {
		t.Fatal("只有 .claude 的项目 import 后不应产生 .agents/（Claude Code 不扫共享根）")
	}
	raw, err := os.ReadFile(filepath.Join(root2, ".claude/settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("settings.json 应为合法 JSON: %v", err)
	}
	if doc.Env["MY_KEY"] != "x" {
		t.Fatalf("用户自有键应保留:\n%s", raw)
	}
	if doc.Env["CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR"] != "1" {
		t.Fatalf("应补入 CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR:\n%s", raw)
	}

	// c) legacy 路径：迁移完成不得再造 .claude/（也没有任何平台目录时
	// 不装共享技能根）。
	a3 := newImportTestApp(t)
	root3 := makeLegacyProject(t)
	if err := os.RemoveAll(filepath.Join(root3, ".claude")); err != nil {
		t.Fatal(err)
	}
	if err := runImport(t, a3, "--yes", root3); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{".claude", ".agents"} {
		if _, err := os.Stat(filepath.Join(root3, dir)); !os.IsNotExist(err) {
			t.Fatalf("legacy 迁移不得再造 %s/", dir)
		}
	}

	// d) 只有 .pi/ 的项目：pi 面照常装配，共享技能根随 pi 存在，不造 .claude/。
	a4 := newImportTestApp(t)
	root4 := makeUpstreamProject(t)
	if err := os.MkdirAll(filepath.Join(root4, ".pi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runImport(t, a4, "--yes", root4); err != nil {
		t.Fatal(err)
	}
	prompts, _ := filepath.Glob(filepath.Join(root4, ".pi/prompts/specrune-*.md"))
	if len(prompts) == 0 {
		t.Fatal("有 .pi 的项目 import 后应装配 .pi/prompts")
	}
	if _, err := os.Stat(filepath.Join(root4, ".agents/skills")); err != nil {
		t.Fatal("有 .pi 的项目 import 后应有 .agents/skills 共享技能根")
	}
	if _, err := os.Stat(filepath.Join(root4, ".claude")); !os.IsNotExist(err) {
		t.Fatal("只有 .pi 的项目 import 后不应产生 .claude/")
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
	write(".specrune/.developer", "name=insider\ninitialized_at=2026-08-03T10:00:38.675873\n")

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
	dev, _ := os.ReadFile(filepath.Join(root, ".specrune/.developer"))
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
	gi1, _ := os.ReadFile(filepath.Join(root, ".specrune/.gitignore"))

	a2 := newImportTestApp(t)
	if err := runImport(t, a2, "--yes", root); err != nil {
		t.Fatal(err)
	}
	gi2, _ := os.ReadFile(filepath.Join(root, ".specrune/.gitignore"))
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
	entries, _ := os.ReadDir(filepath.Join(root, ".specrune"))
	var backupName string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") {
			backupName = e.Name()
		}
	}

	// 改坏 + 删掉用户数据。
	taskPath := filepath.Join(root, ".specrune/tasks/01-01-demo/task.json")
	if err := os.WriteFile(taskPath, []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, ".specrune/workflow.md")); err != nil {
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
	if _, err := os.Stat(filepath.Join(root, ".specrune/workflow.md")); err != nil {
		t.Fatal("workflow.md 应恢复")
	}
	out := importOut(t, fix)
	if !strings.Contains(out, "恢复完成") {
		t.Fatalf("输出应含恢复完成:\n%s", out)
	}
	// 恢复 = 回到导入前：补缺产物（.state/ 连同全部操作日志、
	// .gitattributes、.developer）随恢复移除——restore 日志文件也一并
	// 消失（fd 写孤儿 inode 无害），尾报告须如实说明。
	if _, err := os.Stat(filepath.Join(root, ".specrune/.state")); !os.IsNotExist(err) {
		t.Fatal("恢复应移除 .state/（detect 判据归零，项目回到可导入）")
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
		if err := os.MkdirAll(filepath.Join(root, ".specrune", name), 0o755); err != nil {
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
	entries, _ := os.ReadDir(filepath.Join(root, ".specrune"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") {
			t.Fatal("--dry-run 不得建立备份目录")
		}
	}
	// 补缺面不落：.state 下只允许操作日志。
	specEntries, _ := os.ReadDir(filepath.Join(root, ".specrune", ".state"))
	for _, e := range specEntries {
		if !strings.HasPrefix(e.Name(), "import-") {
			t.Fatalf("--dry-run 不得补缺，.state/ 里应只有操作日志，发现: %s", e.Name())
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

// TestImportHelpShortCircuits 校验 req:cli-contract#cli-self-discovery-contract 帮助路径：--help 不得触发执行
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
	if strings.Contains(out, "不是上游项目") {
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

// ---------------------------------------------------------------- 旧根迁移

// makeLegacyProject 造一个旧根项目，覆盖 Phase 2 关注的随迁面：
// 内部状态子目录、运行时指针、根规则文件、平台 settings、非受管平台目录。
func makeLegacyProject(t *testing.T) string {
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
	legacy := specrune.LegacyDirWorkflow
	write(legacy+"/workflow.md", "# Workflow\n")
	write(legacy+"/.version", "0.7.0-beta.3")
	write(legacy+"/config.yaml", "session_commit_message: \"x\"\n")
	write(legacy+"/tasks/01-01-demo/task.json", `{"id":"01-01-demo","name":"01-01-demo","status":"planning"}`)
	// 任务清单含旧根前缀的 file 引用：随迁改写面（2026-10-11 补）。
	write(legacy+"/tasks/01-01-demo/implement.jsonl",
		`{"file": "`+legacy+`/spec/backend/disk-format.md", "reason": "`+legacy+` 磁盘格式契约"}`+"\n")
	write(legacy+"/.gitignore", ".developer\n.runtime/\n.specrune/\n")
	write(legacy+"/.specrune/snapshots/keep.json", "{}")
	write(legacy+"/.runtime/sessions/sess-1.json", `{"current_task":"`+legacy+`/tasks/01-01-demo","platform":"opencode"}`)
	write(legacy+"/.developer", "name=inside\n")
	// 一条旧 journal 条目：Phase 3 的 journal → 记录转换面。
	write(legacy+"/workspace/inside/journal-1.md",
		"\n## Session 1: 旧会话\n<!-- "+specrune.LegacyJournalMarker+" v=2 fp=deadbeefdeadbeef -->\n\n"+
			"**Date**: 2026-10-01\n**Task**: 旧任务\n**Branch**: `master`\n\n"+
			"### Summary\n\n旧摘要正文。\n\n### Git Commits\n\n(No commits - planning session)\n\n"+
			"### Status\n\n[OK] **Completed**\n")
	write(".gitattributes", legacy+"/workspace/*/journal-*.md merge=union\n")
	write(".gitignore", legacy+"/tmp/\n")
	write(".claude/settings.json", `{"env":{"NOTE":"see `+legacy+`/workflow.md"}}`)
	write(".cursor/rules/x.mdc", "上游装配的内容")
	return root
}

func findBackupName(t *testing.T, root string) string {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(root, ".specrune"))
	name := ""
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") {
			name = e.Name()
		}
	}
	if name == "" {
		t.Fatal("应建立备份目录")
	}
	return name
}

func TestImportLegacyMigration(t *testing.T) {
	a := newImportTestApp(t)
	root := makeLegacyProject(t)

	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	for _, want := range []string{"迁移（" + specrune.LegacyDirWorkflow + " → " + specrune.DirWorkflow + "）", "结构化搬迁", "随迁改写", "迁移完成"} {
		if !strings.Contains(out, want) {
			t.Fatalf("输出应含 %q:\n%s", want, out)
		}
	}

	// 旧根消失、新根就位。
	if _, err := os.Stat(filepath.Join(root, specrune.LegacyDirWorkflow)); !os.IsNotExist(err) {
		t.Fatal("旧根应已被搬迁")
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune/workflow.md")); err != nil {
		t.Fatal("workflow.md 应已迁到 .specrune")
	}
	// 内部状态子目录改名 .state。
	if _, err := os.Stat(filepath.Join(root, ".specrune/.state/snapshots/keep.json")); err != nil {
		t.Fatal("旧内部子目录 .specrune 应改名 .state")
	}
	// 备份落在新根下且含旧根整树。
	backupName := findBackupName(t, root)
	if _, err := os.Stat(filepath.Join(root, ".specrune", backupName, specrune.LegacyDirWorkflow, "workflow.md")); err != nil {
		t.Fatal("备份应含旧根整树")
	}
	// 根 .gitattributes 的已废弃 journal 归并规则被撤除；文件仅含该规则 → 整体删除。
	if _, err := os.Stat(filepath.Join(root, ".gitattributes")); !os.IsNotExist(err) {
		t.Fatal("只含已废弃 journal 归并规则的 .gitattributes 应被删除")
	}
	// 任务清单的旧根前缀被改写（上下文注入按 file 找 spec，死路径=静默失效）。
	mj, err := os.ReadFile(filepath.Join(root, ".specrune/tasks/01-01-demo/implement.jsonl"))
	if err != nil {
		t.Fatal("implement.jsonl 应已随任务树迁到 .specrune")
	}
	if !strings.Contains(string(mj), `"file": ".specrune/spec/backend/disk-format.md"`) {
		t.Fatalf("清单 file 应改写为新根前缀:\n%s", mj)
	}
	if strings.Contains(string(mj), specrune.LegacyDirWorkflow+"/") {
		t.Fatalf("清单不应残留旧根前缀:\n%s", mj)
	}
	// 行为锁：token 替换不分字段——reason 内的旧根叙述随之换为现根
	//（显式契约，防未来被当 bug「修复」；见 engineering #import-migration-fixes）。
	if !strings.Contains(string(mj), `.specrune 磁盘格式契约`) {
		t.Fatalf("reason 内 token 应一并替换:\n%s", mj)
	}
	// 根 .gitignore 改写。
	gi, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if !strings.Contains(string(gi), ".specrune/tmp/") || strings.Contains(string(gi), specrune.LegacyDirWorkflow+"/tmp") {
		t.Fatalf(".gitignore 的旧根引用应改写:\n%s", gi)
	}
	// 内部 .gitignore 的旧内部目录行改为 .state/。
	igi, _ := os.ReadFile(filepath.Join(root, ".specrune/.gitignore"))
	if !strings.Contains(string(igi), ".state/") || strings.Contains(string(igi), ".specrune/") {
		t.Fatalf("内部 .gitignore 应把 .specrune/ 改为 .state/:\n%s", igi)
	}
	// 运行时指针改写。
	rt, _ := os.ReadFile(filepath.Join(root, ".specrune/.runtime/sessions/sess-1.json"))
	if !strings.Contains(string(rt), ".specrune/tasks/01-01-demo") || strings.Contains(string(rt), specrune.LegacyDirWorkflow) {
		t.Fatalf("运行时指针应改写为 .specrune:\n%s", rt)
	}
	// 平台 settings 内引用改写。
	cs, _ := os.ReadFile(filepath.Join(root, ".claude/settings.json"))
	if !strings.Contains(string(cs), ".specrune/workflow.md") {
		t.Fatalf("平台 settings 的旧根引用应改写:\n%s", cs)
	}
	// 非受管平台零触碰。
	cursor, _ := os.ReadFile(filepath.Join(root, ".cursor/rules/x.mdc"))
	if string(cursor) != "上游装配的内容" {
		t.Fatal(".cursor 不应被改动")
	}
}

func TestImportLegacyDryRun(t *testing.T) {
	a := newImportTestApp(t)
	root := makeLegacyProject(t)
	if err := runImport(t, a, "--dry-run", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "已按 --dry-run 停止") || !strings.Contains(out, "将搬迁的树") {
		t.Fatalf("输出应报告将搬迁的树并停止:\n%s", out)
	}
	if !strings.Contains(out, "将转换 1 条 journal 记录；将跳过 0 个坏块") {
		t.Fatalf("输出应报告 journal 转换预览:\n%s", out)
	}
	// 未落盘：旧根原样、无 .specrune、无备份。
	if _, err := os.Stat(filepath.Join(root, specrune.LegacyDirWorkflow, "workflow.md")); err != nil {
		t.Fatal("--dry-run 不得搬迁旧根")
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(err) {
		t.Fatal("--dry-run 不得创建 .specrune")
	}
	ga, _ := os.ReadFile(filepath.Join(root, ".gitattributes"))
	if !strings.Contains(string(ga), specrune.LegacyDirWorkflow+"/workspace") {
		t.Fatalf("--dry-run 不得改写 .gitattributes:\n%s", ga)
	}
}

// TestImportLegacyConvertsJournal 钉 Phase 3 的 CLI 编排：import 旧根时
// journal 被逐块转成记录、源 journal 移除、报告含转换与移除流水，且
// 第二次 import（已无旧根）不再转换。
func TestImportLegacyConvertsJournal(t *testing.T) {
	a := newImportTestApp(t)
	root := makeLegacyProject(t)
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "journal → 记录转换") || !strings.Contains(out, "转换 1 条记录") {
		t.Fatalf("输出应报告 journal 转换:\n%s", out)
	}
	if !strings.Contains(out, "移除源 journal → .specrune/workspace/inside/journal-1.md") {
		t.Fatalf("输出应报告源 journal 移除:\n%s", out)
	}

	recs, _ := filepath.Glob(filepath.Join(root, ".specrune/sessions/*.md"))
	if len(recs) != 1 {
		t.Fatalf("应迁移出 1 条记录，实际 %d: %v", len(recs), recs)
	}
	raw, _ := os.ReadFile(recs[0])
	if !strings.Contains(string(raw), "legacy_source: inside|1|0") {
		t.Fatalf("记录应带来源键:\n%s", raw)
	}
	if !strings.Contains(strings.ReplaceAll(string(raw), "\r\n", "\n"), "## Session 1: 旧会话") {
		t.Fatalf("记录正文应逐字保留源块:\n%s", raw)
	}
	// 源 journal 原件必须在全量备份里（AC5「仅存于 .backup-*」）——移除源文件
	// 的安全前提，否则「迁移」变成不可回滚的数据丢失。
	backupName := findBackupName(t, root)
	if _, err := os.Stat(filepath.Join(root, ".specrune", backupName, specrune.LegacyDirWorkflow, "workspace/inside/journal-1.md")); err != nil {
		t.Fatalf("源 journal 原件应在全量备份中: %v", err)
	}
	// 源 journal 已移除，工作区不留旧格式。
	if _, err := os.Stat(filepath.Join(root, ".specrune/workspace/inside/journal-1.md")); !os.IsNotExist(err) {
		t.Fatal("源 journal 应已移除")
	}

	// 第二次 import：已无旧根 → 补缺路径，不再转换、记录数不变。
	a2 := newImportTestApp(t)
	if err := runImport(t, a2, "--yes", root); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(importOut(t, a2), "journal → 记录转换") {
		t.Fatalf("第二次 import 不应再转换:\n%s", importOut(t, a2))
	}
	recs2, _ := filepath.Glob(filepath.Join(root, ".specrune/sessions/*.md"))
	if len(recs2) != len(recs) {
		t.Fatalf("第二次 import 不应新增记录: %d → %d", len(recs), len(recs2))
	}
}

func TestImportLegacyRestore(t *testing.T) {
	a := newImportTestApp(t)
	root := makeLegacyProject(t)
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	backupName := findBackupName(t, root)

	fix := newImportTestApp(t)
	if err := runImport(t, fix, "--restore", "--yes", "--backup", backupName, root); err != nil {
		t.Fatal(err)
	}
	// 旧根整树回拷。
	if _, err := os.Stat(filepath.Join(root, specrune.LegacyDirWorkflow, "workflow.md")); err != nil {
		t.Fatal("旧根应恢复")
	}
	if _, err := os.Stat(filepath.Join(root, specrune.LegacyDirWorkflow, ".specrune/snapshots/keep.json")); err != nil {
		t.Fatal("旧内部状态应恢复")
	}
	// .specrune 搬迁产物移除（备份目录保留）。
	if _, err := os.Stat(filepath.Join(root, ".specrune/workflow.md")); !os.IsNotExist(err) {
		t.Fatal("搬迁后的 .specrune 内容应移除")
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune/.state")); !os.IsNotExist(err) {
		t.Fatal(".state 应随恢复移除")
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune", backupName)); err != nil {
		t.Fatal("备份目录应保留")
	}
	// 根规则文件回滚到旧引用。
	ga, _ := os.ReadFile(filepath.Join(root, ".gitattributes"))
	if !strings.Contains(string(ga), specrune.LegacyDirWorkflow+"/workspace") {
		t.Fatalf(".gitattributes 应回滚:\n%s", ga)
	}
	if _, err := os.Stat(filepath.Join(root, specrune.LegacyDirWorkflow, ".gitignore")); err != nil {
		t.Fatal("旧根 .gitignore 应恢复")
	}
}

// TestImportCurrentConvertsLegacyJournal 钉 Phase 4：已是 `.specrune` 的仓库
// （本仓及任何硬切后尚未迁移历史的仓库）跑 import 也把遗留 journal 转成记录。
//
// 这是「转换只挂在旧根路径就不会触发」的缺口回归：读侧已只读记录，若这条路径
// 不转换，`.specrune/workspace` 里的历史将永远不可见。
func TestImportCurrentConvertsLegacyJournal(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)
	// 补一条遗留 journal（已是 .specrune 根，没有旧根）。
	journalDir := filepath.Join(root, ".specrune", "workspace", "alice")
	if err := os.MkdirAll(journalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	journal := "\n## Session 1: 遗留会话\n**Date**: 2026-10-01\n**Task**: 旧任务\n" +
		"**Branch**: `master`\n\n### Summary\n\n旧摘要。\n\n### Status\n\n[OK] **Completed**\n"
	if err := os.WriteFile(filepath.Join(journalDir, "journal-1.md"), []byte(journal), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "journal → 记录转换") || !strings.Contains(out, "转换 1 条记录") {
		t.Fatalf("已 .specrune 仓库也应报告 journal 转换:\n%s", out)
	}
	recs, _ := filepath.Glob(filepath.Join(root, ".specrune/sessions/*.md"))
	if len(recs) != 1 {
		t.Fatalf("应转换出 1 条记录，实际 %d: %v", len(recs), recs)
	}
	raw, _ := os.ReadFile(recs[0])
	if !strings.Contains(string(raw), "legacy_source: alice|1|0") {
		t.Fatalf("记录应带来源键:\n%s", raw)
	}
	// 源 journal 移除（原件在全量备份中）。
	if _, err := os.Stat(filepath.Join(journalDir, "journal-1.md")); !os.IsNotExist(err) {
		t.Fatal("源 journal 应已移除")
	}
	backupName := findBackupName(t, root)
	if _, err := os.Stat(filepath.Join(root, ".specrune", backupName,
		".specrune/workspace/alice/journal-1.md")); err != nil {
		t.Fatalf("源 journal 原件应在全量备份中: %v", err)
	}
}

// TestImportCurrentDryRunPreviewsJournalConversion dry-run 也要预览将转换的条数，
// 不落盘。
func TestImportCurrentDryRunPreviewsJournalConversion(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)
	journalDir := filepath.Join(root, ".specrune", "workspace", "alice")
	if err := os.MkdirAll(journalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	journal := "\n## Session 1: 遗留会话\n**Date**: 2026-10-01\n\n### Status\n\n[OK] **Completed**\n"
	if err := os.WriteFile(filepath.Join(journalDir, "journal-1.md"), []byte(journal), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := runImport(t, a, "--dry-run", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "将转换 1 条遗留 journal 记录") {
		t.Fatalf("dry-run 应预览将转换条数:\n%s", out)
	}
	// 未落盘：记录目录为空、源 journal 原样。
	if recs, _ := filepath.Glob(filepath.Join(root, ".specrune/sessions/*.md")); len(recs) != 0 {
		t.Fatalf("dry-run 不得落记录，实际 %v", recs)
	}
	if _, err := os.Stat(filepath.Join(journalDir, "journal-1.md")); err != nil {
		t.Fatal("dry-run 不得移除源 journal")
	}
}

// TestImportCurrentConversionIdempotent 重复 import 不新增/不改写记录，且
// 第二次无遗留 journal 时不再报告转换段。
func TestImportCurrentConversionIdempotent(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)
	journalDir := filepath.Join(root, ".specrune", "workspace", "alice")
	if err := os.MkdirAll(journalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	journal := "\n## Session 1: 幂等会话\n**Date**: 2026-10-01\n\n### Status\n\n[OK] **Completed**\n"
	if err := os.WriteFile(filepath.Join(journalDir, "journal-1.md"), []byte(journal), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	recs1, _ := filepath.Glob(filepath.Join(root, ".specrune/sessions/*.md"))
	if len(recs1) != 1 {
		t.Fatalf("首次应转换 1 条，实际 %d", len(recs1))
	}

	a2 := newImportTestApp(t)
	if err := runImport(t, a2, "--yes", root); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(importOut(t, a2), "journal → 记录转换") {
		t.Fatalf("第二次无遗留 journal，不该再报告转换段:\n%s", importOut(t, a2))
	}
	recs2, _ := filepath.Glob(filepath.Join(root, ".specrune/sessions/*.md"))
	if len(recs2) != len(recs1) {
		t.Fatalf("重复 import 不应新增记录: %d → %d", len(recs1), len(recs2))
	}
}

func TestImportLegacyMergeExistingSpecrune(t *testing.T) {
	a := newImportTestApp(t)
	root := makeLegacyProject(t)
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
	write(".specrune/workflow.md", "# Existing\n")
	write(".specrune/only-here.txt", "keep\n")

	if err := runImport(t, a, "--yes", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "合并既有 .specrune") {
		t.Fatalf("合并场景应如实报告:\n%s", out)
	}
	if !strings.Contains(out, "冲突（保留既有 .specrune 版本，来源原件见备份）→ "+specrune.LegacyDirWorkflow+"/workflow.md") {
		t.Fatalf("冲突条目应逐条报告（req:engineering#import-existing-merge）:\n%s", out)
	}
	// 目标已有的 workflow.md 不被覆盖。
	wf, _ := os.ReadFile(filepath.Join(root, ".specrune/workflow.md"))
	if string(wf) != "# Existing\n" {
		t.Fatalf("既有 .specrune/workflow.md 不应被覆盖，得到:\n%s", wf)
	}
	// 既有独有文件保留。
	if _, err := os.Stat(filepath.Join(root, ".specrune/only-here.txt")); err != nil {
		t.Fatal("既有独有文件应保留")
	}
	// 非冲突条目迁入。
	if _, err := os.Stat(filepath.Join(root, ".specrune/tasks/01-01-demo/task.json")); err != nil {
		t.Fatal("非冲突条目应搬入 .specrune")
	}
	// 旧根清空删除。
	if _, err := os.Stat(filepath.Join(root, specrune.LegacyDirWorkflow)); !os.IsNotExist(err) {
		t.Fatal("合并后旧根应清空删除")
	}
}

// TestImportLegacyIdempotent 钉幂等：已是 .specrune 且无旧根 → 只补缺，
// 不搬迁、不再建迁移备份。
func TestImportLegacyIdempotent(t *testing.T) {
	a := newImportTestApp(t)
	root := makeLegacyProject(t)
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	// 第二次：已无旧根，应走补缺路径。
	a2 := newImportTestApp(t)
	if err := runImport(t, a2, "--yes", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a2)
	if strings.Contains(out, "结构化搬迁") {
		t.Fatalf("第二次导入不应再搬迁:\n%s", out)
	}
	if !strings.Contains(out, "导入完成") {
		t.Fatalf("第二次应走补缺并完成:\n%s", out)
	}
}

// TestImportLegacyHelpContract 钉 help 契约已从「既有文件一律不动」改为
// 结构化搬迁说明。
func TestImportLegacyHelpContract(t *testing.T) {
	a := newImportTestApp(t)
	if err := runImport(t, a, "--help"); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "结构化搬迁") || !strings.Contains(out, "将搬迁的树") {
		t.Fatalf("help 应说明结构化搬迁与 dry-run 报告:\n%s", out)
	}
	if strings.Contains(out, "既有文件一律不动") {
		t.Fatalf("旧的「既有文件一律不动」契约应已删除:\n%s", out)
	}
}

// ------------------------------------------------------------ 版本戳改写

// importVersionApp 造一个「真实发布版」的测试 App：App.Version 决定 import
// 收尾写进 .version 的值，必须显式给定，不能用脚手架默认值。
func importVersionApp(t *testing.T, version string) *App {
	t.Helper()
	a := newImportTestApp(t)
	a.Version = version
	return a
}

func readVersionFile(t *testing.T, root, workflowDir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workflowDir), ".version"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func writeVersionFile(t *testing.T, root, workflowDir, ver string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(workflowDir), ".version")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(ver), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestImportWritesOwnVersion 覆盖验收 1：新根上游版本被改写成 CLI 构建版本，
// 文件恰好无结尾换行，日志留下上游 origination（改写后磁盘上已读不到）。
func TestImportWritesOwnVersion(t *testing.T) {
	root := makeUpstreamProject(t)
	writeVersionFile(t, root, ".specrune", "v0.6.6-26-g98948c1")

	a := importVersionApp(t, "v0.7.1")
	if err := runImport(t, a, "--yes", root); err != nil {
		t.Fatal(err)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.7.1" {
		t.Fatalf(".version 应恰为 v0.7.1（无结尾换行），得到 %q", got)
	}
	if out := importOut(t, a); !strings.Contains(out, "版本 → v0.6.6-26-g98948c1 → v0.7.1（SpecRune）") {
		t.Fatalf("日志应含上游 → SpecRune 的版本行:\n%s", out)
	}
}

// TestImportLegacyWritesOwnVersion 覆盖验收 2：旧根（旧根 `.version`）同样被
// 改写成 CLI 构建版本，且日志保留「旧版本：<上游>」。
func TestImportLegacyWritesOwnVersion(t *testing.T) {
	root := makeLegacyProject(t)
	writeVersionFile(t, root, specrune.LegacyDirWorkflow, "v0.5.3")

	a := importVersionApp(t, "v0.7.1")
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.7.1" {
		t.Fatalf(".version 应恰为 v0.7.1，得到 %q", got)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "旧版本：v0.5.3") {
		t.Fatalf("日志应保留旧版本:\n%s", out)
	}
	if !strings.Contains(out, "版本 → v0.5.3 → v0.7.1（SpecRune）") {
		t.Fatalf("日志应含旧版本 → SpecRune 的版本行:\n%s", out)
	}
}

// TestImportForcesVersionRewrite 覆盖验收 3：上游版本号比 CLI 高也照样改写，
// 不报错、不要求旗标（与 update 的降级闸门刻意不同——两边版本不在同一坐标系）。
func TestImportForcesVersionRewrite(t *testing.T) {
	root := makeUpstreamProject(t)
	writeVersionFile(t, root, ".specrune", "v9.9.9")

	a := importVersionApp(t, "v0.7.1")
	if err := runImport(t, a, "--yes", root); err != nil {
		t.Fatalf("不得因上游版本更高而拒绝: %v", err)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.7.1" {
		t.Fatalf("高版本号也应被改写为 v0.7.1，得到 %q", got)
	}
}

// TestImportDevBuildKeepsUpstreamVersion 覆盖验收 4：开发构建不写 .version，
// 保持上游值；重复 import 仍不写。
func TestImportDevBuildKeepsUpstreamVersion(t *testing.T) {
	root := makeUpstreamProject(t)
	writeVersionFile(t, root, ".specrune", "v0.6.6-26-g98948c1")

	a := importVersionApp(t, "0.1.0-dev")
	if err := runImport(t, a, "--yes", root); err != nil {
		t.Fatal(err)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.6.6-26-g98948c1" {
		t.Fatalf("开发构建不得改写 .version，得到 %q", got)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "跳过 → .version（工具版本是开发构建 0.1.0-dev，保留上游 v0.6.6-26-g98948c1）") {
		t.Fatalf("日志应含跳过原因:\n%s", out)
	}

	a2 := importVersionApp(t, "0.1.0-dev")
	if err := runImport(t, a2, "--yes", root); err != nil {
		t.Fatal(err)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.6.6-26-g98948c1" {
		t.Fatalf("重复 import 仍不得改写 .version，得到 %q", got)
	}
}

// TestImportDryRunPreviewsVersion 覆盖验收 5：dry-run 打印将写入的版本（含开发
// 构建跳过判定），磁盘上的 .version 保持不变。
func TestImportDryRunPreviewsVersion(t *testing.T) {
	root := makeUpstreamProject(t)
	writeVersionFile(t, root, ".specrune", "v0.6.6-26-g98948c1")

	a := importVersionApp(t, "v0.7.1")
	if err := runImport(t, a, "--dry-run", root); err != nil {
		t.Fatal(err)
	}
	if out := importOut(t, a); !strings.Contains(out, "将改写 .version：v0.6.6-26-g98948c1 → v0.7.1（SpecRune）") {
		t.Fatalf("dry-run 应预览将写入的版本:\n%s", out)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.6.6-26-g98948c1" {
		t.Fatalf("dry-run 不得落盘，得到 %q", got)
	}

	// 开发构建：预览「将跳过」，同样不落盘。
	dev := importVersionApp(t, "0.1.0-dev")
	if err := runImport(t, dev, "--dry-run", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, dev)
	if !strings.Contains(out, "将跳过 .version（工具版本是开发构建 0.1.0-dev，保留上游 v0.6.6-26-g98948c1）") {
		t.Fatalf("dry-run 应预览开发构建跳过:\n%s", out)
	}
	if strings.Contains(out, "将改写 .version") {
		t.Fatalf("开发构建不应预告改写:\n%s", out)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.6.6-26-g98948c1" {
		t.Fatalf("开发构建 dry-run 不得落盘，得到 %q", got)
	}
}

// TestImportRestoreRestoresUpstreamVersion 覆盖验收 6：import --restore 之后
// .version 回到备份里的上游版本（恢复语义 = 回到导入前）。
func TestImportRestoreRestoresUpstreamVersion(t *testing.T) {
	root := makeUpstreamProject(t)
	writeVersionFile(t, root, ".specrune", "v0.6.6-26-g98948c1")

	a := importVersionApp(t, "v0.7.1")
	if err := runImport(t, a, "--yes", root); err != nil {
		t.Fatal(err)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.7.1" {
		t.Fatalf("导入后 .version 应为 v0.7.1，得到 %q", got)
	}
	backupName := findBackupName(t, root)

	fix := importVersionApp(t, "v0.7.1")
	if err := runImport(t, fix, "--restore", "--yes", "--backup", backupName, root); err != nil {
		t.Fatal(err)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.6.6-26-g98948c1" {
		t.Fatalf("恢复后 .version 应回到上游版本，得到 %q", got)
	}
}

// TestImportVersionRewriteIdempotent 覆盖验收 7：已是 a.Version 时不产生
// 「已改写」的噪声，重复 import 只有一行「保持」，不出现第二行版本改写。
func TestImportVersionRewriteIdempotent(t *testing.T) {
	root := makeUpstreamProject(t)

	if err := runImport(t, importVersionApp(t, "v0.7.1"), "--yes", root); err != nil {
		t.Fatal(err)
	}
	a2 := importVersionApp(t, "v0.7.1")
	if err := runImport(t, a2, "--yes", root); err != nil {
		t.Fatal(err)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.7.1" {
		t.Fatalf(".version 应保持 v0.7.1，得到 %q", got)
	}
	out := importOut(t, a2)
	if strings.Contains(out, "版本 → ") {
		t.Fatalf("已是 SpecRune 版本时不该报版本改写:\n%s", out)
	}
	if !strings.Contains(out, "保持 → .version（已是 SpecRune 版本 v0.7.1，无需改写）") {
		t.Fatalf("应报告保持而非改写:\n%s", out)
	}
	if n := strings.Count(out, ".version（已经是"); n > 0 {
		t.Fatalf("不应出现误导性措辞:\n%s", out)
	}
}

// TestImportHelpMentionsVersionRewrite 钉 R5 的 help 面：用户能从帮助里知道
// import 会改写 .version、且开发构建例外。
func TestImportHelpMentionsVersionRewrite(t *testing.T) {
	a := newImportTestApp(t)
	if err := runImport(t, a, "--help"); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "收尾把 .specrune/.version 改写成本次构建的 SpecRune 版本") {
		t.Fatalf("help 应说明版本改写语义:\n%s", out)
	}
	if !strings.Contains(out, "-dev") {
		t.Fatalf("help 应说明开发构建例外:\n%s", out)
	}
}

// TestImportLegacyVersionBeforeReadsLegacyRoot 钉 before 的来源：旧根路径必须从
// 旧根 `.version` 取值（那是上游真值），不能读迁移后的 `.specrune/.version`
// 或迁移前不存在的目标文件。这里让新根已有 `.specrune`（合并场景），并给两侧
// 不同版本，确认导入前的「旧版本」行与改写行都说的是旧根值。
func TestImportLegacyVersionBeforeTracksLegacyRoot(t *testing.T) {
	root := makeLegacyProject(t)
	writeVersionFile(t, root, specrune.LegacyDirWorkflow, "v0.5.3")
	// 合并场景：既有 .specrune 有自己的版本，与旧根不同。
	writeVersionFile(t, root, ".specrune", "v0.4.0")

	a := importVersionApp(t, "v0.7.1")
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "旧版本：v0.5.3") {
		t.Fatalf("旧版本应来自旧根 .version:\n%s", out)
	}
	if !strings.Contains(out, "既有 .specrune 版本：v0.4.0") {
		t.Fatalf("合并场景应如实报出既有 .specrune 版本:\n%s", out)
	}
	if !strings.Contains(out, "合并既有 .specrune 的 .version：既有 v0.4.0（旧根 v0.5.3 见备份）") {
		t.Fatalf("合并改写行应标出「旧根值见备份」而非冒充磁盘值:\n%s", out)
	}
	if got := readVersionFile(t, root, ".specrune"); got != "v0.7.1" {
		t.Fatalf(".version 应改写为 v0.7.1，得到 %q", got)
	}
}

// TestImportVersionWriteFailureIsVisible 钉写失败不静默：版本戳写不进去时，
// 日志与完成面都须明说「仍未改写」，否则「导入成功」会掩盖版本戳还停在上游、
// 下次 update 重做迁移的后果。
func TestImportVersionWriteFailureIsVisible(t *testing.T) {
	root := makeUpstreamProject(t)
	writeVersionFile(t, root, ".specrune", "v0.6.6-26-g98948c1")

	// 占位目录让原子写入的 rename 必失败，同时保留「上游值可读」的场景
	// （直接删掉 .version 会让上游值读成未知，测不到真正要说的那句话）。
	verPath := filepath.Join(root, ".specrune", ".version")
	if err := os.Remove(verPath); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(verPath, "blocked"), 0o755); err != nil {
		t.Fatal(err)
	}

	a := importVersionApp(t, "v0.7.1")
	if err := runImport(t, a, "--yes", root); err != nil {
		t.Fatalf("写失败不得中断 import: %v", err)
	}
	out := importOut(t, a)
	if !strings.Contains(out, "失败/锁定 → .version") {
		t.Fatalf("写失败应记流水:\n%s", out)
	}
	if !strings.Contains(out, "版本戳未改写") {
		t.Fatalf("完成面应点明版本戳未改写:\n%s", out)
	}
}
