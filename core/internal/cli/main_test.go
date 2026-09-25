package cli

import (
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
func TestMain(m *testing.M) {
	os.Setenv("SPECRUNE_NO_DAEMON_SPAWN", "1")
	os.Exit(m.Run())
}
