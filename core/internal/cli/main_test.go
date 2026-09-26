package cli

import (
	"fmt"
	"os"
	"testing"
)

// TestMain 给测试进程打上「禁止拉起守护进程」标记，供 spawnDaemon 检查。
//
// cli 的命令处理大量经过 call() 的「远程优先 / 本地兜底」：远程一侧在
// go test 下必须拒绝拉起——测试二进制没有 "daemon run" 分发入口，拉起它
// 只会递归执行测试套件（根因与事故复盘见
// ../../../../../.agents/notes/implemented/testing/2026-09-25-no-daemon-spawn-under-go-test.md）。
// 维护契约：任何会触发惰性启动链路的测试包都要有这份 TestMain。已覆盖：
// internal/cli、internal/daemon。生产二进制不经过任何 TestMain，不受影响。
//
// 同一个生命周期还负责另一条契约（规格 §10.4）：套件不在用户级仓库注册表
// 留残留。禁拉起不禁连接——本机守护进程在线时，经 call() 的命令会把
// t.TempDir() 的临时仓库根登记进 repos.json，测试结束目录删除后就是死路径。
// 所以运行前快照、运行后差集注销（实现见 registry_cleanup_test.go）。
func TestMain(m *testing.M) {
	os.Setenv("SPECRUNE_NO_DAEMON_SPAWN", "1")
	// 剥离仓库定位环境变量：repoRoot() 的解析顺序是 --repo → SPECRUNE_REPO →
	// 从 Cwd 向上找。测试全靠 App.Cwd 指向 t.TempDir() 隔离，但在 SpecRune
	// 自家会话（子代理）里跑 go test 时，环境带着 SPECRUNE_REPO 指向真实
	// 仓库根，所有隔离全部失效——2026-09-26 事故：生命周期测试对真实仓库
	// 执行了 uninstall --yes，删掉了整个 dogfood .trellis/。环境变量只能在
	// 进程级预设，TestMain 是唯一能赶在所有测试之前剥掉它的位置。
	os.Unsetenv("SPECRUNE_REPO")
	before, snapErr := registeredRoots()
	if snapErr != nil {
		fmt.Fprintf(os.Stderr, "specrune 测试: 快照仓库注册表失败（跳过退出时清理）: %v\n", snapErr)
	}
	code := m.Run()
	if snapErr == nil {
		if err := purgeNewRegistryEntries(before); err != nil {
			// 卫生清理失败不翻转退出码：套件本身的成败以测试结果为准，
			// 残留是否复发由 TestSuiteLeavesNoRepoRegistryResidue 哨兵盯住。
			fmt.Fprintf(os.Stderr, "specrune 测试: 注销测试期间新增的仓库注册失败: %v\n", err)
		}
	}
	os.Exit(code)
}

// 哨兵：TestMain 必须剥掉 SPECRUNE_REPO，否则继承自外层会话（如 SpecRune
// 子代理）的仓库根会劫持所有 repoRoot() 解析，测试隔离失效（事故见 TestMain
// 注释）。后续测试仍可用 t.Setenv 覆盖，这里只锁「套件启动时它是空的」。
func TestSuiteStartsWithoutRepoEnv(t *testing.T) {
	if v := os.Getenv("SPECRUNE_REPO"); v != "" {
		t.Fatalf("SPECRUNE_REPO 应被 TestMain 剥离，实际为 %q", v)
	}
}
