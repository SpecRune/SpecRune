//go:build windows

package trellis

import (
	"os/exec"
	"strconv"
	"syscall"
)

// createNoWindow = CREATE_NO_WINDOW，系统不再为子进程分配新控制台。
//
// syscall 包在 Windows 上没有导出这个名字（同 daemon 的 detachedProcess
// 的处理），按 Win32 的值定义。
const createNoWindow = 0x08000000

// detachHookProcess 隔离钩子进程：不随父控制台收事件、不闪黑框。
//
// Windows 没有进程组信号语义，`cmd /c` 的直接子进程是 cmd.exe，真正的活
// 在它的子进程里，超时终止交给 killHookTree 里的 `taskkill /F /T` 按
// 进程树遍历来完成；这里只负责启动隔离。
func detachHookProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// 显式新建进程组，避免 Ctrl-C 之类的控制台事件直接穿透到钩子，
	// 让超时终止成为唯一的收敛路径。
	//
	// CREATE_NO_WINDOW 管的是另一件事：钩子宿主（GUI/RPC 形态）没有控制台
	// 可继承时，cmd.exe 这个 console 子系统程序每次都会被分到新控制台，
	// 表现为闪黑框。两者互不替代，按位或叠加。
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP | createNoWindow
}

// killHookTree 用 `taskkill /F /T` 终止整棵进程树，失败再退回直接 Kill。
func killHookTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(cmd.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := kill.Run(); err == nil {
		return
	}
	_ = cmd.Process.Kill()
}
