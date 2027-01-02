package specrune

import (
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/task"
)

// mustSymlink 造一个符号链接；造不出来就跳过并写明原因。
// 退化分支回归：repoRoot 经由含符号链接的前缀访问（模拟 macOS 的
// /var → /private/var），引用指向**尚不存在**的任务目录（创建任务路径，
// EvalSymlinks 对 candidate 失败）。字面 candidate 由 root 拼出、与
// realRoot 分家——基准必须换到 realRoot，仓库内引用才不会被 within
// 误判成逃逸；返回的落点也要在真实基准下。
func TestResolveTaskRefSymlinkedRootPrefixMissingTarget(t *testing.T) {
	physical := t.TempDir() // 真实仓库位置
	linkRoot := filepath.Join(t.TempDir(), "linked")
	mustSymlink(t, physical, linkRoot)

	got, err := disk.ResolveTaskRef("10-06-newtask", linkRoot)
	if err != nil {
		t.Fatalf("ResolveTaskRef(\"10-06-newtask\", %q) err = %v（仓库内引用不得误判成逃逸）", linkRoot, err)
	}
	// want 必须用解析后的基准：physical 字面（macOS 的 /var/...）本身
	// 就含软链前缀，realRoot = EvalSymlinks(physical) = /private/var/...
	realPhysical, err := filepath.EvalSymlinks(physical)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(realPhysical, ".specrune", "tasks", "10-06-newtask")
	if got != want {
		t.Errorf("落点基准 = %q, want %q（必须在真实基准 realRoot 下）", got, want)
	}
}

// 退化分支回归：绝对引用用**物理形式**表达（不带 root 字面前缀）、且含
// 冗余段（x/../、尾分隔符）时，CutPrefix 未命中、换不了基准——至少要
// Clean。旧实现 Abs() 隐含的清洗在本 PR 换成 CutPrefix 后丢失，脏路径
// 会原样外泄给调用方（创建、展示、写进会话指针）。
func TestResolveTaskRefAbsoluteDirtyRefWithoutRootPrefixIsCleaned(t *testing.T) {
	physical := t.TempDir() // 真实仓库位置
	realPhysical, err := filepath.EvalSymlinks(physical)
	if err != nil {
		t.Fatal(err)
	}
	dirty := filepath.Join(realPhysical, ".specrune", "tasks", "10-06-x", "..", "10-06-newtask") +
		string(filepath.Separator)
	got, err := disk.ResolveTaskRef(dirty, physical)
	if err != nil {
		t.Fatalf("ResolveTaskRef(物理形式的绝对引用, %q) err = %v（仓库内引用不得误判成逃逸）", physical, err)
	}
	want := filepath.Join(realPhysical, ".specrune", "tasks", "10-06-newtask")
	if got != want {
		t.Errorf("落点 = %q, want %q（未命中换基准的分支必须 Clean）", got, want)
	}
}

// ResolveTaskDir 同病回归：root 前缀含符号链接、目标目录尚不存在时，退化
// 分支的基准必须换到 rootResolved——字面 candidate 与解析后的 tasksResolved
// 分家会把仓库内目录误报成「不在 tasks 之内」。
func TestResolveTaskDirSymlinkedRootPrefixMissingTarget(t *testing.T) {
	physical := t.TempDir() // 真实仓库位置
	linkRoot := filepath.Join(t.TempDir(), "linked")
	mustSymlink(t, physical, linkRoot)

	got, err := task.ResolveTaskDir(".specrune/tasks/10-06-newtask", linkRoot)
	if err != nil {
		t.Fatalf("ResolveTaskDir(\".specrune/tasks/10-06-newtask\", %q) err = %v（不存在的目录不得误报成逃逸）", linkRoot, err)
	}
	realPhysical, err := filepath.EvalSymlinks(physical)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(realPhysical, ".specrune", "tasks", "10-06-newtask")
	if got != want {
		t.Errorf("落点 = %q, want %q（必须在真实基准 rootResolved 下）", got, want)
	}
}

// 闸门回归：stateRoot 落在项目之内（项目根经由软链表达）必须被拒绝。
// 旧代码两侧基准分家——stateRoot 解析后的物理形态、projectRoot 字面——
// 项目内的位置被误判成外部而放行，闸门被绕过。
func TestAssertExternalStateRootSymlinkedProjectRootRejectsInsideState(t *testing.T) {
	physical := t.TempDir() // 真实项目位置
	linkRoot := filepath.Join(t.TempDir(), "proj")
	mustSymlink(t, physical, linkRoot)
	// stateRoot 必须真实存在：projectCanonicalPath 靠解析已存在的祖先
	// 还原物理形态，不存在时两侧都停留在字面域，闸门形同虚设。
	stateRoot := filepath.Join(physical, "state")
	if err := os.MkdirAll(stateRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := AssertExternalStateRoot(linkRoot, stateRoot); err == nil {
		t.Fatal("stateRoot 落在被软链表达的项目之内，必须被拒绝")
	}
}
