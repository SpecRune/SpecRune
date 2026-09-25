package daemon

import "testing"

// TestSpawnDaemonRefusedUnderGoTest 锁定测试态的拉起禁令。
//
// go test 下 os.Executable() 是测试二进制，收到 "daemon run" 不会分发成
// 守护进程，而是递归再跑一遍测试套件——套件里的惰性启动再拉起下一代，
// 指数倍增（2026-09-25 事故：两分钟上百个进程，开发机强制关机）。
// 禁令由 TestMain 设置的 SPECRUNE_NO_DAEMON_SPAWN 驱动；若环境变量漏设
// 或守卫被移除，本测试最先变红。
func TestSpawnDaemonRefusedUnderGoTest(t *testing.T) {
	if err := spawnDaemon(); err == nil {
		t.Fatal("测试态下 spawnDaemon 必须拒绝拉起（SPECRUNE_NO_DAEMON_SPAWN 未生效？）：" +
			"测试二进制会递归执行测试套件，这是 2026-09-25 资源耗尽事故的根因")
	}
}
