package trellis

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// 本文件锁定活跃任务绑定的身份守卫（配套 §5「会话身份三通道」）。
//
// 历史背景：守卫曾只认 Platform/PlatformInput，裸终端按 errNoSessionIdentity
// 的提示设置 TRELLIS_CONTEXT_ID（CLI 解析成显式 contextKey 经 IPC 传入）仍被
// 拒绝——`task start` 一到无平台环境的 shell 就必失败，而错误提示自己推荐的
// 正是这条通道。2026-09-25 冒烟测试发现，见
// .agents/notes/implemented/bug-fix/2026-09-25-explicit-context-key-binding.md。

func newBindingFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	taskDir := filepath.Join(TasksDir(root), "09-25-bind")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(taskDir, FileTaskJSON),
		[]byte(`{"id":"bind","name":"bind","title":"绑定回归"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSetActiveTaskAcceptsExplicitContextKey(t *testing.T) {
	root := newBindingFixture(t)

	// 显式 contextKey、无平台输入：这正是 CLI 裸终端经 TRELLIS_CONTEXT_ID /
	// --context-key 走到的路径，必须能绑定。
	if err := SetActiveTask(root, "09-25-bind", ResolveOptions{ContextKeyOverride: "smoke"}); err != nil {
		t.Fatalf("显式 contextKey 被守卫拒绝: %v", err)
	}
	active := ResolveActiveTaskFull(root, ResolveOptions{
		ContextKeyOverride:      "smoke",
		AllowEnvironmentContext: false,
	})
	if active.TaskRef == "" || active.Stale {
		t.Fatalf("绑定后应能解析到活跃任务，得到: %+v", active)
	}

	// 什么显式输入都没有：仍然必须报错——无身份即无活跃任务，绝不推断
	// （这是上游 #608/#511 系列缺陷的结构性防线，不许松动）。
	err := SetActiveTask(root, "09-25-bind", ResolveOptions{})
	if !errors.Is(err, ErrNoSessionIdentity()) {
		t.Fatalf("无身份时应报 errNoSessionIdentity，得到: %v", err)
	}
}

func TestSetActiveTaskStillRequiresExplicitIdentityWithoutKey(t *testing.T) {
	root := newBindingFixture(t)

	// 有平台无键（Platform 显式但解析不出键）与全空输入同理都不可绑定；
	// 这里锁全空输入的最常见误用：靠「会话目录只有一个文件」猜归属。
	if err := SetActiveTask(root, "09-25-bind", ResolveOptions{Platform: "pi"}); !errors.Is(err, ErrNoSessionIdentity()) {
		t.Fatalf("有平台但解析不出键也应报错，得到: %v", err)
	}
}
