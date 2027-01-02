package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/disk"
)

// 本文件锁定活跃任务绑定的身份守卫（配套 req:architecture#data-contract「会话身份三通道」）。
//
// 历史背景：守卫曾只认 Platform/PlatformInput，裸终端按 errNoSessionIdentity
// 的提示设置 SPECRUNE_CONTEXT_ID（CLI 解析成
// 显式 contextKey 经 IPC 传入）仍被拒绝——`task start` 一到无平台环境的 shell
// 就必失败，而错误提示自己推荐的正是这条通道。2026-09-25 冒烟测试发现。

func newBindingFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	taskDir := filepath.Join(disk.TasksDir(root), "09-25-bind")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(taskDir, disk.FileTaskJSON),
		[]byte(`{"id":"bind","name":"bind","title":"绑定回归"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSetActiveTaskAcceptsExplicitContextKey(t *testing.T) {
	root := newBindingFixture(t)

	// 显式 contextKey、无平台输入：这正是 CLI 裸终端经 SPECRUNE_CONTEXT_ID
	// / --context-key 走到的路径，必须能绑定。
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

// TestSanitizeKeyPrefixNormalization（10-31 键归一判例）：env 侧裸 uuid 与
// assemble 侧带 session- 前缀的两种形态必须归一到同一键，否则 task start
// 与注入/派发编译互指不上（新宿主实录）。plugin.js 侧同款剥前缀。
func TestSanitizeKeyPrefixNormalization(t *testing.T) {
	if disk.SanitizeKey("session-abc123") != disk.SanitizeKey("abc123") {
		t.Fatalf("session- 前缀未归一: %q vs %q", disk.SanitizeKey("session-abc123"), disk.SanitizeKey("abc123"))
	}
	// 剥后都空是自然行为（记录）：空键在调用侧早被空串检查拦截。
	if disk.SanitizeKey("session-") != disk.SanitizeKey("") {
		t.Fatal("剥前缀后空形态应与空键等同")
	}
}

// TestSessionCompatLegacyKeyFallback（10-31 键归一判例）：归一前落盘的
// dsh_session-<uuid> 存量绑定在裸 uuid 键查询时必须仍可命中（回退只读、
// 写一律新键——旧文件不被迁移也不被改写）。
func TestSessionCompatLegacyKeyFallback(t *testing.T) {
	repoRoot := t.TempDir()
	if err := os.MkdirAll(disk.SessionsDir(repoRoot), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := disk.SessionPath(repoRoot, "dsh_session-abc123")
	if err := os.WriteFile(legacy, []byte(`{"current_task":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readSessionCompat(repoRoot, "dsh_abc123"); got == nil {
		t.Fatal("裸键应回退命中旧前缀文件")
	}
	if got := readSessionCompat(repoRoot, "dsh_nope"); got != nil {
		t.Fatal("无对应旧文件时应返回 nil")
	}
}
