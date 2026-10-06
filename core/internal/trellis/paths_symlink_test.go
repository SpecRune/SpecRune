package trellis

import (
	"os"
	"path/filepath"
	"testing"
)

// mustSymlink 造一个符号链接；造不出来就跳过并写明原因。
//
// 前提必须探测而不是假设：Windows 未开开发者模式、也不是管理员运行时，
// os.Symlink 直接失败（"A required privilege is not held by the client"）。
// 这说明该平台当前根本表达不了这个场景，跳过并留原因，
// 而不是让整条用例红掉或假装覆盖。
func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("当前平台无法创建符号链接，跳过符号链接用例: %v", err)
	}
}

// 退化分支回归：repoRoot 经由含符号链接的前缀访问（模拟 macOS 的
// /var → /private/var），引用指向**尚不存在**的任务目录（创建任务路径，
// EvalSymlinks 对 candidate 失败）。字面 candidate 由 root 拼出、与
// realRoot 分家——基准必须换到 realRoot，仓库内引用才不会被 within
// 误判成逃逸；返回的落点也要在真实基准下。
func TestResolveTaskRefSymlinkedRootPrefixMissingTarget(t *testing.T) {
	physical := t.TempDir() // 真实仓库位置
	linkRoot := filepath.Join(t.TempDir(), "linked")
	mustSymlink(t, physical, linkRoot)

	got, err := ResolveTaskRef("10-06-newtask", linkRoot)
	if err != nil {
		t.Fatalf("ResolveTaskRef(\"10-06-newtask\", %q) err = %v（仓库内引用不得误判成逃逸）", linkRoot, err)
	}
	// want 必须用解析后的基准：physical 字面（macOS 的 /var/...）本身
	// 就含软链前缀，realRoot = EvalSymlinks(physical) = /private/var/...
	realPhysical, err := filepath.EvalSymlinks(physical)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(realPhysical, ".trellis", "tasks", "10-06-newtask")
	if got != want {
		t.Errorf("落点基准 = %q, want %q（必须在真实基准 realRoot 下）", got, want)
	}
}
