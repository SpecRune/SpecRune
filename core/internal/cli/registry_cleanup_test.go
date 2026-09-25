package cli

import (
	"encoding/json"
	"os"
	"sort"
	"testing"

	"specrune/internal/daemon"
	"specrune/internal/ipc"
	"specrune/internal/platform"
	"specrune/internal/trellis"
)

// 本文件守住一条用户级卫生契约（规格 §10.4）：测试套件不在仓库注册表
// 留残留。
//
// 泄漏机制：cli 测试用 t.TempDir() 当仓库根跑命令，经 call() 的「远程优先」
// 连上开发机正在运行的守护进程（SPECRUNE_NO_DAEMON_SPAWN 只禁拉起、不禁
// 连接），而 handler 侧 handshake / contextCompile / taskCreate / repoRegister
// 都无条件 Register——临时根进了用户级 repos.json，测试结束 Temp 目录删除，
// 死路径永久残留，随每轮全量套件累积。
//
// 清理收口在 TestMain 的生命周期：运行前快照、运行后差集注销。收在这里而
// 不是逐测试 t.Cleanup，是因为泄漏点（call → daemon）是公共设施而非单个
// 测试的行为；收在这里今后新写的测试自动被覆盖。

// registeredRoots 返回当前注册表里的仓库根集合（键为规范化路径）。
//
// 守护进程可达时走 IPC——它活着期间内存名单是权威，文件只是持久化副产品；
// 不可达时退回读文件，此时没有任何进程会把它写回，文件即最终事实；
// 文件不存在视为空集。
func registeredRoots() (map[string]bool, error) {
	roots := map[string]bool{}
	var res ipc.RepoListResult
	err := daemon.CallWithFallback(ipc.MethodRepoList, map[string]any{}, &res, func() error {
		return readRegistryFile(&res.Repos)
	})
	if err != nil {
		return nil, err
	}
	for _, r := range res.Repos {
		roots[platform.NormalizePath(r.Root)] = true
	}
	return roots, nil
}

// readRegistryFile 从用户级 repos.json 读出全部仓库根。
// out 非 nil 时把结果写进 out（供本地兜底拼装 RepoListResult）。
func readRegistryFile(out *[]ipc.RepoStatus) error {
	path, err := platform.RepoRegistryPath()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var stored struct {
		Repos []struct {
			Root string `json:"root"`
		} `json:"repos"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		return err
	}
	if out != nil {
		for _, e := range stored.Repos {
			*out = append(*out, ipc.RepoStatus{Root: e.Root})
		}
	}
	return nil
}

// purgeNewRegistryEntries 把测试期间新增的注册条目注销掉。
//
// 必须优先走 IPC 注销：守护进程在内存里也持有这份名单，绕过它直接改文件，
// 它下次持久化（任何一次 Register/Unregister 都会整体重写文件）就会把内存
// 里的死路径原样写回，等于白删。只有守护进程不可达时才直接原子改写文件。
//
// 已接受的误伤面：测试运行窗口（全量约 25 秒）内用户手工注册的真实仓库
// 会被当成测试残留注销。测试与手工操作同窗口并发是开发机上的罕见场景，
// 为它引入按路径前缀之类的是试探不值得。
func purgeNewRegistryEntries(before map[string]bool) error {
	after, err := registeredRoots()
	if err != nil {
		return err
	}
	var stale []string
	for r := range after {
		if !before[r] {
			stale = append(stale, r)
		}
	}
	if len(stale) == 0 {
		return nil
	}
	sort.Strings(stale)

	ipcOK := true
	for _, root := range stale {
		var out struct {
			Removed bool `json:"removed"`
		}
		// 本地没有 unregister 兜底（fallback 为 nil）：注册表是常驻进程
		// 的内存状态，只有它能权威地删。它不可达就转文件分支。
		if err := daemon.CallWithFallback(ipc.MethodRepoUnregister, map[string]any{"root": root}, &out, nil); err != nil {
			ipcOK = false
			break
		}
	}
	if ipcOK {
		return nil
	}
	return rewriteRegistryFileWithout(stale)
}

// rewriteRegistryFileWithout 是守护进程不可达时的兜底：把文件里的新增条目
// 过滤掉后原子写回。条目按 map 原样保留、仅按 root 键过滤，格式对齐
// daemon.RepoRegistry.persistLocked（两空格缩进 + 结尾换行）。
func rewriteRegistryFileWithout(stale []string) error {
	path, err := platform.RepoRegistryPath()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var stored struct {
		Version int              `json:"version"`
		Repos   []map[string]any `json:"repos"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		return err
	}
	staleSet := map[string]bool{}
	for _, s := range stale {
		staleSet[s] = true
	}
	kept := stored.Repos[:0]
	for _, e := range stored.Repos {
		root, _ := e["root"].(string)
		if staleSet[platform.NormalizePath(root)] {
			continue
		}
		kept = append(kept, e)
	}
	enc, err := json.MarshalIndent(map[string]any{"version": stored.Version, "repos": kept}, "", "  ")
	if err != nil {
		return err
	}
	return trellis.WriteFileAtomic(path, append(enc, '\n'), 0o600)
}

// TestSuiteLeavesNoRepoRegistryResidue 是清理契约的哨兵：触发一次真实的
// 注册路径，再验证差集注销能把注册表复原到快照状态。
//
// 守护进程在线时这是端到端验证——cmdTask create 经 call() 到达真守护进程，
// taskCreate 侧无条件 Register；离线时走本地兜底、不产生注册，本测试退化为
// 验证「清理函数不吃掉既有条目」（误报方向）依然成立。
func TestSuiteLeavesNoRepoRegistryResidue(t *testing.T) {
	before, err := registeredRoots()
	if err != nil {
		t.Fatalf("快照注册表失败: %v", err)
	}
	root, app := initProject(t)
	if err := app.cmdTask([]string{"create", "注册表残留", "--slug", "regresidue", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("构造注册失败: %v", err)
	}
	if err := purgeNewRegistryEntries(before); err != nil {
		t.Fatalf("差集注销失败: %v", err)
	}
	after, err := registeredRoots()
	if err != nil {
		t.Fatalf("复查注册表失败: %v", err)
	}
	for r := range after {
		if !before[r] {
			t.Fatalf("清理后注册表仍有测试新增条目: %s", r)
		}
	}
	_ = root
}
