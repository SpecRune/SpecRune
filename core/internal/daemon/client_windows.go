//go:build windows

package daemon

import (
	"os/exec"
	"syscall"
)

// detachedProcess = DETACHED_PROCESS，让子进程完全不附带控制台。
//
// Go 的 syscall 包在 Windows 上没有导出这个名字（Unix 构建里自然也没有），
// 所以这里按 Win32 的值定义。它与 CREATE_NEW_PROCESS_GROUP 合起来才是
// 「终端关了它还在」：单用后者时进程仍挂在父控制台上，父终端关闭会带走它。
const detachedProcess = 0x00000008

// applyDetachAttrs 让守护进程脱离启动它的终端。
func applyDetachAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess,
		HideWindow:    true,
	}
}
