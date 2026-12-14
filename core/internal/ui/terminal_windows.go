//go:build windows

package ui

import "golang.org/x/sys/windows"

// isTerminalFD 的报告方式是「句柄上能查控制台模式」。
//
// 不用字符设备位：NUL 与 /dev/null 在 Windows 上是字符设备，但 exec.Cmd 不设
// Stdin 时子进程拿到的正是 NUL——按设备位判定会把「没有终端」判成终端
// （2026-12-10 `update --yes` 挂死的那类）。
func isTerminalFD(fd uintptr) bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(fd), &mode) == nil
}
