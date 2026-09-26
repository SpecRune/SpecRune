//go:build windows

package daemon

import (
	"os/exec"
	"syscall"
)

// createNoWindow = CREATE_NO_WINDOW，系统不再为子进程分配新控制台。
//
// syscall 包在 Windows 上没有导出这个名字（同 detachedProcess 的处理），
// 按 Win32 的值定义。
const createNoWindow = 0x08000000

// hideSubagentWindow 隐藏子代理进程的控制台窗口。
//
// 守护进程自身经 applyDetachAttrs 以 DETACHED_PROCESS 启动，没有控制台可
// 继承；它派生的 node.exe 是 console 子系统程序，每次派发都会被系统分配
// 一个新控制台——子代理跑几分钟，黑框就挂几分钟。CREATE_NO_WINDOW 从
// 分配源头掐掉；HideWindow（STARTF_USESHOWWINDOW+SW_HIDE）是另一条等效
// 通路，对 console 程序是双保险，无副作用。
//
// 只隐藏窗口，不动 stdout/stderr 管道——子代理的输出照常被守护进程收集。
func hideSubagentWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNoWindow
	cmd.SysProcAttr.HideWindow = true
}
