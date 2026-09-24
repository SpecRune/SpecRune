//go:build windows

package trellis

import (
	"os/exec"
	"strconv"
	"syscall"
)

// detachHookProcess 在 Windows 上无对应操作。
//
// Windows 没有进程组信号语义，`cmd /c` 的直接子进程是 cmd.exe，真正的活
// 在它的子进程里，因此这里不做任何事——终止交给 killHookTree 里的
// `taskkill /F /T` 按进程树遍历来完成。
func detachHookProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// 显式新建进程组，避免 Ctrl-C 之类的控制台事件直接穿透到钩子，
	// 让超时终止成为唯一的收敛路径。
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP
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
