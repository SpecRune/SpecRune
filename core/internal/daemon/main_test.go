package daemon

import (
	"os"
	"testing"
)

// TestMain 给测试进程打上「禁止拉起守护进程」标记，供 spawnDaemon 检查。
//
// 维护契约：任何会触发惰性启动链路（daemon.EnsureDaemon）的测试包都必须
// 有这份 TestMain——漏设的包一旦走到 spawn，测试二进制会递归执行测试套件
// （根因与事故复盘见
// ../../../../../.agents/notes/implemented/testing/2026-09-25-no-daemon-spawn-under-go-test.md）。
// 已覆盖：internal/cli、internal/daemon。生产二进制不经过任何 TestMain，
// 不受影响。
func TestMain(m *testing.M) {
	os.Setenv("SPECRUNE_NO_DAEMON_SPAWN", "1")
	os.Exit(m.Run())
}
