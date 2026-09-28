//go:build windows

package trellis

import (
	"os/exec"
	"syscall"
)

// hideChildWindow 给 git 这类控制台子系统子进程加 CREATE_NO_WINDOW。
//
// 宿主进程可能没有可见控制台（Windows 服务、无控制台的宿主）；此时每个
// git.exe 都会被系统分配新的可见控制台。一次会话收敛要跑多个 git 命令
// （引用探测、journal 提交），表现为注入时弹出若干黑框、瞬间消失。
// CREATE_NO_WINDOW 让子进程仍拿到控制台（git 的 stderr 与 Pager 都挂在
// 上面），只是不再显示窗口。
//
// 注意它与 DETACHED_PROCESS（完全不配控制台）互斥，二者不可叠加在同一
// 进程上：宿主用前者，子进程用后者。
func hideChildWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
