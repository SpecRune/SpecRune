//go:build !windows

package channel

import (
	"errors"
	"syscall"
)

// pidAlive 判断进程是否存活，等价于 Node 的 `process.kill(pid, 0)`。
//
// 信号 0 不做任何投递，只做权限与存在性检查：
//   - 成功 → 存活
//   - EPERM → 存活，只是不属于当前用户（这是「活着」而不是「死了」，
//     把它当成死了会去偷一个正在被使用的锁）
//   - ESRCH → 不存在
func pidAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	if err == nil {
		return true
	}
	return errors.Is(err, syscall.EPERM)
}

// terminateProcess 请求进程正常结束（SIGTERM）。
func terminateProcess(pid int) { _ = syscall.Kill(pid, syscall.SIGTERM) }

// killProcess 强杀进程（SIGKILL）。
func killProcess(pid int) { _ = syscall.Kill(pid, syscall.SIGKILL) }
