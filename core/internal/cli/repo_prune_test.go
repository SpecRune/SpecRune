package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/ipc"
	"specrune/internal/trellis"
)

// 本文件锁死规格 §22 的一条实现约束：`repo prune` 在守护进程不可达时的本地
// 兜底，必须用同一套剪除判定与同一份 repos.json 格式知识（daemon.RepoRegistry），
// 而不是 CLI 侧自己复刻一套文件读写。
//
// 测试只走临时注册表文件、不经 call()，因此不会把临时仓库根登记进用户级
// 注册表（§10.4 的残留契约由 registry_cleanup_test.go 兜底）。

// writeTestRegistry 写一份注册表文件，格式对齐 daemon persistLocked。
//
// 必须走 json.Marshal 而不是拼字符串：Windows 路径里的反斜杠不转义就不是合法
// JSON，注册表会解析失败成空名单，测试会「剪不掉任何东西」地假通过。
func writeTestRegistry(t *testing.T, path string, roots ...string) {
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

// TestPruneRegistryFileAtFallsBackOnRegistryFile 锁死本地兜底：剪掉失效条目、
// 保留存活条目，写回格式与守护进程 persistLocked 一致（两空格缩进 + 结尾换行）。
func TestPruneRegistryFileAtFallsBackOnRegistryFile(t *testing.T) {
	live := filepath.Join(t.TempDir(), "live")
	if err := os.MkdirAll(trellis.WorkflowDir(live), 0o755); err != nil {
		t.Fatalf("造存活仓库失败: %v", err)
	}
	dead := filepath.Join(t.TempDir(), "dead")
	path := filepath.Join(t.TempDir(), "repos.json")
	writeTestRegistry(t, path, dead, live)

	var out ipc.RepoPruneResult
	if err := pruneRegistryFileAt(path, &out); err != nil {
		t.Fatalf("本地兜底剪除失败: %v", err)
	}
	if len(out.Removed) != 1 || out.Removed[0] != dead {
		t.Fatalf("应只剪掉失效条目 %q，实际 %v", dead, out.Removed)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读回注册表失败: %v", err)
	}
	if !strings.HasSuffix(string(raw), "}\n") {
		t.Errorf("写回应以结尾换行收尾（对齐 persistLocked），实际末尾 %q", string(raw[len(raw)-3:]))
	}
	var stored struct {
		Version int `json:"version"`
		Repos   []struct {
			Root string `json:"root"`
		} `json:"repos"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("写回的注册表解析失败: %v", err)
	}
	if len(stored.Repos) != 1 || stored.Repos[0].Root != live {
		t.Errorf("写回后应只剩存活仓库 %q，实际 %+v", live, stored.Repos)
	}
	if !strings.Contains(string(raw), "\n  \"repos\"") {
		t.Errorf("写回应为两空格缩进（对齐 persistLocked），实际:\n%s", string(raw))
	}
}
