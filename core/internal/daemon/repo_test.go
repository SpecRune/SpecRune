package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/trellis"
)

// 本文件锁死规格 §22（失效仓库条目的一键清理）：剪除的必须是 `repo list` 已经
// 标成 `[路径不存在]` 的那批条目，存活条目一条都不能少，且无可剪时不重写文件。

// liveRepoRoot 造一个带 `.trellis/` 的存活仓库，返回它的根。
func liveRepoRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "live")
	if err := os.MkdirAll(trellis.WorkflowDir(root), 0o755); err != nil {
		t.Fatalf("造存活仓库失败: %v", err)
	}
	return root
}

// writeRegistryFile 写一份注册表文件，格式对齐 persistLocked。
//
// 必须走 json.Marshal 而不是拼字符串：Windows 路径里的反斜杠不转义就不是合法
// JSON，注册表会解析失败成空名单，测试会「剪不掉任何东西」地假通过。
func writeRegistryFile(t *testing.T, path string, roots ...string) {
	t.Helper()
	list := make([]map[string]string, 0, len(roots))
	for _, r := range roots {
		list = append(list, map[string]string{
			"root": r, "firstSeen": "2026-09-27T00:00:00Z", "lastSeen": "2026-09-27T00:00:00Z",
		})
	}
	body, err := json.Marshal(map[string]any{"version": 1, "repos": list})
	if err != nil {
		t.Fatalf("编码注册表失败: %v", err)
	}
	if err := os.WriteFile(path, append(body, '\n'), 0o600); err != nil {
		t.Fatalf("写注册表失败: %v", err)
	}
}

// registryRoots 读回注册表文件里的全部根路径。
func registryRoots(t *testing.T, path string) []string {
	t.Helper()
	r := NewRepoRegistry(path, nil)
	var out []string
	for _, e := range r.Entries() {
		out = append(out, e.Root)
	}
	return out
}

// TestPruneMissingRemovesDeadEntriesKeepsLive 锁死主契约：失效条目被剪除、
// 存活条目原样保留、返回值按路径排序。
func TestPruneMissingRemovesDeadEntriesKeepsLive(t *testing.T) {
	live := liveRepoRoot(t)
	deadA := filepath.Join(t.TempDir(), "dead-a")
	deadB := filepath.Join(t.TempDir(), "dead-b")
	// 根目录还在、但 `.trellis` 没了（ablate 后未 restore）：按 §22.2 与
	// list 的 `[路径不存在]` 同口径，也算失效。
	stripped := filepath.Join(t.TempDir(), "stripped")
	if err := os.MkdirAll(stripped, 0o755); err != nil {
		t.Fatalf("造无标记仓库失败: %v", err)
	}

	path := filepath.Join(t.TempDir(), "repos.json")
	// 故意乱序写，验证返回值排序不依赖文件顺序。
	writeRegistryFile(t, path, deadB, live, deadA, stripped)

	removed := NewRepoRegistry(path, nil).PruneMissing()
	want := []string{deadA, deadB, stripped}
	if len(removed) != len(want) {
		t.Fatalf("剪除数应为 %d，实际 %d（%v）", len(want), len(removed), removed)
	}
	for i, r := range removed {
		if r != want[i] {
			t.Errorf("removed[%d] 应为 %q，实际 %q（返回值必须已排序）", i, want[i], r)
		}
	}

	got := registryRoots(t, path)
	if len(got) != 1 || got[0] != live {
		t.Errorf("注册表应只剩存活仓库 %q，实际 %v", live, got)
	}
}

// TestPruneMissingDoesNotRewriteWhenNothingRemoved 锁死「空操作不落盘」：
// 输入用紧凑格式（persistLocked 会重排成两空格缩进 + 结尾换行），字节不变即
// 证明没有触发持久化。
func TestPruneMissingDoesNotRewriteWhenNothingRemoved(t *testing.T) {
	live := liveRepoRoot(t)
	path := filepath.Join(t.TempDir(), "repos.json")
	raw, err := json.Marshal(map[string]any{"version": 1, "repos": []map[string]string{{"root": live}}})
	if err != nil {
		t.Fatalf("编码注册表失败: %v", err)
	}
	// 紧凑格式（persistLocked 会重排成两空格缩进 + 结尾换行），字节不变即
	// 证明没有触发持久化。
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("写注册表失败: %v", err)
	}

	if removed := NewRepoRegistry(path, nil).PruneMissing(); len(removed) != 0 {
		t.Fatalf("无可剪条目时不应返回内容，实际 %v", removed)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读回注册表失败: %v", err)
	}
	if string(after) != string(raw) {
		t.Errorf("无可剪条目时不应重写文件。\n前: %s\n后: %s", string(raw), string(after))
	}
}

// TestPruneMissingOnMissingRegistryFile 注册表还不存在时是空操作，不报错也不
// 凭空造出文件。
func TestPruneMissingOnMissingRegistryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "repos.json")
	if removed := NewRepoRegistry(path, nil).PruneMissing(); len(removed) != 0 {
		t.Fatalf("注册表不存在时应返回空集，实际 %v", removed)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("注册表不存在时不应被创建（Stat 错误: %v）", err)
	}
}

// TestRepoStatusOfMissingSharesPruneJudgement 锁死 §22.2 的单一来源：list 标
// missing 的集合与 prune 剪除的集合必须完全一致，两个口径分叉是最难查的一类
// 不一致。
func TestRepoStatusOfMissingSharesPruneJudgement(t *testing.T) {
	live := liveRepoRoot(t)
	dead := filepath.Join(t.TempDir(), "dead")
	path := filepath.Join(t.TempDir(), "repos.json")
	writeRegistryFile(t, path, live, dead)

	r := NewRepoRegistry(path, nil)
	var listed, pruned []string
	for _, e := range r.Entries() {
		if RepoStatusOf(e).Missing {
			listed = append(listed, e.Root)
		}
	}
	pruned = r.PruneMissing()

	if len(listed) != 1 || listed[0] != dead {
		t.Fatalf("list 口径的失效集合应恰为 [%q]，实际 %v", dead, listed)
	}
	if len(pruned) != 1 || pruned[0] != listed[0] {
		t.Errorf("prune 剪除集合 %v 应与 list 失效集合 %v 一致", pruned, listed)
	}
}
