//go:build windows

package specrune

import "golang.org/x/sys/windows"

// processAlive 用 OpenProcess + WaitForSingleObject 探测进程存活：
// 拿句柄，看这个句柄是不是还「未触发信号」。
//
// 为什么不能用 os.Process.Signal(syscall.Signal(0))：Go 在 Windows 上只
// 给 os.Process.Signal 实现了 Kill 一条语义，其余信号一律返回 EWINDOWS
// （os/exec_windows.go 里 Signal 的分支只认 Kill）。于是「发 0 号信号
// 探一下」这个 POSIX 惯用法在 Windows 上恒失败——之前的 pidAlive 就栽在这里，
// 对任何 pid（含调用方自己）都返回 false，消融项目锁在 Windows 上形同虚设。
//
// 为什么不用 GetExitCodeProcess == STILL_ACTIVE（也就是「退出码是 259 就
// 当它还活着」这个 Win32 生态里最常见的写法）：259 **同时是一个合法的进程
// 退出码**，任何调过 ExitProcess(259) / return 259 的程序都会和 STILL_ACTIVE
// 撞上，MSDN 也明说这两种情况无法区分。拿它当判据的失败方向恰恰是最坏的那个：
// 判据命中时 acquireAblationLock 走的是「持锁进程还活着」那条分支、直接返错，
// 压根到不了年龄闸门——于是这把锁会被**永久**判成在用，用户每次重试都只看到
// 「已有另一个消融操作在进行中」，而那个操作早就退出了。这正是 pidAlive 存在
// 要消灭的那种活锁（见 ablationstore.go 里 pidAlive 的注释），换个判据不能把
// 它请回来。句柄的信号状态没有这个歧义：进程一终止句柄就触发，一次就问准。
//
// 为什么不用 os.FindProcess：它在 Windows 上对**任何** pid 都返回非 nil 的
// *os.Process，找不到进程也不例外（错误被编码进 Process 的状态里，不在返回值上），
// 所以单靠它判断不了任何事，必须真的去问系统。
//
// 拿不到句柄就判死：OpenProcess 失败绝大多数是 pid 不存在，而「另一个用户的
// 进程导致 ACCESS_DENIED」在本工具的场景里不成立——消融锁的持锁者总是同一
// 个用户跑起来的 specrune。这里选择判死而不是判活，是为了保住「崩溃后不留
// 死锁」这个 pidAlive 存在的理由；万一真的误判，活锁由 acquireAblationLock
// 的锁文件年龄兜底兜住（见 ablationstore.go）。
func processAlive(pid int) bool {
	// PROCESS_QUERY_LIMITED_INFORMATION 是 Vista 起的受限查询权限，普通用户
	// 查自己的进程不需要提权；SYNCHRONIZE 是 WaitForSingleObject 的硬性前提
	// （句柄没有这个访问权就调不动），两者都不要求 PROCESS_QUERY_INFORMATION
	// 那套更宽的权限。
	handle, err := windows.OpenProcess(
		windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE,
		false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	// 第二个参数 0 = 立刻返回，不等：进程句柄已终止时触发信号，存活时超时。
	event, err := windows.WaitForSingleObject(handle, 0)
	if err != nil {
		return false
	}
	return event == uint32(windows.WAIT_TIMEOUT)
}
