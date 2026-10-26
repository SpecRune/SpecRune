package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// import 对上游遗留 `.specrune/scripts` 与 `.specrune/workspace` 的清理面
// （10-26-import-drop-legacy-scripts-workspace）。trellis 包内的清理函数语义由
// legacyroot_test.go 覆盖；这里只测 CLI 编排：接线顺序（转换之后、补缺/装配
// 之内）、日志逐条报告、坏块保护、幂等、--dry-run 预览与 restore 回拷。

// makeUpstreamProjectWithLegacyDirs 在上游新根项目上铺两份遗留目录。
func makeUpstreamProjectWithLegacyDirs(t *testing.T) string {
	t.Helper()
	root := makeUpstreamProject(t)
	writeImportFile(t, root, ".specrune/scripts/task.py", "print('upstream runtime')\n")
	writeImportFile(t, root, ".specrune/workspace/index.md", "# Workspace\n")
	writeImportFile(t, root, ".specrune/workspace/alice/index.md", "# alice\n")
	writeImportFile(t, root, ".specrune/workspace/alice/journal-1.md",
		"\n## Session 1: 遗留会话\n**Date**: 2026-10-01\n\n### Status\n\n[OK] **Completed**\n")
	return root
}

func writeImportFile(t *testing.T, root, rel, content string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// importCleanupLines 取流水里的全部「清理 → 」行。
func importCleanupLines(out string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "清理 → ") {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

// TestImportDropsLegacyScriptsAndWorkspace 是 AC1：新根夹具里两处存在 → import 后
// 两者都不在磁盘上、sessions/ 有转换出的记录、日志含两条「清理 → 」行。
func TestImportDropsLegacyScriptsAndWorkspace(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProjectWithLegacyDirs(t)

	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{".specrune/scripts", ".specrune/workspace"} {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Errorf("%s 应已整树删除，stat err=%v", gone, err)
		}
	}
	recs, _ := filepath.Glob(filepath.Join(root, ".specrune/sessions/*.md"))
	if len(recs) != 1 {
		t.Fatalf("journal 应已转换为 1 条记录，实际 %d: %v", len(recs), recs)
	}

	lines := importCleanupLines(importOut(t, a))
	for _, want := range []string{"清理 → .specrune/scripts", "清理 → .specrune/workspace"} {
		found := false
		for _, l := range lines {
			if l == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("日志缺少 %q，实际 %v", want, lines)
		}
	}
	// 转换必须先于 workspace 删除：源 journal 的移除行也在。
	if out := importOut(t, a); !strings.Contains(out, "移除源 journal → .specrune/workspace/alice/journal-1.md") {
		t.Fatalf("应先转换再删 workspace:\n%s", out)
	}
}

// TestImportLegacyDropsLegacyScriptsAndWorkspace 覆盖旧根迁移路径：`.trellis/scripts`
// 与 `.trellis/workspace` 随搬迁落到 `.specrune/` 之后同样被清掉。
func TestImportLegacyDropsLegacyScriptsAndWorkspace(t *testing.T) {
	a := newImportTestApp(t)
	root := makeLegacyProject(t)
	writeImportFile(t, root, ".trellis/scripts/task.py", "print('upstream runtime')\n")
	writeImportFile(t, root, ".trellis/workspace/index.md", "# Workspace\n")

	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{".specrune/scripts", ".specrune/workspace"} {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Errorf("%s 应已整树删除，stat err=%v", gone, err)
		}
	}
	lines := importCleanupLines(importOut(t, a))
	if len(lines) != 2 {
		t.Fatalf("旧根迁移也应逐条报告两处清理，实际 %v", lines)
	}
}

// TestImportCleanupIsIdempotent 是 AC2：同一夹具追加两处目录再跑一次 → 不报错、
// 不重建，日志没有对应的「清理」行（目录被重建后随即被删也算幂等）。
func TestImportCleanupIsIdempotent(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProjectWithLegacyDirs(t)
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}

	writeImportFile(t, root, ".specrune/scripts/task.py", "print('again')\n")
	writeImportFile(t, root, ".specrune/workspace/alice/index.md", "# alice\n")

	a2 := newImportTestApp(t)
	if err := runImport(t, a2, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a2)
	for _, gone := range []string{".specrune/scripts", ".specrune/workspace"} {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Errorf("%s 不应在第二次 import 后存活（importEnsureDirs 不得复活 workspace）", gone)
		}
	}

	// 第三次：两处都不在 → 零噪声。
	a3 := newImportTestApp(t)
	if err := runImport(t, a3, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	if lines := importCleanupLines(importOut(t, a3)); len(lines) != 0 {
		t.Fatalf("目录不在时不得产生清理日志，实际 %v", lines)
	}
	if strings.Contains(importOut(t, a3), "失败/锁定") {
		t.Fatalf("幂等 import 不应有失败项:\n%s", importOut(t, a3))
	}
	_ = out
}

// TestImportRetainsWorkspaceOnBadBlocks 是 AC3：坏块夹具 —— 源 journal 仍在、
// 日志同时出现「保留源 journal」与「workspace 已保留未删除」，scripts 照常删。
func TestImportRetainsWorkspaceOnBadBlocks(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProject(t)
	writeImportFile(t, root, ".specrune/scripts/task.py", "x\n")
	writeImportFile(t, root, ".specrune/workspace/alice/journal-1.md",
		"\n## Session 0: 编号为零\n**Date**: 2026-10-01\n\n### Status\n\n[OK] **Completed**\n")

	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	badJournal := filepath.Join(root, ".specrune/workspace/alice/journal-1.md")
	if _, err := os.Stat(badJournal); err != nil {
		t.Fatalf("含坏块的源 journal 必须保留: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".specrune/scripts")); !os.IsNotExist(err) {
		t.Error("scripts 与 workspace 互不牵连，应照常删除")
	}
	for _, want := range []string{"保留源 journal → .specrune/workspace/alice/journal-1.md", "已保留未删除"} {
		if !strings.Contains(out, want) {
			t.Fatalf("输出应含 %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "清理 → .specrune/workspace") {
		t.Fatalf("保留时不得报告 workspace 已清理:\n%s", out)
	}
	if lines := importCleanupLines(out); len(lines) != 1 || lines[0] != "清理 → .specrune/scripts" {
		t.Fatalf("只应有 scripts 一条清理行，实际 %v", lines)
	}
}

// TestImportRestoreBringsBackScripts 是 AC4：import 删了 scripts，restore 从全量
// 备份回拷到原位、内容一致。
func TestImportRestoreBringsBackScripts(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProjectWithLegacyDirs(t)
	const body = "print('upstream runtime')\n"
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	backupName := findBackupName(t, root)
	if _, err := os.Stat(filepath.Join(root, ".specrune/scripts")); !os.IsNotExist(err) {
		t.Fatal("import 后 scripts 应已删除")
	}

	fix := newImportTestApp(t)
	if err := runImport(t, fix, "--restore", "--yes", "--backup", backupName, root); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, ".specrune/scripts/task.py"))
	if err != nil {
		t.Fatalf("restore 应把 scripts 回拷到原位: %v", err)
	}
	if string(got) != body {
		t.Fatalf("回拷内容应一致，得到 %q", got)
	}
}

// TestImportDryRunPreviewsLegacyDirs 是 AC5：--dry-run 打印将删除的两处，
// 磁盘上两者都还在（新根与旧根两条路径同形）。
func TestImportDryRunPreviewsLegacyDirs(t *testing.T) {
	t.Run("current", func(t *testing.T) {
		a := newImportTestApp(t)
		root := makeUpstreamProjectWithLegacyDirs(t)
		if err := runImport(t, a, "--dry-run", root); err != nil {
			t.Fatal(err)
		}
		out := importOut(t, a)
		for _, want := range []string{".specrune/scripts/（直接删除）", ".specrune/workspace/（journal 转换后删除"} {
			if !strings.Contains(out, want) {
				t.Fatalf("dry-run 应预览 %q:\n%s", want, out)
			}
		}
		for _, kept := range []string{".specrune/scripts/task.py", ".specrune/workspace/alice/journal-1.md"} {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(kept))); err != nil {
				t.Fatalf("dry-run 不得删除 %s: %v", kept, err)
			}
		}
	})

	t.Run("legacy", func(t *testing.T) {
		a := newImportTestApp(t)
		root := makeLegacyProject(t)
		writeImportFile(t, root, ".trellis/scripts/task.py", "x\n")
		if err := runImport(t, a, "--dry-run", root); err != nil {
			t.Fatal(err)
		}
		if out := importOut(t, a); !strings.Contains(out, ".specrune/scripts/（直接删除）") ||
			!strings.Contains(out, ".specrune/workspace/（journal 转换后删除") {
			t.Fatalf("旧根 dry-run 应按迁移后落点预览两处:\n%s", out)
		}
		if _, err := os.Stat(filepath.Join(root, ".trellis/scripts/task.py")); err != nil {
			t.Fatal("dry-run 不得动旧根")
		}
	})
}

// TestImportLegacyDirCleanupReportMatchesDisk 是 AC6 的守护：日志里的每条
// 「清理 → 」都对应一个已不在盘上的路径，且磁盘上不残留未报告的两处目录
// ——既不漏报也不虚报。
func TestImportLegacyDirCleanupReportMatchesDisk(t *testing.T) {
	a := newImportTestApp(t)
	root := makeUpstreamProjectWithLegacyDirs(t)
	if err := runImport(t, a, "--yes", "--developer", "alice", root); err != nil {
		t.Fatal(err)
	}
	lines := importCleanupLines(importOut(t, a))
	if len(lines) == 0 {
		t.Fatal("应至少报告一条清理")
	}
	for _, l := range lines {
		rel := strings.TrimPrefix(l, "清理 → ")
		// 老装配清理的条目也在同一前缀下；这里只核对这两处。
		if rel != ".specrune/scripts" && rel != ".specrune/workspace" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("%q 被报告为已清理，但磁盘上仍在（虚报）", rel)
		}
	}
	for _, rel := range []string{".specrune/scripts", ".specrune/workspace"} {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			continue // 坏块场景下允许保留，且另有日志行
		}
		reported := false
		for _, l := range lines {
			if l == "清理 → "+rel {
				reported = true
				break
			}
		}
		if !reported {
			t.Errorf("%s 已从磁盘消失但日志未报告（漏报）", rel)
		}
	}
}

// TestImportHelpMentionsLegacyDirCleanup 是 AC7 的文案面：帮助如实说明会清理
// 这两处，并说明坏块时的保留语义。
func TestImportHelpMentionsLegacyDirCleanup(t *testing.T) {
	a := newImportTestApp(t)
	if err := runImport(t, a, "--help"); err != nil {
		t.Fatal(err)
	}
	out := importOut(t, a)
	for _, want := range []string{
		".specrune/scripts/",
		".specrune/workspace/",
		"整树删除",
		"不再补建 .specrune/workspace/",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("import --help 应含 %q:\n%s", want, out)
		}
	}
}
