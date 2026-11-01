//go:build !windows

package specrune

import (
	"os"
	"syscall"
)

// processAlive 用「发 0 号信号」探测进程存活——POSIX 的标准做法：
// kill(pid, 0) 不投递任何信号，只做权限与存在性检查，返回 ESRCH 才代表
// 进程不在。Windows 上这条语义不存在（见 processalive_windows.go），
// 所以两平台各一份实现，pidAlive 留在 ablationstore.go 做跨平台入口。
//
// 判据是「Signal 是否报错」而不是错误码：本工具的所有持锁者都是同一用户
// 跑起来的进程，EPERM 这类「进程在、但我们发不了信号」的情形不在预期内，
// 按已死处理即可——真有偏差时由 acquireAblationLock 的锁文件年龄兜底兜住。
func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	defer func() { _ = proc.Release() }()
	return proc.Signal(syscall.Signal(0)) == nil
}
