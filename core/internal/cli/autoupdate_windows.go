//go:build windows

package cli

import (
	"os/exec"
	"syscall"
)

// prepareDetachedAutoUpdate 隐藏升级子进程的控制台窗口。
//
// 宿主（OpenCode / Pi）可能没有可见控制台；不隐藏时 cmd.exe 与原生二进制
// 每次点火都会闪一个黑框（req:upgrade-contract#auto-update-contract）。
//
// 注意：这里只隐藏窗口，不是 Unix `Setsid` 意义上的「脱离进程树」——Windows
// 的 `taskkill /T` 仍会按父 PID 找到升级进程。升级进程不被连带杀掉靠的是宿主
// 收尾：成功与 error 帧都走 `settleBridgeProcess`，只有 timeout / 管道异常才杀树。
func prepareDetachedAutoUpdate(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= 0x08000000 // CREATE_NO_WINDOW
}

// setAutoUpdateCommandLine 直接给出 CreateProcess 的命令行。
//
// Go 默认的 Windows 参数转义会把内层引号写成 `\"`，而 cmd.exe 不认这种转义；
// 这里必须与 TS 侧 `windowsVerbatimArguments` 同形，原样交给 cmd.exe 解析
// （req:backend/npm-distribution#install-awareness）。
func setAutoUpdateCommandLine(cmd *exec.Cmd, line string) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CmdLine = line
}
