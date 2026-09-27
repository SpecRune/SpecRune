//go:build windows

package platform

import (
	"os"
	"syscall"
	"unsafe"
)

// PROCESS_QUERY_LIMITED_INFORMATION 允许在不具备完全权限时查询进程状态。
const processQueryLimitedInformation = 0x1000

// STILL_ACTIVE 是 GetExitCodeProcess 在进程仍在运行时的返回值。
const stillActive = 259

var (
	kernel32Proc           = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess        = kernel32Proc.NewProc("OpenProcess")
	procGetExitCodeProcess = kernel32Proc.NewProc("GetExitCodeProcess")
	procCloseHandle        = kernel32Proc.NewProc("CloseHandle")
)

// signalProbe 在 Windows 上用 OpenProcess + GetExitCodeProcess 探测进程存活。
//
// 不使用 os.Process.Signal(0)：Windows 上 Signal 只支持 Kill，传 0 会
// 直接返回错误，无法区分「进程不存在」与「不支持该操作」。
func signalProbe(p *os.Process) bool {
	pid := uint32(p.Pid)
	h, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return false
	}
	defer func() { _, _, _ = procCloseHandle.Call(h) }()

	var code uint32
	ret, _, _ := procGetExitCodeProcess.Call(h, uintptr(unsafe.Pointer(&code)))
	if ret == 0 {
		return false
	}
	return code == stillActive
}
