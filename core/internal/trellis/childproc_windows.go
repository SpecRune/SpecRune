//go:build windows

package trellis

import (
	"os/exec"
	"syscall"
)

// hideChildWindow 给 git 这类控制台子系统子进程加 CREATE_NO_WINDOW。
//
// 守护进程以 DETACHED_PROCESS 启动（见 internal/daemon/client_windows.go），
// 自身没有控制台可继承；此时每个 git.exe 都会被系统分配新的可见控制台。
// 一次会话收敛要跑多个 git 命令（引用探测、journal 提交），表现为注入时
// 弹出若干黑框、瞬间消失。CREATE_NO_WINDOW 让子进程仍拿到控制台（git 的
// stderr 与Pager都挂在上面），只是不再显示窗口。
//
// 注意它与 DETACHED_PROCESS（完全不配控制台）互斥，二者不可叠加在同一
// 进程上：宿主用前者，子进程用后者。
func hideChildWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
