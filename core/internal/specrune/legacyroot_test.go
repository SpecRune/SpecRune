package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// LegacyRootCleanup 的行为面（10-26-import-drop-legacy-scripts-workspace）：
// scripts 整树删（不判内容）、workspace 在无坏块时整树删、坏块保留时整个
// workspace 不删、幂等空转。文件落地用既有的 writeFileT（monorepo_test.go）。

func TestLegacyRootCleanupRemovesScriptsAndWorkspace(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, ".specrune/scripts/task.py", "print(1)")
	writeFileT(t, root, ".specrune/scripts/common/paths.py", "x")
	writeFileT(t, root, ".specrune/workspace/index.md", "# 总索引")
	writeFileT(t, root, ".specrune/workspace/alice/index.md", "# alice")
	writeFileT(t, root, ".specrune/workspace/alice/journal-1.md", "## Session 1: x")
	// 邻居必须原样：清理面只认这两个目录名。
	writeFileT(t, root, ".specrune/workflow.md", "# Workflow")
	writeFileT(t, root, ".specrune/tasks/01-01-x/prd.md", "# PRD")

	res := LegacyRootCleanup(root, nil)

	want := []string{".specrune/scripts", ".specrune/workspace"}
	if len(res.Removed) != len(want) {
		t.Fatalf("Removed = %v，期望 %v", res.Removed, want)
	}
	for i, w := range want {
		if res.Removed[i] != w {
			t.Fatalf("Removed[%d] = %q，期望 %q", i, res.Removed[i], w)
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(w))); !os.IsNotExist(err) {
			t.Errorf("%s 应整树删除", w)
		}
	}
	if len(res.Failed) != 0 || res.WorkspaceRetained {
		t.Fatalf("不应有失败或保留: %+v", res)
	}
	for _, keep := range []string{".specrune/workflow.md", ".specrune/tasks/01-01-x/prd.md"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(keep))); err != nil {
			t.Errorf("%s 是邻居，应保留: %v", keep, err)
		}
	}

	// 幂等：目录不在时零动作零噪声（既不算删除也不算失败）。
	again := LegacyRootCleanup(root, nil)
	if len(again.Removed) != 0 || len(again.Failed) != 0 || again.WorkspaceRetained {
		t.Fatalf("重复清理应空转，got %+v", again)
	}
}

// TestLegacyRootCleanupRetainsWorkspaceOnBadBlocks 钉坏块保护：源 journal 因
// 坏块被保留时，整个 workspace 不删（坏块原文只在那里），scripts 照常清理。
func TestLegacyRootCleanupRetainsWorkspaceOnBadBlocks(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, ".specrune/scripts/task.py", "x")
	writeFileT(t, root, ".specrune/workspace/index.md", "# 总索引")
	writeFileT(t, root, ".specrune/workspace/alice/journal-1.md", "## Session 1: x")

	retained := []string{".specrune/workspace/alice/journal-1.md"}
	res := LegacyRootCleanup(root, retained)

	if !res.WorkspaceRetained {
		t.Fatal("存在保留的源 journal 时必须报告 workspace 保留")
	}
	if len(res.Removed) != 1 || res.Removed[0] != ".specrune/scripts" {
		t.Fatalf("scripts 应照常删除，Removed = %v", res.Removed)
	}
	for _, keep := range []string{
		".specrune/workspace/index.md",
		".specrune/workspace/alice/journal-1.md",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(keep))); err != nil {
			t.Errorf("%s 应随 workspace 整树保留: %v", keep, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(".specrune/scripts"))); !os.IsNotExist(err) {
		t.Error(".specrune/scripts 应已删除")
	}

	// 再跑一次仍保留（幂等，且不因 scripts 已没了就把 workspace 也删掉）。
	again := LegacyRootCleanup(root, retained)
	if !again.WorkspaceRetained || len(again.Removed) != 0 {
		t.Fatalf("坏块在场时重复清理仍应保留 workspace，got %+v", again)
	}
}

// TestLegacyRootCleanupRetainsWorkspaceEvenIfEmpty 是「保留」的判据纪律：
// 只要转换报告说保留了源 journal，就不拿「workspace 看起来是空的」去推翻它。
func TestLegacyRootCleanupRetainsWorkspaceEvenIfEmpty(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace), 0o755); err != nil {
		t.Fatal(err)
	}
	res := LegacyRootCleanup(root, []string{".specrune/workspace/alice/journal-1.md"})
	if !res.WorkspaceRetained || len(res.Removed) != 0 {
		t.Fatalf("报告保留了源文件时不得删 workspace，got %+v", res)
	}
}

// TestLegacyRootCleanupReportsFailedDirTruthfully 钉「Removed 只记真删掉的」：
// RemoveAll 返回 nil 但目录仍在（空目录被占用等边界），照旧算删除会让日志
// 虚报一条 `清理 → .specrune/workspace`，而磁盘上它还活着。
func TestLegacyRootCleanupReportsFailedDirTruthfully(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace)
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := func(string) error { return nil } // 什么也没删

	res := legacyRootCleanupWith(root, nil, stub)

	if len(res.Removed) != 0 {
		t.Fatalf("目录仍在时不得报告为已清理，Removed = %v", res.Removed)
	}
	found := false
	for _, f := range res.Failed {
		if strings.HasPrefix(f, disk.DirWorkflow+"/"+disk.DirWorkspace+": ") {
			found = true
		}
	}
	if !found {
		t.Fatalf("未删掉的目录应如实进 Failed，got %+v", res)
	}
}

// TestLegacyRootCleanupRefusesSymlinkOutOfRoot 钉越界保护：workspace 变成指向
// 仓库外的符号链接时拒绝删除（RemoveAll 会顺着链接删到外面）。
func TestLegacyRootCleanupRefusesSymlinkOutOfRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFileT(t, outside, "precious.md", "别删我")
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace)); err != nil {
		t.Skipf("当前环境不支持创建符号链接: %v", err)
	}

	res := LegacyRootCleanup(root, nil)

	if len(res.Removed) != 0 || len(res.Failed) != 1 {
		t.Fatalf("越界链接应被拒绝并报告，got %+v", res)
	}
	if _, err := os.Stat(filepath.Join(outside, "precious.md")); err != nil {
		t.Fatalf("仓库外文件必须原样保留: %v", err)
	}
}

// TestConvertThenCleanupDropsWorkspace 是两条清理的串联：clean workspace 在
// journal 转换后可被整树删除（记录已落 sessions/），坏块文件则拦住整树删除。
func TestConvertThenCleanupDropsWorkspace(t *testing.T) {
	root := t.TempDir()
	writeFileT(t, root, disk.DirWorkflow+"/"+disk.DirWorkspace+"/alice/journal-1.md",
		timelineEntry(1, "好块", "2026-10-01", "t", "master", "Completed", nil, nil))

	rep, err := ConvertLegacyJournals(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Retained) != 0 {
		t.Fatalf("干净 journal 不应保留，got %v", rep.Retained)
	}
	res := LegacyRootCleanup(root, rep.Retained)
	if res.WorkspaceRetained || len(res.Removed) != 1 || res.Removed[0] != disk.DirWorkflow+"/"+disk.DirWorkspace {
		t.Fatalf("转换完成后 workspace 应整树删除，got %+v", res)
	}
	if recs, _ := filepath.Glob(filepath.Join(root, disk.DirWorkflow, disk.DirSessions, "*.md")); len(recs) != 1 {
		t.Fatalf("记录应在删除 workspace 之前落盘，实际 %v", recs)
	}
}

// TestLegacyRootCleanupSymlinkBasis：root 经符号链接引用时（macOS 的
// t.TempDir() 在 /var/folders/... 即 /private/var/... 的符号链接形态），
// 待清理目录被 EvalSymlinks 解析成真身，与未解析的 rootAbs 前缀比对失败，
// 正常目录被误判「解析到仓库外的符号链接」而拒绝删除。基准同样解析后应正常清理。
func TestLegacyRootCleanupSymlinkBasis(t *testing.T) {
	root := t.TempDir()
	if real, err := filepath.EvalSymlinks(root); err != nil || real == root {
		t.Skip("TempDir 不经符号链接，本机无法复现该场景")
	}
	legacy := filepath.Join(root, ".specrune", "scripts")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "marker"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := LegacyRootCleanup(root, nil)
	if _, err := os.Lstat(legacy); err == nil {
		t.Fatalf("符号链接路径下清理被拒：Failed=%v Removed=%v", res.Failed, res.Removed)
	}
	if len(res.Removed) == 0 {
		t.Fatalf("应至少清理一处：Failed=%v Removed=%v", res.Failed, res.Removed)
	}
}
