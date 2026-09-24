//go:build windows

package channel

import "golang.org/x/sys/windows"

const stillActive = 259

// pidAlive 判断进程是否存活，语义对齐 Node 的 `process.kill(pid, 0)`。
//
// Windows 没有信号 0，Node 走的是 OpenProcess：能打开或只有权限不足，
// 都算「存在」。我们照抄这个判据，并额外看一眼退出码，避免 pid 被复用
// 后我们把一个已经死掉的会话当成活的（那会让僵尸锁永远回收不了）。
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		// 进程存在但不属于我们：算活着。
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return true
	}
	return code == stillActive
}

// terminateProcess 请求进程结束。Windows 上没有可捕获的「请优雅退出」信号，
// TerminateProcess 就是唯一手段——调用方随后还会等一小段时间，那只是给
// 文件句柄一点释放时间，不是给进程清理的机会。
func terminateProcess(pid int) { terminateWindowsProcess(pid) }

// killProcess 强杀进程。
func killProcess(pid int) { terminateWindowsProcess(pid) }

func terminateWindowsProcess(pid int) {
	if pid <= 0 {
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_ = windows.TerminateProcess(h, 1)
}
