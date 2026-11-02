//go:build windows

package specrune

import (
	"strconv"

	"golang.org/x/sys/windows"
)

// processStartToken 返回进程创建时刻指纹（GetProcessTimes 的 CreationTime）。
//
// 用途：消融锁记录持锁进程的启动指纹，避免 pid 被系统回收给无关进程后，
// 锁被永久判成「在用」（见 ablationstore.go 的 holderAlive）。
// 用 100ns 精度的 FILETIME 而不是退出码之类：pid 复用后的新进程创建时刻
// 必然不同，指纹随之不同，没有「退出码撞上 STILL_ACTIVE」那种歧义。
//
// 拿不到句柄或时间（进程已退、权限不足）返回 ""，调用方按「不确定」处理。
func processStartToken(pid int) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return ""
	}
	return strconv.FormatInt(creation.Nanoseconds(), 10)
}
