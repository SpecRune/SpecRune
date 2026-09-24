//go:build !windows

package daemon

import (
	"os/exec"
	"syscall"
)

// applyDetachAttrs 让守护进程脱离启动它的终端。
//
// `Setsid` 开一个新会话，于是守护进程没有控制终端、也不在任何终端
// 的进程组里——终端关闭时发给进程组的 SIGHUP 不会到达它。
func applyDetachAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
